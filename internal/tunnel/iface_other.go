// SPDX-License-Identifier: AGPL-3.0-only

//go:build !linux && !windows && !darwin

package tunnel

import (
	"net/netip"

	"golang.zx2c4.com/wireguard/tun"
)

func createTUN() (tun.Device, error) { return nil, ErrUnsupported }

func configure(string, netip.Prefix, netip.Addr) error { return ErrUnsupported }
