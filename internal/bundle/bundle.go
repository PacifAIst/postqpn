// SPDX-License-Identifier: MIT

package bundle

import (
	"encoding/binary"
	"errors"
	"io"
	"net/netip"
	"time"

	"golang.org/x/crypto/chacha20poly1305"
)

// Sizes and limits (docs/PROTOCOL.md section 5).
const (
	Magic           = "PQN1"
	Version         = 0x01
	KindInvite      = 0x01
	KindReply       = 0x02
	HeaderSize      = 6
	NonceSize       = chacha20poly1305.NonceSizeX // 24
	TagSize         = 16
	InvitePTSize    = 512
	ReplyPTSize     = 224
	InviteFrameSize = HeaderSize + NonceSize + InvitePTSize + TagSize // 558
	ReplyFrameSize  = HeaderSize + NonceSize + ReplyPTSize + TagSize  // 270
	SessionIDSize   = 16
	MaxCandidates   = 8

	DefaultTTL = 10 * time.Minute
	MaxTTL     = time.Hour
	Skew       = 120 * time.Second
)

// Errors. Each maps to one plain-English message in internal/ui.
var (
	ErrFormat      = errors.New("bundle: not a PostQPN invite or reply")
	ErrVersion     = errors.New("bundle: made by a different PostQPN version")
	ErrKind        = errors.New("bundle: wrong kind (invite where a reply was expected, or the other way round)")
	ErrDecrypt     = errors.New("bundle: cannot decrypt (wrong secret, mistyped, or tampered with)")
	ErrInvalid     = errors.New("bundle: content is invalid")
	ErrExpired     = errors.New("bundle: expired")
	ErrNotYetValid = errors.New("bundle: created in the future (check this device's clock)")
	ErrSession     = errors.New("bundle: reply belongs to a different invite")
	ErrUnsupported = errors.New("bundle: uses a feature this PostQPN version does not have")
)

// CandKind is the kind of a candidate address (docs/PROTOCOL.md section 5.4).
type CandKind uint8

// Candidate kinds.
const (
	CandLAN    CandKind = 1
	CandSrflx  CandKind = 2
	CandPublic CandKind = 3
	CandMapped CandKind = 4
	CandRelay  CandKind = 5
)

// Candidate is one address where a peer may be reachable.
type Candidate struct {
	Kind CandKind
	Addr netip.AddrPort
}

// NATHint summarises the NAT behaviour a peer observed (section 5.5).
type NATHint uint8

// NAT hints.
const (
	NATUnknown      NATHint = 0
	NATNone         NATHint = 1
	NATEasy         NATHint = 2
	NATHard         NATHint = 3
	NATNoUDP        NATHint = 4
	NATUnknownKind  NATHint = 5
	natHintMaxValue         = NATUnknownKind
)

// Flags (section 5.6).
const (
	FlagMailbox        uint8 = 0x01
	FlagNoLAN          uint8 = 0x02
	FlagRelay          uint8 = 0x04 // invites only: a relay candidate and its ticket (PROTOCOL.md 5.6, 8.6)
	knownFlags               = FlagMailbox | FlagNoLAN | FlagRelay
	implemented              = FlagNoLAN | FlagRelay // FlagMailbox arrives with the mailbox (P2)
	RelayTicketSize          = 24
	roleInviter              = 0x01
	roleJoiner               = 0x02
	candLenV4                = 1 + 2 + 4
	candLenV6                = 1 + 2 + 16
	inviteFixedFields        = 68
	replyFixedFields         = 60
	familyIPv4               = 4
	familyIPv6               = 6
	maxSaneUnixSeconds       = 1 << 40 // rejects absurd timestamps before time.Unix
)

// Invite is the decrypted content of an invite.
type Invite struct {
	SessionID  [SessionIDSize]byte
	Created    time.Time
	Expires    time.Time
	WGPublic   [32]byte
	NAT        NATHint
	Flags      uint8
	Candidates []Candidate
	// RelayTicket is set exactly when Flags has FlagRelay; it follows the
	// candidates in the plaintext (the relay's ticket, PROTOCOL.md 8.6).
	RelayTicket [RelayTicketSize]byte
}

// Reply is the decrypted content of a reply.
type Reply struct {
	SessionID  [SessionIDSize]byte
	Created    time.Time
	WGPublic   [32]byte
	NAT        NATHint
	Flags      uint8
	Candidates []Candidate
}

// Options adjust validation. AllowLoopback is for selftest and local tests
// only; real invites never advertise loopback addresses.
type Options struct {
	AllowLoopback bool
}

