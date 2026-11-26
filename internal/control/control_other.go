// SPDX-License-Identifier: MIT

//go:build !linux && !darwin && !windows

package control

import (
	"errors"
	"net"
)

// DefaultGroup has no meaning here.
const DefaultGroup = ""

var errUnsupported = errors.New("control: the daemon is not supported on this OS")

// IsAdmin is false: the daemon is not supported here.
func IsAdmin() bool { return false }

// DefaultPath has no meaning here.
func DefaultPath() string { return "" }

// Listen is not supported on this OS.
func Listen(ListenConfig) (net.Listener, error) { return nil, errUnsupported }

// Dial is not supported on this OS.
func Dial(string) (net.Conn, error) { return nil, ErrNotRunning }
