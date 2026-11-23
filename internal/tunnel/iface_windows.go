// SPDX-License-Identifier: AGPL-3.0-only

//go:build windows

package tunnel

import (
	"net"
	"net/netip"
	"strings"

	"golang.zx2c4.com/wireguard/tun"
)

func createTUN() (tun.Device, error) {
	dev, err := tun.CreateTUN("PostQPN", MTU)
	if err != nil {
		msg := strings.ToLower(err.Error())
		switch {
		case strings.Contains(msg, "access is denied") || strings.Contains(msg, "elevation"):
			return nil, ErrPrivileges
		case strings.Contains(msg, "wintun") && (strings.Contains(msg, "not found") || strings.Contains(msg, "load")):
			return nil, ErrDriver // wintun.dll is not next to postqpn.exe
		}
		return nil, err
	}
	return dev, nil
}

func configure(name string, own netip.Prefix, _ netip.Addr) error {
	// Without this, Windows runs duplicate-address detection on the new
	// address and does not route traffic into the adapter for several
	// seconds (CI showed the first ping lost). There is no other host on a
	// point-to-point tunnel, so detection has nothing to find; the official
	// WireGuard client for Windows turns it off for the same reason.
	if err := run("netsh", "interface", "ipv4", "set", "interface",
		"interface="+name, "dadtransmits=0", "routerdiscovery=disabled"); err != nil {
		return err
	}
	mask := net.IP(net.CIDRMask(own.Bits(), 32)).String()
	return run("netsh", "interface", "ipv4", "set", "address",
		"name="+name, "source=static", "address="+own.Addr().String(), "mask="+mask)
}
