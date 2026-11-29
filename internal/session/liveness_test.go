// SPDX-License-Identifier: MIT

package session

import (
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/PacifAIst/postqpn/internal/ui"
)

// TestDefaultTimingToleratesSleep: a peer may stay silent for as long as
// the post-quantum key may age, because a phone with its screen off runs,
// and sends, nothing for minutes. Until 2026-11-29 PeerSilence was 60 s, so
// every session to a sleeping phone ended after a minute (reported on a
// real Android phone; this test fails with that value).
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
}

// TestSessionSurvivesPeerSleep: the default liveness timers, scaled down by
// 300 (the old 60 s PeerSilence would be 200 ms, the key's 30 minutes are
// 6 s), and both devices silent for 1.5 s (7.5 minutes at full scale), as
// when a phone sleeps. The session must stay up, say once that the other
// device is silent, say when it is back, and go on refreshing its
// post-quantum key and answering pings. With the old PeerSilence it ended
// with "connection lost".
func TestSessionSurvivesPeerSleep(t *testing.T) {
	const scale = 300
	d := DefaultTiming()
	tm := SelftestTiming()
	tm.PeerSilence, tm.PSKMaxAge, tm.PSKWarnAge = d.PeerSilence/scale, d.PSKMaxAge/scale, d.PSKWarnAge/scale
	tm.SilenceWarn, tm.SilentPing = d.SilenceWarn/scale, d.SilentPing/scale
	tm.RetransmitMin, tm.RetransmitMax = 50*time.Millisecond, 200*time.Millisecond

	var asleep, slept atomic.Bool
	var start, wake sync.Once
	var wakeEpoch, wakePongs uint64
	drop := func([]byte) bool { return asleep.Load() }
	done := func(s Snapshot) bool {
		if s.State == StateConnected && s.Epoch >= 2 {
			start.Do(func() {
				asleep.Store(true)
				time.AfterFunc(1500*time.Millisecond, func() { asleep.Store(false); slept.Store(true) })
			})
		}
		if !slept.Load() {
			return false
		}
		wake.Do(func() { wakeEpoch, wakePongs = s.Epoch, s.Pongs })
		return s.Epoch >= wakeEpoch+2 && s.Pongs >= wakePongs+5
	}
	var outA, outB syncBuffer
	sa, sb := pairInProcess(t, tm,
		Config{Until: done, dropOut: drop, Out: ui.NewPrinter(&outA)},
		Config{dropOut: drop, Out: ui.NewPrinter(&outB)})
	errA, errB := runBoth(sa, sb)
	if errA != nil || !errors.Is(errB, ui.PeerClosed) {
		t.Fatalf("the session did not survive the sleep: A %v, B %v\nA:\n%s\nB:\n%s", errA, errB, outA.String(), outB.String())
	}
	for name, out := range map[string]string{"A": outA.String(), "B": outB.String()} {
		if !strings.Contains(out, "Nothing heard from the other device") || !strings.Contains(out, "The other device is back.") {
			t.Fatalf("%s did not report the silence and the return:\n%s", name, out)
		}
	}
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
