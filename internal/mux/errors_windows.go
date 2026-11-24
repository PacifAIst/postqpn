// SPDX-License-Identifier: MIT

//go:build windows

package mux

import "syscall"

// WSAEADDRINUSE: the address is already in use.
var errAddrInUse error = syscall.Errno(10048)
