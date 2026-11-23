// SPDX-License-Identifier: AGPL-3.0-only

// Package localstatus lets `postqpn status` read the state of sessions
// running on this device, before the Phase 4 background service exists
// (docs/ARCHITECTURE.md section 7.2).
//
// Each running session listens on a Unix socket in a per-user directory
// (mode 0700) and, on every connection, writes one plain-text status snapshot
// and closes. It reads nothing from the client, so it accepts no commands.
// Unix sockets work on Linux, macOS and Windows 10 1803 or later.
package localstatus

import (
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	prefix   = "status-"
	suffix   = ".sock"
	maxReply = 64 << 10
	// maxSocketPath is the smallest Unix socket path limit among the
	// supported systems (sun_path is 104 bytes on macOS, 108 on Linux and
	// Windows), keeping one byte for the terminating NUL.
	maxSocketPath = 104
)

// ErrPathTooLong means the per-user directory's path is too long for a Unix
// socket on this system.
var ErrPathTooLong = errors.New("localstatus: status socket path is too long for this system")

// Dir returns (and creates, mode 0700) the per-user directory.
func Dir() (string, error) {
	base := os.Getenv("XDG_RUNTIME_DIR")
	if base == "" || runtime.GOOS == "windows" {
		var err error
		base, err = os.UserCacheDir() // %LocalAppData% on Windows
		if err != nil {
			return "", err
		}
	}
	d := filepath.Join(base, "postqpn")
	if err := os.MkdirAll(d, 0o700); err != nil {
		return "", err
	}
	if runtime.GOOS != "windows" {
		if err := os.Chmod(d, 0o700); err != nil {
			return "", err
		}
	}
	return d, nil
}

// Server serves status snapshots for one session.
type Server struct {
	ln   net.Listener
	path string
	wg   sync.WaitGroup
}

// Serve starts serving text() to every connection.
func Serve(text func() string) (*Server, error) {
	d, err := Dir()
	if err != nil {
		return nil, err
	}
	p := filepath.Join(d, prefix+strconv.Itoa(os.Getpid())+suffix)
	if len(p) >= maxSocketPath {
		return nil, ErrPathTooLong
	}
	os.Remove(p) // a stale socket left by a crashed process with our PID
	ln, err := net.Listen("unix", p)
	if err != nil {
		return nil, err
	}
	s := &Server{ln: ln, path: p}
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			c.SetWriteDeadline(time.Now().Add(time.Second))
			io.WriteString(c, text())
			c.Close()
		}
	}()
	return s, nil
}

// Close stops serving and removes the socket file.
func (s *Server) Close() {
	s.ln.Close()
	s.wg.Wait()
	os.Remove(s.path)
}

// Query collects the status of every running session. Sockets that refuse
// connections belong to sessions that ended without cleaning up; they are
// removed.
func Query() ([]string, error) {
	d, err := Dir()
	if err != nil {
		return nil, err
	}
	matches, err := filepath.Glob(filepath.Join(d, prefix+"*"+suffix))
	if err != nil {
		return nil, err
	}
	var out []string
	for _, p := range matches {
		c, err := net.DialTimeout("unix", p, time.Second)
		if err != nil {
			var ne *net.OpError
			if errors.As(err, &ne) {
				os.Remove(p)
			}
			continue
		}
		c.SetReadDeadline(time.Now().Add(2 * time.Second))
		b, _ := io.ReadAll(io.LimitReader(c, maxReply))
		c.Close()
		pid := strings.TrimSuffix(strings.TrimPrefix(filepath.Base(p), prefix), suffix)
		out = append(out, "Session (process "+pid+")\n"+string(b))
	}
	return out, nil
}
