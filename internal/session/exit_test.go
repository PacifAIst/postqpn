// SPDX-License-Identifier: MIT

package session

import (
	"errors"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/PacifAIst/postqpn/internal/bundle"
	"github.com/PacifAIst/postqpn/internal/ctrl"
	"github.com/PacifAIst/postqpn/internal/mux"
	"github.com/PacifAIst/postqpn/internal/overlay"
	"github.com/PacifAIst/postqpn/internal/ui"
)

// fakeExit records StartExit and its undo.
type fakeExit struct {
	mu      sync.Mutex
	started netip.Prefix
	stopped bool
}

func (f *fakeExit) start(p netip.Prefix, _ string) (func(), error) {
	f.mu.Lock()
	f.started = p
	f.mu.Unlock()
	return func() { f.mu.Lock(); f.stopped = true; f.mu.Unlock() }, nil
}

// fakeRouter records a desktop exit client's RouteAll, Repin and Close.
type fakeRouter struct {
	mu     sync.Mutex
	iface  string
	pinned []netip.Addr // RouteAll's peer, then each Repin
	closed bool
}

func (f *fakeRouter) route(iface string, peer netip.Addr) (Router, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.iface, f.pinned = iface, append(f.pinned, peer)
	return f, nil
}

func (f *fakeRouter) Repin(peer netip.Addr) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.pinned = append(f.pinned, peer)
	return nil
}

func (f *fakeRouter) Close() { f.mu.Lock(); f.closed = true; f.mu.Unlock() }

func (f *fakeRouter) Report() ([]netip.Addr, string, bool) {
	return []netip.Addr{netip.MustParseAddr("1.1.1.1"), netip.MustParseAddr("9.9.9.9")}, "", true
}

// exitPair runs an inviter (A) and a joiner (B) with in-memory tunnels;
// offer and want set who offers the exit and who wants it.
func exitPair(t *testing.T, offerA, wantB bool) (*TunnelOptions, *TunnelOptions, *fakeExit, string, string) {
	t.Helper()
	ta, tb, fe, _, outA, outB := exitPairRouted(t, offerA, wantB)
	return ta, tb, fe, outA, outB
}

// exitPairRouted is exitPair with a desktop's RouteAll (fakeRouter) on
// both tunnels.
func exitPairRouted(t *testing.T, offerA, wantB bool) (*TunnelOptions, *TunnelOptions, *fakeExit, *fakeRouter, string, string) {
	t.Helper()
	fe, fr := &fakeExit{}, &fakeRouter{}
	ta := &TunnelOptions{Dev: newMemTUN(), Name: "a", StartExit: fe.start, RouteAll: fr.route}
	tb := &TunnelOptions{Dev: newMemTUN(), Name: "b", StartExit: fe.start, RouteAll: fr.route}
	var outA, outB syncBuffer
	done := func(s Snapshot) bool { return s.Tunnel == "up" && s.Pongs >= 2 }
	sa, sb := pairInProcess(t, SelftestTiming(),
		Config{Until: done, Tunnel: ta, OfferExit: offerA, Out: ui.NewPrinter(&outA)},
		Config{Tunnel: tb, WantExit: wantB, Out: ui.NewPrinter(&outB)})
	errA, errB := runBoth(sa, sb)
	if errA != nil || !errors.Is(errB, ui.PeerClosed) {
		t.Fatalf("A: %v, B: %v\n%s\n%s", errA, errB, outA.String(), outB.String())
	}
	return ta, tb, fe, fr, outA.String(), outB.String()
}

// TestExitClientDesktop: on a desktop the exit client's routes come from
// RouteAll, called once the tunnel is up, with the peer's address (the pin
// keeps the tunnel's own packets out of the tunnel), and closed at the end.
// Only B, the client, calls it, and B says where DNS goes.
func TestExitClientDesktop(t *testing.T) {
	_, _, _, fr, _, outB := exitPairRouted(t, true, true)
	fr.mu.Lock()
	defer fr.mu.Unlock()
	if fr.iface != "b" || len(fr.pinned) != 1 || !fr.pinned[0].IsLoopback() || !fr.closed {
		t.Fatalf("RouteAll on %q pinned %v, closed %v", fr.iface, fr.pinned, fr.closed)
	}
	for _, want := range []string{"DNS lookups go to 1.1.1.1 and 9.9.9.9, through the tunnel", "IPv6 is kept off"} {
		if !strings.Contains(outB, want) {
			t.Fatalf("B lacks %q:\n%s", want, outB)
		}
	}
}

