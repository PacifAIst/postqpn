// SPDX-License-Identifier: MIT

//go:build windows

package tunnel

import (
	"os/exec"
	"strconv"
	"strings"
	"testing"
)

// exitDNSRules counts Windows's NRPT rules marked as PostQPN's
// (allroutes_windows.go), for TestRealExitClient.
func exitDNSRules(t *testing.T) (int, bool) {
	t.Helper()
	out, err := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command",
		"(Get-DnsClientNrptRule | Where-Object Comment -eq '"+nrptMark+"' | Measure-Object).Count").Output()
	if err != nil {
		t.Errorf("reading the NRPT rules: %v", err)
		return 0, false
	}
	n, err := strconv.Atoi(strings.TrimSpace(string(out)))
	if err != nil {
		t.Errorf("reading the NRPT rules: %q", out)
		return 0, false
	}
	return n, true
}

// TestNRPTCommand: one rule for ".", with both servers, after removing old ones.
func TestNRPTCommand(t *testing.T) {
	c := nrptAdd(ExitDNS)
	for _, want := range []string{nrptRemove, "Add-DnsClientNrptRule -Namespace '.' -NameServers '1.1.1.1','9.9.9.9' -Comment 'PostQPN'", "Clear-DnsClientCache"} {
		if !strings.Contains(c, want) {
			t.Errorf("%q lacks %q", c, want)
		}
	}
	if !strings.HasPrefix(c, "$ErrorActionPreference = 'Stop'; ") || strings.Index(c, nrptRemove) > strings.Index(c, "Add-DnsClientNrptRule") {
		t.Errorf("errors must stop the command, and old rules go first: %q", c)
	}
}

// TestNRPTFailureIsReported: without administrator rights the rule cannot
// be added, and the command must then fail (exit code 1), not hide it.
func TestNRPTFailureIsReported(t *testing.T) {
	if exec.Command("net", "session").Run() == nil {
		t.Skip("running as administrator: the rule would really be added")
	}
	err := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command", nrptAdd(ExitDNS)).Run()
	if err == nil {
		t.Fatal("adding the rule without administrator rights reported success")
	}
}
