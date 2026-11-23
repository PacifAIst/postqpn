// SPDX-License-Identifier: AGPL-3.0-only

//go:build darwin

package tunnel

import (
	"math/bits"
	"net/netip"
	"syscall"

	"golang.org/x/net/route"
)

// LocalRoutes reads the IPv4 routing table through the routing socket.
func LocalRoutes() ([]netip.Prefix, error) {
	rib, err := route.FetchRIB(syscall.AF_INET, route.RIBTypeRoute, 0)
	if err != nil {
		return nil, err
	}
	msgs, err := route.ParseRIB(route.RIBTypeRoute, rib)
	if err != nil {
		return nil, err
	}
	var out []netip.Prefix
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
		if p, err := netip.AddrFrom4(dst.IP).Prefix(ones); err == nil {
			out = append(out, p)
		}
	}
	return out, nil
}
