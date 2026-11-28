// SPDX-License-Identifier: MIT

//go:build darwin

package tunnel

import (
	"net/netip"
	"os/exec"
	"strings"
)

// The exit client's system commands on macOS (allroutes.go): route(8) and
// ifconfig(8). macOS keeps its DNS servers (they are set per network
// service, not per interface); the note says what that means.

// ula6 gives the utun interface an IPv6 address, so that macOS accepts the
// IPv6 halves on it (the Android app uses the same one).
const ula6 = "fd50:7178:7071::2"

func pathTo(a netip.Addr) (hop, error) {
	args := []string{"-n", "get"}
	if a.Is6() {
		args = append(args, "-inet6")
	}
	out, err := exec.Command("route", append(args, a.String())...).Output()
	if err != nil {
		return hop{}, ErrNoPath
	}
	return parseRouteGet(string(out))
}

func hostArgs(verb string, a netip.Addr, h hop) []string {
	args := []string{"-n", verb}
	if a.Is6() {
		args = append(args, "-inet6")
	}
	args = append(args, "-host", a.String())
	if h.gw.IsValid() {
		return append(args, h.gw.String()) // a link-local gateway keeps its %interface
	}
	return append(args, "-interface", h.dev)
}

func addHost(a netip.Addr, h hop) (bool, error) {
	err := run("route", hostArgs("add", a, h)...)
	if err != nil && strings.Contains(err.Error(), "File exists") {
		return false, nil // the user's own route: kept, and not removed
	}
	return err == nil, err
}

func delHost(a netip.Addr, h hop) { _ = run("route", hostArgs("delete", a, h)...) }

func addOnLink(p netip.Prefix, iface string) error {
	family := "-inet"
	if p.Addr().Is6() {
		family = "-inet6"
		_ = run("ifconfig", iface, "inet6", ula6, "prefixlen", "128") // once is enough; a second time fails harmlessly
	}
	return run("route", "-q", "-n", "add", family, p.String(), "-interface", iface)
}

func tunnelDev(iface string) string { return iface }

func setDNS(string, []netip.Addr) ([]netip.Addr, string) {
	return nil, "DNS: macOS keeps its usual DNS servers. If that is your router, your provider can see the names you look up; to avoid it, set DNS to 1.1.1.1 in System Settings > Network > (your network) > Details > DNS while connected."
}

// unsetDNS: nothing to undo here; the DNS settings go with the interface.
func unsetDNS(string) {}
