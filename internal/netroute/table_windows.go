// SPDX-License-Identifier: MIT

//go:build windows

package netroute

import (
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

// Table reads the IPv4 routing table from `route print -4`, without a
// console window (the tray app is a windowed program).
func Table() ([]Route, error) {
	cmd := exec.Command("route", "print", "-4")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	return parseRoutePrint(string(out)), nil
}
