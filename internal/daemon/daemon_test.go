// SPDX-License-Identifier: MIT

package daemon

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/PacifAIst/postqpn/internal/bundle"
	"github.com/PacifAIst/postqpn/internal/control"
	"github.com/PacifAIst/postqpn/internal/session"
	"github.com/PacifAIst/postqpn/internal/ui"
)

func testEndpoint(t *testing.T) string {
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

// testDaemon is a daemon on a test endpoint whose flows run on loopback
// with in-memory tunnel interfaces.
type testDaemon struct {
	path   string
	srv    *Server
	mu     sync.Mutex
	closed []func() bool
}

func startDaemon(t *testing.T) *testDaemon {
	t.Helper()
	d := &testDaemon{path: testEndpoint(t)}
	l, err := control.Listen(control.ListenConfig{Path: d.path, Insecure: true})
	if err != nil {
		t.Fatal(err)
	}
	d.srv = NewServer(Config{Base: session.FlowOptions{
		Loopback: true, Timing: session.SelftestTiming(), UserAgent: "postqpn-test",
		NewTunnel: func() (*session.TunnelOptions, error) {
			to, closed := session.MemTunnel("pqtest")
			d.mu.Lock()
			d.closed = append(d.closed, closed)
			d.mu.Unlock()
			return to, nil
		},
	}})
	go d.srv.Serve(l)
	t.Cleanup(func() {
		d.srv.Shutdown()
		l.Close()
	})
	return d
}

// interfacesClosed reports whether every interface the daemon created has
// been closed.
func (d *testDaemon) interfacesClosed() bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, c := range d.closed {
		if !c() {
			return false
		}
	}
	return len(d.closed) > 0
}

type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

