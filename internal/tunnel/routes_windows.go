// SPDX-License-Identifier: AGPL-3.0-only

//go:build windows

package tunnel

import (
	"net/netip"
	"os/exec"
)

// LocalRoutes reads the IPv4 routing table from `route print -4`. Only rows
// that start with two dotted-quad fields (destination, netmask) are used, so
// the localized headers do not matter.
func LocalRoutes() ([]netip.Prefix, error) {
	out, err := exec.Command("route", "print", "-4").Output()
	if err != nil {
		return nil, err
	}
	return parseRoutePrint(string(out)), nil
}
