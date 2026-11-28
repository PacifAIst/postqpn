// SPDX-License-Identifier: MIT

//go:build !android

package mobile

import (
	"errors"

	"github.com/PacifAIst/postqpn/internal/session"
)

// androidTunnel exists only in the Android build; elsewhere JoinTunnel fails
// cleanly (the command line has its own tunnel code).
func androidTunnel(VPN) (*session.TunnelOptions, error) {
	return nil, errors.New("mobile: the tunnel needs Android's VpnService")
}
