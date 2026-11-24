// SPDX-License-Identifier: AGPL-3.0-only

package stun

import "net/netip"

// NATType is the verdict of comparing two STUN servers' answers
// (docs/PROTOCOL.md section 8.2). Values match the bundle NAT hint.
type NATType uint8

// NAT verdicts.
const (
	NATUnknown     NATType = 0 // STUN disabled
	NATNone        NATType = 1 // a mapped address is one of our own addresses
	NATEasy        NATType = 2 // endpoint-independent mapping
	NATHard        NATType = 3 // endpoint-dependent mapping ("symmetric")
	NATNoUDP       NATType = 4 // no server answered
	NATUnknownKind NATType = 5 // only one server answered
)

// Observation is one server's answer, or its absence.
type Observation struct {
	Name   string // as configured, e.g. stun.l.google.com:19302
	Server netip.AddrPort
	Mapped netip.AddrPort // invalid if the server did not answer
}

// Classify turns observations from the same socket into a verdict.
func Classify(obs []Observation, local []netip.Addr) NATType {
	var answered []netip.AddrPort
	for _, o := range obs {
		if o.Mapped.IsValid() {
			answered = append(answered, o.Mapped)
		}
	}
	if len(answered) == 0 {
		return NATNoUDP
	}
	for _, m := range answered {
		for _, l := range local {
			if m.Addr() == l.Unmap() {
				return NATNone
			}
		}
	}
	if len(answered) == 1 {
		return NATUnknownKind
	}
	for _, m := range answered[1:] {
		if m != answered[0] {
			return NATHard
		}
	}
	return NATEasy
}

// Describe is the plain-English verdict for `postqpn stun`.
func (n NATType) Describe() string {
	switch n {
	case NATNone:
		return "Your device has a public address (no NAT). Direct connections work."
	case NATEasy:
		return "Your network allows direct connections (easy NAT)."
	case NATHard:
		// NAT lab (docs/TESTING.md section 4): hard:none connects, hard:easy
		// does not (the easy side's router filters by address and port).
		return "Your network changes your public port for every destination (hard or symmetric NAT). A direct connection usually works only if the other device has a public address (no NAT); otherwise use IPv6, or wait for the relay (planned)."
	case NATNoUDP:
		return "No STUN server answered. This network may block UDP, or you are offline."
	case NATUnknownKind:
		return "Only one STUN server answered, so your NAT type is unknown. Direct connections may still work."
	}
	return "NAT type unknown (STUN disabled)."
}
