// SPDX-License-Identifier: MIT

package relay

import (
	"errors"
	"net"
	"net/netip"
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
		if VerifyTicket(&s.cfg.Key, m.SessionID, m.Ticket, now) != nil {
			s.stats.Refused++
			return nil, to, false
		}
		ses := s.sessions[m.SessionID]
		if ses == nil {
			if len(s.sessions) >= s.cfg.MaxSessions {
				s.stats.Refused++
				return nil, to, false
			}
			ses = &session{refill: now, tokens: float64(s.cfg.MaxRate)}
			s.sessions[m.SessionID] = ses
		}
		ses.addr[m.Role] = from // a later BIND moves the role (roaming)
		ses.expiry = Expiry(m.Ticket)
		ses.lastSeen = now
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
		s.stats.Forwarded++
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
		}
	}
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