// TestExitClientNoOffer: without an exit offered, RouteAll is never called.
func TestExitClientNoOffer(t *testing.T) {
	_, _, _, fr, _, _ := exitPairRouted(t, false, true)
	fr.mu.Lock()
	defer fr.mu.Unlock()
	if len(fr.pinned) != 0 {
		t.Fatalf("RouteAll called without an exit: %v", fr.pinned)
	}
}

// TestExitClientRoaming: when the peer's address changes, the pin follows.
func TestExitClientRoaming(t *testing.T) {
	fr := &fakeRouter{}
	var out syncBuffer
	s := &Session{out: ui.NewPrinter(&out), allRoutes: fr, remote: netip.MustParseAddrPort("203.0.113.9:4500")}
	s.repinExit()
	if len(fr.pinned) != 1 || fr.pinned[0] != netip.MustParseAddr("203.0.113.9") {
		t.Fatalf("pinned %v", fr.pinned)
	}
}

// TestExitRoamingSourceRewriteAttack simulates an on-path attacker on the
// exit client's network: once B's routes are in place, it rewrites the
// outer source address of one authenticated packet from the exit (a PING) to
// an address of its choice. The packet still authenticates, because the
// outer address is not covered by the AEAD. Before the fix, B followed the
// "roaming" peer and moved its pin to that address, so B's own traffic to it
// would have bypassed the tunnel. Now B neither pins nor follows it, warns
// once, and keeps using the exit's real address.
func TestExitRoamingSourceRewriteAttack(t *testing.T) {
	fe, fr := &fakeExit{}, &fakeRouter{}
	ta := &TunnelOptions{Dev: newMemTUN(), Name: "a", StartExit: fe.start}
	tb := &TunnelOptions{Dev: newMemTUN(), Name: "b", RouteAll: fr.route}
	attacker := netip.MustParseAddr("198.51.100.66")
	var rewritten atomic.Bool
	rewrite := func(p *mux.Packet) {
		fr.mu.Lock()
		routed := len(fr.pinned) > 0
		fr.mu.Unlock()
		if routed && len(p.Data) > 0 && p.Data[0] == ctrl.TypePing && rewritten.CompareAndSwap(false, true) {
			p.From = netip.AddrPortFrom(attacker, p.From.Port())
		}
	}
	var outA, outB syncBuffer
	done := func(s Snapshot) bool { return s.Tunnel == "up" && s.Pongs >= 8 }
	sa, sb := pairInProcess(t, SelftestTiming(),
		Config{Until: done, Tunnel: ta, OfferExit: true, Out: ui.NewPrinter(&outA)},
		Config{Tunnel: tb, WantExit: true, Out: ui.NewPrinter(&outB), rewriteIn: rewrite})
	errA, errB := runBoth(sa, sb)
	if errA != nil || !errors.Is(errB, ui.PeerClosed) {
		t.Fatalf("A: %v, B: %v\n%s\n%s", errA, errB, outA.String(), outB.String())
	}
	if !rewritten.Load() {
		t.Fatal("the attack was never simulated: no PING reached B after its routes were set")
	}
	fr.mu.Lock()
	defer fr.mu.Unlock()
	for _, a := range fr.pinned {
		if a == attacker {
			t.Fatalf("B pinned the attacker's address %v (pins %v): its traffic to it would bypass the tunnel", a, fr.pinned)
		}
		if !a.IsLoopback() { // the exit announced 127.0.0.1 and ::1; either may carry the path
			t.Fatalf("B pinned %v, which the exit never announced (pins %v)", a, fr.pinned)
		}
	}
	if len(fr.pinned) == 0 {
		t.Fatal("B set no pin")
	}
	if r, err := netip.ParseAddrPort(sb.Snapshot().Remote); err != nil || !r.Addr().IsLoopback() {
		t.Fatalf("B's remote is %q, want the exit's real address", sb.Snapshot().Remote)
	}
	if !strings.Contains(outB.String(), "never announced") {
		t.Fatalf("B did not warn about the unannounced address:\n%s", outB.String())
	}
}

