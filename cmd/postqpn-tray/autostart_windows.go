// SPDX-License-Identifier: MIT

//go:build windows

package main

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strings"
	"syscall"
	"unicode/utf16"

	"golang.org/x/sys/windows"
)

// "Start with Windows and connect": a scheduled task that starts the tray
// app at sign-in with administrator rights (a task may elevate without the
// UAC prompt each time; a Run key could not) and the --autostart flag,
// which connects to the remembered server without showing the panel.
//
// The task is registered from an XML definition, not from schtasks'
// short options: those leave Task Scheduler's defaults, under which a
// laptop on battery never starts the task and a running one is stopped
// after three days. The definition also needs no stored password (it runs
// with the signed-in user's own token).

const taskName = "PostQPN"

// errScheduler: Windows' Task Scheduler service does not run, so no task
// can be made or read (schtasks then says "the network address is
// invalid"). It normally always runs; a restart brings it back.
var errScheduler = errors.New(`the Windows "Task Scheduler" service is not running, so PostQPN cannot start with Windows. Restart the PC (or start that service), then try again`)

// schedulerRunning reports whether the Task Scheduler service runs.
func schedulerRunning() bool {
	scm, err := windows.OpenSCManager(nil, nil, windows.SC_MANAGER_CONNECT)
	if err != nil {
		return true // cannot tell: let schtasks report what is wrong
	}
	defer windows.CloseServiceHandle(scm)
	name, _ := windows.UTF16PtrFromString("Schedule")
	svc, err := windows.OpenService(scm, name, windows.SERVICE_QUERY_STATUS)
	if err != nil {
		return true
	}
	defer windows.CloseServiceHandle(svc)
	var st windows.SERVICE_STATUS
	if windows.QueryServiceStatus(svc, &st) != nil {
		return true
	}
	return st.CurrentState == windows.SERVICE_RUNNING
}

// schtasks runs schtasks.exe without a console window and returns its
// output as text (it writes in the OEM code page, as consoles do).
func schtasks(args ...string) (string, error) {
	cmd := exec.Command("schtasks.exe", args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(fromOEM(out)), err
}

// fromOEM decodes text in the OEM code page (accents in a Spanish
// Windows's messages, for example); unchanged if it cannot.
func fromOEM(b []byte) string {
	if len(b) == 0 {
		return ""
	}
	const cpOEM = 1 // CP_OEMCP
	n, err := windows.MultiByteToWideChar(cpOEM, 0, &b[0], int32(len(b)), nil, 0)
	if err != nil || n <= 0 {
		return string(b)
	}
	w := make([]uint16, n)
	if _, err := windows.MultiByteToWideChar(cpOEM, 0, &b[0], int32(len(b)), &w[0], n); err != nil {
		return string(b)
	}
	return string(utf16.Decode(w))
}

// autostartEnabled reports whether the task exists.
func autostartEnabled() bool { return taskExists(taskName) }

func taskExists(name string) bool {
	_, err := schtasks("/Query", "/TN", name)
	return err == nil
}

// setAutostart creates or deletes the task.
func setAutostart(on bool) error {
	if !schedulerRunning() {
		return errScheduler
	}
	if !on {
		return deleteTask(taskName)
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	u, err := user.Current()
	if err != nil {
		return err
	}
	return createTask(taskName, exe, "--autostart", u.Username)
}

func deleteTask(name string) error {
	if !taskExists(name) {
		return nil
	}
	if out, err := schtasks("/Delete", "/TN", name, "/F"); err != nil {
		return taskError(out, err)
	}
	return nil
}

// createTask registers (or replaces) a task that runs exe with args at
// the sign-in of userName (DOMAIN\name), elevated, from an XML definition.
func createTask(name, exe, args, userName string) error {
	def, err := taskXML(exe, args, userName)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp("", "postqpn-task-*.xml")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(def)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	if out, err := schtasks("/Create", "/TN", name, "/XML", f.Name(), "/F"); err != nil {
		return taskError(out, err)
	}
	return nil
}

func taskError(out string, err error) error {
	if out == "" {
		return err
	}
	return errors.New(strings.TrimPrefix(out, "ERROR: "))
}

// taskXML is the task definition, in UTF-16 with a byte-order mark as
// schtasks /XML expects.
func taskXML(exe, args, userName string) ([]byte, error) {
	esc := func(s string) string {
		var b bytes.Buffer
		_ = xml.EscapeText(&b, []byte(s))
		return b.String()
	}
	if exe == "" || userName == "" {
		return nil, errors.New("task definition: no program or user")
	}
	text := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-16"?>
<Task version="1.2" xmlns="http://schemas.microsoft.com/windows/2004/02/mit/task">
  <RegistrationInfo>
    <Description>PostQPN: start at sign-in and connect to the remembered server.</Description>
  </RegistrationInfo>
  <Triggers>
    <LogonTrigger>
      <Enabled>true</Enabled>
      <UserId>%[3]s</UserId>
    </LogonTrigger>
  </Triggers>
  <Principals>
    <Principal id="Author">
      <UserId>%[3]s</UserId>
      <LogonType>InteractiveToken</LogonType>
      <RunLevel>HighestAvailable</RunLevel>
    </Principal>
  </Principals>
  <Settings>
    <MultipleInstancesPolicy>IgnoreNew</MultipleInstancesPolicy>
    <DisallowStartIfOnBatteries>false</DisallowStartIfOnBatteries>
    <StopIfGoingOnBatteries>false</StopIfGoingOnBatteries>
    <AllowHardTerminate>true</AllowHardTerminate>
    <StartWhenAvailable>true</StartWhenAvailable>
    <AllowStartOnDemand>true</AllowStartOnDemand>
    <Enabled>true</Enabled>
    <Hidden>false</Hidden>
    <ExecutionTimeLimit>PT0S</ExecutionTimeLimit>
    <Priority>7</Priority>
  </Settings>
  <Actions Context="Author">
    <Exec>
      <Command>%[1]s</Command>
      <Arguments>%[2]s</Arguments>
      <WorkingDirectory>%[4]s</WorkingDirectory>
    </Exec>
  </Actions>
</Task>
`, esc(exe), esc(args), esc(userName), esc(filepath.Dir(exe)))
	u := utf16.Encode([]rune(text))
	out := make([]byte, 2, 2+2*len(u))
	out[0], out[1] = 0xFF, 0xFE // UTF-16 little-endian byte-order mark
	for _, c := range u {
		out = append(out, byte(c), byte(c>>8))
	}
	return out, nil
}
