// SPDX-License-Identifier: MIT

//go:build linux || darwin

package control

import (
	"errors"
	"io/fs"
	"net"
	"os"
	"os/user"
	"path/filepath"
	"runtime"
	"strconv"
	"syscall"
	"time"
)

// DefaultGroup is the group whose members may use the daemon.
var DefaultGroup = map[string]string{"linux": "postqpn", "darwin": "admin"}[runtime.GOOS]

// IsAdmin reports whether this process runs as root.
func IsAdmin() bool { return os.Geteuid() == 0 }

// DefaultPath is the daemon's socket.
func DefaultPath() string {
	if runtime.GOOS == "darwin" {
		return "/var/run/postqpn/control.sock"
	}
	return "/run/postqpn/control.sock"
}

// Listen opens the daemon's socket: root-owned, group-owned, 0660, in a
// 0750 directory (Insecure: 0600, the caller's own directory).
func Listen(cfg ListenConfig) (net.Listener, error) {
	path := cfg.Path
	if path == "" {
		path = DefaultPath()
	}
	gid := -1
	if !cfg.Insecure {
		name := cfg.Group
		if name == "" {
			name = DefaultGroup
		}
		g, err := user.LookupGroup(name)
		if err != nil {
			return nil, &GroupMissingError{Group: name}
		}
		if gid, err = strconv.Atoi(g.Gid); err != nil {
			return nil, err
		}
		dir := filepath.Dir(path)
		if err := os.MkdirAll(dir, 0o750); err != nil {
			return nil, err
		}
		if err := os.Chown(dir, 0, gid); err != nil {
			return nil, err
		}
		if err := os.Chmod(dir, 0o750); err != nil {
			return nil, err
		}
	}
	// A socket file left by a crashed daemon is removed, but only when
	// nothing answers on it.
	if c, err := net.DialTimeout("unix", path, time.Second); err == nil {
		c.Close()
		return nil, ErrAlreadyRunning
	}
	_ = os.Remove(path)
	l, err := net.Listen("unix", path)
	if err != nil {
		return nil, err
	}
	mode := fs.FileMode(0o660)
	if cfg.Insecure {
		mode = 0o600
	}
	if err := os.Chmod(path, mode); err != nil {
		l.Close()
		return nil, err
	}
	if gid >= 0 {
		if err := os.Chown(path, 0, gid); err != nil {
			l.Close()
			return nil, err
		}
	}
	return l, nil
}

// Dial connects to the daemon. It never waits for a daemon that is not
// there: a missing socket fails at once.
func Dial(path string) (net.Conn, error) {
	if path == "" {
		path = DefaultPath()
	}
	c, err := net.DialTimeout("unix", path, 2*time.Second)
	switch {
	case err == nil:
		return c, nil
	case errors.Is(err, fs.ErrNotExist), errors.Is(err, syscall.ENOENT), errors.Is(err, syscall.ECONNREFUSED):
		return nil, ErrNotRunning
	case errors.Is(err, fs.ErrPermission), errors.Is(err, syscall.EACCES):
		return nil, ErrDenied
	}
	return nil, err
}
