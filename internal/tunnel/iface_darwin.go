// SPDX-License-Identifier: AGPL-3.0-only

//go:build darwin

package tunnel

import (
	"errors"
	"net/netip"
	"os"
	"syscall"

	"golang.zx2c4.com/wireguard/tun"
)

func createTUN() (tun.Device, error) {
	dev, err := tun.CreateTUN("utun", MTU)
	if err != nil {
		if errors.Is(err, os.ErrPermission) || errors.Is(err, syscall.EPERM) || errors.Is(err, syscall.EACCES) {
			return nil, ErrPrivileges
		}
		return nil, err
	}
	return dev, nil
}

// configure uses a point-to-point address (utun interfaces need a
// destination) plus a route for the rest of the overlay /24.
func configure(name string, own netip.Prefix, peer netip.Addr) error {
	if err := run("ifconfig", name, "inet", own.Addr().String(), peer.String(), "netmask", "255.255.255.255", "mtu", "1420", "up"); err != nil {
		return err
	}
	return run("route", "-q", "-n", "add", "-inet", own.Masked().String(), "-interface", name)
}
