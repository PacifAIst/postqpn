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

// exitPair runs an inviter (A) and a joiner (B) with in-memory tunnels;
// offer and want set who offers the exit and who wants it.
func exitPair(t *testing.T, offerA, wantB bool) (*TunnelOptions, *TunnelOptions, *fakeExit, string, string) {
	t.Helper()
	fe := &fakeExit{}
	ta := &TunnelOptions{Dev: newMemTUN(), Name: "a", StartExit: fe.start}
	tb := &TunnelOptions{Dev: newMemTUN(), Name: "b", StartExit: fe.start}
	var outA, outB syncBuffer
	done := func(s Snapshot) bool { return s.Tunnel == "up" && s.Pongs >= 2 }
	sa, sb := pairInProcess(t, SelftestTiming(),
		Config{Until: done, Tunnel: ta, OfferExit: offerA, Out: ui.NewPrinter(&outA)},
		Config{Tunnel: tb, WantExit: wantB, Out: ui.NewPrinter(&outB)})
	errA, errB := runBoth(sa, sb)
	if errA != nil || !errors.Is(errB, ui.PeerClosed) {
		t.Fatalf("A: %v, B: %v\n%s\n%s", errA, errB, outA.String(), outB.String())
	}
	return ta, tb, fe, outA.String(), outB.String()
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
