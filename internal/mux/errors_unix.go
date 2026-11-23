// SPDX-License-Identifier: AGPL-3.0-only

//go:build !windows

package mux

import "syscall"

var errAddrInUse error = syscall.EADDRINUSE
