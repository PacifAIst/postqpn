// SPDX-License-Identifier: MIT

//go:build android

package mobile

import (
	"errors"
	"net/netip"

	"github.com/PacifAIst/postqpn/internal/session"
	"golang.zx2c4.com/wireguard/tun"
)

// androidTunnel is the session's tunnel on Android: a deferred device that
// becomes the VpnService interface once the address range is agreed.
func androidTunnel(vpn VPN) (*session.TunnelOptions, error) {
	d := newDeferredTUN()
	opts := &session.TunnelOptions{Dev: d, Name: "PostQPN"}
	opts.Configure = func(p netip.Prefix, own, peer netip.Addr) error {
		// AllTraffic is set by the session when the exit node is on (row P4).
		fd := vpn.Establish(p.String(), own.String(), peer.String(), opts.AllTraffic)
		if fd < 0 {
			return errors.New("mobile: the VPN interface could not be created")
		}
		dev, _, err := tun.CreateUnmonitoredTUNFromFD(fd)
		if err != nil {
			return err
		}
		d.set(dev)
		return nil
	}
	return opts, nil
}
