// SPDX-License-Identifier: MIT

// Package control is the transport between the CLI and `postqpn daemon`
// (docs/PHASE4.md item B): a local socket and nothing else. Linux and macOS
// use a Unix socket owned by root and a group (mode 0660, in a 0750
// directory); Windows uses a named pipe whose DACL grants SYSTEM and
// Administrators full control and the "PostQPN Users" group read and write
// (without the right to create pipe instances), and which rejects remote
// clients. The socket's permissions are the only authentication. There is
// no network listener.
package control

import (
	"errors"
	"fmt"
)

// ListenConfig configures the daemon's endpoint.
type ListenConfig struct {
	Path  string // "" = DefaultPath()
	Group string // "" = DefaultGroup

	// Insecure is for tests only: the endpoint is restricted to the current
	// user instead of root/Administrators and a group, and no group must
	// exist.
	Insecure bool
}

var (
	// ErrNotRunning means nothing listens on the endpoint.
	ErrNotRunning = errors.New("PostQPN daemon isn't running")
	// ErrDenied means the endpoint exists but this user may not use it.
	ErrDenied = errors.New("not allowed to talk to the PostQPN daemon")
	// ErrAlreadyRunning means another daemon already owns the endpoint.
	ErrAlreadyRunning = errors.New("a PostQPN daemon is already running")
)

// GroupMissingError means the access group does not exist yet.
type GroupMissingError struct{ Group string }

func (e *GroupMissingError) Error() string {
	return fmt.Sprintf("the %q group does not exist", e.Group)
}
