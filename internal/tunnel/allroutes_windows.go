// SPDX-License-Identifier: MIT

//go:build windows

package tunnel

import (
	"net"
	"net/netip"
	"strconv"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The exit client's system calls and commands on Windows (allroutes.go):
// the IP Helper API to find a path, netsh for routes (store=active: never
// written to the registry, so nothing survives a reboot) and DNS.

func pathTo(a netip.Addr) (hop, error) {
	a = a.Unmap()
	var sa windows.Sockaddr
	family := uint16(windows.AF_INET)
	if a.Is4() {
		sa = &windows.SockaddrInet4{Addr: a.As4()}
	} else {
		sa, family = &windows.SockaddrInet6{Addr: a.As16()}, windows.AF_INET6
	}
	var idx uint32
	if err := windows.GetBestInterfaceEx(sa, &idx); err != nil {
		return hop{}, ErrNoPath
	}
	rows, free, err := routeRows(family)
	if err != nil {
		return hop{}, err
	}
	defer free()
	best, h := -1, hop{}
	for i := range rows {
		r := &rows[i]
		dst, ok := sockaddrAddr(&r.DestinationPrefix.Prefix)
		if !ok || r.InterfaceIndex != idx {
			continue
		}
		p := netip.PrefixFrom(dst, int(r.DestinationPrefix.PrefixLength))
		if !p.Contains(a) || p.Bits() <= best {
			continue
		}
		best = p.Bits()
		gw, _ := sockaddrAddr(&r.NextHop)
		if gw.IsUnspecified() {
			gw = netip.Addr{}
		}
		h = hop{gw: gw, dev: strconv.Itoa(int(idx))}
	}
	if best < 0 {
		return hop{}, ErrNoPath
	}
	return h, nil
}

func routeRows(family uint16) ([]windows.MibIpForwardRow2, func(), error) {
	var t *windows.MibIpForwardTable2
	if err := windows.GetIpForwardTable2(family, &t); err != nil {
		return nil, nil, err
	}
	return t.Rows(), func() { windows.FreeMibTable(unsafe.Pointer(t)) }, nil
}

// sockaddrAddr reads a SOCKADDR_INET: sockaddr_in (the address at byte 4)
// or sockaddr_in6 (at byte 8).
func sockaddrAddr(s *windows.RawSockaddrInet) (netip.Addr, bool) {
	b := (*[28]byte)(unsafe.Pointer(s))
	switch s.Family {
	case windows.AF_INET:
		return netip.AddrFrom4([4]byte(b[4:8])), true
	case windows.AF_INET6:
		return netip.AddrFrom16([16]byte(b[8:24])), true
	}
	return netip.Addr{}, false
}

// hasHostRoute reports whether the table already has a route for exactly a
// (the user's own: kept, and not removed). Asked of the table rather than
// read from netsh's message, which Windows translates.
func hasHostRoute(a netip.Addr) bool {
	family := uint16(windows.AF_INET)
	if a.Is6() {
		family = windows.AF_INET6
	}
	rows, free, err := routeRows(family)
	if err != nil {
		return false
	}
	defer free()
	for i := range rows {
		dst, ok := sockaddrAddr(&rows[i].DestinationPrefix.Prefix)
		if ok && dst == a && int(rows[i].DestinationPrefix.PrefixLength) == a.BitLen() {
			return true
		}
	}
	return false
}

func netshFamily(a netip.Addr) string {
	if a.Is6() {
		return "ipv6"
	}
	return "ipv4"
}

func hostArgs(verb string, a netip.Addr, h hop) []string {
	args := []string{"interface", netshFamily(a), verb, "route", "prefix=" + hostPrefix(a).String(), "interface=" + h.dev}
	if h.gw.IsValid() {
		args = append(args, "nexthop="+h.gw.WithZone("").String())
	}
	return append(args, "store=active")
}

func addHost(a netip.Addr, h hop) (bool, error) {
	if hasHostRoute(a) {
		return false, nil
	}
	err := run("netsh", hostArgs("add", a, h)...)
	return err == nil, err
}

func delHost(a netip.Addr, h hop) { _ = run("netsh", hostArgs("delete", a, h)...) }

func addOnLink(p netip.Prefix, iface string) error {
	return run("netsh", "interface", netshFamily(p.Addr()), "add", "route", "prefix="+p.String(), "interface="+iface, "store=active")
}

// tunnelDev is the tunnel interface's index, as pathTo reports interfaces.
func tunnelDev(iface string) string {
	ifc, err := net.InterfaceByName(iface)
	if err != nil {
		return ""
	}
	return strconv.Itoa(ifc.Index)
}

// setDNS gives the tunnel adapter the DNS servers and the lowest interface
// metric, so Windows asks them first (both go with the adapter), and adds
// the NRPT rule below, so Windows asks only them.
func setDNS(iface string, servers []netip.Addr) ([]netip.Addr, string) {
	if run("netsh", "interface", "ipv4", "set", "dnsservers", "name="+iface, "source=static",
		"address="+servers[0].String(), "register=none", "validate=no") != nil {
		return nil, "DNS: Windows did not take the tunnel's DNS servers, so lookups go to your usual DNS servers, perhaps outside the tunnel."
	}
	for i, s := range servers[1:] {
		_ = run("netsh", "interface", "ipv4", "add", "dnsservers", "name="+iface,
			"address="+s.String(), "index="+strconv.Itoa(i+2), "validate=no")
	}
	_ = run("netsh", "interface", "ipv4", "set", "interface", "interface="+iface, "metric=1")
	if run("powershell.exe", "-NoProfile", "-NonInteractive", "-Command", nrptAdd(servers)) != nil {
		return servers, "Windows did not take the rule that sends every DNS lookup to these servers, so it may also ask your usual DNS server: check with a DNS leak test (docs/guides/vpn.md)."
	}
	return servers, ""
}

// The stronger DNS rule (brief decision #1): a Name Resolution Policy Table
// rule for "." sends every lookup to the tunnel's DNS servers only, so
// Windows does not also ask the other adapters' DNS servers in parallel.
// Unlike the adapter's settings, the rule is stored by Windows and does
// not go with the interface: unsetDNS removes it, and nrptAdd first
// removes any rule a crashed session left (all marked with nrptMark).
const nrptMark = "PostQPN"

const nrptRemove = "Get-DnsClientNrptRule | Where-Object Comment -eq '" + nrptMark + "' | Remove-DnsClientNrptRule -Force; "

func nrptAdd(servers []netip.Addr) string {
	q := make([]string, len(servers))
	for i, s := range servers {
		q[i] = "'" + s.String() + "'"
	}
	// Stop: a failed cmdlet ends the command with exit code 1 (otherwise
	// the last command's success would hide it).
	return "$ErrorActionPreference = 'Stop'; " + nrptRemove +
		"Add-DnsClientNrptRule -Namespace '.' -NameServers " + strings.Join(q, ",") +
		" -Comment '" + nrptMark + "'; Clear-DnsClientCache"
}

func unsetDNS(string) {
	_ = run("powershell.exe", "-NoProfile", "-NonInteractive", "-Command", nrptRemove+"Clear-DnsClientCache")
}
