// SPDX-License-Identifier: MIT

package punch

import (
	"net/netip"
	"testing"
	"time"

	"github.com/PacifAIst/postqpn/internal/bundle"
)

func addrs(ss ...string) []netip.Addr {
	var out []netip.Addr
	for _, s := range ss {
		out = append(out, netip.MustParseAddr(s))
	}
	return out
}

func TestGatherOrderAndLimits(t *testing.T) {
	local := addrs("127.0.0.1", "fe80::1", "192.168.1.5", "10.0.0.5", "172.16.0.9", "192.168.50.1",
		"2001:db8::5", "2001:db8::6", "2001:db8::7", "8.8.4.4")
	srflx := []netip.AddrPort{netip.MustParseAddrPort("203.0.113.9:40000"), netip.MustParseAddrPort("[2001:db8::5]:4000")}
	got := Gather(GatherOptions{Port: 4000, HasIPv4: true, HasIPv6: true, Srflx: srflx, Local: local})
	want := []string{"192.168.1.5:4000", "10.0.0.5:4000", "172.16.0.9:4000", "[2001:db8::5]:4000", "[2001:db8::6]:4000", "8.8.4.4:4000", "203.0.113.9:40000"}
	if len(got) != len(want) {
		t.Fatalf("got %v", got)
	}
	for i := range want {
		if got[i].Addr.String() != want[i] {
			t.Fatalf("candidate %d: %v, want %s", i, got[i].Addr, want[i])
		}
	}
	noLAN := Gather(GatherOptions{Port: 4000, HasIPv4: true, NoLAN: true, Local: local})
	for _, c := range noLAN {
		if c.Kind == bundle.CandLAN {
			t.Fatal("--no-lan leaked a LAN address")
		}
	}
	// Every gathered list must be acceptable to the bundle encoder.
	var key [32]byte
	inv := &bundle.Invite{Created: time.Unix(1795392000, 0), Expires: time.Unix(1795392600, 0), Candidates: got}
	inv.WGPublic[0] = 1
	if _, err := bundle.MarshalInvite(inv, bundle.Options{}); err != nil {
		t.Fatalf("gathered candidates rejected by bundle: %v", err)
	}
	_ = key
}

// TestGatherPortMapping: a public port mapping is a kind 4 candidate after
// the public IPv4 and before the server-reflexive ones; a mapping behind a
// carrier-grade NAT (100.64/10) or a private one is never advertised.
func TestGatherPortMapping(t *testing.T) {
	local := addrs("192.168.1.5")
	srflx := []netip.AddrPort{netip.MustParseAddrPort("203.0.113.9:40000")}
	got := Gather(GatherOptions{Port: 4000, HasIPv4: true, Srflx: srflx, Local: local,
		Mapped: netip.MustParseAddrPort("198.51.100.4:4000")})
	if len(got) != 3 || got[1].Kind != bundle.CandMapped || got[1].Addr.String() != "198.51.100.4:4000" || got[2].Kind != bundle.CandSrflx {
		t.Fatalf("got %v", got)
	}
	for _, bad := range []string{"100.72.1.2:4000", "10.1.2.3:4000"} {
		got := Gather(GatherOptions{Port: 4000, HasIPv4: true, Local: local, Mapped: netip.MustParseAddrPort(bad)})
		for _, c := range got {
			if c.Kind == bundle.CandMapped {
				t.Fatalf("advertised a non-public mapping %s", bad)
			}
		}
	}
	// The same address from STUN and from the mapping appears once.
	dup := Gather(GatherOptions{Port: 4000, HasIPv4: true, Local: local, Srflx: srflx, Mapped: srflx[0]})
	if len(dup) != 2 || dup[1].Kind != bundle.CandMapped {
		t.Fatalf("duplicate handling: %v", dup)
	}
	var key [32]byte
	inv := &bundle.Invite{Created: time.Unix(1795392000, 0), Expires: time.Unix(1795392600, 0), Candidates: got}
	inv.WGPublic[0] = 1
	if _, err := bundle.MarshalInvite(inv, bundle.Options{}); err != nil {
		t.Fatalf("kind 4 candidate rejected by bundle: %v", err)
	}
	_ = key
}

