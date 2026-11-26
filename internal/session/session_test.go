// SPDX-License-Identifier: MIT

package session

import (
	"bytes"
	"context"
	"encoding/base32"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/PacifAIst/postqpn/internal/bundle"
	"github.com/PacifAIst/postqpn/internal/ctrl"
	"github.com/PacifAIst/postqpn/internal/mux"
	"github.com/PacifAIst/postqpn/internal/pqkex"
	"github.com/PacifAIst/postqpn/internal/punch"
	"github.com/PacifAIst/postqpn/internal/ui"
)

// syncBuffer collects printer output from both sessions' goroutines.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

// secretForms returns every textual form of a key we would expect a leak to
// take: hex (both cases), base32 and base64 (all variants), whole and as an
// 8-byte prefix.
func secretForms(k []byte) []string {
	var out []string
	for _, b := range [][]byte{k, k[:8]} {
		out = append(out,
			hex.EncodeToString(b), strings.ToUpper(hex.EncodeToString(b)),
			base32.StdEncoding.EncodeToString(b), base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(b),
			base64.StdEncoding.EncodeToString(b), base64.RawStdEncoding.EncodeToString(b),
			base64.URLEncoding.EncodeToString(b), base64.RawURLEncoding.EncodeToString(b))
	}
	return out
}

// TestSelftestAndNoSecretInOutput runs the full selftest and then greps
// everything it printed and every status snapshot for every key the
// sessions ever held (and everything derived from them).
func TestSelftestAndNoSecretInOutput(t *testing.T) {
	var mu sync.Mutex
	var keys [][]byte
	keylog := func(name string, k []byte) {
		mu.Lock()
		defer mu.Unlock()
		keys = append(keys, k)
		if strings.HasPrefix(name, "psk") {
			psk := pqkex.Key(k)
			ek := pqkex.DeriveEpochKeys(&psk)
			keys = append(keys, ek.I2R[:], ek.R2I[:], ek.Confirm[:], ek.WGPSK[:])
		}
	}
	var out syncBuffer
	if err := runSelftest(context.Background(), ui.NewPrinter(&out), SelftestTiming(), keylog); err != nil {
		t.Fatalf("selftest: %v\n%s", err, out.String())
	}
	text := out.String()
	if !strings.Contains(text, "Selftest passed: ") {
		t.Fatalf("no success line:\n%s", text)
	}
	if !strings.Contains(text, "Waiting for post-quantum key exchange") {
		t.Fatal("the waiting-for-post-quantum state was never shown")
	}
	// 3 pairing keys + psk_0 ×2 sessions + ≥3 rounds × 2 sides, each with 4 derived keys.
	if len(keys) < 3+2*5+6*5 {
		t.Fatalf("only %d keys logged", len(keys))
	}
	for _, k := range keys {
		for _, f := range secretForms(k) {
			if strings.Contains(text, f) {
				t.Fatalf("secret material printed: %q", f)
			}
		}
	}
}

