// SPDX-License-Identifier: AGPL-3.0-only

//go:build windows

package mux

import "syscall"

// WSAEADDRINUSE: the address is already in use.
var errAddrInUse error = syscall.Errno(10048)
