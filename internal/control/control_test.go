// SPDX-License-Identifier: MIT

package control

import (
	"bufio"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

// testPath returns a fresh endpoint: a short Unix socket path (macOS limits
// them to about 104 bytes) or a unique pipe name.
func testPath(t *testing.T) string {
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

func listen(t *testing.T, path string) net.Listener {
	t.Helper()
	l, err := Listen(ListenConfig{Path: path, Insecure: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	return l
}

// TestFullDuplex: the server writes while its own read is still pending
// (with synchronous pipe handles on Windows this would deadlock), then the
// client writes and the pending read returns.
func TestFullDuplex(t *testing.T) {
	path := testPath(t)
	l := listen(t, path)
	got := make(chan string, 1)
	go func() {
		c, err := l.Accept()
		if err != nil {
			got <- "accept: " + err.Error()
			return
		}
		defer c.Close()
		lines := make(chan string, 1)
		go func() {
			s, _ := bufio.NewReader(c).ReadString('\n')
			lines <- s
		}()
		time.Sleep(100 * time.Millisecond) // the read above is now pending
		if _, err := c.Write([]byte("hello\n")); err != nil {
			got <- "write: " + err.Error()
			return
		}
		got <- <-lines
	}()
	c, err := Dial(path)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	r := bufio.NewReader(c)
	_ = c.SetReadDeadline(time.Now().Add(5 * time.Second))
	if s, err := r.ReadString('\n'); err != nil || s != "hello\n" {
		t.Fatalf("client read %q, %v", s, err)
	}
	if _, err := c.Write([]byte("ping\n")); err != nil {
		t.Fatal(err)
	}
	select {
	case s := <-got:
		if s != "ping\n" {
			t.Fatalf("server got %q", s)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("server never got the client's line (no full duplex)")
	}
}

// TestNotRunningFailsFast: no daemon, no hang.
func TestNotRunningFailsFast(t *testing.T) {
	start := time.Now()
	_, err := Dial(testPath(t))
	if !errors.Is(err, ErrNotRunning) || time.Since(start) > time.Second {
		t.Fatalf("got %v after %v", err, time.Since(start))
	}
}

// TestSecondDaemonRefused: a second listener on the same endpoint fails.
func TestSecondDaemonRefused(t *testing.T) {
	path := testPath(t)
	l := listen(t, path)
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			c.Close()
		}
	}()
	if l2, err := Listen(ListenConfig{Path: path, Insecure: true}); !errors.Is(err, ErrAlreadyRunning) {
		if l2 != nil {
			l2.Close()
		}
		t.Fatalf("second listener: %v", err)
	}
}

// TestTwoClients: two connections at the same time, each answered.
func TestTwoClients(t *testing.T) {
	path := testPath(t)
	l := listen(t, path)
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				s, _ := bufio.NewReader(c).ReadString('\n')
				_, _ = c.Write([]byte("echo " + s))
			}()
		}
	}()
	c1, err := Dial(path)
	if err != nil {
		t.Fatal(err)
	}
	defer c1.Close()
	c2, err := Dial(path)
	if err != nil {
		t.Fatal(err)
	}
	defer c2.Close()
	for i, c := range []net.Conn{c2, c1} {
		if _, err := c.Write([]byte("x\n")); err != nil {
			t.Fatal(err)
		}
		_ = c.SetReadDeadline(time.Now().Add(5 * time.Second))
		if s, err := bufio.NewReader(c).ReadString('\n'); err != nil || s != "echo x\n" {
			t.Fatalf("client %d: %q %v", i, s, err)
		}
	}
}

// TestCloseUnblocksAccept: Close makes a pending Accept return.
func TestCloseUnblocksAccept(t *testing.T) {
	l, err := Listen(ListenConfig{Path: testPath(t), Insecure: true})
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { _, err := l.Accept(); done <- err }()
	time.Sleep(100 * time.Millisecond)
	l.Close()
	select {
	case err := <-done:
		if !errors.Is(err, net.ErrClosed) {
			t.Fatalf("Accept after Close: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Accept still blocked after Close")
	}
}
