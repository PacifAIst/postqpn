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

// The probe order (docs/PHASE4.md P2, PROTOCOL.md 8.5). With a signal
// channel between the two devices (the mailbox's go1 slot), the session
// decides who sends first, instead of leaving it to when a person pastes a
// code: the inviter goes first. It sends its first probe, then posts go1
// (causal order: the joiner cannot start before it). The joiner sends no
// probe of its own until it sees go1 or receives the inviter's probe, and
// it answers every probe throughout. That fixes the owner's T1 failure,
// where the joiner's early probes broke the inviter's home network.
// No path within OrderAttempt: exit 5, with the role-swap suggestion when
// nothing came back, exactly as in static-file and text pairing.
//
// The opposite-order retry (a quiet pause, then a second attempt with the
// joiner first) is parked (owner, 2026-11-27): in the NAT lab it connected
// the mirror case in only 7 of 20 runs, even with the causal order. Its
// design stays in PROTOCOL.md 8.5; its code is in git history (69d0131).
//
// Without a signal channel (static-file and text pairing) none of this
// applies, and the joiner probes from the start, as before.

// OrderSignal is the signal channel. Post tells the other device that this
// one is probing in the given attempt (only attempt 1 is used); Wait returns
// once the other device has posted it.
type OrderSignal interface {
	Post(ctx context.Context, attempt int) error
	Wait(ctx context.Context, attempt int) error
}

// FileSignal is a test-only OrderSignal: an empty file go1 in a directory
// both devices can see (the NAT lab's namespaces share one file system).
// It stands in for the mailbox until the mailbox exists (a scaffold: P2 is
// not done until the mailbox drives the order, PHASE4.md P2).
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

// orderState is the session's part of the probe order. on is false when
// the session has no signal channel.
type orderState struct {
	on        bool
	holding   bool      // the joiner, until the inviter has gone first
	holdUntil time.Time // the joiner gives up waiting here
	signals   chan int  // attempts the other device has posted
	ctx       context.Context
}

// startOrder begins the attempt (Run calls it when there is a signal channel).
func (s *Session) startOrder(ctx context.Context, now time.Time) {
	o := &s.order
	o.on, o.ctx, o.signals = true, ctx, make(chan int, 1)
	if s.peer.Inviter {
		s.beginAttempt(now)
		return
	}
	o.holding, o.holdUntil = true, s.peer.ProbeDeadline
	go func() {
		if ctx.Err() == nil && s.cfg.Order.Wait(ctx, 1) == nil {
			select {
			case o.signals <- 1:
			case <-ctx.Done():
			}
		}
	}()
	s.out.Wait("Waiting for the other device to send first…")
}

// beginAttempt starts probing. The inviter sends its first probe, then posts
// go1 (causal order, PROTOCOL.md 8.5).
func (s *Session) beginAttempt(now time.Time) {
	s.order.holding = false
	s.prober = punch.NewProber(s.peer.PeerCandidates, now, now.Add(s.t.OrderAttempt), s.t.Probe)
	if s.peer.Inviter {
		for _, pr := range s.prober.Due(now) {
			s.sendProbe(pr)
		}
		ctx := s.order.ctx
		go func() { _ = s.cfg.Order.Post(ctx, 1) }()
	}
}

// onSignal handles the inviter's go1 from Run's loop.
func (s *Session) onSignal(_ int, now time.Time) {
	if s.state == StateFindingPath && s.order.holding {
		s.beginAttempt(now)
	}
}

// onProbeWhileHolding: the inviter's probe reached the waiting joiner, so
// the inviter went first; the joiner starts at once.
func (s *Session) onProbeWhileHolding(now time.Time) {
	if s.order.holding {
		s.beginAttempt(now)
	}
}

// orderTick replaces the plain probe schedule while finding a path.
func (s *Session) orderTick(now time.Time) error {
	if p, ok := s.prober.Decide(now); ok {
		s.lock(p, now)
		return nil
	}
	if s.order.holding {
		if now.After(s.order.holdUntil) {
			s.explainPath()
			return s.noPath()
		}
		return nil
	}
	for _, pr := range s.prober.Due(now) {
		s.sendProbe(pr)
	}
	if s.prober.Expired(now) {
		s.explainPath()
		return s.noPath()
	}
	return nil
}
