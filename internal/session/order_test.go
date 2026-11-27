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

func (m *memSignal) seqOf(a int) int64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.seq[a]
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

func orderTiming() Timing {
	tm := SelftestTiming()
	tm.OrderAttempt = time.Second
	tm.OrderQuiet = 1500 * time.Millisecond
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

// lastBefore returns the time of the last probe sent before event seq.
func (l *probeLog) lastBefore(seq int64) (time.Time, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for i := len(l.seqs) - 1; i >= 0; i-- {
		if l.seqs[i] < seq {
			return l.times[i], true
		}
	}
	return time.Time{}, false
}

func (l *probeLog) between(a, b time.Time) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	n := 0
	for _, t := range l.times {
		if t.After(a) && t.Before(b) {
			n++
		}
	}
	return n
}

// TestProbeOrderInviterFirst: with a signal channel the joiner sends no
// probe of its own before the inviter has started, and a healthy pair
// connects in attempt 1.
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
	go1, ok := sig.at(1)
	if !ok || logB.between(time.Time{}, go1) != 0 {
		t.Fatalf("go1 posted %v; joiner probes before it: %d", ok, logB.between(time.Time{}, go1))
	}
	// Causal order (PROTOCOL.md 8.5): the inviter's first probe precedes go1.
	if _, ok := logA.lastBefore(sig.seqOf(1)); !ok {
		t.Fatal("go1 was posted before the inviter's first probe")
	}
	if _, ok := sig.at(2); ok || strings.Contains(outA.String()+outB.String(), "Second attempt") {
		t.Fatalf("a second attempt in a healthy pair:\n%s\n%s", outA.String(), outB.String())
	}
	if !strings.Contains(outB.String(), "Waiting for the other device to send first") {
		t.Fatalf("joiner:\n%s", outB.String())
	}
}

// TestProbeOrderRetryConnects is the mirror case of docs/PHASE4.md P2: the
// joiner's network eats everything the inviter sends until the joiner has
// sent first. Attempt 1 (inviter first) fails, both devices stay quiet,
// and attempt 2 (joiner first) connects.
func TestProbeOrderRetryConnects(t *testing.T) {
	sig := newMemSignal()
	tm := orderTiming()
	var outA, outB syncBuffer
	var logA, logB probeLog
	dropA := func(d []byte) bool {
		logA.note(d)
		_, joinerFirst := sig.at(2)
		return !joinerFirst
	}
	done := func(s Snapshot) bool { return s.State == StateConnected && s.Pongs >= 2 }
	sa, sb := pairInProcess(t, tm,
		Config{Until: done, Order: sig, Out: ui.NewPrinter(&outA), dropOut: dropA},
		Config{Order: sig, Out: ui.NewPrinter(&outB), dropOut: func(d []byte) bool { logB.note(d); return false }})
	errA, errB := runBoth(sa, sb)
	if errA != nil || !errors.Is(errB, ui.PeerClosed) {
		t.Fatalf("A: %v, B: %v\n%s\n%s", errA, errB, outA.String(), outB.String())
	}
	for _, want := range []string{"No direct path in the first attempt", "Second attempt: the other device sends first"} {
		if !strings.Contains(outA.String(), want) {
			t.Fatalf("inviter lacks %q:\n%s", want, outA.String())
		}
	}
	if !strings.Contains(outB.String(), "Second attempt: this device sends first") {
		t.Fatalf("joiner:\n%s", outB.String())
	}
	// The pause is quiet: neither device sends a probe of its own.
	go2, _ := sig.at(2)
	// Causal order (PROTOCOL.md 8.5): the joiner's first attempt-2 probe
	// precedes go2. Its last probe before go2 must be that one, not one of
	// attempt 1, which ended a whole pause earlier.
	if last, ok := logB.lastBefore(sig.seqOf(2)); !ok || go2.Sub(last) > 200*time.Millisecond {
		t.Fatalf("go2 was posted before the joiner's first attempt-2 probe (last probe %v before go2)", go2.Sub(last))
	}
	from, to := go2.Add(-tm.OrderQuiet+300*time.Millisecond), go2.Add(-100*time.Millisecond)
	if n := logA.between(from, to) + logB.between(from, to); n != 0 {
		t.Fatalf("%d probes during the pause", n)
	}
}

