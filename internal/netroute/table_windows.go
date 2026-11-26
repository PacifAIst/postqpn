// SPDX-License-Identifier: MIT

//go:build windows

package netroute

import "os/exec"

// Table reads the IPv4 routing table from `route print -4`.
func Table() ([]Route, error) {
	out, err := exec.Command("route", "print", "-4").Output()
	if err != nil {
		return nil, err
	}
	return parseRoutePrint(string(out)), nil
}
