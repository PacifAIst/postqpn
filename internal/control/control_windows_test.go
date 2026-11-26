// SPDX-License-Identifier: MIT

//go:build windows

package control

import (
	"testing"

	"golang.org/x/sys/windows"
)

// TestPipeSDDL: the DACL written once for decision D1. SYSTEM and
// Administrators full control, the group read and write without the right
// to create pipe instances, nothing inherited, and it parses.
func TestPipeSDDL(t *testing.T) {
	const users = "S-1-5-21-1-2-3-1001"
	got := pipeSDDL(users)
	want := "D:P(A;;GA;;;SY)(A;;GA;;;BA)(A;;0x12019b;;;S-1-5-21-1-2-3-1001)"
	if got != want {
		t.Fatalf("got %s", got)
	}
	if _, err := windows.SecurityDescriptorFromString(got); err != nil {
		t.Fatal(err)
	}
	const appendData = 0x4 // FILE_APPEND_DATA = FILE_CREATE_PIPE_INSTANCE on pipes
	if 0x12019b&appendData != 0 {
		t.Fatal("the group could create pipe instances")
	}
}

// TestMissingGroupRefused: without the group, the daemon does not start.
func TestMissingGroupRefused(t *testing.T) {
	_, err := Listen(ListenConfig{Path: `\\.\pipe\postqpn-test-nogroup`, Group: "PostQPN Group That Does Not Exist"})
	if _, ok := err.(*GroupMissingError); !ok {
		t.Fatalf("got %v", err)
	}
}
