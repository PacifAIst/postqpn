// SPDX-License-Identifier: MIT

//go:build !linux && !windows && !darwin

package tunnel

import "net/netip"

// LocalRoutes is not implemented on this system; interface addresses are
// still checked.
func LocalRoutes() ([]netip.Prefix, error) { return nil, ErrUnsupported }
