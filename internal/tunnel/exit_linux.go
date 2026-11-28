// SPDX-License-Identifier: MIT

//go:build linux

package tunnel

import (
	"bytes"
	"net/netip"
	"os"
)

const ipForward = "/proc/sys/net/ipv4/ip_forward"

// StartExit makes this machine the exit node for the overlay range p, whose
// traffic arrives on interface iface (docs/PHASE4.md P4): IPv4 forwarding
// on, and iptables rules that let the tunnel's traffic out under this
// machine's own address, let the answers back in, and clamp TCP's segment
// size to the path (the phone's tunnel MTU is 1280). The rules are inserted
// first, so a default FORWARD policy of DROP does not block them. stop
// removes every rule and restores the previous forwarding setting.
func StartExit(p netip.Prefix, iface string) (func(), error) {
	old, err := os.ReadFile(ipForward)
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(ipForward, []byte("1"), 0o644); err != nil {
		return nil, err
	}
	src := p.Masked().String()
	rules := [][]string{ // table, chain, match and target
		{"nat", "POSTROUTING", "-s", src, "!", "-o", iface, "-j", "MASQUERADE"},
		{"filter", "FORWARD", "-i", iface, "-s", src, "-j", "ACCEPT"},
		{"filter", "FORWARD", "-o", iface, "-d", src, "-m", "conntrack", "--ctstate", "RELATED,ESTABLISHED", "-j", "ACCEPT"},
		{"mangle", "FORWARD", "-i", iface, "-p", "tcp", "--tcp-flags", "SYN,RST", "SYN", "-j", "TCPMSS", "--clamp-mss-to-pmtu"},
		{"mangle", "FORWARD", "-o", iface, "-p", "tcp", "--tcp-flags", "SYN,RST", "SYN", "-j", "TCPMSS", "--clamp-mss-to-pmtu"},
	}
	var added [][]string
	stop := func() {
		for i := len(added) - 1; i >= 0; i-- {
			r := added[i]
			_ = run("iptables", append([]string{"-t", r[0], "-D", r[1]}, r[2:]...)...)
		}
		_ = os.WriteFile(ipForward, bytes.TrimSpace(old), 0o644)
	}
	for _, r := range rules {
		if err := run("iptables", append([]string{"-t", r[0], "-I", r[1]}, r[2:]...)...); err != nil {
			stop()
			return nil, err
		}
		added = append(added, r)
	}
	return stop, nil
}