// MarshalInvite builds the 512-byte invite plaintext, refusing anything the
// parser would reject.
func MarshalInvite(inv *Invite, o Options) ([]byte, error) {
	if err := checkHintFlags(inv.NAT, inv.Flags); err != nil {
		return nil, err
	}
	if inv.WGPublic == [32]byte{} || inv.Created.Unix() <= 0 {
		return nil, ErrInvalid
	}
	if d := inv.Expires.Sub(inv.Created); d <= 0 || d > MaxTTL {
		return nil, ErrInvalid
	}
	pt := make([]byte, InvitePTSize)
	pt[0] = roleInviter
	copy(pt[1:17], inv.SessionID[:])
	binary.LittleEndian.PutUint64(pt[17:25], uint64(inv.Created.Unix()))
	binary.LittleEndian.PutUint64(pt[25:33], uint64(inv.Expires.Unix()))
	copy(pt[33:65], inv.WGPublic[:])
	pt[65] = byte(inv.NAT)
	pt[66] = inv.Flags
	if err := checkRelay(inv.Flags, inv.Candidates, inv.RelayTicket); err != nil {
		return nil, err
	}
	end, err := putCandidates(pt[67:], inv.Candidates, o)
	if err != nil {
		return nil, err
	}
	if inv.Flags&FlagRelay != 0 {
		copy(pt[67+end:], inv.RelayTicket[:])
	}
	return pt, nil
}

// checkRelay: an invite has a relay candidate exactly when it has the RELAY
// flag, at most one, and then a non-zero ticket.
func checkRelay(flags uint8, cands []Candidate, ticket [RelayTicketSize]byte) error {
	n := 0
	for _, c := range cands {
		if c.Kind == CandRelay {
			n++
		}
	}
	has := flags&FlagRelay != 0
	switch {
	case n > 1, has != (n == 1), has == (ticket == [RelayTicketSize]byte{}):
		return ErrInvalid
	}
	return nil
}

// MarshalReply builds the 224-byte reply plaintext.
func MarshalReply(r *Reply, o Options) ([]byte, error) {
	if err := checkHintFlags(r.NAT, r.Flags); err != nil {
		return nil, err
	}
	if r.WGPublic == [32]byte{} || r.Created.Unix() <= 0 {
		return nil, ErrInvalid
	}
	pt := make([]byte, ReplyPTSize)
	pt[0] = roleJoiner
	copy(pt[1:17], r.SessionID[:])
	binary.LittleEndian.PutUint64(pt[17:25], uint64(r.Created.Unix()))
	copy(pt[25:57], r.WGPublic[:])
	pt[57] = byte(r.NAT)
	pt[58] = r.Flags
	if r.Flags&FlagRelay != 0 || checkRelay(0, r.Candidates, [RelayTicketSize]byte{}) != nil {
		return nil, ErrInvalid // relays belong to the inviter
	}
	if _, err := putCandidates(pt[59:], r.Candidates, o); err != nil {
		return nil, err
	}
	return pt, nil
}

// putCandidates writes cand_count and the candidates into b and returns the
// number of bytes used.
func putCandidates(b []byte, cands []Candidate, o Options) (int, error) {
	if len(cands) > MaxCandidates {
		return 0, ErrInvalid
	}
	b[0] = byte(len(cands))
	off := 1
	seen := make(map[netip.AddrPort]bool, len(cands))
	for _, c := range cands {
		if !candidateAllowed(c, o) || seen[c.Addr] {
			return 0, ErrInvalid
		}
		seen[c.Addr] = true
		a := c.Addr.Addr()
		fam := familyIPv6
		if a.Is4() {
			fam = familyIPv4
		}
		b[off] = byte(c.Kind)<<4 | byte(fam)
		binary.LittleEndian.PutUint16(b[off+1:off+3], c.Addr.Port())
		off += 3
		if a.Is4() {
			v := a.As4()
			off += copy(b[off:], v[:])
		} else {
			v := a.As16()
			off += copy(b[off:], v[:])
		}
	}
	return off, nil
}