// TestExitRoamingOnlyToAnnouncedAddresses: a desktop exit client follows
// the exit to a new port, or to another address the exit announced, and
// moves the pin with it; it does not follow to any other address. A session
// without exit routes follows anywhere, as before (no pin can leak).
func TestExitRoamingOnlyToAnnouncedAddresses(t *testing.T) {
	exit := netip.MustParseAddrPort("203.0.113.9:4500")
	second := netip.MustParseAddrPort("198.51.100.20:4500")
	foreign := netip.MustParseAddrPort("198.51.100.66:4500")
	fr := &fakeRouter{}
	var out syncBuffer
	s := &Session{out: ui.NewPrinter(&out), allRoutes: fr, remote: exit,
		peer: Peer{PeerCandidates: []bundle.Candidate{{Kind: bundle.CandPublic, Addr: exit}, {Kind: bundle.CandSrflx, Addr: second}}}}
	s.roam(foreign)
	if s.remote != exit || len(fr.pinned) != 0 || s.roamRefused != 1 {
		t.Fatalf("followed an unannounced address: remote %v, pins %v, refused %d", s.remote, fr.pinned, s.roamRefused)
	}
	newPort := netip.AddrPortFrom(exit.Addr(), 4501)
	s.roam(newPort)
	if s.remote != newPort || len(fr.pinned) != 1 || fr.pinned[0] != exit.Addr() {
		t.Fatalf("a new port of the same address: remote %v, pins %v", s.remote, fr.pinned)
	}
	s.roam(second)
	if s.remote != second || len(fr.pinned) != 2 || fr.pinned[1] != second.Addr() {
		t.Fatalf("an announced address: remote %v, pins %v", s.remote, fr.pinned)
	}
	plain := &Session{out: ui.NewPrinter(&out), remote: exit}
	plain.roam(foreign)
	if plain.remote != foreign {
		t.Fatalf("a session without exit routes must roam freely: remote %v", plain.remote)
	}
}

// TestExitRefusesUnannouncedPath: if the path itself ended up at an address
// the exit never announced (an attacker rewrote the probe replies), the exit
// client sets no routes at all and ends with its own problem, instead of
// pinning that address.
func TestExitRefusesUnannouncedPath(t *testing.T) {
	fr := &fakeRouter{}
	var out syncBuffer
	s := &Session{out: ui.NewPrinter(&out), exitRole: overlay.ExitClient,
		cfg:    Config{Tunnel: &TunnelOptions{Name: "b", RouteAll: fr.route}},
		remote: netip.MustParseAddrPort("198.51.100.66:4500"),
		peer:   Peer{PeerCandidates: []bundle.Candidate{{Kind: bundle.CandPublic, Addr: netip.MustParseAddrPort("203.0.113.9:4500")}}}}
	if err := s.routeAll(); !errors.Is(err, errUnannounced) {
		t.Fatalf("routeAll: %v, want errUnannounced", err)
	}
	if len(fr.pinned) != 0 {
		t.Fatalf("pinned %v", fr.pinned)
	}
}

// TestExitNode: A offers, B wants. B's tunnel is told to carry all traffic,
// A becomes the exit for the agreed range, and A undoes it at the end.
func TestExitNode(t *testing.T) {
	ta, tb, fe, outA, outB := exitPair(t, true, true)
	fe.mu.Lock()
	defer fe.mu.Unlock()
	if !tb.AllTraffic || ta.AllTraffic {
		t.Fatalf("AllTraffic: A %v, B %v", ta.AllTraffic, tb.AllTraffic)
	}
	if fe.started != netip.MustParsePrefix("10.77.0.0/24") || !fe.stopped {
		t.Fatalf("exit started for %v, stopped %v", fe.started, fe.stopped)
	}
	if !strings.Contains(outB, "All internet traffic of this device goes through the other device") ||
		!strings.Contains(outA, "sends its internet traffic out through this one") {
		t.Fatalf("A:\n%s\nB:\n%s", outA, outB)
	}
}

// TestExitWantedNotOffered: B wants an exit that A does not offer: no exit,
// a clear warning on B, and B's tunnel carries only the private network.
func TestExitWantedNotOffered(t *testing.T) {
	_, tb, fe, _, outB := exitPair(t, false, true)
	fe.mu.Lock()
	defer fe.mu.Unlock()
	if tb.AllTraffic || fe.started.IsValid() {
		t.Fatalf("AllTraffic %v, exit started %v", tb.AllTraffic, fe.started)
	}
	if !strings.Contains(outB, "does not offer to be an exit node") {
		t.Fatalf("B:\n%s", outB)
	}
}