// waitFor polls until re matches the buffer (or fails the test).
func waitFor(t *testing.T, b *syncBuffer, re *regexp.Regexp) []string {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		if m := re.FindStringSubmatch(b.String()); m != nil {
			return m
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("no %v in:\n%s", re, b.String())
	return nil
}

func eventually(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal(what)
}

// TestDaemonEndToEnd drives two daemons through the client, as two CLIs
// would, and checks the properties of docs/PHASE4.md item B: the daemon
// never touches files, status works from a second client while the first
// holds a session, and down through the client stops the session (keys
// erased, interface gone).
func TestDaemonEndToEnd(t *testing.T) {
	cliDir := t.TempDir()
	daemonDir := t.TempDir()
	t.Chdir(daemonDir) // a file written by the daemon would land here
	inviter, joiner := startDaemon(t), startDaemon(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	// The inviter's CLI: file mode; the CLI writes the file.
	var outA syncBuffer
	stdinR, stdinW := io.Pipe()
	defer stdinW.Close()
	wrote := make(chan string, 1)
	invDone := make(chan error, 1)
	go func() {
		invDone <- Run(ctx, inviter.path, Request{Op: "invite", TTL: 600, Net: &NetOptions{NoPortMap: true}}, IO{
			Stdout: &outA, Stdin: stdinR, Out: ui.NewPrinter(&outA),
			WriteFile: func(name string, frame []byte) error {
				err := os.WriteFile(filepath.Join(cliDir, name), frame, 0o600)
				wrote <- name
				return err
			},
		})
	}()
	var name string
	select {
	case name = <-wrote:
	case <-time.After(20 * time.Second):
		t.Fatalf("no invite file event:\n%s", outA.String())
	}
	frame, err := os.ReadFile(filepath.Join(cliDir, name))
	if err != nil {
		t.Fatal(err)
	}
	secret, err := bundle.ParseSecret(waitFor(t, &outA, regexp.MustCompile(`#k=([A-Z2-7]{52})`))[1])
	if err != nil {
		t.Fatal(err)
	}

	// Two clients, one daemon: status while the first client holds the flow.
	texts, err := Status(inviter.path)
	if err != nil || len(texts) != 1 || !strings.Contains(texts[0], "State:") {
		t.Fatalf("status during pairing: %q, %v", texts, err)
	}

	// The joiner's CLI hands the daemon the bytes it loaded.
	var outB syncBuffer
	joinDone := make(chan error, 1)
	go func() {
		joinDone <- Run(ctx, joiner.path, Request{Op: "join", Frame: frame, Secret: secret[:], Net: &NetOptions{NoPortMap: true}},
			IO{Stdout: &outB, Out: ui.NewPrinter(&outB)})
	}()
	reply := waitFor(t, &outB, regexp.MustCompile(`PQR1-[A-Za-z0-9_-]+`))[0]
	if _, err := io.WriteString(stdinW, reply+"\n"); err != nil {
		t.Fatal(err)
	}
	for _, ch := range []chan error{invDone, joinDone} {
		select {
		case err := <-ch:
			if err != nil {
				t.Fatalf("detach: %v\ninviter:\n%s\njoiner:\n%s", err, outA.String(), outB.String())
			}
		case <-time.After(30 * time.Second):
			t.Fatalf("never detached\ninviter:\n%s\njoiner:\n%s", outA.String(), outB.String())
		}
	}
	for _, want := range []string{"Tunnel up on pqtest", "keeps this session running in the background"} {
		if !strings.Contains(outA.String(), want) {
			t.Fatalf("inviter output lacks %q:\n%s", want, outA.String())
		}
	}

	// The daemon never touched a file.
	if e, _ := os.ReadDir(daemonDir); len(e) != 0 {
		t.Fatalf("the daemon wrote into its working folder: %v", e)
	}
	if e, _ := os.ReadDir(cliDir); len(e) != 1 {
		t.Fatalf("the CLI's folder: %v", e)
	}

	// The session runs on in the daemon after the client detached.
	texts, err = Status(inviter.path)
	if err != nil || len(texts) != 1 || !strings.Contains(texts[0], "(connected)") {
		t.Fatalf("status after detach: %q, %v", texts, err)
	}

	// down through the client: the session stops (its shutdown erases the
	// keys, see session.TestDownErasesKeys), the interface is gone, and the
	// daemon holds nothing.
	n, err := Down(inviter.path)
	if err != nil || n != 1 {
		t.Fatalf("down: %d, %v", n, err)
	}
	if inviter.srv.Sessions() != 0 || !inviter.interfacesClosed() {
		t.Fatalf("after down: %d sessions, interfaces closed %v", inviter.srv.Sessions(), inviter.interfacesClosed())
	}
	eventually(t, "the joiner's session did not end after its peer's down", func() bool {
		return joiner.srv.Sessions() == 0 && joiner.interfacesClosed()
	})
}

// TestDaemonRefusesUnknownFields: nothing outside the API (a path, say)
// can be smuggled into a request.
func TestDaemonRefusesUnknownFields(t *testing.T) {
	d := startDaemon(t)
	c, err := control.Dial(d.path)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if _, err := io.WriteString(c, `{"op":"invite","ttl":600,"dir":"/etc"}`+"\n"); err != nil {
		t.Fatal(err)
	}
	_ = c.SetReadDeadline(time.Now().Add(10 * time.Second))
	line, err := bufio.NewReader(c).ReadBytes('\n')
	if err != nil {
		t.Fatal(err)
	}
	var e Event
	if err := json.Unmarshal(line, &e); err != nil || e.Ev != "problem" || !strings.Contains(e.What, "could not read the request") {
		t.Fatalf("got %s", line)
	}
	if d.srv.Sessions() != 0 {
		t.Fatal("a flow started anyway")
	}
}

// TestNoDaemon: one plain-English problem, at once, for every command.
func TestNoDaemon(t *testing.T) {
	path := testEndpoint(t)
	start := time.Now()
	err := Run(context.Background(), path, Request{Op: "invite", TTL: 600}, IO{Stdout: io.Discard})
	if !errors.Is(err, ui.DaemonNotRunning) {
		t.Fatalf("run: %v", err)
	}
	if _, err := Status(path); !errors.Is(err, ui.DaemonNotRunning) {
		t.Fatalf("status: %v", err)
	}
	if _, err := Down(path); !errors.Is(err, ui.DaemonNotRunning) {
		t.Fatalf("down: %v", err)
	}
	if time.Since(start) > 2*time.Second {
		t.Fatalf("took %v: the client must not hang", time.Since(start))
	}
}

// TestCancelBeforeReady: Ctrl+C in the CLI while pairing ends the flow in
// the daemon (keys erased); nothing is left behind.
func TestCancelBeforeReady(t *testing.T) {
	d := startDaemon(t)
	ctx, cancel := context.WithCancel(context.Background())
	var out syncBuffer
	stdinR, stdinW := io.Pipe() // the user has typed nothing yet
	defer stdinW.Close()
	done := make(chan error, 1)
	go func() {
		done <- Run(ctx, d.path, Request{Op: "invite", TTL: 600, Text: true, Net: &NetOptions{NoPortMap: true}},
			IO{Stdout: &out, Stdin: stdinR})
	}()
	waitFor(t, &out, regexp.MustCompile(`PQN1-`))
	cancel()
	select {
	case err := <-done:
		var p *ui.Problem
		if !errors.As(err, &p) || p.Code != ui.CodeInterrupted {
			t.Fatalf("got %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Run did not return after cancel")
	}
	eventually(t, "the flow outlived the cancel", func() bool { return d.srv.Sessions() == 0 })
}
