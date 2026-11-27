// SPDX-License-Identifier: MIT

package session

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/PacifAIst/postqpn/internal/punch"
)

// The probe order (docs/PHASE4.md, P2). With a signal channel between the
// two devices (the mailbox's go1 and go2 slots), the session decides who
// sends first, instead of leaving it to when a person pastes a code:
//
//   - the device that goes first sends its first probe, then posts its
//     signal (causal order: the other one cannot start before it);
//   - attempt 1: the inviter probes and posts go1; the joiner sends no
//     probe of its own until it sees go1 or hears the inviter;
//   - no path within OrderAttempt: both devices stay quiet for OrderQuiet,
//     so that router state left over from attempt 1 expires;
//   - attempt 2: the joiner probes and posts go2; the inviter starts when
//     it sees go2 or hears the joiner;
//   - no path in attempt 2 either: exit 5, without the role-swap hint
//     (both orders were tried).
//
// "Quiet" means no unsolicited probes. A probe that arrives is always
// answered. While the joiner waits for go1, the inviter's probe also ends
// the wait at once: the inviter has gone first. During the pause a probe
// starts nothing (PROTOCOL.md 8.5): it may be a late probe of the other
// device's attempt 1, and only go2 (for the inviter) or the end of the
// pause (for the joiner) starts attempt 2.
// Without a signal channel (static-file and text pairing) none of this
// applies, and the joiner probes from the start, as before.

// OrderSignal is the signal channel. Post tells the other device that this
// one is probing in the given attempt (1 or 2); Wait returns once the other
// device has posted that attempt.
type OrderSignal interface {
	Post(ctx context.Context, attempt int) error
	Wait(ctx context.Context, attempt int) error
}

// FileSignal is a test-only OrderSignal: empty files go1 and go2 in a
// directory both devices can see (the NAT lab's namespaces share one file
// system). It stands in for the mailbox until the mailbox exists.
type FileSignal struct{ Dir string }

func (f FileSignal) name(attempt int) string {
	return filepath.Join(f.Dir, fmt.Sprintf("go%d", attempt))
}

// Post creates go<attempt>.
func (f FileSignal) Post(_ context.Context, attempt int) error {
	return os.WriteFile(f.name(attempt), nil, 0o644)
}

// Wait polls for go<attempt>.
func (f FileSignal) Wait(ctx context.Context, attempt int) error {
	t := time.NewTicker(200 * time.Millisecond)
	defer t.Stop()
	for {
		if _, err := os.Stat(f.name(attempt)); err == nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-t.C:
		}
	}
}

// orderState is the session's part of the probe order. attempt is 0 when
// the session has no signal channel.
type orderState struct {
	attempt   int       // 1 or 2
	holding   bool      // sending no probes of our own
	want      int       // the attempt whose signal from the other device releases us (0: none)
	quietEnd  time.Time // end of the pause after attempt 1 (zero: no pause)
	holdUntil time.Time // give up waiting here
	signals   chan int  // attempts the other device has posted
	ctx       context.Context
}

// startOrder begins attempt 1 (Run calls it when there is a signal channel).
func (s *Session) startOrder(ctx context.Context, now time.Time) {
	o := &s.order
	o.attempt, o.ctx, o.signals = 1, ctx, make(chan int, 2)
	if s.peer.Inviter {
		s.beginAttempt(now, 1)
		return
	}
	o.holding, o.want, o.holdUntil = true, 1, s.peer.ProbeDeadline
	s.waitSignal(1)
	s.out.Wait("Waiting for the other device to send first…")
}

// beginAttempt starts probing in the given attempt; the device that goes
// first in it tells the other one.
func (s *Session) beginAttempt(now time.Time, attempt int) {
	o := &s.order
	first := s.peer.Inviter == (attempt == 1)
	o.attempt, o.holding, o.want, o.quietEnd = attempt, false, 0, time.Time{}
	s.prober = punch.NewProber(s.peer.PeerCandidates, now, now.Add(s.t.OrderAttempt), s.t.Probe)
	if attempt == 2 {
		who := "the other device"
		if first {
			who = "this device"
		}
		s.out.Wait("Second attempt: %s sends first…", who)
	}
	if first {
		// Causal order (PROTOCOL.md 8.5): the first PROBE goes out before the
		// signal, so the other device cannot start before it. Signalling and
		// probing at the same moment left the order to a race (lab, 2026-11-27).
		for _, pr := range s.prober.Due(now) {
			s.sendProbe(pr)
		}
		ctx := o.ctx
		go func() { _ = s.cfg.Order.Post(ctx, attempt) }()
	}
}

// waitSignal waits in the background for the other device's signal.
func (s *Session) waitSignal(attempt int) {
	o := s.order
	go func() {
		if o.ctx.Err() == nil && s.cfg.Order.Wait(o.ctx, attempt) == nil {
			select {
			case o.signals <- attempt:
			case <-o.ctx.Done():
			}
		}
	}()
}

// onSignal handles the other device's signal from Run's loop.
func (s *Session) onSignal(attempt int, now time.Time) {
	if s.state == StateFindingPath && s.order.holding && attempt == s.order.want {
		s.beginAttempt(now, attempt)
	}
}

// onProbeWhileHolding: a probe from the inviter while the joiner waits for
// go1 means the inviter went first, so attempt 1 starts at once. During the
// pause a probe starts nothing (it is answered by handle as always): it may
// be a late probe of the other device's attempt 1 (a bug until 2026-11-27,
// TestProbeOrderPauseIgnoresLateProbes).
func (s *Session) onProbeWhileHolding(now time.Time) {
	if o := &s.order; o.holding && o.want == 1 {
		s.beginAttempt(now, 1)
	}
}

// orderTick replaces the plain probe schedule while finding a path.
func (s *Session) orderTick(now time.Time) error {
	o := &s.order
	if p, ok := s.prober.Decide(now); ok {
		s.lock(p, now) // a reply can still arrive while holding
		return nil
	}
	if o.holding {
		switch {
		case !s.peer.Inviter && !o.quietEnd.IsZero() && !now.Before(o.quietEnd):
			s.beginAttempt(now, 2) // the joiner goes first in attempt 2
		case now.After(o.holdUntil):
			s.explainPath()
			return s.noPath()
		}
		return nil
	}
	for _, pr := range s.prober.Due(now) {
		s.sendProbe(pr)
	}
	if !s.prober.Expired(now) {
		return nil
	}
	if o.attempt == 2 {
		s.explainPath()
		return s.noPath()
	}
	// Attempt 1 failed: pause, then the opposite order.
	o.holding, o.quietEnd = true, now.Add(s.t.OrderQuiet)
	o.holdUntil = o.quietEnd.Add(s.t.OrderQuiet + s.t.OrderAttempt)
	if s.peer.Inviter {
		o.want = 2
		s.waitSignal(2)
	}
	s.out.Info("  No direct path in the first attempt. Both devices pause for %s, then try the opposite order.", s.t.OrderQuiet)
	return nil
}
