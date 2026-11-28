// SPDX-License-Identifier: MIT

//go:build linux

package tunnel

import (
	"fmt"
	"net/netip"
	"os"
	"os/exec"
	"slices"
	"strings"
)

// The exit client's system commands on Linux (allroutes.go): iproute2, and
// systemd-resolved for DNS.

func pathTo(a netip.Addr) (hop, error) {
	out, err := exec.Command("ip", "-o", "route", "get", a.String()).Output()
	if err != nil {
		return hop{}, ErrNoPath
	}
	return parseIPRouteGet(string(out))
}

func ipFamily(a netip.Addr, args ...string) []string {
	if a.Is6() {
		return append([]string{"-6"}, args...)
	}
	return args
}

func hostArgs(verb string, a netip.Addr, h hop) []string {
	args := ipFamily(a, "route", verb, hostPrefix(a).String())
	if h.gw.IsValid() {
		args = append(args, "via", h.gw.WithZone("").String())
	}
	return append(args, "dev", h.dev)
}

func addHost(a netip.Addr, h hop) (bool, error) {
	err := run("ip", hostArgs("add", a, h)...)
	if err != nil && strings.Contains(err.Error(), "File exists") {
		return false, nil // the user's own route: kept, and not removed
	}
	return err == nil, err
}

func delHost(a netip.Addr, h hop) { _ = run("ip", hostArgs("del", a, h)...) }

func addOnLink(p netip.Prefix, iface string) error {
	return run("ip", ipFamily(p.Addr(), "route", "add", p.String(), "dev", iface)...)
}

func tunnelDev(iface string) string { return iface }

// setDNS points this device's DNS into the tunnel through systemd-resolved
// (per interface, so it goes with the interface). Without it, the servers
// in /etc/resolv.conf stay: public ones are reached through the tunnel
// anyway, local ones (your router) are not.
func setDNS(iface string, servers []netip.Addr) ([]netip.Addr, string) {
	conf, _ := os.ReadFile("/etc/resolv.conf")
	ns := resolvConfServers(string(conf))
	udp, _ := os.ReadFile("/proc/net/udp")
	if slices.Contains(ns, resolvedStub) && stubIn(string(udp)) {
		args := []string{"dns", iface}
		for _, s := range servers {
			args = append(args, s.String())
		}
		if run("resolvectl", args...) == nil && run("resolvectl", "domain", iface, "~.") == nil {
			_ = run("resolvectl", "default-route", iface, "yes") // older systemd lacks it; "~." is enough there
			return servers, ""
		}
		return nil, "DNS: systemd-resolved did not take the tunnel's DNS servers, so lookups go to your usual DNS servers, perhaps outside the tunnel."
	}
	var local []netip.Addr
	for _, a := range ns {
		if privateDNS(a) {
			local = append(local, a)
		}
	}
	if len(ns) > 0 && len(local) == 0 {
		return ns, "" // public servers: their lookups go through the tunnel
	}
	if len(ns) == 0 {
		return nil, "DNS: no DNS server found in /etc/resolv.conf; lookups may not work."
	}
	return nil, fmt.Sprintf("DNS: this device asks %s, on your local network, so those lookups do not go through the tunnel. To send them through it, put \"nameserver 1.1.1.1\" in /etc/resolv.conf while connected.", joinAddrs(local))
}

// unsetDNS: nothing to undo here; the DNS settings go with the interface.
func unsetDNS(string) {}
