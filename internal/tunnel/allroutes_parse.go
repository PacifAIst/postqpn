// SPDX-License-Identifier: MIT

package tunnel

import (
	"bufio"
	"net/netip"
	"strings"
)

// The parsers of the exit client's system commands (allroutes.go), in one
// file without build tags, so that their tests run on every system.

// parseIPRouteGet reads Linux's `ip -o route get ADDR`, for example
// "203.0.113.5 via 192.168.1.1 dev wlan0 src 192.168.1.10 uid 0 \ cache".
func parseIPRouteGet(out string) (hop, error) {
	f := strings.Fields(out)
	if len(f) == 0 {
		return hop{}, ErrNoPath
	}
	switch f[0] {
	case "local", "broadcast":
		return hop{local: true}, nil
	case "unreachable", "blackhole", "prohibit", "throw":
		return hop{}, ErrNoPath
	}
	var h hop
	for i := 0; i+1 < len(f); i++ {
		switch f[i] {
		case "via":
			v := f[i+1]
			if (v == "inet" || v == "inet6") && i+2 < len(f) { // "via inet6 fe80::1"
				v = f[i+2]
			}
			if a, err := netip.ParseAddr(v); err == nil {
				h.gw = a
			}
		case "dev":
			h.dev = f[i+1]
		}
	}
	if h.dev == "" {
		return hop{}, ErrNoPath
	}
	if h.dev == "lo" {
		h.local = true
	}
	return h, nil
}

// parseRouteGet reads macOS's `route -n get ADDR`: the "gateway:" and
// "interface:" lines. A gateway that is not an address (link#4, a MAC
// address) means on-link.
func parseRouteGet(out string) (hop, error) {
	var h hop
	sc := bufio.NewScanner(strings.NewReader(out))
	for sc.Scan() {
		k, v, ok := strings.Cut(strings.TrimSpace(sc.Text()), ":")
		if !ok {
			continue
		}
		v = strings.TrimSpace(v)
		switch k {
		case "gateway":
			if a, err := netip.ParseAddr(v); err == nil {
				h.gw = a
			}
		case "interface":
			h.dev = v
		}
	}
	if h.dev == "" {
		return hop{}, ErrNoPath
	}
	if strings.HasPrefix(h.dev, "lo") {
		h.local = true
	}
	return h, nil
}

// resolvConfServers lists the nameserver lines of /etc/resolv.conf.
func resolvConfServers(conf string) []netip.Addr {
	var out []netip.Addr
	sc := bufio.NewScanner(strings.NewReader(conf))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) >= 2 && f[0] == "nameserver" {
			if a, err := netip.ParseAddr(f[1]); err == nil {
				out = append(out, a.Unmap())
			}
		}
	}
	return out
}

// resolvedStub is systemd-resolved's local stub resolver.
var resolvedStub = netip.MustParseAddr("127.0.0.53")

// stubIn reports whether /proc/net/udp (its content) has a socket bound to
// 127.0.0.53:53: then systemd-resolved serves this network namespace. In
// another namespace (a container, the NAT lab), resolv.conf may still name
// the stub while resolvectl reaches the host's resolver and would set the
// DNS of an unrelated host interface. The kernel prints the address as the
// raw 32-bit value: byte-reversed on little-endian machines.
func stubIn(procUDP string) bool {
	return strings.Contains(procUDP, "3500007F:0035") || strings.Contains(procUDP, "7F000035:0035")
}
