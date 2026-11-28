// SPDX-License-Identifier: MIT

// Package overlay chooses the tunnel's private address range so that both
// peers agree, even when the default range is already used on one of them
// (docs/PROTOCOL.md section 9.8). It is pure: no I/O, no clock; the session
// passes in the local interface addresses and routes.
package overlay

import (
	"crypto/hkdf"
	"crypto/sha256"
	"errors"
	"net/netip"
)

// Count is the number of candidate ranges.
const Count = 8

// MsgSize is the size of the OVERLAY message body.
const MsgSize = 8

// Message flags (docs/PROTOCOL.md section 9.8).
const (
	FlagForced    = 0x01 // the sender was given --overlay
	FlagHaveYour  = 0x02 // the sender has received the receiver's OVERLAY
	FlagNoTunnel  = 0x04 // the sender runs without a tunnel
	FlagExitOffer = 0x08 // the sender offers to be the receiver's exit node (row P4)
	FlagExitWant  = 0x10 // the sender wants to send all its traffic through the receiver (row P4)
	FlagRemember  = 0x20 // the sender runs with --remember (row P5): remembered only when both set it
	knownFlags    = FlagForced | FlagHaveYour | FlagNoTunnel | FlagExitOffer | FlagExitWant | FlagRemember
)

// ExitRole is this side's part in an exit node (row P4): active only when
// one side offers and the other wants.
type ExitRole int

// Exit roles.
const (
	ExitNone   ExitRole = iota
	ExitClient          // this device sends all its traffic through the peer
	ExitServer          // the peer's traffic leaves through this device
)

// Exit decides this side's exit role from both OVERLAY messages.
func Exit(mine, peer Info) ExitRole {
	switch {
	case mine.ExitWant && peer.ExitOffer:
		return ExitClient
	case mine.ExitOffer && peer.ExitWant:
		return ExitServer
	}
	return ExitNone
}

// Errors.
var (
	ErrMalformed      = errors.New("overlay: malformed message")
	ErrNoFreeRange    = errors.New("overlay: every candidate range is in use on one of the devices")
	ErrForcedMismatch = errors.New("overlay: the two devices were given different --overlay ranges")
	ErrNoTunnel       = errors.New("overlay: the other device runs without a tunnel")
	ErrBadForced      = errors.New("overlay: --overlay must be a private IPv4 range (inside 10.0.0.0/8, 172.16.0.0/12 or 192.168.0.0/16) from /8 to /30, for example 10.88.0.0/24")
)

// privateBlocks are the RFC 1918 ranges. A forced range must lie inside one
// of them. Otherwise a paired peer could force a public range: forcing
// 1.1.1.0/30 would make the inviter 1.1.1.1 and send this device's DNS
// queries to that resolver into the tunnel, to the peer; forcing 8.0.0.0/8
// would black-hole a sixteenth of the Internet for this device. Public
// ranges sit behind the default route, which the collision check ignores.
var privateBlocks = []netip.Prefix{
	netip.MustParsePrefix("10.0.0.0/8"),
	netip.MustParsePrefix("172.16.0.0/12"),
	netip.MustParsePrefix("192.168.0.0/16"),
}

const label = "postqpn v1 overlay"

// Candidates derives the 8 candidate /24 ranges and the IPv6 ULA /64 from
// th_1. Candidate 0 is the brief's 10.77.0.0/24; 1–4 lie in 10.64.0.0/10;
// 5–7 lie in 172.16.0.0/12, so a VPN route over all of 10.0.0.0/8 cannot
// exhaust every choice.
func Candidates(th1 *[32]byte) (cands [Count]netip.Prefix, ula netip.Prefix) {
	prk, _ := hkdf.Extract(sha256.New, th1[:], []byte(label))
	h, _ := hkdf.Expand(sha256.New, prk, label, 32)
	cands[0] = netip.MustParsePrefix("10.77.0.0/24")
	for i := 1; i < Count; i++ {
		a, b := h[2*i], h[2*i+1]
		if i <= 4 {
			cands[i] = netip.PrefixFrom(netip.AddrFrom4([4]byte{10, 64 + a%64, b, 0}), 24)
		} else {
			cands[i] = netip.PrefixFrom(netip.AddrFrom4([4]byte{172, 16 + a%16, b, 0}), 24)
		}
	}
	var u [16]byte
	u[0] = 0xfd
	copy(u[1:6], h[16:21])
	ula = netip.PrefixFrom(netip.AddrFrom16(u), 64)
	return cands, ula
}

// Collides reports whether p is in use on this device: an interface address
// lies inside it, or a route of /8 or longer overlaps it. Shorter routes are
// catch-alls (default routes, full-tunnel VPNs use 0/1 and 128/1); a more
// specific /24 still routes correctly beside them.
func Collides(p netip.Prefix, addrs []netip.Addr, routes []netip.Prefix) bool {
	for _, a := range addrs {
		if p.Contains(a.Unmap()) {
			return true
		}
	}
	for _, r := range routes {
		if r.Addr().Is4() && r.Bits() >= 8 && r.Overlaps(p) {
			return true
		}
	}
	return false
}

