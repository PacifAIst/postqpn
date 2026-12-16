// SPDX-License-Identifier: MIT

//go:build windows

package main

import (
	"encoding/xml"
	"fmt"
	"os"
	"os/user"
	"strings"
	"testing"
	"unicode/utf16"

	"golang.org/x/sys/windows"
)

// TestTaskXML: the definition is UTF-16 with a byte-order mark, well
// formed, with the path escaped, elevated, with the user's own token, and
// without the battery and three-day limits of schtasks' defaults.
func TestTaskXML(t *testing.T) {
	exe := `C:\Users\A & B\PostQPN <test>\postqpn-tray.exe`
	b, err := taskXML(exe, "--autostart", `PC\a&b`)
	if err != nil {
		t.Fatal(err)
	}
	if len(b) < 2 || b[0] != 0xFF || b[1] != 0xFE || len(b)%2 != 0 {
		t.Fatalf("not UTF-16LE with a byte-order mark")
	}
	u := make([]uint16, 0, len(b)/2-1)
	for i := 2; i < len(b); i += 2 {
		u = append(u, uint16(b[i])|uint16(b[i+1])<<8)
	}
	text := string(utf16.Decode(u))
	var task struct {
		Command  string `xml:"Actions>Exec>Command"`
		Dir      string `xml:"Actions>Exec>WorkingDirectory"`
		User     string `xml:"Principals>Principal>UserId"`
		Logon    string `xml:"Principals>Principal>LogonType"`
		Level    string `xml:"Principals>Principal>RunLevel"`
		Battery  string `xml:"Settings>DisallowStartIfOnBatteries"`
		Stop     string `xml:"Settings>StopIfGoingOnBatteries"`
		Limit    string `xml:"Settings>ExecutionTimeLimit"`
		Triggers string `xml:"Triggers>LogonTrigger>UserId"`
	}
	// encoding/xml reads UTF-8: the declaration says UTF-16 for schtasks.
	dec := xml.NewDecoder(strings.NewReader(strings.Replace(text, `encoding="UTF-16"`, `encoding="UTF-8"`, 1)))
	if err := dec.Decode(&task); err != nil {
		t.Fatalf("not well formed: %v\n%s", err, text)
	}
	want := map[string][2]string{
		"Command": {task.Command, exe}, "WorkingDirectory": {task.Dir, `C:\Users\A & B\PostQPN <test>`},
		"UserId": {task.User, `PC\a&b`}, "LogonTrigger UserId": {task.Triggers, `PC\a&b`},
		"LogonType": {task.Logon, "InteractiveToken"}, "RunLevel": {task.Level, "HighestAvailable"},
		"DisallowStartIfOnBatteries": {task.Battery, "false"}, "StopIfGoingOnBatteries": {task.Stop, "false"},
		"ExecutionTimeLimit": {task.Limit, "PT0S"},
	}
	for name, v := range want {
		if v[0] != v[1] {
			t.Errorf("%s = %q, want %q", name, v[0], v[1])
		}
	}
}

// TestAutostartTask: Task Scheduler accepts the definition: the task is
// made, reads back with the settings that matter, and is deleted. Needs
// administrator rights and a running Task Scheduler (the CI runners).
func TestAutostartTask(t *testing.T) {
	if !windows.GetCurrentProcessToken().IsElevated() {
		t.Skip("needs administrator rights")
	}
	if !schedulerRunning() {
		t.Skip("the Task Scheduler service is not running")
	}
	u, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	name := fmt.Sprintf("PostQPN-test-%d", os.Getpid())
	exe := `C:\Windows\System32\notepad.exe`
	if err := createTask(name, exe, "--autostart", u.Username); err != nil {
		t.Fatalf("create: %v", err)
	}
	t.Cleanup(func() { _ = deleteTask(name) })
	if !taskExists(name) {
		t.Fatal("the task does not exist after creating it")
	}
	out, err := schtasks("/Query", "/TN", name, "/XML")
	if err != nil {
		t.Fatalf("query: %v: %s", err, out)
	}
	for _, s := range []string{"<RunLevel>HighestAvailable</RunLevel>", "<LogonType>InteractiveToken</LogonType>",
		"<DisallowStartIfOnBatteries>false</DisallowStartIfOnBatteries>", "<ExecutionTimeLimit>PT0S</ExecutionTimeLimit>",
		"--autostart", "notepad.exe"} {
		if !strings.Contains(out, s) {
			t.Errorf("the registered task lacks %s:\n%s", s, out)
		}
	}
	if err := deleteTask(name); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if taskExists(name) {
		t.Fatal("the task still exists after deleting it")
	}
}

func TestFromOEM(t *testing.T) {
	if got := fromOEM([]byte("ERROR: plain ASCII")); got != "ERROR: plain ASCII" {
		t.Fatalf("got %q", got)
	}
	if got := fromOEM(nil); got != "" {
		t.Fatalf("got %q", got)
	}
}