func TestProberSchedule(t *testing.T) {
	now := time.Unix(1000, 0)
	peer := []bundle.Candidate{
		{Kind: bundle.CandLAN, Addr: netip.MustParseAddrPort("192.168.1.5:4000")},
		{Kind: bundle.CandSrflx, Addr: netip.MustParseAddrPort("203.0.113.9:40000")},
		{Kind: bundle.CandRelay, Addr: netip.MustParseAddrPort("198.51.100.1:3478")},
	}
	tm := DefaultTiming()
	p := NewProber(peer, now, now.Add(10*time.Minute), tm)
	if n := len(p.Due(now)); n != 3 {
		t.Fatalf("the relay candidate is probed too (PROTOCOL.md 8.6): %d probes", n)
	}
	if len(p.Due(now.Add(100*time.Millisecond))) != 0 {
		t.Fatal("probed before the burst interval")
	}
	if len(p.Due(now.Add(150*time.Millisecond))) != 3 {
		t.Fatal("burst interval not honoured")
	}
	// After the burst, slow mode: every 2 s.
	late := now.Add(tm.BurstDuration + time.Second)
	p.Due(late)
	if len(p.Due(late.Add(time.Second))) != 0 || len(p.Due(late.Add(2*time.Second))) != 3 {
		t.Fatal("slow interval not honoured")
	}
	// A probe from the peer switches back to burst.
	p.OnProbeReceived(late.Add(2100 * time.Millisecond))
	if len(p.Due(late.Add(2100*time.Millisecond))) != 3 {
		t.Fatal("did not return to burst mode")
	}
	if len(p.Due(now.Add(11*time.Minute))) != 0 || !p.Expired(now.Add(11*time.Minute)) {
		t.Fatal("probing past the deadline")
	}
}

func TestProberPrefersBetterPathWithinSettle(t *testing.T) {
	now := time.Unix(1000, 0)
	lan := netip.MustParseAddrPort("192.168.1.5:4000")
	pub := netip.MustParseAddrPort("203.0.113.9:40000")
	p := NewProber([]bundle.Candidate{{Kind: bundle.CandSrflx, Addr: pub}, {Kind: bundle.CandLAN, Addr: lan}}, now, now.Add(time.Minute), DefaultTiming())
	probes := p.Due(now)
	p.OnReply(probes[0].ID, pub, now.Add(10*time.Millisecond))
	if _, ok := p.Decide(now.Add(100 * time.Millisecond)); ok {
		t.Fatal("decided before PATH_SETTLE")
	}
	p.OnReply(probes[1].ID, lan, now.Add(200*time.Millisecond))
	path, ok := p.Decide(now.Add(400 * time.Millisecond))
	if !ok || path.Addr != lan || path.Describe() != "LAN" {
		t.Fatalf("got %+v", path)
	}
	// Unknown probe IDs are ignored.
	p2 := NewProber([]bundle.Candidate{{Kind: bundle.CandSrflx, Addr: pub}}, now, now.Add(time.Minute), DefaultTiming())
	p2.OnReply([8]byte{1}, pub, now)
	if _, ok := p2.Decide(now.Add(time.Second)); ok {
		t.Fatal("accepted a reply to a probe we never sent")
	}
}

func TestPeerReflexive(t *testing.T) {
	now := time.Unix(1000, 0)
	cand := netip.MustParseAddrPort("203.0.113.9:40000")
	other := netip.MustParseAddrPort("203.0.113.9:40007") // NAT used a different port
	p := NewProber([]bundle.Candidate{{Kind: bundle.CandSrflx, Addr: cand}}, now, now.Add(time.Minute), DefaultTiming())
	pr := p.Due(now)
	p.OnReply(pr[0].ID, other, now)
	path, ok := p.Decide(now.Add(time.Second))
	if !ok || path.Addr != other || path.Priority != 3 {
		t.Fatalf("got %+v", path)
	}
}

func TestTriggeredCheck(t *testing.T) {
	now := time.Unix(1000, 0)
	advertised := netip.MustParseAddrPort("203.0.113.9:40000")
	actual := netip.MustParseAddrPort("203.0.113.9:51234") // the peer's NAT picked a new port
	p := NewProber([]bundle.Candidate{{Kind: bundle.CandSrflx, Addr: advertised}}, now, now.Add(time.Minute), DefaultTiming())
	p.Due(now)
	if !p.AddTriggered(actual, now.Add(10*time.Millisecond)) || p.AddTriggered(actual, now) {
		t.Fatal("triggered address must be added exactly once")
	}
	probes := p.Due(now.Add(10 * time.Millisecond)) // immediately, not after the interval
	if len(probes) != 2 || probes[1].Dst != actual {
		t.Fatalf("probes: %+v", probes)
	}
	p.OnReply(probes[1].ID, actual, now.Add(20*time.Millisecond))
	if path, ok := p.Decide(now.Add(time.Second)); !ok || path.Addr != actual {
		t.Fatal("no path through the triggered address")
	}
	for i := 0; i < 20; i++ {
		p.AddTriggered(netip.AddrPortFrom(netip.MustParseAddr("198.51.100.1"), uint16(1000+i)), now)
	}
	if len(p.cands) > 2+maxTriggered {
		t.Fatalf("triggered addresses not bounded: %d", len(p.cands))
	}
}
