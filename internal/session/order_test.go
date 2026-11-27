// SPDX-License-Identifier: MIT

package session

import (
	"context"
	"errors"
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
	"github.com/PacifAIst/postqpn/internal/ui"
)

// eventSeq orders test events across goroutines; clock readings can tie
// (Go's clock on Windows advances in steps).
var eventSeq atomic.Int64

// memSignal is an in-memory OrderSignal shared by two in-process sessions.
type memSignal struct {
	mu     sync.Mutex
	posted map[int]time.Time
	seq    map[int]int64
	ch     map[int]chan struct{}
}

func newMemSignal() *memSignal {
	return &memSignal{posted: map[int]time.Time{}, seq: map[int]int64{}, ch: map[int]chan struct{}{}}
}

func (m *memSignal) chLocked(a int) chan struct{} {
	if m.ch[a] == nil {
		m.ch[a] = make(chan struct{})
	}
	return m.ch[a]
}

func (m *memSignal) Post(_ context.Context, a int) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.posted[a]; !ok {
		m.posted[a], m.seq[a] = time.Now(), eventSeq.Add(1)
		close(m.chLocked(a))
	}
	return nil
}

func (m *memSignal) Wait(ctx context.Context, a int) error {
	m.mu.Lock()
	c := m.chLocked(a)
	m.mu.Unlock()
	select {
	case <-c:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (m *memSignal) at(a int) (time.Time, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.posted[a]
	return t, ok
}

func (m *memSignal) seqOf(a int) int64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.seq[a]
}

func orderTiming() Timing {
	tm := SelftestTiming()
	tm.OrderAttempt = time.Second
	return tm
}

// probeLog records when each device sent a PROBE (not a reply).
type probeLog struct {
	mu    sync.Mutex
	times []time.Time
	seqs  []int64
}

func (l *probeLog) note(d []byte) {
	if len(d) > 0 && d[0] == ctrl.TypeProbe {
		l.mu.Lock()
		l.times = append(l.times, time.Now())
		l.seqs = append(l.seqs, eventSeq.Add(1))
		l.mu.Unlock()
	}
}

// countBefore counts the probes sent before event seq.
func (l *probeLog) countBefore(seq int64) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	n := 0
	for _, s := range l.seqs {
		if s < seq {
			n++
		}
	}
	return n
}

// TestProbeOrderInviterFirst: with a signal channel the joiner sends no
// probe of its own before go1, the inviter sends its first probe before
// posting go1 (causal order, PROTOCOL.md 8.5), and a healthy pair connects.
func TestProbeOrderInviterFirst(t *testing.T) {
	sig := newMemSignal()
	var outA, outB syncBuffer
	var logA, logB probeLog
	done := func(s Snapshot) bool { return s.State == StateConnected && s.Pongs >= 2 }
	sa, sb := pairInProcess(t, orderTiming(),
		Config{Until: done, Order: sig, Out: ui.NewPrinter(&outA), dropOut: func(d []byte) bool { logA.note(d); return false }},
		Config{Order: sig, Out: ui.NewPrinter(&outB), dropOut: func(d []byte) bool { logB.note(d); return false }})
	errA, errB := runBoth(sa, sb)
	if errA != nil || !errors.Is(errB, ui.PeerClosed) {
		t.Fatalf("A: %v, B: %v\n%s\n%s", errA, errB, outA.String(), outB.String())
	}
	if _, ok := sig.at(1); !ok {
		t.Fatal("go1 was never posted")
	}
	if n := logB.countBefore(sig.seqOf(1)); n != 0 {
		t.Fatalf("the joiner sent %d probes before go1", n)
	}
	if logA.countBefore(sig.seqOf(1)) == 0 {
		t.Fatal("go1 was posted before the inviter's first probe")
	}
	if !strings.Contains(outB.String(), "Waiting for the other device to send first") {
		t.Fatalf("joiner:\n%s", outB.String())
	}
}

// TestProbeOrderMirrorGivesSwapHint is the mirror case of docs/PHASE4.md
// P2: everything the inviter sends is lost (the joiner's network takes the
// early packets). With the retry parked, mailbox mode ends like static and
// text pairing: exit 5 after the one attempt, and the joiner, which heard
// nothing, is told to swap the roles. No second attempt is made.
func TestProbeOrderMirrorGivesSwapHint(t *testing.T) {
	sig := newMemSignal()
	var outA, outB syncBuffer
	all := func([]byte) bool { return true }
	sa, sb := pairInProcess(t, orderTiming(),
		Config{Order: sig, Out: ui.NewPrinter(&outA), dropOut: all},
		Config{Order: sig, Out: ui.NewPrinter(&outB)})
	errA, errB := runBoth(sa, sb)
	var pa, pb *ui.Problem
	if !errors.As(errA, &pa) || pa.Code != ui.CodeNoPath || !errors.As(errB, &pb) || pb.Code != ui.CodeNoPath {
		t.Fatalf("A: %v, B: %v", errA, errB)
	}
	if !strings.Contains(pb.Do, "roles swapped: run `postqpn invite` on this device") {
		t.Fatalf("joiner: %q", pb.Do)
	}
	if _, ok := sig.at(2); ok || strings.Contains(outA.String()+outB.String(), "attempt") {
		t.Fatalf("a second attempt was made:\n%s\n%s", outA.String(), outB.String())
	}
}

// TestProbeOrderOneAttempt: a lone device with an unreachable peer probes
// for one attempt (OrderAttempt) and ends with exit 5 and the role-swap
// hint; the inviter posts go1, the joiner never posts anything.
func TestProbeOrderOneAttempt(t *testing.T) {
	for _, inviter := range []bool{true, false} {
		m, err := mux.Listen(mux.Options{Loopback: true})
		if err != nil {
			t.Fatal(err)
		}
		var own, peer pqkex.Key
		own[0], peer[0] = 1, 2
		sig := newMemSignal()
		var out syncBuffer
		tm := orderTiming()
		s, err := New(Config{Mux: m, Timing: tm, Order: sig, Out: ui.NewPrinter(&out)}, Peer{
			Inviter: inviter, OwnWG: own, PeerWG: peer,
			PeerCandidates: []bundle.Candidate{{Kind: bundle.CandLAN, Addr: netip.MustParseAddrPort("127.0.0.1:9")}},
			ProbeDeadline:  time.Now().Add(20 * time.Second),
			OwnNAT:         bundle.NATEasy, PeerNAT: bundle.NATEasy,
		})
		if err != nil {
			t.Fatal(err)
		}
		if !inviter {
			_ = sig.Post(context.Background(), 1) // the inviter's part
		}
		start := time.Now()
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		err = s.Run(ctx)
		cancel()
		m.Close()
		var p *ui.Problem
		if !errors.As(err, &p) || p.Code != ui.CodeNoPath || !strings.Contains(p.Do, "roles swapped") {
			t.Fatalf("inviter=%v: %v\n%s", inviter, err, out.String())
		}
		if d := time.Since(start); d > tm.OrderAttempt+2*time.Second {
			t.Fatalf("inviter=%v: took %v, more than one attempt", inviter, d)
		}
		if _, ok := sig.at(1); !ok {
			t.Fatalf("inviter=%v: no go1", inviter)
		}
		if _, ok := sig.at(2); ok {
			t.Fatalf("inviter=%v: go2 posted", inviter)
		}
	}
}
