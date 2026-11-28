// SPDX-License-Identifier: MIT

//go:build !windows

package tunnel

import "testing"

// exitDNSRules: only Windows has a DNS rule that outlives the interface.
func exitDNSRules(*testing.T) (int, bool) { return 0, false }
