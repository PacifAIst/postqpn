// SPDX-License-Identifier: MIT

// Package netroute reads this device's IPv4 routing table: the routes
// (overlay collision checks, PROTOCOL.md 9.8) and the default gateway
// (port mapping, docs/PHASE4.md item A). Linux reads /proc/net/route, macOS
// the routing socket, Windows `route print -4`.
package netroute

import (
	"errors"
	"net/netip"
)

// ErrUnsupported means this OS has no route reader.
var ErrUnsupported = errors.New("netroute: not supported on this OS")

// Route is one IPv4 route.
type Route struct {
	Dst     netip.Prefix
	Gateway netip.Addr // invalid for a directly connected (on-link) route
	Metric  int
}

// Prefixes returns the destinations of rs.
func Prefixes(rs []Route) []netip.Prefix {
	out := make([]netip.Prefix, 0, len(rs))
	for _, r := range rs {
		out = append(out, r.Dst)
	}
	return out
}

// DefaultGatewayOf returns the gateway of the default route (0.0.0.0/0)
// with the lowest metric among those that have a gateway.
func DefaultGatewayOf(rs []Route) (netip.Addr, bool) {
	var best Route
	found := false
	for _, r := range rs {
		if r.Dst.Bits() != 0 || !r.Gateway.IsValid() || !r.Gateway.Is4() {
			continue
		}
		if !found || r.Metric < best.Metric {
			best, found = r, true
		}
	}
	return best.Gateway, found
}

// DefaultGateway reads the table and returns its default gateway.
func DefaultGateway() (netip.Addr, error) {
	rs, err := Table()
	if err != nil {
		return netip.Addr{}, err
	}
	gw, ok := DefaultGatewayOf(rs)
	if !ok {
		return netip.Addr{}, errors.New("netroute: no default gateway")
	}
	return gw, nil
}
