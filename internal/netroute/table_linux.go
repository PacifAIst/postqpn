// SPDX-License-Identifier: MIT

//go:build linux

package netroute

import (
	"bufio"
	"os"
)

// Table reads the IPv4 routing table (/proc/net/route).
func Table() ([]Route, error) {
	f, err := os.Open("/proc/net/route")
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return parseProcRoute(bufio.NewScanner(f)), nil
}
