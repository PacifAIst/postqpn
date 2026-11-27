// SPDX-License-Identifier: MIT

package relay

import (
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"sort"
	"sync"
	"time"
)

// Config configures a Server.
type Config struct {
	Key         Key
	MaxSessions int           // 0: DefaultMaxSessions
	IdleExpiry  time.Duration // 0: IdleExpiry
	MaxRate     int64         // bytes per second per session, 0: no limit
	MaxBytes    int64         // bytes per session in total, 0: no limit
	Now         func() time.Time
	// Log, if set, gets one line per event worth a log entry (postqpn relay
	// --verbose): a role bound or moved, a refused BIND and why, the first
	// packet forwarded in each direction, an idle pairing dropped. Lines
	// contain the peers' addresses, which the relay sees anyway.
	Log func(string)
}

// SessionSummary is one pairing's activity since the previous Summary.
type SessionSummary struct {
	ID        string         // first 4 bytes of session_id, hex
	Inviter   netip.AddrPort // bound address (zero: not bound)
	Joiner    netip.AddrPort
	Binds     uint64 // valid BINDs (keepalives included)
	Forwarded uint64 // DATA messages forwarded
}

// Stats counts what the relay did. It holds no addresses.
type Stats struct {
	Sessions  int
	Bound     uint64 // valid BINDs answered
	Refused   uint64 // BINDs without a valid ticket, or over the session limit
	Forwarded uint64 // DATA messages forwarded
	Dropped   uint64 // DATA messages not forwarded
}

type session struct {
	addr     [3]netip.AddrPort // by role (index 1 and 2)
	expiry   time.Time         // the ticket's
	lastSeen time.Time
	bytes    int64
	tokens   float64
	refill   time.Time
	started  [3]bool // a packet from this role was forwarded (for the log)
	binds    uint64  // since the last Summary
	fwd      uint64
}

func roleName(r byte) string {
	if r == RoleInviter {
		return "inviter"
	}
	return "joiner"
}

func (s *Server) logf(format string, a ...any) {
	if s.cfg.Log != nil {
		s.cfg.Log(fmt.Sprintf(format, a...))
	}
}

