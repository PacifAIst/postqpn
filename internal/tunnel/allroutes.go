// SPDX-License-Identifier: MIT

package tunnel

import (
	"errors"
	"net/netip"
	"slices"
	"strings"
)

// The desktop exit client (docs/PHASE4.md P4, PROTOCOL.md row P4): all of
// this device's traffic goes into the tunnel interface, so that it leaves
// through the other device (the exit, such as your VPS), like a VPN.
//
//   - IPv4 as two halves, 0.0.0.0/1 and 128.0.0.0/1: more specific than the
//     default route, which stays untouched, and less specific than any
//     route to the local network, which keeps working.
//   - IPv6 the same way, ::/1 and 8000::/1, into the interface, where
//     WireGuard drops it (the exit carries IPv4 only until P1): it cannot
//     leak around the tunnel, and apps fall back to IPv4.
//   - The one exception is the peer's address: the tunnel's own outer
//     packets. A host route keeps it on the path the system used before
//     (the pin), and follows the peer when it roams (Repin).
//   - DNS goes into the tunnel too (1.1.1.1 and 9.9.9.9), where the system
//     lets PostQPN set it per interface (Linux with systemd-resolved,
//     Windows). Elsewhere the note says what to do.
//
// The halves and the DNS settings belong to the tunnel interface and
// disappear with it, so a crash cannot leave the device without Internet.
// Only the pin outlives a crash, and it repeats the path the system used
// anyway. Close removes the pin; the interface's own routes go when the
// session closes the interface.

var (
	halves4 = []netip.Prefix{netip.MustParsePrefix("0.0.0.0/1"), netip.MustParsePrefix("128.0.0.0/1")}
	halves6 = []netip.Prefix{netip.MustParsePrefix("::/1"), netip.MustParsePrefix("8000::/1")}

	// ExitDNS are the DNS servers an exit client uses, through the tunnel
	// (the same as the Android app's).
	ExitDNS = []netip.Addr{netip.MustParseAddr("1.1.1.1"), netip.MustParseAddr("9.9.9.9")}

	// probe4 and probe6 are public addresses whose path is the default route
	// of each family: the pin falls back to it when the peer roams to an
	// address whose path the halves already cover. Only the route table is
	// asked; nothing is sent to them.
	probe4 = netip.MustParseAddr("192.0.2.1")
	probe6 = netip.MustParseAddr("2001:db8::1")
)

// ErrNoPath means the system has no route to the peer's address.
var ErrNoPath = errors.New("tunnel: no route to the other device's address")

// hop is the path the system uses to one address.
type hop struct {
	gw    netip.Addr // invalid: on-link (no gateway)
	dev   string     // Linux, macOS: the interface name; Windows: its index
	local bool       // the address is this device's own (or loopback): no pin
}

// AllRoutes is a running exit client's routing.
type AllRoutes struct {
	iface    string
	def4     hop // the default paths before the halves existed
	def6     hop
	pinned   netip.Addr
	pinHop   hop
	pinOwned bool // the pin is ours to remove (not a route the user had)

	// DNS lists the servers that now answer this device's lookups through
	// the tunnel; nil if PostQPN could not set them, and then DNSNote says
	// what that means.
	DNS     []netip.Addr
	DNSNote string
	// IPv6Off: IPv6 traffic goes into the tunnel and is dropped there.
	IPv6Off bool
}

// RouteAll sends all of this device's traffic into the tunnel interface
// iface, except the packets to the peer's address peer.
func RouteAll(iface string, peer netip.Addr) (*AllRoutes, error) {
	r := &AllRoutes{iface: iface}
	r.def4, _ = pathTo(probe4)
	r.def6, _ = pathTo(probe6)
	if err := r.Repin(peer); err != nil {
		return nil, err
	}
	for _, p := range halves4 {
		if err := addOnLink(p, iface); err != nil {
			r.Close()
			return nil, err
		}
	}
	r.IPv6Off = true
	for _, p := range halves6 {
		if err := addOnLink(p, iface); err != nil {
			r.IPv6Off = false
		}
	}
	r.DNS, r.DNSNote = setDNS(iface, ExitDNS)
	return r, nil
}

// Repin moves the pin to the peer's new address (roaming).
func (r *AllRoutes) Repin(peer netip.Addr) error {
	peer = peer.Unmap()
	if peer == r.pinned {
		return nil
	}
	h, err := pathTo(peer)
	if (err == nil && h.local) || peer.IsLoopback() || slices.Contains(LocalAddrs(), peer) {
		r.unpin()
		r.pinned = peer // this device's own address: no pin needed
		return nil
	}
	if err != nil || r.isTunnel(h) {
		// The halves already cover it: use the family's default path.
		h = r.def4
		if peer.Is6() {
			h = r.def6
		}
		if h.dev == "" {
			if err == nil {
				err = ErrNoPath
			}
			return err
		}
	}
	owned, err := addHost(peer, h)
	if err != nil {
		return err
	}
	r.unpin()
	r.pinned, r.pinHop, r.pinOwned = peer, h, owned
	return nil
}

func (r *AllRoutes) isTunnel(h hop) bool { return h.dev != "" && h.dev == tunnelDev(r.iface) }

func (r *AllRoutes) unpin() {
	if r.pinOwned {
		delHost(r.pinned, r.pinHop)
	}
	r.pinned, r.pinHop, r.pinOwned = netip.Addr{}, hop{}, false
}

// Close removes the pin and Windows's DNS rule. The halves and the other
// DNS settings go with the interface.
func (r *AllRoutes) Close() {
	r.unpin()
	if r.DNS != nil {
		unsetDNS(r.iface)
		r.DNS = nil
	}
}

// Report says what the routing covers, for the session's messages.
func (r *AllRoutes) Report() (dns []netip.Addr, dnsNote string, ipv6Off bool) {
	return r.DNS, r.DNSNote, r.IPv6Off
}

// hostPrefix is the /32 or /128 of a.
func hostPrefix(a netip.Addr) netip.Prefix { return netip.PrefixFrom(a, a.BitLen()) }

// privateDNS reports whether a DNS server sits on the local network (its
// lookups would not go through the tunnel).
func privateDNS(a netip.Addr) bool {
	a = a.Unmap()
	return a.IsPrivate() || a.IsLinkLocalUnicast() || a.IsLoopback()
}

// joinAddrs writes addresses for a message: "1.1.1.1 and 9.9.9.9".
func joinAddrs(as []netip.Addr) string {
	s := make([]string, len(as))
	for i, a := range as {
		s[i] = a.String()
	}
	if len(s) <= 1 {
		return strings.Join(s, "")
	}
	return strings.Join(s[:len(s)-1], ", ") + " and " + s[len(s)-1]
}
