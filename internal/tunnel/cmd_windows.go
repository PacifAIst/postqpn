// SPDX-License-Identifier: MIT

//go:build windows

package tunnel

import (
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

// noConsole starts a networking command (netsh, route, powershell) without a
// console window. In a console program the command shares the console; a
// windowed program (postqpn-tray) would otherwise flash one window per
// command. Output still comes back through the pipes.
func noConsole(cmd *exec.Cmd) *exec.Cmd {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	return cmd
}