// parseCandidates reads cand_count and the candidates. With a relay ticket
// (FlagRelay, invites only) the ticket follows; every remaining byte (the
// padding) must be zero.
func parseCandidates(b []byte, o Options, flags uint8, ticket *[RelayTicketSize]byte) ([]Candidate, error) {
	n := int(b[0])
	if n > MaxCandidates {
		return nil, ErrInvalid
	}
	off := 1
	cands := make([]Candidate, 0, n)
	seen := make(map[netip.AddrPort]bool, n)
	for i := 0; i < n; i++ {
		if off+candLenV4 > len(b) {
			return nil, ErrInvalid
		}
		kind, fam := CandKind(b[off]>>4), b[off]&0x0f
		port := binary.LittleEndian.Uint16(b[off+1 : off+3])
		off += 3
		var a netip.Addr
		switch fam {
		case familyIPv4:
			a = netip.AddrFrom4([4]byte(b[off : off+4]))
			off += 4
		case familyIPv6:
			if off+16 > len(b) {
				return nil, ErrInvalid
			}
			a = netip.AddrFrom16([16]byte(b[off : off+16]))
			if a.Is4In6() {
				return nil, ErrInvalid
			}
			off += 16
		default:
			return nil, ErrInvalid
		}
		c := Candidate{Kind: kind, Addr: netip.AddrPortFrom(a, port)}
		if !candidateAllowed(c, o) || seen[c.Addr] {
			return nil, ErrInvalid
		}
		seen[c.Addr] = true
		cands = append(cands, c)
	}
	if flags&FlagRelay != 0 {
		if ticket == nil || off+RelayTicketSize > len(b) {
			return nil, ErrInvalid
		}
		copy(ticket[:], b[off:off+RelayTicketSize])
		off += RelayTicketSize
	}
	for _, x := range b[off:] {
		if x != 0 {
			return nil, ErrInvalid
		}
	}
	var t [RelayTicketSize]byte
	if ticket != nil {
		t = *ticket
	}
	if checkRelay(flags, cands, t) != nil {
		return nil, ErrInvalid
	}
	return cands, nil
}

var cgnat = netip.MustParsePrefix("100.64.0.0/10")

func candidateAllowed(c Candidate, o Options) bool {
	a := c.Addr.Addr()
	if !a.IsValid() || c.Addr.Port() == 0 || a.Is4In6() || a.Zone() != "" {
		return false
	}
	if a.IsUnspecified() || a.IsMulticast() || a.IsLinkLocalUnicast() {
		return false
	}
	if a.IsLoopback() {
		return o.AllowLoopback && c.Kind == CandLAN
	}
	switch c.Kind {
	case CandLAN:
		return a.IsPrivate() || cgnat.Contains(a)
	case CandPublic:
		return a.IsGlobalUnicast() && !a.IsPrivate() && !cgnat.Contains(a)
	case CandSrflx, CandMapped, CandRelay:
		return a.IsGlobalUnicast()
	}
	return false
}

func unix(b []byte) (time.Time, bool) {
	v := int64(binary.LittleEndian.Uint64(b))
	if v <= 0 || v > maxSaneUnixSeconds {
		return time.Time{}, false
	}
	return time.Unix(v, 0), true
}

// UnmarshalInvite parses a 512-byte invite plaintext (no time checks).
func UnmarshalInvite(pt []byte, o Options) (*Invite, error) {
	if len(pt) != InvitePTSize || pt[0] != roleInviter {
		return nil, ErrInvalid
	}
	inv := &Invite{NAT: NATHint(pt[65]), Flags: pt[66]}
	copy(inv.SessionID[:], pt[1:17])
	var ok1, ok2 bool
	inv.Created, ok1 = unix(pt[17:25])
	inv.Expires, ok2 = unix(pt[25:33])
	if !ok1 || !ok2 {
		return nil, ErrInvalid
	}
	copy(inv.WGPublic[:], pt[33:65])
	if err := checkHintFlags(inv.NAT, inv.Flags); err != nil {
		return nil, err
	}
	if inv.WGPublic == [32]byte{} {
		return nil, ErrInvalid
	}
	cands, err := parseCandidates(pt[67:], o, inv.Flags, &inv.RelayTicket)
	if err != nil {
		return nil, err
	}
	inv.Candidates = cands
	return inv, nil
}

// UnmarshalReply parses a 224-byte reply plaintext (no time checks).
func UnmarshalReply(pt []byte, o Options) (*Reply, error) {
	if len(pt) != ReplyPTSize || pt[0] != roleJoiner {
		return nil, ErrInvalid
	}
	r := &Reply{NAT: NATHint(pt[57]), Flags: pt[58]}
	copy(r.SessionID[:], pt[1:17])
	var ok bool
	r.Created, ok = unix(pt[17:25])
	if !ok {
		return nil, ErrInvalid
	}
	copy(r.WGPublic[:], pt[25:57])
	if err := checkHintFlags(r.NAT, r.Flags); err != nil {
		return nil, err
	}
	if r.WGPublic == [32]byte{} {
		return nil, ErrInvalid
	}
	cands, err := parseCandidates(pt[59:], o, r.Flags, nil) // a reply never has a relay (nil: FlagRelay is rejected)
	if err != nil {
		return nil, err
	}
	r.Candidates = cands
	return r, nil
}

