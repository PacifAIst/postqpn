// SPDX-License-Identifier: AGPL-3.0-only

package tunnel

import (
	"os"
	"testing"

	"golang.zx2c4.com/wireguard/device"
)

// TestDebugFlapVerbose is a debugging aid: POSTQPN_WG_DEBUG=1 runs the flap
// scenario with wireguard-go's verbose log.
func TestDebugFlapVerbose(t *testing.T) {
	if os.Getenv("POSTQPN_WG_DEBUG") != "1" {
		t.Skip("debugging aid")
	}
	logLevel = device.LogLevelVerbose
	defer func() { logLevel = device.LogLevelSilent }()
	TestStartupInterfaceFlap(t)
}

func TestDebugGapVerbose(t *testing.T) {
	if os.Getenv("POSTQPN_WG_DEBUG") != "1" {
		t.Skip("debugging aid")
	}
	logLevel = device.LogLevelVerbose
	defer func() { logLevel = device.LogLevelSilent }()
	TestStartupGap(t)
}
