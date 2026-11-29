// SPDX-License-Identifier: MIT

//go:build !windows

package main

import (
	"os"
	"syscall"
	"testing"
	"time"
)

// TestHangupEndsSessionCleanly: closing the SSH terminal (PuTTY) sends
// SIGHUP. It must cancel the session's context like Ctrl+C, so the session
// sends CLOSE and the peer (a phone) stops at once instead of keeping a
// dead session. Before the fix SIGHUP was not handled: its default action
// killed the process (and here, the test binary).
func TestHangupEndsSessionCleanly(t *testing.T) {
	ctx, stop := stopContext()
	defer stop()
	if err := syscall.Kill(os.Getpid(), syscall.SIGHUP); err != nil {
		t.Fatal(err)
	}
	select {
	case <-ctx.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("SIGHUP did not end the session")
	}
}