// Summary returns each pairing's activity since the previous call and
// resets the counters.
func (s *Server) Summary() []SessionSummary {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []SessionSummary
	for id, ses := range s.sessions {
		out = append(out, SessionSummary{ID: hex.EncodeToString(id[:4]), Inviter: ses.addr[RoleInviter], Joiner: ses.addr[RoleJoiner], Binds: ses.binds, Forwarded: ses.fwd})
		ses.binds, ses.fwd = 0, 0
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// Server is the relay's state. Handle is safe for concurrent use.
type Server struct {
	cfg       Config
	mu        sync.Mutex
	sessions  map[[SessionIDSize]byte]*session
	lastSweep time.Time
	stats     Stats
}

// NewServer returns a relay with the given key and limits.
func NewServer(c Config) *Server {
	if c.MaxSessions <= 0 {
		c.MaxSessions = DefaultMaxSessions
	}
	if c.IdleExpiry <= 0 {
		c.IdleExpiry = IdleExpiry
	}
	if c.Now == nil {
		c.Now = time.Now
	}
	return &Server{cfg: c, sessions: map[[SessionIDSize]byte]*session{}}
}

// Stats returns the counters.
func (s *Server) Stats() Stats {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := s.stats
	st.Sessions = len(s.sessions)
	return st
}

// Handle decides what to do with one datagram from `from`: the datagram to
// send and where, or ok == false to send nothing. A BIND with a valid ticket
// is answered with BOUND; anything else from someone without a valid ticket
// gets no answer. DATA is forwarded, unchanged and unread, to the other
// role's bound address, and only from the address that bound its own role.
func (s *Server) Handle(d []byte, from netip.AddrPort) (out []byte, to netip.AddrPort, ok bool) {
	m, err := Parse(d)
	if err != nil {
		return nil, to, false
	}
	from = netip.AddrPortFrom(from.Addr().Unmap(), from.Port())
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.cfg.Now()
	s.sweep(now)
	switch m.Op {
	case OpBind:
		if err := VerifyTicket(&s.cfg.Key, m.SessionID, m.Ticket, now); err != nil {
			s.stats.Refused++
			s.logf("refused a BIND from %s: %s", from, refusal(err))
			return nil, to, false
		}
		ses := s.sessions[m.SessionID]
		if ses == nil {
			if len(s.sessions) >= s.cfg.MaxSessions {
				s.stats.Refused++
				s.logf("refused a BIND from %s: already %d pairings (--max-sessions)", from, s.cfg.MaxSessions)
				return nil, to, false
			}
			ses = &session{refill: now, tokens: float64(s.cfg.MaxRate)}
			s.sessions[m.SessionID] = ses
		}
		if ses.addr[m.Role] != from {
			s.logf("pairing %x: %s bound from %s", m.SessionID[:4], roleName(m.Role), from)
		}
		ses.addr[m.Role] = from // a later BIND moves the role (roaming)
		ses.expiry = Expiry(m.Ticket)
		ses.lastSeen = now
		ses.binds++
		s.stats.Bound++
		return Bound(), from, true
	case OpData:
		ses := s.sessions[m.SessionID]
		other := RoleInviter + RoleJoiner - m.Role
		switch {
		case ses == nil, now.After(ses.expiry), ses.addr[m.Role] != from, !ses.addr[other].IsValid(), !s.allow(ses, len(m.Inner), now):
			s.stats.Dropped++
			return nil, to, false
		}
		ses.lastSeen = now
		ses.fwd++
		s.stats.Forwarded++
		if !ses.started[m.Role] {
			ses.started[m.Role] = true
			s.logf("pairing %x: forwarding %s → %s (first packet)", m.SessionID[:4], roleName(m.Role), roleName(other))
		}
		return m.Inner, ses.addr[other], true
	}
	return nil, to, false // BOUND sent to a relay, say
}

// allow applies the byte caps to n more bytes.
func (s *Server) allow(ses *session, n int, now time.Time) bool {
	if s.cfg.MaxBytes > 0 && ses.bytes+int64(n) > s.cfg.MaxBytes {
		return false
	}
	if r := s.cfg.MaxRate; r > 0 {
		ses.tokens += now.Sub(ses.refill).Seconds() * float64(r)
		if ses.tokens > float64(r) {
			ses.tokens = float64(r) // a burst of at most one second
		}
		ses.refill = now
		if ses.tokens < float64(n) {
			return false
		}
		ses.tokens -= float64(n)
	}
	ses.bytes += int64(n)
	return true
}

// sweep drops sessions idle for longer than IdleExpiry (at most once a second).
func (s *Server) sweep(now time.Time) {
	if now.Sub(s.lastSweep) < time.Second {
		return
	}
	s.lastSweep = now
	for id, ses := range s.sessions {
		if now.Sub(ses.lastSeen) > s.cfg.IdleExpiry {
			delete(s.sessions, id)
			s.logf("pairing %x: idle for %s, dropped", id[:4], s.cfg.IdleExpiry)
		}
	}
}

// refusal is the log text for a ticket that did not verify.
func refusal(err error) string {
	switch {
	case errors.Is(err, ErrNoTicket):
		return "no ticket"
	case errors.Is(err, ErrExpired):
		return "expired ticket"
	}
	return "wrong ticket (not made with this relay's key, or for another pairing)"
}

// Serve runs the relay on conn until it is closed.
func (s *Server) Serve(conn *net.UDPConn) error {
	buf := make([]byte, 65536)
	for {
		n, from, err := conn.ReadFromUDPAddrPort(buf)
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return nil
			}
			var ne net.Error
			if errors.As(err, &ne) && ne.Timeout() {
				continue
			}
			continue // ICMP errors surface as read errors on some systems
		}
		if out, to, ok := s.Handle(buf[:n], from); ok {
			_, _ = conn.WriteToUDPAddrPort(out, to)
		}
	}
}
