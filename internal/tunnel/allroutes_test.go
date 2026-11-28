// SPDX-License-Identifier: MIT

package tunnel

import (
	"errors"
	"net/netip"
	"testing"
)

// The exit client's parsers (allroutes_parse.go), on every system. The
// commands themselves run in TestRealExitClient (CI, all six systems).

func TestParseIPRouteGet(t *testing.T) {
	gw := netip.MustParseAddr("192.168.1.1")
	ll := netip.MustParseAddr("fe80::1")
	cases := []struct {
		out  string
		want hop
		err  error
	}{
		{"203.0.113.5 via 192.168.1.1 dev wlan0 src 192.168.1.10 uid 0 \\    cache ", hop{gw: gw, dev: "wlan0"}, nil},
		{"192.168.1.20 dev wlan0 src 192.168.1.10 uid 0 \\    cache ", hop{dev: "wlan0"}, nil},
		{"2001:db8::7 from :: via fe80::1 dev eth0 proto ra src 2001:db8::10 metric 100 pref medium", hop{gw: ll, dev: "eth0"}, nil},
		{"198.51.100.4 via inet6 fe80::1 dev eth0 src 192.0.2.5 uid 0", hop{gw: ll, dev: "eth0"}, nil},
		{"local 192.168.1.10 dev lo table local src 192.168.1.10 uid 0", hop{local: true}, nil},
		{"127.0.0.1 dev lo src 127.0.0.1 uid 0", hop{dev: "lo", local: true}, nil},
		{"unreachable 2001:db8::1 dev lo table unspec proto kernel src ::1 metric 4294967295 error -101", hop{}, ErrNoPath},
		{"", hop{}, ErrNoPath},
	}
	for _, c := range cases {
		h, err := parseIPRouteGet(c.out)
		if !errors.Is(err, c.err) || h != c.want {
			t.Errorf("parseIPRouteGet(%q) = %+v, %v; want %+v, %v", c.out, h, err, c.want, c.err)
		}
	}
}

func TestParseRouteGet(t *testing.T) {
	viaGW := `   route to: 203.0.113.5
destination: default
       mask: default
    gateway: 192.168.1.1
  interface: en0
      flags: <UP,GATEWAY,DONE,STATIC,PRCLONING,GLOBAL>
 recvpipe  sendpipe  ssthresh  rtt,msec    rttvar  hopcount      mtu     expire
       0         0         0         0         0         0      1500         0
`
	onLink := `   route to: 192.168.1.20
destination: 192.168.1.0
       mask: 255.255.255.0
  interface: en0
      flags: <UP,DONE,CLONING,STATIC>
`
	linkGW := "   route to: 192.168.1.20\n    gateway: link#6\n  interface: en0\n"
	v6 := "   route to: 2001:db8::7\n    gateway: fe80::1%en0\n  interface: en0\n"
	own := "   route to: 192.168.1.10\n  interface: lo0\n"
	cases := []struct {
		out  string
		want hop
		err  error
	}{
		{viaGW, hop{gw: netip.MustParseAddr("192.168.1.1"), dev: "en0"}, nil},
		{onLink, hop{dev: "en0"}, nil},
		{linkGW, hop{dev: "en0"}, nil},
		{v6, hop{gw: netip.MustParseAddr("fe80::1%en0"), dev: "en0"}, nil},
		{own, hop{dev: "lo0", local: true}, nil},
		{"route: writing to routing socket: not in table\n", hop{}, ErrNoPath},
	}
	for _, c := range cases {
		h, err := parseRouteGet(c.out)
		if !errors.Is(err, c.err) || h != c.want {
			t.Errorf("parseRouteGet(%q) = %+v, %v; want %+v, %v", c.out, h, err, c.want, c.err)
		}
	}
}

func TestResolvConfServers(t *testing.T) {
	conf := "# generated\nnameserver 127.0.0.53\noptions edns0 trust-ad\nsearch lan\nnameserver ::ffff:192.168.1.1\nnameserver bogus\n"
	got := resolvConfServers(conf)
	want := []netip.Addr{resolvedStub, netip.MustParseAddr("192.168.1.1")}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("resolvConfServers = %v, want %v", got, want)
	}
	for _, c := range []struct {
		a     string
		local bool
	}{{"192.168.1.1", true}, {"10.0.0.2", true}, {"fe80::1", true}, {"fd00::53", true}, {"127.0.0.53", true}, {"1.1.1.1", false}, {"80.58.61.250", false}, {"2606:4700:4700::1111", false}} {
		if privateDNS(netip.MustParseAddr(c.a)) != c.local {
			t.Errorf("privateDNS(%s) != %v", c.a, c.local)
		}
	}
	if s := joinAddrs(ExitDNS); s != "1.1.1.1 and 9.9.9.9" {
		t.Errorf("joinAddrs = %q", s)
	}
	// /proc/net/udp with systemd-resolved's stub (little-endian), and without.
	withStub := "  sl  local_address rem_address   st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode ref pointer drops\n" +
		"  3: 3500007F:0035 00000000:0000 07 00000000:00000000 00:00000000 00000000   991        0 21070 2 0000000000000000 0\n"
	without := "  sl  local_address rem_address   st\n  7: 00000000:14E9 00000000:0000 07 00000000:00000000\n"
	if !stubIn(withStub) || stubIn(without) || !stubIn("  1: 7F000035:0035 00000000:0000 07") {
		t.Error("stubIn misreads /proc/net/udp")
	}
}

// The halves cover every address except none, and never the default route.
func TestHalvesCoverEverything(t *testing.T) {
	for _, a := range []string{"0.0.0.0", "1.2.3.4", "127.255.255.255", "128.0.0.0", "203.0.113.9", "255.255.255.255"} {
		n := 0
		for _, p := range halves4 {
			if p.Contains(netip.MustParseAddr(a)) {
				n++
			}
		}
		if n != 1 {
			t.Errorf("%s is in %d IPv4 halves, want 1", a, n)
		}
	}
	for _, a := range []string{"::", "2001:db8::1", "7fff::1", "8000::", "fe80::1", "ffff::1"} {
		n := 0
		for _, p := range halves6 {
			if p.Contains(netip.MustParseAddr(a)) {
				n++
			}
		}
		if n != 1 {
			t.Errorf("%s is in %d IPv6 halves, want 1", a, n)
		}
	}
	for _, p := range append(append([]netip.Prefix{}, halves4...), halves6...) {
		if p.Bits() != 1 {
			t.Errorf("%v: want a /1, more specific than the default route only", p)
		}
	}
}