func checkHintFlags(h NATHint, f uint8) error {
	if h > natHintMaxValue || f&^knownFlags != 0 {
		return ErrInvalid
	}
	if f&^implemented != 0 {
		return ErrUnsupported
	}
	return nil
}

// seal encrypts a plaintext into a frame of the given kind.
func seal(key *[32]byte, kind byte, pt []byte, rand io.Reader) ([]byte, error) {
	aead, err := chacha20poly1305.NewX(key[:])
	if err != nil {
		return nil, err
	}
	frame := make([]byte, HeaderSize+NonceSize, HeaderSize+NonceSize+len(pt)+TagSize)
	copy(frame, Magic)
	frame[4] = Version
	frame[5] = kind
	if _, err := io.ReadFull(rand, frame[HeaderSize:]); err != nil {
		return nil, err
	}
	return aead.Seal(frame, frame[HeaderSize:HeaderSize+NonceSize], pt, frame[:HeaderSize]), nil
}

// open checks the frame header and decrypts it (validation steps 1 and 2).
func open(key *[32]byte, kind byte, frame []byte) ([]byte, error) {
	want := InviteFrameSize
	if kind == KindReply {
		want = ReplyFrameSize
	}
	if len(frame) < HeaderSize || string(frame[:4]) != Magic {
		return nil, ErrFormat
	}
	if frame[4] != Version {
		return nil, ErrVersion
	}
	if frame[5] != kind {
		if frame[5] == KindInvite || frame[5] == KindReply {
			return nil, ErrKind
		}
		return nil, ErrFormat
	}
	if len(frame) != want {
		return nil, ErrFormat
	}
	aead, err := chacha20poly1305.NewX(key[:])
	if err != nil {
		return nil, err
	}
	pt, err := aead.Open(nil, frame[HeaderSize:HeaderSize+NonceSize], frame[HeaderSize+NonceSize:], frame[:HeaderSize])
	if err != nil {
		return nil, ErrDecrypt
	}
	return pt, nil
}

// SealInvite encrypts an invite with k_a2b. It returns the 558-byte frame and
// the plaintext (needed for the pairing transcript).
func SealInvite(key *[32]byte, inv *Invite, rand io.Reader, o Options) (frame, pt []byte, err error) {
	pt, err = MarshalInvite(inv, o)
	if err != nil {
		return nil, nil, err
	}
	frame, err = seal(key, KindInvite, pt, rand)
	return frame, pt, err
}

// OpenInvite decrypts and fully validates an invite at time now.
func OpenInvite(key *[32]byte, frame []byte, now time.Time, o Options) (*Invite, []byte, error) {
	pt, err := open(key, KindInvite, frame)
	if err != nil {
		return nil, nil, err
	}
	inv, err := UnmarshalInvite(pt, o)
	if err != nil {
		return nil, nil, err
	}
	if d := inv.Expires.Sub(inv.Created); d <= 0 || d > MaxTTL {
		return nil, nil, ErrInvalid
	}
	if inv.Created.After(now.Add(Skew)) {
		return nil, nil, ErrNotYetValid
	}
	if now.After(inv.Expires.Add(Skew)) {
		return nil, nil, ErrExpired
	}
	return inv, pt, nil
}

// SealReply encrypts a reply with k_b2a.
func SealReply(key *[32]byte, r *Reply, rand io.Reader, o Options) (frame, pt []byte, err error) {
	pt, err = MarshalReply(r, o)
	if err != nil {
		return nil, nil, err
	}
	frame, err = seal(key, KindReply, pt, rand)
	return frame, pt, err
}

// OpenReply decrypts and validates a reply against the invite it answers.
func OpenReply(key *[32]byte, frame []byte, inv *Invite, now time.Time, o Options) (*Reply, []byte, error) {
	pt, err := open(key, KindReply, frame)
	if err != nil {
		return nil, nil, err
	}
	r, err := UnmarshalReply(pt, o)
	if err != nil {
		return nil, nil, err
	}
	if r.Created.Before(inv.Created.Add(-Skew)) || r.Created.After(inv.Expires.Add(Skew)) {
		return nil, nil, ErrInvalid
	}
	if now.After(inv.Expires.Add(Skew)) {
		return nil, nil, ErrExpired
	}
	if !equalConstantTime(r.SessionID[:], inv.SessionID[:]) {
		return nil, nil, ErrSession
	}
	if r.WGPublic == inv.WGPublic {
		return nil, nil, ErrInvalid
	}
	return r, pt, nil
}
