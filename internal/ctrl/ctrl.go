// SPDX-License-Identifier: AGPL-3.0-only

package ctrl

import (
	"encoding/binary"
	"errors"
)

// Wire constants from docs/PROTOCOL.md section 7.
const (
	HeaderSize     = 12
	TagSize        = 16
	Overhead       = HeaderSize + TagSize
	MaxDatagram    = 1200
	MaxPlaintext   = MaxDatagram - Overhead // 1172
	FragHeaderSize = 6
	MaxFragPayload = MaxPlaintext - FragHeaderSize // 1166
	MaxFrags       = 4
	CounterLimit   = uint64(1) << 60

	FlagFrag = 0x01
)

// Message types (docs/PROTOCOL.md section 7.6).
const (
	TypeProbe      byte = 0x50
	TypeProbeReply byte = 0x51
	TypePumpPK     byte = 0x52
	TypePumpCT     byte = 0x53
	TypePumpACK    byte = 0x54
	TypePumpDone   byte = 0x55
	TypePing       byte = 0x56
	TypePong       byte = 0x57
	TypeClose      byte = 0x58
	TypeOverlay    byte = 0x59 // docs/PROTOCOL.md section 9.8

	typeFirst = 0x50
	typeLast  = 0x5F
)

// Body sizes fixed by the protocol.
const (
	ProbeSize      = 9
	ProbeReplySize = 27
	PumpPKSize     = 32 + 1216
	PumpCTSize     = 1120 + 32
	PumpACKSize    = 64
	PumpDoneSize   = 0
	CloseSize      = 1
	OverlaySize    = 8
	PingMinSize    = 18
	PingMaxData    = 1024
)

// Errors. None of them carries packet contents or key material.
var (
	ErrMalformed      = errors.New("ctrl: malformed packet")
	ErrUnknownEpoch   = errors.New("ctrl: no keys for this epoch")
	ErrAuth           = errors.New("ctrl: authentication failed")
	ErrReplay         = errors.New("ctrl: replayed or too old")
	ErrCounterLimit   = errors.New("ctrl: counter limit reached")
	ErrTooLarge       = errors.New("ctrl: message too large")
	ErrNoKeys         = errors.New("ctrl: no key set for that epoch")
	ErrBadMessageSize = errors.New("ctrl: wrong body size for message type")
)

// IsControl reports whether a datagram belongs to the control class of the
// socket mux (docs/PROTOCOL.md section 6, row 3).
func IsControl(d []byte) bool {
	return len(d) >= Overhead && d[0] >= typeFirst && d[0] <= typeLast
}

// Header is the cleartext (but authenticated) part of a control packet.
type Header struct {
	Type    byte
	Flags   byte
	Epoch16 uint16
	Counter uint64
}

func (h Header) put(b []byte) {
	b[0] = h.Type
	b[1] = h.Flags
	binary.LittleEndian.PutUint16(b[2:4], h.Epoch16)
	binary.LittleEndian.PutUint64(b[4:12], h.Counter)
}

// ParseHeader reads and checks the header of a received datagram.
func ParseHeader(d []byte) (Header, error) {
	if len(d) < Overhead || len(d) > MaxDatagram {
		return Header{}, ErrMalformed
	}
	h := Header{
		Type:    d[0],
		Flags:   d[1],
		Epoch16: binary.LittleEndian.Uint16(d[2:4]),
		Counter: binary.LittleEndian.Uint64(d[4:12]),
	}
	if !knownType(h.Type) || h.Flags&^FlagFrag != 0 {
		return Header{}, ErrMalformed
	}
	if h.Flags&FlagFrag != 0 != fragmented(h.Type) {
		return Header{}, ErrMalformed
	}
	return h, nil
}

func knownType(t byte) bool { return t >= TypeProbe && t <= TypeOverlay }

// fragmented reports whether a message type always uses fragment framing.
func fragmented(t byte) bool { return t == TypePumpPK || t == TypePumpCT }

// CheckBodySize enforces the exact or bounded body size of each type.
func CheckBodySize(t byte, body []byte) error {
	n := len(body)
	ok := false
	switch t {
	case TypeProbe:
		ok = n == ProbeSize
	case TypeProbeReply:
		ok = n == ProbeReplySize
	case TypePumpPK:
		ok = n == PumpPKSize
	case TypePumpCT:
		ok = n == PumpCTSize
	case TypePumpACK:
		ok = n == PumpACKSize
	case TypePumpDone:
		ok = n == PumpDoneSize
	case TypeClose:
		ok = n == CloseSize
	case TypeOverlay:
		ok = n == OverlaySize
	case TypePing, TypePong:
		if n >= PingMinSize {
			l := int(binary.LittleEndian.Uint16(body[16:18]))
			ok = l <= PingMaxData && n == PingMinSize+l
		}
	}
	if !ok {
		return ErrBadMessageSize
	}
	return nil
}

func nonce(counter uint64) []byte {
	var n [12]byte
	binary.LittleEndian.PutUint64(n[4:], counter)
	return n[:]
}
