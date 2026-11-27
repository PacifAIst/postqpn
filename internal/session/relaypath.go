// SPDX-License-Identifier: MIT

package session

import (
	"time"

	"github.com/PacifAIst/postqpn/internal/bundle"
	"github.com/PacifAIst/postqpn/internal/relay"
)

// The relay (docs/PHASE4.md P3, PROTOCOL.md 8.6). A session with a relay
// binds its role at the relay (BIND with the pairing's ticket), probes the
// relay candidate like any other, and keeps binding as a keepalive while
// the relay path is in use. The mux wraps everything sent to the relay's
// address in DATA; what the relay forwards arrives as ordinary datagrams
// from the relay's address. Packets through the relay stay end-to-end
// encrypted and authenticated, exactly as on a direct path.

// bindRetry: BIND is repeated this often until the relay answers.
const bindRetry = time.Second

func (s *Session) relayRole() byte {
	if s.peer.Inviter {
		return relay.RoleInviter
	}
	return relay.RoleJoiner
}

// probeCandidates is what the session probes: the peer's candidates and,
// with a relay, the relay candidate (the joiner already has it from the
// invite; the inviter adds its own).
func (s *Session) probeCandidates() []bundle.Candidate {
	c := append([]bundle.Candidate(nil), s.peer.PeerCandidates...)
	r := s.peer.Relay.Addr
	if !r.IsValid() {
		return c
	}
	for _, x := range c {
		if x.Kind == bundle.CandRelay && x.Addr == r {
			return c
		}
	}
	return append(c, bundle.Candidate{Kind: bundle.CandRelay, Addr: r})
}

// sendBind sends BIND (a relay message: the mux does not wrap it).
func (s *Session) sendBind(now time.Time) {
	r := s.peer.Relay
	_ = s.cfg.Mux.WriteTo(relay.Bind(r.SessionID, r.Ticket, s.relayRole()), r.Addr)
	wait := relay.BindInterval
	if !s.relayBound {
		wait = bindRetry
	}
	s.nextBind = now.Add(wait)
}

// bindTick repeats BIND (keepalive and roaming) while the relay may be
// needed: until a direct path is locked, and for as long as the relay path
// is in use. After a direct path locks, the relay hears nothing more.
func (s *Session) bindTick(now time.Time) {
	if s.nextBind.IsZero() || now.Before(s.nextBind) {
		return
	}
	if s.locked && !s.viaRelay() {
		s.nextBind = time.Time{}
		return
	}
	s.sendBind(now)
}

// viaRelay reports whether the locked path goes through the relay.
func (s *Session) viaRelay() bool {
	return s.locked && s.peer.Relay.Addr.IsValid() && s.remote == s.peer.Relay.Addr
}