// pairInProcess builds two sessions over loopback, as selftest does, with
// per-test timing and hooks.
func pairInProcess(t *testing.T, t1 Timing, cfgA, cfgB Config, mutate ...func(a, b *Peer)) (*Session, *Session) {
	t.Helper()
	opts := bundle.Options{AllowLoopback: true}
	ma, err := mux.Listen(mux.Options{Loopback: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ma.Close() })
	mb, err := mux.Listen(mux.Options{Loopback: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { mb.Close() })
	g := func(m *mux.Mux) []bundle.Candidate {
		return punch.Gather(punch.GatherOptions{Port: m.Port(), HasIPv4: m.HasIPv4(), HasIPv6: m.HasIPv6(), Loopback: true})
	}
	inv, err := NewInviter(time.Now(), bundle.DefaultTTL, g(ma), bundle.NATEasy, 0, opts)
	if err != nil {
		t.Fatal(err)
	}
	j, pb, err := Join(inv.Secret(), inv.Frame, time.Now(), g(mb), bundle.NATEasy, 0, opts)
	if err != nil {
		t.Fatal(err)
	}
	pa, err := inv.AcceptReply(j.ReplyFrame, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range mutate {
		m(&pa, &pb)
	}
	cfgA.Mux, cfgA.Timing = ma, t1
	cfgB.Mux, cfgB.Timing = mb, t1
	sa, err := New(cfgA, pa)
	if err != nil {
		t.Fatal(err)
	}
	sb, err := New(cfgB, pb)
	if err != nil {
		t.Fatal(err)
	}
	return sa, sb
}

func runBoth(sa, sb *Session) (errA, errB error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	ca, cb := make(chan error, 1), make(chan error, 1)
	go func() { ca <- sa.Run(ctx) }()
	go func() { cb <- sb.Run(ctx) }()
	return <-ca, <-cb
}

// TestRound0FailureIsVisibleAndDistinct drops every datagram above 1000
// bytes (the X-Wing messages) on both sides. Probes still work, so the path
// is found; the sessions must then sit visibly in "waiting-pq", and end with
// the dedicated post-quantum message and exit code 6, not "no path".
func TestRound0FailureIsVisibleAndDistinct(t *testing.T) {
	tm := SelftestTiming()
	tm.Round0Timeout = 1500 * time.Millisecond
	big := func(d []byte) bool { return len(d) > 1000 }
	var mu sync.Mutex
	var states []State
	var waitingStatus string
	var out syncBuffer
	onState := func(s Snapshot) {
		mu.Lock()
		defer mu.Unlock()
		states = append(states, s.State)
		if s.State == StateWaitingPQ {
			waitingStatus = s.Format()
		}
	}
	sa, sb := pairInProcess(t, tm,
		Config{Out: ui.NewPrinter(&out), dropOut: big, OnState: onState},
		Config{dropOut: big})
	errA, errB := runBoth(sa, sb)
	for _, err := range []error{errA, errB} {
		var p *ui.Problem
		if !errors.As(err, &p) || (p != ui.PQRound0Failed && p != ui.PeerClosedPQ) {
			t.Fatalf("got %v, want the round-0 post-quantum failure", err)
		}
	}
	if !errors.Is(errA, ui.PQRound0Failed) && !errors.Is(errB, ui.PQRound0Failed) {
		t.Fatal("neither side reported the post-quantum failure")
	}
	if ui.PQRound0Failed.Code != ui.CodePQFailed || ui.PQRound0Failed.Code == ui.NoPath(false).Code {
		t.Fatal("round-0 failure must have its own exit code")
	}
	mu.Lock()
	defer mu.Unlock()
	if !containsState(states, StateWaitingPQ) || containsState(states, StateConnected) {
		t.Fatalf("states %v: must pass through waiting-pq and never claim connected", states)
	}
	if !strings.Contains(waitingStatus, "waiting-pq") || !strings.Contains(waitingStatus, "waiting for the first key exchange") ||
		!strings.Contains(waitingStatus, "exit code 6") || !strings.Contains(waitingStatus, "exit code 5") {
		t.Fatalf("status while waiting:\n%s", waitingStatus)
	}
	if !strings.Contains(out.String(), "Waiting for post-quantum key exchange") {
		t.Fatalf("terminal output never showed the waiting state:\n%s", out.String())
	}
}

func containsState(ss []State, s State) bool {
	for _, x := range ss {
		if x == s {
			return true
		}
	}
	return false
}

// TestStaleKeyFailsClosed: no pump round after round 0, so the key ages out.
// The ending side shows the owner's wording; the peer learns why.
func TestStaleKeyFailsClosed(t *testing.T) {
	tm := SelftestTiming()
	tm.PumpInterval = time.Hour
	tm.PSKWarnAge = 300 * time.Millisecond
	tm.PSKMaxAge = 700 * time.Millisecond
	var out syncBuffer
	sa, sb := pairInProcess(t, tm, Config{Out: ui.NewPrinter(&out)}, Config{Out: ui.NewPrinter(&out)})
	errA, errB := runBoth(sa, sb)
	stale := 0
	for _, err := range []error{errA, errB} {
		switch {
		case errors.Is(err, ui.PQStale):
			stale++
		case errors.Is(err, ui.PeerClosedStale):
		default:
			t.Fatalf("unexpected end: %v", err)
		}
	}
	if stale == 0 {
		t.Fatal("nobody failed closed")
	}
	want := "Session ended because the post-quantum key couldn't be refreshed for 30 minutes — this is a safety feature."
	if ui.PQStale.What != want || ui.PQStale.Do != "Run postqpn invite again to reconnect." {
		t.Fatal("fail-closed wording differs from the owner's text")
	}
	if !strings.Contains(out.String(), "has not been refreshed") {
		t.Fatal("no warning before the fail-closed stop")
	}
}

// TestNoPathFailure: the peer's candidate is a port nobody listens on.
func TestNoPathFailure(t *testing.T) {
	m, err := mux.Listen(mux.Options{Loopback: true})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	var own, peer pqkex.Key
	own[0], peer[0] = 1, 2
	tm := SelftestTiming()
	var out bytes.Buffer
	s, err := New(Config{Mux: m, Timing: tm, Out: ui.NewPrinter(&out)}, Peer{
		OwnWG: own, PeerWG: peer,
		PeerCandidates: []bundle.Candidate{{Kind: bundle.CandLAN, Addr: netip.MustParseAddrPort("127.0.0.1:9")}},
		ProbeDeadline:  time.Now().Add(500 * time.Millisecond),
		OwnNAT:         bundle.NATHard, PeerNAT: bundle.NATHard,
	})
	if err != nil {
		t.Fatal(err)
	}
	err = s.Run(context.Background())
	var p *ui.Problem
	if !errors.As(err, &p) || p.Code != ui.CodeNoPath || !strings.Contains(p.What, "hard NAT on both sides") {
		t.Fatalf("got %v", err)
	}
	// The failure explains itself: what was sent where, and what came back.
	sent := s.probes.Sent
	for _, want := range []string{
		fmt.Sprintf("Sent %d probes", sent),
		fmt.Sprintf("127.0.0.1:9 (its local network address): %d", sent),
		"Received from the other device: 0 probes and 0 replies; 0 unreadable packets.",
	} {
		if sent == 0 || !strings.Contains(out.String(), want) {
			t.Fatalf("missing %q in:\n%s", want, out.String())
		}
	}
}

// TestNoPathShowsBlockedDirection: everything the inviter sends is lost, so
// neither side finds a path. The joiner's probes still reach the inviter,
// and the two outputs must show that: the inviter received probes, the
// joiner received nothing. That is how a failed real-network test tells
// which side's network drops packets.
func TestNoPathShowsBlockedDirection(t *testing.T) {
	tm := SelftestTiming()
	var outA, outB bytes.Buffer
	all := func([]byte) bool { return true }
	short := func(a, b *Peer) {
		a.ProbeDeadline = time.Now().Add(time.Second)
		b.ProbeDeadline = time.Now().Add(time.Second)
	}
	sa, sb := pairInProcess(t, tm, Config{Out: ui.NewPrinter(&outA), dropOut: all}, Config{Out: ui.NewPrinter(&outB)}, short)
	errA, errB := runBoth(sa, sb)
	for _, err := range []error{errA, errB} {
		var p *ui.Problem
		if !errors.As(err, &p) || p.Code != ui.CodeNoPath {
			t.Fatalf("A: %v, B: %v", errA, errB)
		}
	}
	if sa.probes.In == 0 || sb.probes.In != 0 || sb.probes.Replies != 0 {
		t.Fatalf("inviter received %+v, joiner received %+v", sa.probes, sb.probes)
	}
	if !strings.Contains(outB.String(), "Received from the other device: 0 probes and 0 replies") ||
		!strings.Contains(outA.String(), fmt.Sprintf("Received from the other device: %d probes", sa.probes.In)) {
		t.Fatalf("inviter:\n%s\njoiner:\n%s", outA.String(), outB.String())
	}
	if snap := sb.Snapshot(); snap.Probes.Sent == 0 || snap.Probes.Targets == 0 {
		t.Fatalf("snapshot: %+v", snap.Probes)
	}
	// The joiner heard nothing at all: suggest swapping the roles, worded
	// for its own role. The inviter heard probes, so the role order is not
	// the explanation and it gets the general message.
	var pa, pb *ui.Problem
	errors.As(errA, &pa)
	errors.As(errB, &pb)
	if !strings.Contains(pb.Do, "roles swapped: run `postqpn invite` on this device") {
		t.Fatalf("joiner: %q", pb.Do)
	}
	if strings.Contains(pa.Do, "roles swapped") {
		t.Fatalf("inviter: %q", pa.Do)
	}
}

// TestNoPathSwapRolesInviter: an inviter that heard nothing is told to join
// next time; two hard NATs keep their own message (a swap cannot help).
func TestNoPathSwapRolesInviter(t *testing.T) {
	for _, hard := range []bool{false, true} {
		m, err := mux.Listen(mux.Options{Loopback: true})
		if err != nil {
			t.Fatal(err)
		}
		var own, peer pqkex.Key
		own[0], peer[0] = 1, 2
		nat := bundle.NATEasy
		if hard {
			nat = bundle.NATHard
		}
		s, err := New(Config{Mux: m, Timing: SelftestTiming()}, Peer{
			Inviter: true, OwnWG: own, PeerWG: peer,
			PeerCandidates: []bundle.Candidate{{Kind: bundle.CandSrflx, Addr: netip.MustParseAddrPort("127.0.0.1:9")}},
			ProbeDeadline:  time.Now().Add(300 * time.Millisecond),
			OwnNAT:         nat, PeerNAT: nat,
		})
		if err != nil {
			t.Fatal(err)
		}
		err = s.Run(context.Background())
		m.Close()
		var p *ui.Problem
		if !errors.As(err, &p) || p.Code != ui.CodeNoPath {
			t.Fatalf("hard=%v: %v", hard, err)
		}
		swapped := strings.Contains(p.Do, "roles swapped: run `postqpn join` on this device")
		if swapped == hard {
			t.Fatalf("hard=%v: %q", hard, p.Do)
		}
	}
}

func TestProbeReplyEncoding(t *testing.T) {
	b := probeReply([]byte("12345678"), netip.MustParseAddrPort("203.0.113.7:51243"))
	if len(b) != ctrl.ProbeReplySize || b[8] != 4 || b[9] != 0x2b || b[10] != 0xc8 || !bytes.Equal(b[11:15], []byte{203, 0, 113, 7}) {
		t.Fatalf("%x", b)
	}
}

// TestTriggeredCheckFixesOneWayReachability: one side's advertised addresses
// are useless (as with a symmetric NAT that picks a new port for the peer),
// but the other side's probes reach it. The ICE-style triggered check must
// still give BOTH sides a path, whichever of them is the pump initiator, so
// the failure is never misreported as a post-quantum problem.
func TestTriggeredCheckFixesOneWayReachability(t *testing.T) {
	dead := []bundle.Candidate{{Kind: bundle.CandLAN, Addr: netip.MustParseAddrPort("127.0.0.1:9")}}
	for _, side := range []string{"inviter has dead candidates", "joiner has dead candidates"} {
		t.Run(side, func(t *testing.T) {
			tm := SelftestTiming()
			done := func(s Snapshot) bool { return s.State == StateConnected && s.Pongs >= 2 }
			sa, sb := pairInProcess(t, tm, Config{Until: done}, Config{},
				func(a, b *Peer) {
					if side == "inviter has dead candidates" {
						a.PeerCandidates = dead
					} else {
						b.PeerCandidates = dead
					}
				})
			errA, errB := runBoth(sa, sb)
			if errA != nil || !errors.Is(errB, ui.PeerClosed) {
				t.Fatalf("A: %v, B: %v", errA, errB)
			}
		})
	}
}

// TestRound0NeverStartedIsAPathProblem: the initiator's key-exchange packets
// never arrive (not even the small second fragment), so the responder must
// call it a one-way path problem (exit 5), never a large-packet problem.
func TestRound0NeverStartedIsAPathProblem(t *testing.T) {
	tm := SelftestTiming()
	tm.Round0Timeout = 1500 * time.Millisecond
	dropPump := func(d []byte) bool { return d[0] >= ctrl.TypePumpPK && d[0] <= ctrl.TypePumpDone }
	sa, sb := pairInProcess(t, tm, Config{}, Config{})
	// Drop pump packets sent by whichever side is the initiator.
	ini, res := sa, sb
	if sa.pump.Role() != pqkex.Initiator {
		ini, res = sb, sa
	}
	ini.cfg.dropOut = dropPump
	errI, errR := runBoth(ini, res)
	if !errors.Is(errR, ui.OneWayPath) && !errors.Is(errR, ui.PeerClosedPQ) {
		t.Fatalf("responder: %v", errR)
	}
	if errors.Is(errR, ui.PQRound0Failed) {
		t.Fatal("responder blamed packet size although nothing arrived")
	}
	if !errors.Is(errI, ui.PQRound0Failed) && !errors.Is(errI, ui.PeerClosedPQ) {
		t.Fatalf("initiator: %v", errI)
	}
	if errors.Is(errI, ui.PeerClosedPQ) && errors.Is(errR, ui.PeerClosedPQ) {
		t.Fatal("both sides claim the other one failed")
	}
	if ui.OneWayPath.Code != ui.CodeNoPath {
		t.Fatal("a one-way path is a path problem (exit 5)")
	}
}

// TestWireGuardPSKFollowsEveryEpoch runs the full session with in-memory
// tunnels: after every install (docs/PROTOCOL.md section 9.7) WireGuard must
// hold exactly wgpsk of the new epoch, and no longer the previous one, on
// both sides; and data must flow through the tunnel.
func TestWireGuardPSKFollowsEveryEpoch(t *testing.T) {
	type side struct {
		mu     sync.Mutex
		chain  [][]byte // psk_0, psk_1, ... in the order the session derived them
		checks int
		bad    string
	}
	var sa, sb side
	keylogFor := func(sd *side) func(string, []byte) {
		return func(name string, k []byte) {
			if strings.HasPrefix(name, "psk") {
				sd.mu.Lock()
				sd.chain = append(sd.chain, k)
				sd.mu.Unlock()
			}
		}
	}
	checkFor := func(sd *side) func(*Session, uint64) {
		return func(s *Session, epoch uint64) {
			sd.mu.Lock()
			defer sd.mu.Unlock()
			if s.tun == nil && epoch == 1 {
				return // the tunnel starts once the overlay range is agreed (PROTOCOL.md 9.8)
			}
			sd.checks++
			if s.tun == nil || int(epoch) >= len(sd.chain) {
				sd.bad = "no tunnel or unknown epoch"
				return
			}
			cur := pqkex.Key(sd.chain[epoch])
			prev := pqkex.Key(sd.chain[epoch-1])
			want, old := pqkex.DeriveEpochKeys(&cur).WGPSK, pqkex.DeriveEpochKeys(&prev).WGPSK
			if !s.tun.PSKMatches(&want) || s.tun.PSKMatches(&old) {
				sd.bad = fmt.Sprintf("epoch %d: WireGuard does not hold wgpsk_%d", epoch, epoch)
			}
		}
	}
	tm := SelftestTiming()
	ta, tb := newMemTUN(), newMemTUN()
	var passed atomic.Bool
	done := func(s Snapshot) bool { return s.Epoch >= 3 && passed.Load() }
	a, b := pairInProcess(t, tm,
		Config{Until: done, keylog: keylogFor(&sa), afterInstall: checkFor(&sa), Tunnel: &TunnelOptions{Dev: ta, Name: "a"}},
		Config{keylog: keylogFor(&sb), afterInstall: checkFor(&sb), Tunnel: &TunnelOptions{Dev: tb, Name: "b"}})
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	go func() { passed.Store(tunnelPings(ctx, a, b, ta, tb, 2)) }()
	errA, errB := runBoth(a, b)
	if errA != nil || !errors.Is(errB, ui.PeerClosed) {
		t.Fatalf("A: %v, B: %v", errA, errB)
	}
	for name, sd := range map[string]*side{"A": &sa, "B": &sb} {
		if sd.bad != "" || sd.checks < 2 {
			t.Fatalf("%s: %d installs checked, problem: %q", name, sd.checks, sd.bad)
		}
	}
}

func TestStatusFormatTunnel(t *testing.T) {
	waiting := Snapshot{State: StateWaitingPQ, Tunnel: "waiting", TunnelName: "pqn0", Round0Left: 12 * time.Second}.Format()
	if !strings.Contains(waiting, "Tunnel:         not started") || !strings.Contains(waiting, "exit code 6") || !strings.Contains(waiting, "exit code 5") {
		t.Fatalf("waiting:\n%s", waiting)
	}
	up := Snapshot{State: StateConnected, Epoch: 4, Tunnel: "up", TunnelName: "pqn0", OwnIP: "10.77.0.1", PeerIP: "10.77.0.2",
		Handshake: 7 * time.Second, TunnelRx: 1234, TunnelTx: 5678}.Format()
	for _, want := range []string{"up on pqn0: this device 10.77.0.1, peer 10.77.0.2", "last handshake 7s ago; 1234 bytes in, 5678 bytes out", "epoch 4"} {
		if !strings.Contains(up, want) {
			t.Fatalf("missing %q in:\n%s", want, up)
		}
	}
	ended := Snapshot{State: StateClosed, Ended: "Your peer ended the session.", EndedCode: ui.CodePeerClosed}.Format()
	if !strings.Contains(ended, "(exit code 7)") {
		t.Fatalf("ended:\n%s", ended)
	}
}

// overlayPair runs two sessions with in-memory tunnels and fake route tables
// (no real interface addresses), and returns both snapshots taken once both
// tunnels carry traffic, plus everything they printed.
func overlayPair(t *testing.T, routesA, routesB []netip.Prefix, forcedA netip.Prefix) (Snapshot, Snapshot, string, error, error) {
	t.Helper()
	ta, tb := newMemTUN(), newMemTUN()
	var out syncBuffer
	var passed atomic.Bool
	var snapA, snapB atomic.Value
	none := func() []netip.Addr { return nil }
	var a, b *Session
	done := func(s Snapshot) bool {
		if passed.Load() {
			snapA.Store(a.Snapshot())
			snapB.Store(b.Snapshot())
			return true
		}
		return false
	}
	a, b = pairInProcess(t, SelftestTiming(),
		Config{Out: ui.NewPrinter(&out).WithPrefix("A: "), Until: done, Overlay: forcedA,
			Tunnel: &TunnelOptions{Dev: ta, Name: "a"}, routes: func() []netip.Prefix { return routesA }, addrs: none},
		Config{Out: ui.NewPrinter(&out).WithPrefix("B: "),
			Tunnel: &TunnelOptions{Dev: tb, Name: "b"}, routes: func() []netip.Prefix { return routesB }, addrs: none})
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	go func() { passed.Store(tunnelPings(ctx, a, b, ta, tb, 2)) }()
	errA, errB := runBoth(a, b)
	if !passed.Load() {
		t.Logf("pings through the tunnel did not complete; status at the end:\nA:\n%s\nB:\n%s", a.Snapshot().Format(), b.Snapshot().Format())
	}
	sa, _ := snapA.Load().(Snapshot)
	sb, _ := snapB.Load().(Snapshot)
	return sa, sb, out.String(), errA, errB
}

// TestOverlayFakeRouteTableTwoPeersAgree is the owner's acceptance test for
// row 14: A's route table already has 10.77.0.0/24; both peers must pick the
// same next range, say why on each side, show it in status, and carry traffic.
func TestOverlayFakeRouteTableTwoPeersAgree(t *testing.T) {
	routesA := []netip.Prefix{netip.MustParsePrefix("0.0.0.0/0"), netip.MustParsePrefix("10.77.0.0/24")}
	sa, sb, out, errA, errB := overlayPair(t, routesA, nil, netip.Prefix{})
	if errA != nil || !errors.Is(errB, ui.PeerClosed) {
		t.Fatalf("A: %v, B: %v\n%s", errA, errB, out)
	}
	pa, _, _ := strings.Cut(sa.Overlay, " ")
	pb, _, _ := strings.Cut(sb.Overlay, " ")
	if pa == "" || pa != pb || pa == "10.77.0.0/24" {
		t.Fatalf("A chose %q, B chose %q", sa.Overlay, sb.Overlay)
	}
	p := netip.MustParsePrefix(pa)
	if sa.OwnIP != sb.PeerIP || sb.OwnIP != sa.PeerIP || !p.Contains(netip.MustParseAddr(sa.OwnIP)) {
		t.Fatalf("addresses: A %s/%s, B %s/%s", sa.OwnIP, sa.PeerIP, sb.OwnIP, sb.PeerIP)
	}
	wantA := "A: ✔ Using overlay " + sa.OwnIP + "/24 (10.77.0.0/24 was in use on this machine)."
	wantB := "B: ✔ Using overlay " + sb.OwnIP + "/24 (10.77.0.0/24 was in use on the other device)."
	if !strings.Contains(out, wantA) || !strings.Contains(out, wantB) {
		t.Fatalf("log lines missing; want\n%s\n%s\ngot:\n%s", wantA, wantB, out)
	}
	if !strings.Contains(sa.Format(), "Overlay:        "+pa+" (10.77.0.0/24 was in use on this machine)") {
		t.Fatalf("status:\n%s", sa.Format())
	}
}

func TestOverlayForced(t *testing.T) {
	f := netip.MustParsePrefix("10.123.0.0/24")
	sa, sb, out, errA, _ := overlayPair(t, nil, nil, f)
	if errA != nil || !strings.HasPrefix(sa.Overlay, "10.123.0.0/24") || !strings.HasPrefix(sb.Overlay, "10.123.0.0/24") {
		t.Fatalf("A %q, B %q, err %v\n%s", sa.Overlay, sb.Overlay, errA, out)
	}
	if !strings.Contains(out, "B: ✔ Using overlay 10.123.0.") || !strings.Contains(sb.Overlay, "--overlay on the other device") {
		t.Fatalf("B did not explain the forced range:\n%s", out)
	}
}

func TestOverlayPeerWithoutTunnel(t *testing.T) {
	ta := newMemTUN()
	none := func() []netip.Addr { return nil }
	a, b := pairInProcess(t, SelftestTiming(),
		Config{Tunnel: &TunnelOptions{Dev: ta, Name: "a"}, routes: func() []netip.Prefix { return nil }, addrs: none},
		Config{})
	start := time.Now()
	errA, errB := runBoth(a, b)
	if !errors.Is(errA, ui.PeerNoTunnel) || !errors.Is(errB, ui.PeerClosedTunnel) {
		t.Fatalf("A: %v, B: %v", errA, errB)
	}
	if time.Since(start) > 10*time.Second {
		t.Fatalf("took %v: the side without a tunnel was not told", time.Since(start))
	}
	if ui.PeerNoTunnel.Code != ui.CodeTunnel {
		t.Fatal("exit code 11 expected")
	}
}

// TestDownErasesKeys: Stop (postqpn down) sends CLOSE, closes the tunnel and
// leaves no key material in the session.
func TestDownErasesKeys(t *testing.T) {
	ta, tb := newMemTUN(), newMemTUN()
	none := func() []netip.Addr { return nil }
	noRoutes := func() []netip.Prefix { return nil }
	var out syncBuffer
	a, b := pairInProcess(t, SelftestTiming(),
		Config{Out: ui.NewPrinter(&out), Tunnel: &TunnelOptions{Dev: ta, Name: "a"}, routes: noRoutes, addrs: none},
		Config{Tunnel: &TunnelOptions{Dev: tb, Name: "b"}, routes: noRoutes, addrs: none})
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	go func() {
		if tunnelPings(ctx, a, b, ta, tb, 1) {
			a.Stop()
		}
	}()
	errA, errB := runBoth(a, b)
	if errA != nil || !errors.Is(errB, ui.PeerClosed) {
		t.Fatalf("A: %v, B: %v", errA, errB)
	}
	var zero pqkex.Key
	if a.peer.OwnWGPriv != ([32]byte{}) || a.pendingWG != zero || a.curWG != zero || a.peer.PSK0 != zero {
		t.Fatal("key material left in the session after postqpn down")
	}
	if a.tun == nil || a.tun.PSKMatches(&zero) {
		t.Fatal("tunnel not closed")
	}
	if !strings.Contains(out.String(), "Stopped by postqpn down") {
		t.Fatalf("output:\n%s", out.String())
	}
	if s := a.Snapshot(); s.State != StateClosed || s.EndedCode != ui.CodeOK {
		t.Fatalf("snapshot %+v", s)
	}
}

// TestJoinerPreContactTTL: the joiner's probes leave with PreContactTTL
// until it hears from the inviter, then with the normal TTL; the inviter
// never changes its TTL; the socket ends with its original TTL
// (docs/PROTOCOL.md section 8.4).
func TestJoinerPreContactTTL(t *testing.T) {
	var mu sync.Mutex
	var seqA, seqB []int
	rec := func(seq *[]int) func(int) {
		return func(ttl int) { mu.Lock(); *seq = append(*seq, ttl); mu.Unlock() }
	}
	done := func(s Snapshot) bool { return s.State == StateConnected && s.Pongs >= 2 }
	sa, sb := pairInProcess(t, SelftestTiming(), Config{Until: done, onTTL: rec(&seqA)}, Config{onTTL: rec(&seqB)})
	if !sa.peer.Inviter || sb.peer.Inviter {
		t.Fatal("pairInProcess roles changed")
	}
	ttl0 := sb.cfg.Mux.TTL()
	errA, errB := runBoth(sa, sb)
	if errA != nil || !errors.Is(errB, ui.PeerClosed) {
		t.Fatalf("A: %v, B: %v", errA, errB)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(seqA) != 0 || len(seqB) != 2 || seqB[0] != punch.PreContactTTL || seqB[1] != 0 {
		t.Fatalf("inviter TTL changes %v, joiner %v", seqA, seqB)
	}
	if got := sb.cfg.Mux.TTL(); got != ttl0 {
		t.Fatalf("joiner TTL after the session: %d, want %d", got, ttl0)
	}
}

// TestJoinerTTLRestoredWhenNothingHeard: a joiner that never hears from the
// inviter keeps the short TTL while searching, says so in its explanation,
// and restores the normal TTL when the session ends.
func TestJoinerTTLRestoredWhenNothingHeard(t *testing.T) {
	var seq []int
	var out bytes.Buffer
	all := func([]byte) bool { return true }
	short := func(a, b *Peer) {
		a.ProbeDeadline = time.Now().Add(time.Second)
		b.ProbeDeadline = time.Now().Add(time.Second)
	}
	sa, sb := pairInProcess(t, SelftestTiming(), Config{dropOut: all},
		Config{Out: ui.NewPrinter(&out), onTTL: func(ttl int) { seq = append(seq, ttl) }}, short)
	ttl0 := sb.cfg.Mux.TTL()
	runBoth(sa, sb)
	if len(seq) != 2 || seq[0] != punch.PreContactTTL || seq[1] != 0 || sb.cfg.Mux.TTL() != ttl0 {
		t.Fatalf("joiner TTL changes %v, TTL now %d, want %d", seq, sb.cfg.Mux.TTL(), ttl0)
	}
	if !strings.Contains(out.String(), fmt.Sprintf("sent its IPv4 probes with TTL %d", punch.PreContactTTL)) {
		t.Fatalf("explanation:\n%s", out.String())
	}
}

// TestPreContactTTLOverride: --test-pre-contact-ttl replaces the protocol's
// value for the joiner (real-network TTL sweeps only).
func TestPreContactTTLOverride(t *testing.T) {
	var mu sync.Mutex
	var seq []int
	done := func(s Snapshot) bool { return s.State == StateConnected && s.Pongs >= 1 }
	sa, sb := pairInProcess(t, SelftestTiming(), Config{Until: done},
		Config{PreContactTTL: 5, onTTL: func(ttl int) { mu.Lock(); seq = append(seq, ttl); mu.Unlock() }})
	runBoth(sa, sb)
	mu.Lock()
	defer mu.Unlock()
	if len(seq) != 2 || seq[0] != 5 || seq[1] != 0 {
		t.Fatalf("joiner TTL changes %v, want [5 0]", seq)
	}
}
