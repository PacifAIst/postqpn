// SPDX-License-Identifier: MIT

//go:build windows

package main

import (
	"errors"
	"os"
	"os/exec"
	"os/user"
	"strings"
	"syscall"

	"golang.org/x/sys/windows"
)

// "Start with Windows and connect": a scheduled task that starts the tray
// app at sign-in with administrator rights (a task may elevate without the
// UAC prompt each time; a Run key could not) and the --autostart flag,
// which connects to the remembered server without showing the panel.

const taskName = "PostQPN"

func schtasks(args ...string) (string, error) {
	cmd := exec.Command("schtasks.exe", args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

// autostartEnabled reports whether the task exists.
func autostartEnabled() bool {
	_, err := schtasks("/Query", "/TN", taskName)
	return err == nil
}

// setAutostart creates or deletes the task.
func setAutostart(on bool) error {
	if !on {
		if !autostartEnabled() {
			return nil
		}
		out, err := schtasks("/Delete", "/TN", taskName, "/F")
		if err != nil {
			return errors.New(out)
		}
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	u, err := user.Current()
	if err != nil {
		return err
	}
	out, err := schtasks("/Create", "/TN", taskName, "/SC", "ONLOGON", "/RU", u.Username, "/IT", "/RL", "HIGHEST", "/F",
		"/TR", `"`+exe+`" --autostart`)
	if err != nil {
		return errors.New(out)
	}
	return nil
}
