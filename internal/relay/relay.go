// SPDX-License-Identifier: MIT

// Package relay is PostQPN's relay for two peers that find no direct path
// (docs/PHASE4.md P3, PROTOCOL.md section 8.6). It forwards datagrams that
// are already end-to-end encrypted (WireGuard and PostQPN control packets)
// and holds no key that could open them.
//
// It is not an open relay: a peer must present a ticket, minted by the
// relay owner's own devices with the relay key K_r and bound to one
// pairing's session_id, before anything it sends is forwarded. A request
// without a valid ticket gets no answer at all.
package relay

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/binary"
	"errors"
	"time"
)

// Wire constants (PROTOCOL.md 8.6).
const (
	MsgType       = 0x5F // inside the control range: the mux passes it on
	OpBind        = 0x01 // peer → relay: 0x5F ‖ 0x01 ‖ session_id 16 ‖ ticket 24 ‖ role 1
	OpBound       = 0x02 // relay → peer: 0x5F ‖ 0x02
	OpData        = 0x03 // peer → relay: 0x5F ‖ 0x03 ‖ session_id 16 ‖ role 1 ‖ inner datagram
	SessionIDSize = 16
	TicketSize    = 24
	KeySize       = 32
	RoleInviter   = 1
	RoleJoiner    = 2
	BindSize      = 2 + SessionIDSize + TicketSize + 1 // 43
	DataHeader    = 2 + SessionIDSize + 1              // 19
	ticketMACSize = 16
	label         = "postqpn v1 relay"
)

// Timers and limits (PROTOCOL.md 13).
const (
	BindInterval       = 25 * time.Second // peers repeat BIND: keepalive, roaming
	IdleExpiry         = 5 * time.Minute  // a session nobody used for this long is dropped
	DefaultMaxSessions = 64
	TicketGrace        = 24 * time.Hour // a ticket is valid for the invite lifetime plus this
)

// Errors of VerifyTicket and Parse.
var (
	ErrNoTicket  = errors.New("relay: no ticket")
	ErrBadTicket = errors.New("relay: ticket does not verify")
	ErrExpired   = errors.New("relay: ticket expired")
	ErrFormat    = errors.New("relay: malformed message")
)

// Key is the relay key K_r.
type Key [KeySize]byte

// MintTicket returns expiry u64 (little-endian Unix seconds) ‖
// HMAC-SHA256(K_r, "postqpn v1 relay" ‖ session_id ‖ expiry)[0..16].
func MintTicket(k *Key, sessionID [SessionIDSize]byte, expiry time.Time) [TicketSize]byte {
	var t [TicketSize]byte
	binary.LittleEndian.PutUint64(t[:8], uint64(expiry.Unix()))
	copy(t[8:], ticketMAC(k, sessionID, t[:8]))
	return t
}

func ticketMAC(k *Key, sessionID [SessionIDSize]byte, expiry []byte) []byte {
	m := hmac.New(sha256.New, k[:])
	m.Write([]byte(label))
	m.Write(sessionID[:])
	m.Write(expiry)
	return m.Sum(nil)[:ticketMACSize]
}

// VerifyTicket checks a ticket for this session at time now.
func VerifyTicket(k *Key, sessionID [SessionIDSize]byte, t [TicketSize]byte, now time.Time) error {
	if t == ([TicketSize]byte{}) {
		return ErrNoTicket
	}
	if subtle.ConstantTimeCompare(t[8:], ticketMAC(k, sessionID, t[:8])) != 1 {
		return ErrBadTicket
	}
	if exp := int64(binary.LittleEndian.Uint64(t[:8])); exp < 0 || now.Unix() > exp {
		return ErrExpired
	}
	return nil
}

// Expiry returns the expiry time written in a ticket.
func Expiry(t [TicketSize]byte) time.Time {
	return time.Unix(int64(binary.LittleEndian.Uint64(t[:8])), 0)
}

// IsMsg reports whether d is a relay message (its first byte is 0x5F).
func IsMsg(d []byte) bool { return len(d) >= 2 && d[0] == MsgType }

// Bind builds a BIND message.
func Bind(sessionID [SessionIDSize]byte, t [TicketSize]byte, role byte) []byte {
	b := make([]byte, 0, BindSize)
	b = append(b, MsgType, OpBind)
	b = append(b, sessionID[:]...)
	b = append(b, t[:]...)
	return append(b, role)
}

// Bound is the relay's answer to a valid BIND.
func Bound() []byte { return []byte{MsgType, OpBound} }

// AppendData appends a DATA message carrying inner to dst.
func AppendData(dst []byte, sessionID [SessionIDSize]byte, role byte, inner []byte) []byte {
	dst = append(dst, MsgType, OpData)
	dst = append(dst, sessionID[:]...)
	dst = append(dst, role)
	return append(dst, inner...)
}

// Msg is a parsed relay message. Inner aliases the input.
type Msg struct {
	Op        byte
	SessionID [SessionIDSize]byte
	Ticket    [TicketSize]byte
	Role      byte
	Inner     []byte
}

// Parse decodes a relay message strictly: exact lengths, a known operation,
// role 1 or 2.
func Parse(d []byte) (Msg, error) {
	var m Msg
	if !IsMsg(d) {
		return m, ErrFormat
	}
	m.Op = d[1]
	switch m.Op {
	case OpBound:
		if len(d) != 2 {
			return m, ErrFormat
		}
		return m, nil
	case OpBind:
		if len(d) != BindSize {
			return m, ErrFormat
		}
		copy(m.SessionID[:], d[2:18])
		copy(m.Ticket[:], d[18:42])
		m.Role = d[42]
	case OpData:
		if len(d) <= DataHeader {
			return m, ErrFormat
		}
		copy(m.SessionID[:], d[2:18])
		m.Role = d[18]
		m.Inner = d[DataHeader:]
	default:
		return m, ErrFormat
	}
	if m.Role != RoleInviter && m.Role != RoleJoiner {
		return m, ErrFormat
	}
	return m, nil
}
