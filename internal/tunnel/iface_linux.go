// SPDX-License-Identifier: MIT

//go:build linux

package tunnel

import (
	"errors"
	"net/netip"
	"os"
	"syscall"

	"golang.zx2c4.com/wireguard/tun"
)

func createTUN() (tun.Device, error) {
	dev, err := tun.CreateTUN("pqn%d", MTU) // the kernel picks pqn0, pqn1, …: several sessions (several devices on one server)
	if err != nil {
		if errors.Is(err, os.ErrPermission) || errors.Is(err, syscall.EPERM) || errors.Is(err, syscall.EACCES) {
			return nil, ErrPrivileges
		}
		if errors.Is(err, os.ErrNotExist) {
			return nil, ErrDriver // no /dev/net/tun
		}
		return nil, err
	}
	return dev, nil
}

func configure(name string, own netip.Prefix, _ netip.Addr) error {
	if err := run("ip", "address", "add", own.String(), "dev", name); err != nil {
		return err
	}
	return run("ip", "link", "set", "dev", name, "mtu", "1420", "up")
}
