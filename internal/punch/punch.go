// SPDX-License-Identifier: MIT

package punch

import (
	"crypto/rand"
	"net"
	"net/netip"
	"time"

	"github.com/PacifAIst/postqpn/internal/bundle"
)

// Timing (docs/PROTOCOL.md section 8.4 and 13).
type Timing struct {
	BurstInterval time.Duration
	BurstDuration time.Duration
	SlowInterval  time.Duration
	Settle        time.Duration
}

// DefaultTiming is the specified schedule.
func DefaultTiming() Timing {
	return Timing{
		BurstInterval: 150 * time.Millisecond,
		BurstDuration: 15 * time.Second,
		SlowInterval:  2 * time.Second,
		Settle:        300 * time.Millisecond,
	}
}

// PreContactTTL is the IPv4 TTL of the joiner's datagrams until it has
// received an authenticated packet from the inviter (docs/PROTOCOL.md
// section 8.4). High enough to pass the joiner's own NATs, so they let the
// inviter's probes in later; low enough to expire before the inviter's
// network, where early unsolicited probes can break some routers. Chosen
// in the NAT lab (docs/TESTING.md section 4, "TTL study").
const PreContactTTL = 7

// LocalAddrs lists the addresses on this device's interfaces that are up.
func LocalAddrs() []netip.Addr {
	var out []netip.Addr
	ifs, err := net.Interfaces()
	if err != nil {
		return nil
	}
	for _, ifc := range ifs {
		if ifc.Flags&net.FlagUp == 0 {
			continue
		}
		addrs, _ := ifc.Addrs()
		for _, a := range addrs {
			if p, err := netip.ParsePrefix(a.String()); err == nil {
				out = append(out, p.Addr().Unmap())
			}
		}
	}
	return out
}

// GatherOptions configure Gather.
type GatherOptions struct {
	Port     uint16
	HasIPv4  bool
	HasIPv6  bool
	NoLAN    bool
	Loopback bool             // advertise loopback only (selftest, same-machine tests)
	Srflx    []netip.AddrPort // STUN results
	Local    []netip.Addr     // nil = LocalAddrs()
}

var cgnat = netip.MustParsePrefix("100.64.0.0/10")

// Gather builds the candidate list in specification order, at most 8, no
// duplicates: LAN (≤3), global IPv6 (≤2), public IPv4 (≤1), server-reflexive
// (≤2) (docs/PROTOCOL.md section 8.3).
func Gather(o GatherOptions) []bundle.Candidate {
	if o.Loopback {
		var out []bundle.Candidate
		if o.HasIPv4 {
			out = append(out, bundle.Candidate{Kind: bundle.CandLAN, Addr: netip.AddrPortFrom(netip.MustParseAddr("127.0.0.1"), o.Port)})
		}
		if o.HasIPv6 {
			out = append(out, bundle.Candidate{Kind: bundle.CandLAN, Addr: netip.AddrPortFrom(netip.IPv6Loopback(), o.Port)})
		}
		return out
	}
	local := o.Local
	if local == nil {
		local = LocalAddrs()
	}
	var lan, v6, pub4 []bundle.Candidate
	for _, a := range local {
		if a.IsLoopback() || a.IsLinkLocalUnicast() || a.IsMulticast() || a.IsUnspecified() || a.Zone() != "" {
			continue
		}
		if (a.Is4() && !o.HasIPv4) || (a.Is6() && !o.HasIPv6) {
			continue
		}
		c := bundle.Candidate{Addr: netip.AddrPortFrom(a, o.Port)}
		switch {
		case a.IsPrivate() || cgnat.Contains(a):
			c.Kind = bundle.CandLAN
			if !o.NoLAN {
				lan = append(lan, c)
			}
		case a.Is6() && a.IsGlobalUnicast():
			c.Kind = bundle.CandPublic
			v6 = append(v6, c)
		case a.Is4() && a.IsGlobalUnicast():
			c.Kind = bundle.CandPublic
			pub4 = append(pub4, c)
		}
	}
	var srflx []bundle.Candidate
	for _, s := range o.Srflx {
		if s.Addr().IsGlobalUnicast() {
			srflx = append(srflx, bundle.Candidate{Kind: bundle.CandSrflx, Addr: s})
		}
	}
	var out []bundle.Candidate
	seen := map[netip.AddrPort]bool{}
	add := func(cs []bundle.Candidate, limit int) {
		n := 0
		for _, c := range cs {
			if n == limit || len(out) == bundle.MaxCandidates || seen[c.Addr] {
				continue
			}
			seen[c.Addr] = true
			out = append(out, c)
			n++
		}
	}
	add(lan, 3)
	add(v6, 2)
	add(pub4, 1)
	add(srflx, 2)
	return out
}

// Path is a working route to the peer.
type Path struct {
	Addr     netip.AddrPort
	Priority int // 1 LAN, 2 IPv6, 3 IPv4, 4 relay
}

// Describe is the plain-English path name used in messages and status.
func (p Path) Describe() string {
	switch p.Priority {
	case 1:
		return "LAN"
	case 2:
		return "UDP, IPv6"
	case 3:
		return "UDP, IPv4"
	}
	return "relay"
}

func priority(kind bundle.CandKind, a netip.Addr) int {
	switch {
	case kind == bundle.CandRelay:
		return 4
	case kind == bundle.CandLAN || a.IsLoopback():
		return 1
	case a.Is6():
		return 2
	}
	return 3
}

