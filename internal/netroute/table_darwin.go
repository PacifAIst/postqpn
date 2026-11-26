// SPDX-License-Identifier: MIT

//go:build darwin

package netroute

import (
	"math/bits"
	"net/netip"
	"syscall"

	"golang.org/x/net/route"
)

// Table reads the IPv4 routing table through the routing socket.
func Table() ([]Route, error) {
	rib, err := route.FetchRIB(syscall.AF_INET, route.RIBTypeRoute, 0)
	if err != nil {
		return nil, err
	}
	msgs, err := route.ParseRIB(route.RIBTypeRoute, rib)
	if err != nil {
		return nil, err
	}
	var out []Route
	for _, m := range msgs {
		rm, ok := m.(*route.RouteMessage)
		if !ok || len(rm.Addrs) <= syscall.RTAX_NETMASK {
			continue
		}
		dst, ok := rm.Addrs[syscall.RTAX_DST].(*route.Inet4Addr)
		if !ok {
			continue
		}
		ones := 32 // host route unless a netmask says otherwise
		if mask, ok := rm.Addrs[syscall.RTAX_NETMASK].(*route.Inet4Addr); ok {
			ones = 0
			for _, b := range mask.IP {
				ones += bits.OnesCount8(b)
			}
		}
		p, err := netip.AddrFrom4(dst.IP).Prefix(ones)
		if err != nil {
			continue
		}
		r := Route{Dst: p}
		if rm.Flags&syscall.RTF_GATEWAY != 0 {
			if gw, ok := rm.Addrs[syscall.RTAX_GATEWAY].(*route.Inet4Addr); ok {
				r.Gateway = netip.AddrFrom4(gw.IP)
			}
		}
		out = append(out, r)
	}
	return out, nil
}
