// SPDX-License-Identifier: MIT

//go:build !windows

package tunnel

import "os/exec"

// noConsole is a no-op outside Windows (see cmd_windows.go).
func noConsole(cmd *exec.Cmd) *exec.Cmd { return cmd }