// Probe is one probe to send now.
type Probe struct {
	ID      [8]byte
	Dst     netip.AddrPort
	CandIdx int
}

// Prober schedules probes and picks the path. It does no I/O and reads no
// clock: the session passes the time in.
type Prober struct {
	t          Timing
	cands      []bundle.Candidate
	burstUntil time.Time
	deadline   time.Time
	nextSend   time.Time
	ids        map[[8]byte]int // outstanding probe ID → candidate index
	order      [][8]byte       // for bounding ids
	best       *Path
	firstOK    time.Time
	triggered  int
}

const maxOutstanding = 512

// NewProber starts probing peer candidates now, in burst mode, until deadline.
// Relay candidates are skipped until Phase 4.
func NewProber(peer []bundle.Candidate, now, deadline time.Time, t Timing) *Prober {
	var cands []bundle.Candidate
	for _, c := range peer {
		if c.Kind != bundle.CandRelay {
			cands = append(cands, c)
		}
	}
	return &Prober{t: t, cands: cands, burstUntil: now.Add(t.BurstDuration), deadline: deadline, nextSend: now, ids: map[[8]byte]int{}}
}

// Due returns the probes to send at now (one per candidate per interval).
func (p *Prober) Due(now time.Time) []Probe {
	if now.Before(p.nextSend) || now.After(p.deadline) {
		return nil
	}
	interval := p.t.SlowInterval
	if now.Before(p.burstUntil) {
		interval = p.t.BurstInterval
	}
	p.nextSend = now.Add(interval)
	out := make([]Probe, 0, len(p.cands))
	for i, c := range p.cands {
		var id [8]byte
		_, _ = rand.Read(id[:])
		p.remember(id, i)
		out = append(out, Probe{ID: id, Dst: c.Addr, CandIdx: i})
	}
	return out
}

func (p *Prober) remember(id [8]byte, idx int) {
	if len(p.order) >= maxOutstanding {
		delete(p.ids, p.order[0])
		p.order = p.order[1:]
	}
	p.ids[id] = idx
	p.order = append(p.order, id)
}

// OnProbeReceived switches back to burst mode: the peer is now probing too.
func (p *Prober) OnProbeReceived(now time.Time) {
	if until := now.Add(p.t.BurstDuration); until.After(p.burstUntil) {
		p.burstUntil = until
		p.nextSend = now
	}
}

// OnReply records a PROBE_REPLY to one of our probes. The working remote
// endpoint is the reply's source address.
func (p *Prober) OnReply(id [8]byte, from netip.AddrPort, now time.Time) {
	idx, ok := p.ids[id]
	if !ok {
		return
	}
	kind := p.cands[idx].Kind
	if from != p.cands[idx].Addr {
		kind = bundle.CandPublic // peer-reflexive: a direct path we did not know about
	}
	path := Path{Addr: from, Priority: priority(kind, from.Addr())}
	if p.best == nil {
		p.firstOK = now
	}
	if p.best == nil || path.Priority < p.best.Priority {
		p.best = &path
	}
}

// Decide returns the chosen path once PATH_SETTLE has passed since the first
// working path (so a better path that answers slightly later still wins).
func (p *Prober) Decide(now time.Time) (Path, bool) {
	if p.best == nil || now.Sub(p.firstOK) < p.t.Settle {
		return Path{}, false
	}
	return *p.best, true
}

// maxTriggered bounds how many addresses AddTriggered may add.
const maxTriggered = 8

// AddTriggered adds the source of an authenticated PROBE as a probe target:
// an ICE "triggered check" (RFC 8445 section 7.3.1.4). The peer reached us
// from that address, so a probe sent back to it can pass the peer's NAT even
// when the peer's advertised addresses do not work (for example a symmetric
// NAT that uses a new port for us). Probing restarts at once.
func (p *Prober) AddTriggered(from netip.AddrPort, now time.Time) bool {
	for _, c := range p.cands {
		if c.Addr == from {
			return false
		}
	}
	if p.triggered >= maxTriggered {
		return false
	}
	kind := bundle.CandPublic
	if a := from.Addr(); a.IsPrivate() || cgnat.Contains(a) || a.IsLoopback() {
		kind = bundle.CandLAN
	}
	p.cands = append(p.cands, bundle.Candidate{Kind: kind, Addr: from})
	p.triggered++
	p.nextSend = now
	return true
}

// PathFrom describes the path to an address the peer is already talking to
// us from (it locked its path before we did).
func (p *Prober) PathFrom(from netip.AddrPort) Path {
	kind := bundle.CandPublic
	for _, c := range p.cands {
		if c.Addr == from {
			kind = c.Kind
		}
	}
	return Path{Addr: from, Priority: priority(kind, from.Addr())}
}

// Target is one address the prober sends to.
type Target struct {
	Addr      netip.AddrPort
	Kind      bundle.CandKind
	Triggered bool // learned from the source of the peer's probe (AddTriggered)
}

// Targets lists the probed addresses: the peer's candidates, then the
// triggered ones.
func (p *Prober) Targets() []Target {
	out := make([]Target, len(p.cands))
	first := len(p.cands) - p.triggered
	for i, c := range p.cands {
		out[i] = Target{Addr: c.Addr, Kind: c.Kind, Triggered: i >= first}
	}
	return out
}

// Expired reports that the deadline passed without a working path.
func (p *Prober) Expired(now time.Time) bool { return p.best == nil && now.After(p.deadline) }

// Deadline returns the probing deadline.
func (p *Prober) Deadline() time.Time { return p.deadline }
