// SPDX-License-Identifier: MIT

package session

import (
	"sync"
	"time"

	"github.com/PacifAIst/postqpn/internal/pqkex"
)

// Link carries what only the platform knows about this device into the
// running session: whether it has a network at all, that the network has
// just changed or the user is looking (so check the connection now), and
// whether anyone can see the app. The Android app sets it from Android's
// own callbacks. A desktop or a server has none (nil) and nothing changes
// for it.
type Link struct {
	mu      sync.Mutex
	offline bool
	hidden  bool
	checks  uint64
	wake    chan struct{}
}

// NewLink returns a Link that is online and visible.
func NewLink() *Link { return &Link{wake: make(chan struct{}, 1)} }

func (l *Link) update(f func()) {
	l.mu.Lock()
	f()
	l.mu.Unlock()
	select {
	case l.wake <- struct{}{}:
	default: // a wake-up is already waiting
	}
}

// Offline says that this device has no network. The session then waits: it
// sends nothing, and the silence does not count against the other device.
func (l *Link) Offline() { l.update(func() { l.offline = true }) }

// Online says that a network came (back) or changed: the session checks the
// connection over it at once.
func (l *Link) Online() { l.update(func() { l.offline = false; l.checks++ }) }

// Check asks the session to test the connection now.
func (l *Link) Check() { l.update(func() { l.checks++ }) }

// SetHidden says whether the app is out of sight (or the screen off): the
// session then wakes the processor as rarely as it can.
func (l *Link) SetHidden(h bool) { l.update(func() { l.hidden = h }) }

// woken is signalled after every change (nil, so never, without a Link).
func (l *Link) woken() <-chan struct{} {
	if l == nil {
		return nil
	}
	return l.wake
}

func (l *Link) state() (offline, hidden bool, checks uint64) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.offline, l.hidden, l.checks
}

const (
	// busyTick is the tick of a connected session that is waiting for an
	// answer (a key exchange round, a check), when idle ticks are on.
	busyTick = 250 * time.Millisecond
	// lateAnswer is how long after an unanswered idle ping the joiner
	// starts asking again every two seconds.
	lateAnswer = 3 * time.Second
	// staleHandshake: WireGuard refuses keys older than 180 s. Go's clock
	// stops while a phone is suspended, so after a sleep wireguard-go would
	// still use such keys and only notice 15 s later that nobody answers.
	staleHandshake = 170 * time.Second
)

// adoptLink takes the Link's state as the session starts.
func (s *Session) adoptLink() {
	if s.cfg.Link != nil {
		s.offline, s.hidden, s.checks = s.cfg.Link.state()
	}
}

// onLink reacts to a change of the Link.
func (s *Session) onLink(now time.Time) {
	was, checks := s.offline, s.checks
	s.offline, s.hidden, s.checks = s.cfg.Link.state()
	switch {
	case s.offline:
		s.checkSeq = 0
		if !was && s.state == StateConnected {
			s.waited = true
			s.out.Wait("No network. The connection waits and continues when a network is back.")
		}
	case was || s.checks != checks:
		s.check(now, true)
	}
}

// check tests the connection: a ping now and every PingInterval until one
// sent from now on is answered. The answer proves that packets pass both
// ways over the network as it is now, and tells the server this device's
// new address (docs/PROTOCOL.md 7.5). strict: end the session after
// CheckSilence without an answer, not only after AwakeSilence.
func (s *Session) check(now time.Time, strict bool) {
	if s.state != StateConnected || s.offline {
		return
	}
	s.checkSeq, s.checkStrict = s.pingSeq+1, strict
	s.awakeSilence = 0
	if s.pump.Busy() {
		s.retransWait, s.retransAt = s.t.RetransmitMin, now
	}
	s.ping(now)
}

// checked: a ping of the check was answered.
func (s *Session) checked() {
	s.checkSeq = 0
	if s.tun != nil && s.tun.KeepaliveOn() {
		last := time.Unix(s.tstats.LastHandshakeSec, 0)
		_ = s.tun.Refresh(wallSince(time.Now(), last) > staleHandshake)
	}
	if s.waited {
		s.waited = false
		s.out.OK("The network is back: the connection continues.")
	}
}

// quiet: the connection has proved itself, so pings only need to keep it
// open and notice its end, every IdlePing. Never while a test counts pings.
func (s *Session) quiet() bool {
	return s.t.IdlePing > s.t.PingInterval && s.pongs >= s.t.IdleAfter && s.cfg.Until == nil
}

// pingDue reports whether to ping now. A quiet joiner whose ping got no
// answer asks again every two seconds: one lost packet must not look like a
// lost server, and a lost server should be noticed soon.
func (s *Session) pingDue(now time.Time) bool {
	if s.offline {
		return false
	}
	if !now.Before(s.nextPing) {
		return true
	}
	return !s.peer.Inviter && s.quiet() && s.awakeSilence > s.t.IdlePing+lateAnswer && now.Sub(s.lastPing) >= 2*s.t.PingInterval
}

// nextTick is how long the session may sleep until its next tick. With
// IdleTick set, a connected session with nothing to wait for wakes the
// processor about once a second, or every HiddenTick when nobody can see
// the app, instead of 20 times a second.
func (s *Session) nextTick(now time.Time) time.Duration {
	if s.t.IdleTick <= s.t.Tick || s.state != StateConnected || s.cfg.Until != nil || !s.settled() {
		return s.t.Tick
	}
	idle := s.t.IdleTick
	if s.hidden {
		idle = max(idle, s.t.HiddenTick)
	}
	if s.offline {
		return idle
	}
	if s.pump.Busy() || s.checkSeq != 0 {
		return max(s.t.Tick, min(busyTick, idle))
	}
	idle = min(idle, s.nextPing.Sub(now))
	if s.pump.Role() == pqkex.Initiator {
		idle = min(idle, s.nextRound.Sub(now))
	}
	return max(idle, s.t.Tick)
}

// settled: everything that follows the first key exchange is done.
func (s *Session) settled() bool {
	if !s.ov.started || s.ov.peer == nil || !s.ov.peerHasMine {
		return false
	}
	return s.cfg.Tunnel == nil || (s.tun != nil && s.tun.KeepaliveOn())
}
