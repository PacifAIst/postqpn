// SPDX-License-Identifier: MIT

//go:build windows

package control

import (
	"net"
	"os"
	"runtime"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// DefaultGroup is the local group whose members may use the daemon
// (owner decision D1, docs/PHASE4.md).
const DefaultGroup = "PostQPN Users"

const defaultPipe = `\\.\pipe\postqpn`

// IsAdmin reports whether this process runs elevated ("Run as
// administrator").
func IsAdmin() bool { return windows.GetCurrentProcessToken().IsElevated() }

// DefaultPath is the daemon's named pipe.
func DefaultPath() string { return defaultPipe }

// pipeRights is what the group gets: FILE_GENERIC_READ, FILE_WRITE_DATA,
// FILE_WRITE_EA and FILE_WRITE_ATTRIBUTES, but not FILE_APPEND_DATA, which
// on a pipe is the right to create a new instance (a member could
// otherwise impersonate the daemon to other members).
const pipeRights = "0x12019b"

// pipeSDDL is the pipe's DACL: SYSTEM and Administrators full control,
// the group read and write, nobody else, nothing inherited.
func pipeSDDL(groupSID string) string {
	return "D:P(A;;GA;;;SY)(A;;GA;;;BA)(A;;" + pipeRights + ";;;" + groupSID + ")"
}

type pipeAddr string

func (a pipeAddr) Network() string { return "pipe" }
func (a pipeAddr) String() string  { return string(a) }

// pipeConn is one connected pipe instance. The handle is overlapped, so
// os.File puts it on the runtime's I/O completion port: reads and writes
// may run at the same time, and deadlines work.
type pipeConn struct {
	*os.File
	name string
}

func (c *pipeConn) LocalAddr() net.Addr  { return pipeAddr(c.name) }
func (c *pipeConn) RemoteAddr() net.Addr { return pipeAddr(c.name) }

type pipeListener struct {
	name   string
	sa     *windows.SecurityAttributes
	mu     sync.Mutex
	next   windows.Handle // the instance waiting for the next client
	closed bool
}

// Listen creates the daemon's pipe. The first instance is created with
// FILE_FLAG_FIRST_PIPE_INSTANCE, so the daemon refuses to start if another
// process already owns the name.
func Listen(cfg ListenConfig) (net.Listener, error) {
	name := cfg.Path
	if name == "" {
		name = defaultPipe
	}
	var sddl string
	if cfg.Insecure {
		u, err := windows.GetCurrentProcessToken().GetTokenUser()
		if err != nil {
			return nil, err
		}
		sddl = "D:P(A;;GA;;;" + u.User.Sid.String() + ")"
	} else {
		group := cfg.Group
		if group == "" {
			group = DefaultGroup
		}
		sid, _, _, err := windows.LookupSID("", group)
		if err != nil {
			return nil, &GroupMissingError{Group: group}
		}
		sddl = pipeSDDL(sid.String())
	}
	sd, err := windows.SecurityDescriptorFromString(sddl)
	if err != nil {
		return nil, err
	}
	l := &pipeListener{name: name, sa: &windows.SecurityAttributes{
		Length:             uint32(unsafe.Sizeof(windows.SecurityAttributes{})),
		SecurityDescriptor: sd,
	}}
	h, err := l.create(true)
	if err == windows.ERROR_ACCESS_DENIED || err == windows.ERROR_PIPE_BUSY {
		return nil, ErrAlreadyRunning
	}
	if err != nil {
		return nil, err
	}
	l.next = h
	return l, nil
}

func (l *pipeListener) create(first bool) (windows.Handle, error) {
	mode := uint32(windows.PIPE_ACCESS_DUPLEX | windows.FILE_FLAG_OVERLAPPED)
	if first {
		mode |= windows.FILE_FLAG_FIRST_PIPE_INSTANCE
	}
	n, err := windows.UTF16PtrFromString(l.name)
	if err != nil {
		return windows.InvalidHandle, err
	}
	return windows.CreateNamedPipe(n, mode,
		windows.PIPE_TYPE_BYTE|windows.PIPE_READMODE_BYTE|windows.PIPE_WAIT|windows.PIPE_REJECT_REMOTE_CLIENTS,
		windows.PIPE_UNLIMITED_INSTANCES, 64<<10, 64<<10, 0, l.sa)
}

// connectPipe waits for a client on h (overlapped, so Close can cancel it).
func connectPipe(h windows.Handle) error {
	ev, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(ev)
	ov := new(windows.Overlapped) // heap: must not move while the I/O is pending
	ov.HEvent = ev
	err = windows.ConnectNamedPipe(h, ov)
	switch err {
	case nil, windows.ERROR_PIPE_CONNECTED:
		return nil
	case windows.ERROR_IO_PENDING:
		if _, err := windows.WaitForSingleObject(ev, windows.INFINITE); err != nil {
			return err
		}
		var n uint32
		err = windows.GetOverlappedResult(h, ov, &n, false)
		runtime.KeepAlive(ov)
		return err
	}
	return err
}

func (l *pipeListener) Accept() (net.Conn, error) {
	for {
		l.mu.Lock()
		if l.closed {
			l.mu.Unlock()
			return nil, net.ErrClosed
		}
		h := l.next
		l.mu.Unlock()

		err := connectPipe(h)
		l.mu.Lock()
		if l.closed {
			l.mu.Unlock()
			return nil, net.ErrClosed
		}
		// Prepare the next instance first, so that a client always finds one.
		nh, cerr := l.create(false)
		if cerr != nil {
			l.mu.Unlock()
			windows.CloseHandle(h)
			return nil, cerr
		}
		l.next = nh
		l.mu.Unlock()
		if err != nil {
			windows.CloseHandle(h) // a client that came and went; wait for the next
			continue
		}
		return &pipeConn{File: os.NewFile(uintptr(h), l.name), name: l.name}, nil
	}
}

// Close stops accepting; a pending Accept returns net.ErrClosed.
func (l *pipeListener) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed {
		return nil
	}
	l.closed = true
	_ = windows.CancelIoEx(l.next, nil)
	return windows.CloseHandle(l.next)
}

func (l *pipeListener) Addr() net.Addr { return pipeAddr(l.name) }

// Dial connects to the daemon's pipe. A missing pipe fails at once; a busy
// one is retried briefly. The client allows the server identification
// only, never impersonation.
func Dial(path string) (net.Conn, error) {
	name := path
	if name == "" {
		name = defaultPipe
	}
	n, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return nil, err
	}
	for attempt := 0; ; attempt++ {
		h, err := windows.CreateFile(n, windows.GENERIC_READ|windows.FILE_WRITE_DATA, 0, nil, windows.OPEN_EXISTING,
			windows.FILE_FLAG_OVERLAPPED|windows.SECURITY_SQOS_PRESENT|windows.SECURITY_IDENTIFICATION, 0)
		switch err {
		case nil:
			return &pipeConn{File: os.NewFile(uintptr(h), name), name: name}, nil
		case windows.ERROR_FILE_NOT_FOUND:
			return nil, ErrNotRunning
		case windows.ERROR_ACCESS_DENIED:
			return nil, ErrDenied
		case windows.ERROR_PIPE_BUSY:
			if attempt < 40 {
				time.Sleep(50 * time.Millisecond)
				continue
			}
		}
		return nil, err
	}
}
