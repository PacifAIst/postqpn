// SPDX-License-Identifier: MIT

package tunnel

import (
	"errors"
	"net/netip"

	"github.com/PacifAIst/postqpn/internal/netroute"
)

// LocalRoutes reads the IPv4 routing table (internal/netroute) for the
// overlay collision check (docs/PROTOCOL.md section 9.8).
func LocalRoutes() ([]netip.Prefix, error) {
	rs, err := netroute.Table()
	if errors.Is(err, netroute.ErrUnsupported) {
		return nil, ErrUnsupported
	}
	if err != nil {
		return nil, err
	}
	return netroute.Prefixes(rs), nil
}
