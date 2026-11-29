// SPDX-License-Identifier: MIT

package session

import (
	"errors"
	"net/netip"
	"strings"

	"github.com/PacifAIst/postqpn/internal/overlay"
)

// The exit node (docs/PHASE4.md P4, PROTOCOL.md 9.8 and row P4). Both ends
// opt in: one offers (--offer-exit, Linux), the other wants (the Android
// app's "Use as VPN" switch, --exit-via-peer on a desktop). The roles
// follow from the two OVERLAY messages, so both devices agree:
//
//   - the exit client routes all its traffic into the tunnel (Android in
//     Configure, a desktop with RouteAll), and its WireGuard accepts every
//     address from the peer;
//   - the exit server forwards and masquerades the overlay range out of its
//     own address once the tunnel is up, and undoes it when the session ends.

// allIPv4 is what the exit client's WireGuard accepts from the exit.
var allIPv4 = netip.MustParsePrefix("0.0.0.0/0")

// decideExit sets the exit role once both OVERLAY messages are known, and
// says what it means.
func (s *Session) decideExit() {
	s.exitRole = overlay.Exit(s.ov.mine, *s.ov.peer)
	switch {
	case s.exitRole == overlay.ExitClient:
		s.cfg.Tunnel.AllTraffic = true
		s.out.OK("All internet traffic of this device goes through the other device (exit node): websites see its address, and it sees which sites you visit.")
	case s.exitRole == overlay.ExitServer:
		s.out.OK("The other device sends its internet traffic out through this one (exit node).")
	case s.ov.mine.ExitWant:
		s.out.Warn("The other device does not offer to be an exit node, so only the private network goes through the tunnel; other traffic goes out as usual.")
	case s.ov.mine.ExitOffer && !s.ov.peer.ExitWant:
		s.out.Info("  The other device did not ask to use this one as its exit node.")
	}
}

// peerIPs is what WireGuard accepts from the peer.
func (s *Session) peerIPs() []netip.Prefix {
	if s.exitRole == overlay.ExitClient {
		return []netip.Prefix{allIPv4}
	}
	return []netip.Prefix{netip.PrefixFrom(s.peerIP, 32)}
}

// routeAll sends all of an exit client's traffic into the tunnel, on a
// desktop (on Android, Configure has done it), and says what it covers.
//
// The pin (the host route that keeps the tunnel's own packets out of the
// tunnel) may only cover an address the peer announced (announced): the
// outer source address of a datagram is not authenticated, so an address
// learned from it alone could have been chosen by an on-path attacker, who
// would then choose which address bypasses the tunnel.
func (s *Session) routeAll() error {
	if s.exitRole != overlay.ExitClient || s.cfg.Tunnel.RouteAll == nil {
		return nil
	}
	if !s.announced(s.remote.Addr()) {
		return errUnannounced
	}
	r, err := s.cfg.Tunnel.RouteAll(s.cfg.Tunnel.Name, s.remote.Addr())
	if err != nil {
		return err
	}
	s.allRoutes = r
	dns, note, v6Off := r.Report()
	switch {
	case len(dns) > 0:
		s.out.OK("DNS lookups go to %s, through the tunnel.", addrList(dns))
		if note != "" {
			s.out.Info("  %s", note)
		}
	case note != "":
		s.out.Warn("%s", note)
	}
	if v6Off {
		s.out.Info("  IPv6 is kept off while connected (the tunnel carries IPv4 for now), so it cannot leak around the tunnel; apps use IPv4.")
	} else {
		s.out.Warn("IPv6 could not be kept off: if this device has an IPv6 address, websites may still see it.")
	}
	return nil
}

// errUnannounced: an exit client's peer is at an address it never announced.
var errUnannounced = errors.New("session: the exit's address was not announced")

// announced reports whether a is an address the peer authenticated: one of
// its candidates in the pairing bundles (for a remembered device, the server
// address it dialled, with the port from the authenticated RESUMED), or the
// relay of the pairing. Ports do not matter: the pin is a host route.
func (s *Session) announced(a netip.Addr) bool {
	a = a.Unmap()
	for _, c := range s.peer.PeerCandidates {
		if c.Addr.Addr().Unmap() == a {
			return true
		}
	}
	return s.peer.Relay.Addr.IsValid() && s.peer.Relay.Addr.Addr().Unmap() == a
}

// roam follows the peer to the source address of an authenticated control
// packet (docs/PROTOCOL.md 7.5). On a desktop exit client the pin follows
// the peer too, so there the session follows only to an address the peer
// announced, or to a new port of the current address; anything else is
// counted and not followed (the session keeps sending to the address it
// has). Elsewhere roaming is unrestricted: without a pin, a rewritten
// source address can only misdirect ciphertext, as in WireGuard.
func (s *Session) roam(to netip.AddrPort) {
	if s.allRoutes != nil && to.Addr().Unmap() != s.remote.Addr().Unmap() && !s.announced(to.Addr()) {
		if s.roamRefused == 0 {
			s.out.Warn("Ignored packets that claimed to come from an address the other device never announced; the tunnel keeps using the address it has.")
		}
		s.roamRefused++
		return
	}
	s.remote = to
	s.repinExit()
}

// repinExit keeps the tunnel's own packets out of the tunnel when the peer
// roams to a new address.
func (s *Session) repinExit() {
	if s.allRoutes == nil {
		return
	}
	if err := s.allRoutes.Repin(s.remote.Addr()); err != nil {
		s.out.Warn("The other device's address changed and the route to it could not follow (%v); if the tunnel stops, connect again.", err)
	}
}

func addrList(as []netip.Addr) string {
	s := make([]string, len(as))
	for i, a := range as {
		s[i] = a.String()
	}
	return strings.Join(s, " and ")
}

// startExit turns this device into the peer's exit, once the tunnel is up.
func (s *Session) startExit(p netip.Prefix) error {
	if s.exitRole != overlay.ExitServer || s.cfg.Tunnel.StartExit == nil {
		return nil
	}
	stop, err := s.cfg.Tunnel.StartExit(p, s.cfg.Tunnel.Name)
	if err != nil {
		return err
	}
	s.exitStop = stop
	return nil
}
