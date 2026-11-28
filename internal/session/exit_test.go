// SPDX-License-Identifier: MIT

package session

import (
	"errors"
	"net/netip"
	"strings"
	"sync"
	"testing"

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
