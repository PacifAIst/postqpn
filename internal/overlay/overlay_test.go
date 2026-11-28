// SPDX-License-Identifier: MIT

package overlay

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/netip"
	"os"
	"testing"
)

func pfx(s string) netip.Prefix { return netip.MustParsePrefix(s) }

func TestCandidates(t *testing.T) {
	var th [32]byte
	th[0] = 1
	c, ula := Candidates(&th)
	if c[0] != pfx("10.77.0.0/24") {
		t.Fatal("candidate 0 must be the brief's 10.77.0.0/24")
	}
	seen := map[netip.Prefix]bool{}
	for i, p := range c {
		if p.Bits() != 24 || p.Masked() != p {
			t.Fatalf("candidate %d %v", i, p)
		}
		switch {
		case i >= 1 && i <= 4 && !pfx("10.64.0.0/10").Contains(p.Addr()):
			t.Fatalf("candidate %d %v outside 10.64.0.0/10", i, p)
		case i >= 5 && !pfx("172.16.0.0/12").Contains(p.Addr()):
			t.Fatalf("candidate %d %v outside 172.16.0.0/12", i, p)
		}
		seen[p] = true
	}
	if !pfx("fd00::/8").Contains(ula.Addr()) || ula.Bits() != 64 {
		t.Fatalf("ULA %v", ula)
	}
	c2, _ := Candidates(&th)
	if c != c2 {
		t.Fatal("not deterministic")
	}
}

func TestCollides(t *testing.T) {
	p := pfx("10.77.0.0/24")
	cases := []struct {
		addrs  []netip.Addr
		routes []netip.Prefix
		want   bool
	}{
		{nil, nil, false},
		{[]netip.Addr{netip.MustParseAddr("10.77.0.5")}, nil, true},
		{nil, []netip.Prefix{pfx("10.77.0.0/24")}, true},
		{nil, []netip.Prefix{pfx("10.77.0.128/25")}, true}, // more specific route inside
		{nil, []netip.Prefix{pfx("10.0.0.0/8")}, true},     // VPN over all of 10/8
		{nil, []netip.Prefix{pfx("0.0.0.0/0")}, false},     // default route
		{nil, []netip.Prefix{pfx("0.0.0.0/1"), pfx("128.0.0.0/1")}, false},
		{nil, []netip.Prefix{pfx("192.168.1.0/24"), pfx("10.78.0.0/24")}, false},
	}
	for i, c := range cases {
		if got := Collides(p, c.addrs, c.routes); got != c.want {
			t.Errorf("case %d: got %v", i, got)
		}
	}
}

// TestFakeRouteTableTwoPeersAgree is the owner's acceptance test for row 14:
// one device has 10.77.0.0/24 in its route table; both pick the next range
// and agree.
func TestFakeRouteTableTwoPeersAgree(t *testing.T) {
	var th [32]byte
	th[3] = 7
	cands, _ := Candidates(&th)
	routesA := []netip.Prefix{pfx("0.0.0.0/0"), pfx("192.168.1.0/24"), pfx("10.77.0.0/24")}
	routesB := []netip.Prefix{pfx("0.0.0.0/0"), pfx("192.168.50.0/24")}
	a := Info{Collide: Bitmap(cands, nil, routesA)}
	b := Info{Collide: Bitmap(cands, nil, routesB)}
	ca, errA := Choose(cands, a, b)
	cb, errB := Choose(cands, b, a)
	if errA != nil || errB != nil || ca.Prefix != cb.Prefix || ca.Index != 1 || ca.Prefix != cands[1] {
		t.Fatalf("A %+v %v, B %+v %v", ca, errA, cb, errB)
	}
	if Host(ca.Prefix, 1) == Host(ca.Prefix, 2) || !ca.Prefix.Contains(Host(ca.Prefix, 2)) {
		t.Fatal("host addresses")
	}
}

func TestChooseRules(t *testing.T) {
	var th [32]byte
	cands, _ := Candidates(&th)
	if _, err := Choose(cands, Info{Collide: 0xF0}, Info{Collide: 0x0F}); !errors.Is(err, ErrNoFreeRange) {
		t.Fatal("all used must fail")
	}
	f := pfx("10.99.0.0/24")
	if c, err := Choose(cands, Info{Forced: f}, Info{Collide: 0xFF}); err != nil || c.Prefix != f || !c.Forced {
		t.Fatal("a forced range wins")
	}
	if _, err := Choose(cands, Info{Forced: f}, Info{Forced: pfx("10.98.0.0/24")}); !errors.Is(err, ErrForcedMismatch) {
		t.Fatal("different forced ranges must fail")
	}
	if _, err := Choose(cands, Info{}, Info{NoTunnel: true}); !errors.Is(err, ErrNoTunnel) {
		t.Fatal("no-tunnel peer")
	}
	for _, bad := range []string{"10.0.0.0/7", "10.0.0.0/31", "10.0.0.1/24", "fd00::/64",
		// Public or only partly private: a peer must not be able to route
		// public addresses into the tunnel (1.1.1.0/30 would make the
		// inviter 1.1.1.1, a public DNS resolver).
		"1.1.1.0/30", "8.0.0.0/8", "172.0.0.0/8", "172.16.0.0/11", "192.168.0.0/15", "192.169.0.0/16", "100.64.0.0/10"} {
		if CheckForced(pfx(bad)) == nil {
			t.Errorf("%s accepted", bad)
		}
	}
	for _, good := range []string{"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "10.123.0.0/24", "172.31.255.252/30", "192.168.77.0/24"} {
		if err := CheckForced(pfx(good)); err != nil {
			t.Errorf("%s rejected: %v", good, err)
		}
	}
}