// TestProbeOrderPauseIgnoresLateProbes: the joiner starts 300 ms after the
// inviter, so its attempt 1 is still running when the inviter's pause
// begins. Those late probes are answered but must not start the inviter's
// attempt 2: only go2 does (PROTOCOL.md 8.5). Before that rule the inviter
// skipped its pause, ran attempt 2 while its packets were still lost, and
// gave up before the joiner's attempt 2 (CI, race detector on macOS,
// 2026-11-27). This test fails every time without the rule.
func TestProbeOrderPauseIgnoresLateProbes(t *testing.T) {
	sig := newMemSignal()
	tm := orderTiming()
	var outA, outB syncBuffer
	var logA probeLog
	dropA := func(d []byte) bool {
		logA.note(d)
		_, joinerFirst := sig.at(2)
		return !joinerFirst
	}
	done := func(s Snapshot) bool { return s.State == StateConnected && s.Pongs >= 2 }
	sa, sb := pairInProcess(t, tm,
		Config{Until: done, Order: sig, Out: ui.NewPrinter(&outA), dropOut: dropA},
		Config{Order: sig, Out: ui.NewPrinter(&outB)})
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	ca, cb := make(chan error, 1), make(chan error, 1)
	startA := time.Now()
	go func() { ca <- sa.Run(ctx) }()
	time.Sleep(300 * time.Millisecond) // the joiner's attempt 1 overlaps the inviter's pause
	go func() { cb <- sb.Run(ctx) }()
	errA, errB := <-ca, <-cb
	if errA != nil || !errors.Is(errB, ui.PeerClosed) {
		t.Fatalf("A: %v, B: %v\n%s\n%s", errA, errB, outA.String(), outB.String())
	}
	if sa.probes.In == 0 {
		t.Fatal("the joiner's late probes never reached the inviter: the test proves nothing")
	}
	// From the end of its attempt 1 until go2 the inviter sends no probe.
	go2, _ := sig.at(2)
	if n := logA.between(startA.Add(tm.OrderAttempt+150*time.Millisecond), go2.Add(-50*time.Millisecond)); n != 0 {
		t.Fatalf("the inviter sent %d probes during its pause\n%s", n, outA.String())
	}
}

// TestProbeOrderBothFail: when neither order works the session ends with
// exit 5, and without the role-swap hint, since both orders were tried.
func TestProbeOrderBothFail(t *testing.T) {
	for _, inviter := range []bool{true, false} {
		m, err := mux.Listen(mux.Options{Loopback: true})
		if err != nil {
			t.Fatal(err)
		}
		var own, peer pqkex.Key
		own[0], peer[0] = 1, 2
		sig := newMemSignal()
		var out syncBuffer
		s, err := New(Config{Mux: m, Timing: orderTiming(), Order: sig, Out: ui.NewPrinter(&out)}, Peer{
			Inviter: inviter, OwnWG: own, PeerWG: peer,
			PeerCandidates: []bundle.Candidate{{Kind: bundle.CandLAN, Addr: netip.MustParseAddrPort("127.0.0.1:9")}},
			ProbeDeadline:  time.Now().Add(20 * time.Second),
			OwnNAT:         bundle.NATEasy, PeerNAT: bundle.NATEasy,
		})
		if err != nil {
			t.Fatal(err)
		}
		// Play the other device's part of the signal.
		go func() {
			if !inviter {
				_ = sig.Post(context.Background(), 1)
				return
			}
			for !strings.Contains(out.String(), "No direct path in the first attempt") {
				time.Sleep(20 * time.Millisecond)
			}
			_ = sig.Post(context.Background(), 2)
		}()
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		err = s.Run(ctx)
		cancel()
		m.Close()
		var p *ui.Problem
		if !errors.As(err, &p) || p.Code != ui.CodeNoPath || strings.Contains(p.Do, "roles swapped") {
			t.Fatalf("inviter=%v: %v\n%s", inviter, err, out.String())
		}
		own1, _ := sig.at(1)
		own2, _ := sig.at(2)
		if own1.IsZero() || own2.IsZero() || !strings.Contains(out.String(), "Second attempt") {
			t.Fatalf("inviter=%v: go1 %v, go2 %v\n%s", inviter, own1, own2, out.String())
		}
	}
}
