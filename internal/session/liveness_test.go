// SPDX-License-Identifier: MIT

package session

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/PacifAIst/postqpn/internal/ui"
)

// TestDefaultTimingToleratesSleep: the inviter (a server) may hear nothing
// from its peer for as long as the post-quantum key may age, because a phone
// with its screen off runs, and sends, nothing for minutes. Until 2026-11-29
// every session ended after 60 s of silence, so a session to a sleeping
// phone ended after a minute (reported on a real Android phone). The joiner
// gives up much sooner, but counts only time it was running.
func TestDefaultTimingToleratesSleep(t *testing.T) {
	d := DefaultTiming()
	if d.PeerSilence < d.PSKMaxAge {
		t.Fatalf("PeerSilence %v < PSKMaxAge %v: a session to a sleeping phone ends while its key is still valid", d.PeerSilence, d.PSKMaxAge)
	}
	if d.SilenceWarn <= 0 || d.SilenceWarn >= d.PeerSilence {
		t.Fatalf("SilenceWarn %v must say so long before the session ends (%v)", d.SilenceWarn, d.PeerSilence)
	}
	if d.SilentPing <= d.PingInterval {
		t.Fatalf("SilentPing %v must be longer than PingInterval %v", d.SilentPing, d.PingInterval)
	}
	if d.AwakeSilence <= 0 || d.AwakeSilence >= d.PeerSilence {
		t.Fatalf("AwakeSilence %v: the joiner must notice a lost inviter long before PeerSilence %v", d.AwakeSilence, d.PeerSilence)
	}
	if d.TickGap <= d.Tick || d.TickGap >= d.AwakeSilence {
		t.Fatalf("TickGap %v must lie between Tick %v and AwakeSilence %v", d.TickGap, d.Tick, d.AwakeSilence)
	}
}

// scaledTiming is the default liveness timers divided by 300 (the 30-minute
// limit becomes 6 s, a minute 200 ms), with fast rounds for the tests.
func scaledTiming() Timing {
	const scale = 300
	d := DefaultTiming()
	tm := SelftestTiming()
	tm.PeerSilence, tm.PSKMaxAge, tm.PSKWarnAge = d.PeerSilence/scale, d.PSKMaxAge/scale, d.PSKWarnAge/scale
	tm.SilenceWarn, tm.SilentPing, tm.AwakeSilence = d.SilenceWarn/scale, d.SilentPing/scale, d.AwakeSilence/scale
	tm.TickGap = 500 * time.Millisecond // above the test's 50 ms ticks, below the 1.5 s sleep
	tm.RetransmitMin, tm.RetransmitMax = 50*time.Millisecond, 200*time.Millisecond
	return tm
}

// TestSessionSurvivesPeerSleep: the joiner B (the phone) sleeps for 1.5 s
// (7.5 minutes at full scale): its event loop stops, as a suspended phone's
// does, and it sends nothing. The inviter A must keep the session, say once
// that B is silent and when B is back, and the session must go on
// refreshing its key and answering pings. With the old 60 s limit, A ended
// the session ("connection lost"); and B's own sleep must not count as
// silence on B.
func TestSessionSurvivesPeerSleep(t *testing.T) {
	var sleeping, slept atomic.Bool
	var start, wake sync.Once
	var wakeEpoch, wakePongs uint64
	freeze := func() {
		if sleeping.Load() {
			time.Sleep(1500 * time.Millisecond)
			sleeping.Store(false)
			slept.Store(true)
		}
	}
	done := func(s Snapshot) bool {
		if s.State == StateConnected && s.Epoch >= 2 {
			start.Do(func() { sleeping.Store(true) })
		}
		if !slept.Load() {
			return false
		}
		wake.Do(func() { wakeEpoch, wakePongs = s.Epoch, s.Pongs })
		return s.Epoch >= wakeEpoch+2 && s.Pongs >= wakePongs+5
	}
	var outA, outB syncBuffer
	sa, sb := pairInProcess(t, scaledTiming(),
		Config{Until: done, Out: ui.NewPrinter(&outA)},
		Config{freeze: freeze, Out: ui.NewPrinter(&outB)})
	errA, errB := runBoth(sa, sb)
	if errA != nil || !errors.Is(errB, ui.PeerClosed) {
		t.Fatalf("the session did not survive the sleep: A %v, B %v\nA:\n%s\nB:\n%s", errA, errB, outA.String(), outB.String())
	}
	if out := outA.String(); !strings.Contains(out, "Nothing heard from the other device") || !strings.Contains(out, "The other device is back.") {
		t.Fatalf("A did not report the silence and the return:\n%s", out)
	}
}

// TestJoinerDetectsLostInviter: the inviter A goes silent for good while the
// joiner B keeps running (A's SSH window was closed and it could not even
// say goodbye). B must end within about AwakeSilence (200 ms here, a minute
// at full scale), so the app can reconnect, while A, the inviter, would
// still wait. The first version of the sleep fix let B wait the full 30
// minutes too, so a phone showed a dead tunnel as connected (reported on a
// real phone).
func TestJoinerDetectsLostInviter(t *testing.T) {
	var dead atomic.Bool
	var diedAt atomic.Int64
	dropA := func([]byte) bool { return dead.Load() }
	watchB := func(s Snapshot) bool {
		if s.State == StateConnected && s.Epoch >= 1 && !dead.Load() {
			diedAt.Store(time.Now().UnixNano())
			dead.Store(true)
		}
		return false
	}
	var outA, outB syncBuffer
	sa, sb := pairInProcess(t, scaledTiming(),
		Config{dropOut: dropA, Out: ui.NewPrinter(&outA)},
		Config{Until: watchB, Out: ui.NewPrinter(&outB)})
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	ca, cb := make(chan error, 1), make(chan error, 1)
	go func() { ca <- sa.Run(ctx) }()
	go func() { cb <- sb.Run(ctx) }()
	var errB error
	select {
	case errB = <-cb:
	case err := <-ca:
		t.Fatalf("the inviter ended first (%v): it must keep waiting for a silent joiner", err)
	}
	took := time.Since(time.Unix(0, diedAt.Load()))
	if !dead.Load() || !errors.Is(errB, ui.ConnectionLostAwake) {
		t.Fatalf("B: %v, want ConnectionLostAwake\n%s", errB, outB.String())
	}
	if limit := scaledTiming().PeerSilence / 2; took > limit {
		t.Fatalf("B noticed the lost inviter after %v, want well under %v", took, limit)
	}
	select {
	case err := <-ca:
		t.Fatalf("the inviter ended on its own (%v) while it should still tolerate the silence", err)
	default:
	}
	cancel()
	<-ca
}

// TestSilencePingsBackOff: while the peer is silent, pings go out at the
// SilentPing interval, not every PingInterval, so a sleeping phone's radio
// is not woken every second.
func TestSilencePingsBackOff(t *testing.T) {
	s := &Session{t: DefaultTiming()}
	if got := s.pingInterval(); got != time.Second {
		t.Fatalf("awake: next ping in %v", got)
	}
	s.silent = true
	if got := s.pingInterval(); got != 25*time.Second {
		t.Fatalf("silent: next ping in %v", got)
	}
}
