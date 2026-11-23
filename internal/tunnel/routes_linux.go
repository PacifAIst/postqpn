// SPDX-License-Identifier: AGPL-3.0-only

//go:build linux

package tunnel

import (
	"bufio"
	"net/netip"
	"os"
)

// LocalRoutes reads the IPv4 routing table (/proc/net/route). Destination
// and mask are little-endian hex.
func LocalRoutes() ([]netip.Prefix, error) {
	f, err := os.Open("/proc/net/route")
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return parseProcRoute(bufio.NewScanner(f)), nil
}