// Bitmap returns bit i set when candidate i collides on this device.
func Bitmap(cands [Count]netip.Prefix, addrs []netip.Addr, routes []netip.Prefix) uint8 {
	var b uint8
	for i, c := range cands {
		if Collides(c, addrs, routes) {
			b |= 1 << i
		}
	}
	return b
}

// Info is one side's contribution, carried in the OVERLAY message.
type Info struct {
	Collide   uint8        // bit i: candidate i is in use on the sender
	Forced    netip.Prefix // valid if the sender was given --overlay
	HaveYour  bool
	NoTunnel  bool
	ExitOffer bool // --offer-exit (row P4)
	ExitWant  bool // the sender wants the receiver as its exit (row P4)
	Remember  bool // the sender runs with --remember (row P5)
}

// CheckForced validates an --overlay range, ours or the peer's: IPv4, /8 to
// /30, written as its network address, and inside RFC 1918 private space.
func CheckForced(p netip.Prefix) error {
	if !p.IsValid() || !p.Addr().Is4() || p.Bits() < 8 || p.Bits() > 30 || p.Masked() != p {
		return ErrBadForced
	}
	for _, b := range privateBlocks {
		if b.Bits() <= p.Bits() && b.Contains(p.Addr()) {
			return nil
		}
	}
	return ErrBadForced
}

// Marshal encodes the 8-byte OVERLAY body:
// bitmap ‖ flags ‖ forced IPv4 network (4) ‖ forced prefix length ‖ 0.
func (i Info) Marshal() []byte {
	b := make([]byte, MsgSize)
	b[0] = i.Collide
	if i.Forced.IsValid() {
		b[1] |= FlagForced
		a := i.Forced.Addr().As4()
		copy(b[2:6], a[:])
		b[6] = byte(i.Forced.Bits())
	}
	if i.HaveYour {
		b[1] |= FlagHaveYour
	}
	if i.NoTunnel {
		b[1] |= FlagNoTunnel
	}
	if i.ExitOffer {
		b[1] |= FlagExitOffer
	}
	if i.ExitWant {
		b[1] |= FlagExitWant
	}
	if i.Remember {
		b[1] |= FlagRemember
	}
	return b
}

// Parse decodes and validates an OVERLAY body.
func Parse(b []byte) (Info, error) {
	if len(b) != MsgSize || b[1]&^knownFlags != 0 || b[7] != 0 {
		return Info{}, ErrMalformed
	}
	i := Info{Collide: b[0], HaveYour: b[1]&FlagHaveYour != 0, NoTunnel: b[1]&FlagNoTunnel != 0,
		ExitOffer: b[1]&FlagExitOffer != 0, ExitWant: b[1]&FlagExitWant != 0, Remember: b[1]&FlagRemember != 0}
	if b[1]&FlagForced != 0 {
		p := netip.PrefixFrom(netip.AddrFrom4([4]byte(b[2:6])), int(b[6]))
		if CheckForced(p) != nil {
			return Info{}, ErrMalformed
		}
		i.Forced = p
	} else if b[2]|b[3]|b[4]|b[5]|b[6] != 0 {
		return Info{}, ErrMalformed
	}
	return i, nil
}

// Choice is the agreed range.
type Choice struct {
	Prefix  netip.Prefix
	Index   int  // candidate index, or -1 for a forced range
	Forced  bool // came from --overlay (on either side)
	Skipped []int
}

// Choose is the deterministic rule both peers apply to the same two Infos:
// a forced range wins (both forced: they must be equal); otherwise the
// lowest candidate free on both sides. It is symmetric: Choose(c, a, b) ==
// Choose(c, b, a).
func Choose(cands [Count]netip.Prefix, a, b Info) (Choice, error) {
	if a.NoTunnel || b.NoTunnel {
		return Choice{}, ErrNoTunnel
	}
	switch {
	case a.Forced.IsValid() && b.Forced.IsValid() && a.Forced != b.Forced:
		return Choice{}, ErrForcedMismatch
	case a.Forced.IsValid():
		return Choice{Prefix: a.Forced, Index: -1, Forced: true}, nil
	case b.Forced.IsValid():
		return Choice{Prefix: b.Forced, Index: -1, Forced: true}, nil
	}
	used := a.Collide | b.Collide
	var skipped []int
	for i := 0; i < Count; i++ {
		if used&(1<<i) == 0 {
			return Choice{Prefix: cands[i], Index: i, Skipped: skipped}, nil
		}
		skipped = append(skipped, i)
	}
	return Choice{}, ErrNoFreeRange
}

// Host returns the n-th address of p (inviter n = 1, joiner n = 2).
func Host(p netip.Prefix, n int) netip.Addr {
	a := p.Masked().Addr()
	for i := 0; i < n; i++ {
		a = a.Next()
	}
	return a
}