// TestPeerCannotForcePublicRange: an OVERLAY message from the peer that
// forces a public range is rejected like any malformed message, so it can
// never be chosen.
func TestPeerCannotForcePublicRange(t *testing.T) {
	evil := []byte{0, FlagForced, 1, 1, 1, 0, 30, 0} // --overlay 1.1.1.0/30
	if _, err := Parse(evil); !errors.Is(err, ErrMalformed) {
		t.Fatalf("public forced range accepted: %v", err)
	}
}

func TestMessageRoundTrip(t *testing.T) {
	for _, in := range []Info{
		{}, {Collide: 0x05, HaveYour: true}, {Forced: pfx("10.88.0.0/24")}, {NoTunnel: true, HaveYour: true},
	} {
		b := in.Marshal()
		out, err := Parse(b)
		if err != nil || out != in {
			t.Fatalf("%+v → %x → %+v %v", in, b, out, err)
		}
	}
	// The exit flags (row P4) round-trip, and decide the roles.
	for _, in := range []Info{{ExitOffer: true}, {ExitWant: true}, {ExitOffer: true, HaveYour: true}, {Remember: true}, {Remember: true, ExitWant: true}} {
		if out, err := Parse(in.Marshal()); err != nil || out != in {
			t.Fatalf("exit flags: %+v → %+v %v", in, out, err)
		}
	}
	if Exit(Info{ExitWant: true}, Info{ExitOffer: true}) != ExitClient || Exit(Info{ExitOffer: true}, Info{ExitWant: true}) != ExitServer ||
		Exit(Info{ExitWant: true}, Info{}) != ExitNone || Exit(Info{ExitOffer: true}, Info{ExitOffer: true}) != ExitNone {
		t.Fatal("exit roles")
	}
	for _, bad := range [][]byte{
		make([]byte, 7), {0, 0x40, 0, 0, 0, 0, 0, 0}, {0, 0, 0, 0, 0, 0, 0, 1}, // 0x08, 0x10: exit (row P4); 0x20: remember (row P5)
		{0, FlagForced, 10, 0, 0, 1, 24, 0}, {0, 0, 10, 0, 0, 0, 0, 0},
	} {
		if _, err := Parse(bad); err == nil {
			t.Errorf("accepted %x", bad)
		}
	}
}

type hexBytes []byte

func (h *hexBytes) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return err
	}
	v, err := hex.DecodeString(s)
	*h = v
	return err
}

// TestVectors checks testdata/vectors/overlay.json: the candidates and ULA
// for the th_1 of pqkex.json round 0, and selection cases.
func TestVectors(t *testing.T) {
	raw, err := os.ReadFile("../../testdata/vectors/overlay.json")
	if err != nil {
		t.Fatal(err)
	}
	var v struct {
		TH1        hexBytes `json:"th_1"`
		Candidates []string `json:"candidates"`
		ULA        string   `json:"ula"`
		Cases      []struct {
			Name   string   `json:"name"`
			AMsg   hexBytes `json:"a_msg"`
			BMsg   hexBytes `json:"b_msg"`
			Prefix string   `json:"prefix"`
			Error  string   `json:"error"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	cands, ula := Candidates((*[32]byte)(v.TH1))
	for i, c := range cands {
		if c.String() != v.Candidates[i] {
			t.Fatalf("candidate %d: %v, want %s", i, c, v.Candidates[i])
		}
	}
	if ula.String() != v.ULA {
		t.Fatalf("ULA %v, want %s", ula, v.ULA)
	}
	for _, c := range v.Cases {
		a, errA := Parse(c.AMsg)
		b, errB := Parse(c.BMsg)
		if errA != nil || errB != nil {
			t.Fatalf("%s: parse", c.Name)
		}
		ch, err := Choose(cands, a, b)
		ch2, err2 := Choose(cands, b, a)
		if (err2 == nil) != (err == nil) {
			t.Fatalf("%s: the two peers disagree on success", c.Name)
		}
		if (err == nil) != (c.Error == "") || (err != nil && err.Error() != c.Error) {
			t.Fatalf("%s: err %v, want %q", c.Name, err, c.Error)
		}
		if err == nil && (ch.Prefix.String() != c.Prefix || ch2.Prefix != ch.Prefix) {
			t.Fatalf("%s: %v / %v, want %s", c.Name, ch.Prefix, ch2.Prefix, c.Prefix)
		}
		if !bytes.Equal(a.Marshal(), c.AMsg) {
			t.Fatalf("%s: re-encoding differs", c.Name)
		}
	}
}
