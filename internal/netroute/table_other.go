// SPDX-License-Identifier: MIT

//go:build !linux && !windows && !darwin

package netroute

// Table is not available on this OS.
func Table() ([]Route, error) { return nil, ErrUnsupported }
