// SPDX-License-Identifier: MIT

//go:build !linux

package tunnel

import "net/netip"

// StartExit: an exit node needs Linux in this version (docs/PHASE4.md P4,
// owner decision D4); Windows and macOS exits come later.
func StartExit(netip.Prefix, string) (func(), error) { return nil, ErrUnsupported }
