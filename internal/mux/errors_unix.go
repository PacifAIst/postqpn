// SPDX-License-Identifier: MIT

//go:build !windows

package mux

import "syscall"

var errAddrInUse error = syscall.EADDRINUSE
