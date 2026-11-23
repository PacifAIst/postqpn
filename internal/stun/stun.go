// SPDX-License-Identifier: AGPL-3.0-only

package stun

import (
	"encoding/binary"
	"errors"
	"net/netip"
)

// RFC 8489 constants. STUN is big-endian (docs/PROTOCOL.md section 8.1).
const (
	HeaderSize     = 20
	MagicCookie    = 0x2112A442
	TxIDSize       = 12
	typeBindingReq = 0x0001
	typeBindingOK  = 0x0101
	typeBindingErr = 0x0111

	attrMappedAddress    = 0x0001
	attrXORMappedAddress = 0x0020
	familyIPv4           = 0x01
	familyIPv6           = 0x02
)

// Errors.
var (
	ErrNotResponse     = errors.New("stun: not a binding response")
	ErrMalformed       = errors.New("stun: malformed message")
	ErrServerError     = errors.New("stun: server returned an error response")
	ErrUnknownRequired = errors.New("stun: unknown comprehension-required attribute")
	ErrNoAddress       = errors.New("stun: response carries no mapped address")
)

// knownRequired lists the comprehension-required attributes (type < 0x8000)
// this client understands well enough to ignore: RFC 8489 ones and the
// RFC 3489 ones that older servers still send. Anything else in that range
// makes the transaction fail (RFC 8489 section 6.3.3).
var knownRequired = map[uint16]bool{
	0x0001: true, // MAPPED-ADDRESS
	0x0002: true, // RESPONSE-ADDRESS (RFC 3489)
	0x0003: true, // CHANGE-REQUEST (RFC 3489)
	0x0004: true, // SOURCE-ADDRESS (RFC 3489)
	0x0005: true, // CHANGED-ADDRESS (RFC 3489)
	0x0006: true, // USERNAME
	0x0007: true, // PASSWORD (RFC 3489)
	0x0008: true, // MESSAGE-INTEGRITY
	0x0009: true, // ERROR-CODE
	0x000A: true, // UNKNOWN-ATTRIBUTES
	0x000B: true, // REFLECTED-FROM (RFC 3489)
	0x0014: true, // REALM
	0x0015: true, // NONCE
	0x001C: true, // MESSAGE-INTEGRITY-SHA256
	0x001D: true, // PASSWORD-ALGORITHM
	0x001E: true, // USERHASH
	0x0020: true, // XOR-MAPPED-ADDRESS
}

// NewRequest builds a Binding Request with no attributes. In particular it
// sends no SOFTWARE attribute, which would tell STUN operators what program
// is calling.
func NewRequest(txid [TxIDSize]byte) []byte {
	b := make([]byte, HeaderSize)
	binary.BigEndian.PutUint16(b[0:2], typeBindingReq)
	binary.BigEndian.PutUint32(b[4:8], MagicCookie)
	copy(b[8:20], txid[:])
	return b
}

// IsResponse is the socket mux's STUN test (docs/PROTOCOL.md section 6):
// a Binding success or error response with the magic cookie. Both types
// have a non-zero second byte, so a WireGuard packet never matches.
func IsResponse(d []byte) bool {
	if len(d) < HeaderSize || binary.BigEndian.Uint32(d[4:8]) != MagicCookie {
		return false
	}
	t := binary.BigEndian.Uint16(d[0:2])
	return t == typeBindingOK || t == typeBindingErr
}

// Response is a parsed Binding success response.
type Response struct {
	TxID   [TxIDSize]byte
	Mapped netip.AddrPort
}

// TxIDOf returns the transaction ID of a message that passed IsResponse.
func TxIDOf(d []byte) (id [TxIDSize]byte) {
	copy(id[:], d[8:20])
	return id
}

// ParseResponse validates a Binding response and extracts the mapped
// address, preferring XOR-MAPPED-ADDRESS over MAPPED-ADDRESS.
func ParseResponse(d []byte) (*Response, error) {
	if !IsResponse(d) {
		return nil, ErrNotResponse
	}
	n := int(binary.BigEndian.Uint16(d[2:4]))
	if n != len(d)-HeaderSize || n%4 != 0 {
		return nil, ErrMalformed
	}
	r := &Response{TxID: TxIDOf(d)}
	isErr := binary.BigEndian.Uint16(d[0:2]) == typeBindingErr
	var xorAddr, plainAddr netip.AddrPort
	for a := d[HeaderSize:]; len(a) > 0; {
		if len(a) < 4 {
			return nil, ErrMalformed
		}
		typ := binary.BigEndian.Uint16(a[0:2])
		l := int(binary.BigEndian.Uint16(a[2:4]))
		padded := (l + 3) &^ 3
		if len(a) < 4+padded {
			return nil, ErrMalformed
		}
		val := a[4 : 4+l]
		a = a[4+padded:]
		if typ < 0x8000 && !knownRequired[typ] {
			return nil, ErrUnknownRequired
		}
		switch typ {
		case attrXORMappedAddress:
			ap, err := parseAddress(val, true, r.TxID)
			if err != nil {
				return nil, err
			}
			if !xorAddr.IsValid() {
				xorAddr = ap
			}
		case attrMappedAddress:
			ap, err := parseAddress(val, false, r.TxID)
			if err != nil {
				return nil, err
			}
			if !plainAddr.IsValid() {
				plainAddr = ap
			}
		}
	}
	if isErr {
		return nil, ErrServerError
	}
	switch {
	case xorAddr.IsValid():
		r.Mapped = xorAddr
	case plainAddr.IsValid():
		r.Mapped = plainAddr
	default:
		return nil, ErrNoAddress
	}
	return r, nil
}

func parseAddress(v []byte, xor bool, txid [TxIDSize]byte) (netip.AddrPort, error) {
	if len(v) < 4 {
		return netip.AddrPort{}, ErrMalformed
	}
	port := binary.BigEndian.Uint16(v[2:4])
	if xor {
		port ^= MagicCookie >> 16
	}
	var mask [16]byte
	binary.BigEndian.PutUint32(mask[0:4], MagicCookie)
	copy(mask[4:], txid[:])
	switch v[1] {
	case familyIPv4:
		if len(v) != 8 {
			return netip.AddrPort{}, ErrMalformed
		}
		var a [4]byte
		copy(a[:], v[4:8])
		if xor {
			for i := range a {
				a[i] ^= mask[i]
			}
		}
		return netip.AddrPortFrom(netip.AddrFrom4(a), port), nil
	case familyIPv6:
		if len(v) != 20 {
			return netip.AddrPort{}, ErrMalformed
		}
		var a [16]byte
		copy(a[:], v[4:20])
		if xor {
			for i := range a {
				a[i] ^= mask[i]
			}
		}
		return netip.AddrPortFrom(netip.AddrFrom16(a), port), nil
	}
	return netip.AddrPort{}, ErrMalformed
}
