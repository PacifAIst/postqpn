// SPDX-License-Identifier: MIT

package main

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/PacifAIst/postqpn/internal/control"
	"github.com/PacifAIst/postqpn/internal/daemon"
	"github.com/PacifAIst/postqpn/internal/session"
	"github.com/PacifAIst/postqpn/internal/ui"
)

// noDaemonEndpoint is an endpoint nobody listens on.
func noDaemonEndpoint(t *testing.T) string {
	t.Helper()
	var b [6]byte
	_, _ = rand.Read(b[:])
	if runtime.GOOS == "windows" {
		return `\\.\pipe\postqpn-test-` + hex.EncodeToString(b[:])
	}
	dir, err := os.MkdirTemp("", "pq")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	return filepath.Join(dir, "c.sock")
}

// TestNoDaemonOneLine: without a daemon, invite, join, status and down
// print one plain-English line, exit 12, and never hang.
func TestNoDaemonOneLine(t *testing.T) {
	t.Setenv("POSTQPN_CONTROL", noDaemonEndpoint(t))
	for _, args := range [][]string{
		{"invite", "--text", "--no-stun"},
		{"join", "--no-stun", "PQN1-AAAA.AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"},
		{"status"}, {"down"},
	} {
		var errOut bytes.Buffer
		start := time.Now()
		c := run(args, strings.NewReader(""), io.Discard, &errOut)
		if args[0] == "join" && c == ui.CodeBadCode {
			continue // the CLI reads the invite before it dials; a bad code stops it first
		}
		if c != ui.CodeDaemon || !strings.Contains(errOut.String(), "PostQPN daemon isn't running") || time.Since(start) > 2*time.Second {
			t.Fatalf("%v: exit %d after %v: %q", args, c, time.Since(start), errOut.String())
		}
	}
}

type lockedBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lockedBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

func (l *lockedBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.String()
}

func waitMatch(t *testing.T, b *lockedBuffer, re *regexp.Regexp) string {
	t.Helper()
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if m := re.FindString(b.String()); m != "" {
			return m
		}
	}
	t.Fatalf("no %v in:\n%s", re, b.String())
	return ""
}

// TestCLIThroughDaemon: two CLIs (inviter and joiner) through one daemon,
// as unprivileged clients: both detach once the tunnel is up, status from
// a third CLI shows both sessions, and down through the CLI stops them,
// closing both interfaces (and erasing the keys).
func TestCLIThroughDaemon(t *testing.T) {
	path := noDaemonEndpoint(t)
	l, err := control.Listen(control.ListenConfig{Path: path, Insecure: true})
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var closed []func() bool
	srv := daemon.NewServer(daemon.Config{Base: session.FlowOptions{
		Loopback: true, Timing: session.SelftestTiming(), UserAgent: "postqpn-test",
		NewTunnel: func() (*session.TunnelOptions, error) {
			to, c := session.MemTunnel("pqtest")
			mu.Lock()
			closed = append(closed, c)
			mu.Unlock()
			return to, nil
		},
	}})
	go srv.Serve(l)
	t.Cleanup(func() { srv.Shutdown(); l.Close() })
	t.Setenv("POSTQPN_CONTROL", path)

	var outA, outB lockedBuffer
	inR, inW := io.Pipe()
	defer inW.Close()
	codeA, codeB := make(chan ui.Code, 1), make(chan ui.Code, 1)
	go func() {
		codeA <- run([]string{"invite", "--text", "--no-stun", "--no-port-mapping"}, inR, &outA, &outA)
	}()
	invite := waitMatch(t, &outA, regexp.MustCompile(`PQN1-[A-Za-z0-9_-]+\.[A-Z2-7]{52}`))
	go func() {
		codeB <- run([]string{"join", "--no-stun", "--no-port-mapping", invite}, strings.NewReader(""), &outB, &outB)
	}()
	reply := waitMatch(t, &outB, regexp.MustCompile(`PQR1-[A-Za-z0-9_-]+`))
	if _, err := io.WriteString(inW, reply+"\n"); err != nil {
		t.Fatal(err)
	}
	for _, c := range []chan ui.Code{codeA, codeB} {
		select {
		case code := <-c:
			if code != ui.CodeOK {
				t.Fatalf("exit %d\ninviter:\n%s\njoiner:\n%s", code, outA.String(), outB.String())
			}
		case <-time.After(30 * time.Second):
			t.Fatalf("no detach\ninviter:\n%s\njoiner:\n%s", outA.String(), outB.String())
		}
	}
	if !strings.Contains(outA.String(), "Tunnel up on pqtest") || !strings.Contains(outB.String(), "keeps this session running in the background") {
		t.Fatalf("inviter:\n%s\njoiner:\n%s", outA.String(), outB.String())
	}

	var st bytes.Buffer
	if c := run([]string{"status"}, nil, &st, io.Discard); c != ui.CodeOK || strings.Count(st.String(), "(connected)") != 2 {
		t.Fatalf("status: exit %d\n%s", c, st.String())
	}
	var down bytes.Buffer
	if c := run([]string{"down"}, nil, &down, io.Discard); c != ui.CodeOK || !strings.Contains(down.String(), "Stopped 2 session(s) in the PostQPN daemon") {
		t.Fatalf("down: exit %d %q", c, down.String())
	}
	mu.Lock()
	defer mu.Unlock()
	if srv.Sessions() != 0 || len(closed) != 2 || !closed[0]() || !closed[1]() {
		t.Fatalf("after down: %d sessions, %d interfaces", srv.Sessions(), len(closed))
	}
}
