// SPDX-License-Identifier: MIT

//go:build windows

package main

import (
	"errors"
	"net"
	"net/http"
	"os/exec"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// TestKillSwitch: with the filters on, another program (curl) still reaches
// loopback, and its connection anywhere else is refused at once by the
// filter instead of timing out; this process (the app) is not blocked.
// Needs administrator rights, as the app has (the Windows CI runners do).
func TestKillSwitch(t *testing.T) {
	if !windows.GetCurrentProcessToken().IsElevated() {
		t.Skip("needs administrator rights")
	}
	curl, err := exec.LookPath("curl.exe")
	if err != nil {
		t.Skip("no curl.exe")
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		_ = http.Serve(ln, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok")) }))
	}()

	var k killSwitch
	if err := k.engage(); err != nil {
		t.Fatal(err)
	}
	defer k.release()
	if !k.engaged() {
		t.Fatal("not engaged")
	}

	out, err := exec.Command(curl, "-s", "-m", "5", "http://"+ln.Addr().String()+"/").CombinedOutput()
	if err != nil || string(out) != "ok" {
		t.Fatalf("loopback blocked for other programs: %v %q", err, out)
	}

	start := time.Now()
	err = exec.Command(curl, "-s", "-m", "8", "http://192.0.2.1/").Run() // TEST-NET-1
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 7 || time.Since(start) > 4*time.Second {
		t.Fatalf("another program's connection was not refused by the filter: %v after %s", err, time.Since(start).Round(time.Millisecond))
	}

	// This process is the app: its own traffic (to the server) passes.
	c, err := net.DialTimeout("udp", "192.0.2.1:9", time.Second)
	if err != nil {
		t.Fatalf("the app itself is blocked: %v", err)
	}
	if _, err := c.Write([]byte("x")); err != nil {
		t.Fatalf("the app itself is blocked: %v", err)
	}
	c.Close()

	k.release()
	if k.engaged() {
		t.Fatal("still engaged after release")
	}
}
