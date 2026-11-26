// SPDX-License-Identifier: MIT

package session

import (
	"context"
	"net/netip"

	"github.com/PacifAIst/postqpn/internal/bundle"
	"github.com/PacifAIst/postqpn/internal/mux"
	"github.com/PacifAIst/postqpn/internal/portmap"
	"github.com/PacifAIst/postqpn/internal/punch"
	"github.com/PacifAIst/postqpn/internal/stun"
)

// NetInfo is what this device learned about its own network.
type NetInfo struct {
	V4, V6  []stun.Observation
	NAT     stun.NATType
	Srflx   []netip.AddrPort // distinct server-reflexive addresses
	PortMap *portmap.Mapping // the router's port mapping, if any (public only)
}

func (n NetInfo) closePortMap() {
	if n.PortMap != nil {
		n.PortMap.Close()
	}
}

// Hint converts the verdict into the bundle's NAT hint.
func (n NetInfo) Hint() bundle.NATHint { return bundle.NATHint(n.NAT) }

// OpenMux opens the shared socket with a STUN client wired to it.
func OpenMux(port uint16, loopback bool) (*mux.Mux, *stun.Client, error) {
	var m *mux.Mux
	client := stun.NewClient(func(b []byte, to netip.AddrPort) error { return m.WriteTo(b, to) })
	m, err := mux.Listen(mux.Options{Port: port, Loopback: loopback, OnSTUN: client.Handle})
	if err != nil {
		return nil, nil, err
	}
	return m, client, nil
}

// Discover queries the STUN servers over every open address family. With no
// servers (--no-stun) it returns NATUnknown and no reflexive addresses.
func Discover(ctx context.Context, m *mux.Mux, c *stun.Client, servers []string) NetInfo {
	var n NetInfo
	if len(servers) == 0 {
		return n
	}
	if m.HasIPv4() {
		n.V4 = c.Discover(ctx, servers, "ip4")
	}
	if m.HasIPv6() {
		n.V6 = c.Discover(ctx, servers, "ip6")
	}
	local := punch.LocalAddrs()
	n.NAT = stun.Classify(n.V4, local)
	if n.NAT == stun.NATNoUDP {
		// IPv4 got nothing: an IPv6-only network can still work.
		if v6 := stun.Classify(n.V6, local); v6 != stun.NATNoUDP {
			n.NAT = v6
		}
	}
	seen := map[netip.AddrPort]bool{}
	for _, o := range append(append([]stun.Observation{}, n.V4...), n.V6...) {
		if o.Mapped.IsValid() && !seen[o.Mapped] {
			seen[o.Mapped] = true
			n.Srflx = append(n.Srflx, o.Mapped)
		}
	}
	return n
}
