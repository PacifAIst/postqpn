// SPDX-License-Identifier: MIT

package remember

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/netip"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
)

// Records live as one small JSON file each, readable only by the account
// that runs PostQPN (administrator or root): servers/ on a client,
// devices/ on a server. Writes go to a temporary file first, then replace
// the old file, so a crash never leaves half a record.

// Key updates (PROTOCOL.md 8.7). After every reconnect both sides derive
// the next key from the one used, but neither side can know that the other
// has derived it too: the session that would tell may end at any moment.
// So neither side drops a key the other may still use:
//
//   - the client keeps the key the server last confirmed (Key) next to the
//     new one (Next), tries Next first and falls back to Key; the server's
//     answer under Next confirms it;
//   - the server keeps its confirmed key (Cur) and every successor that a
//     session derived from it (Next), because a device and a copy of its
//     record may both reconnect with Cur and each derive a different one;
//     the first successor that a RESUME uses becomes Cur, and every other
//     key is retired.
//
// Retired keys are kept (MaxRetired) only to recognise, and report, a copy
// of an old record.

// Server is a client's record of a remembered server.
type Server struct {
	ID      ID             `json:"id"`
	Key     Key            `json:"key"`            // the key the server last confirmed
	Next    *Key           `json:"next,omitempty"` // derived at the last reconnect, until the server confirms it
	Addr    netip.AddrPort `json:"addr"`           // the server's address and its reconnect port
	Exit    bool           `json:"exit"`           // send all traffic through it (as at the pairing)
	Created time.Time      `json:"created"`
}

// Name is how the user refers to a remembered server: its address.
func (s *Server) Name() string { return s.Addr.Addr().String() }

// Keys returns the keys to try, in order: the unconfirmed next key, then
// the confirmed one.
func (s *Server) Keys() []Key {
	if s.Next != nil {
		return []Key{*s.Next, s.Key}
	}
	return []Key{s.Key}
}

// Confirm records that the server answered a RESUME made with used: an
// answer under the next key confirms it; an answer under the confirmed key
// means the server never derived the next one, which is dropped.
func (s *Server) Confirm(used Key) {
	if s.Next != nil && *s.Next == used {
		s.Key = used
	}
	s.Next = nil
}

// Advance stores the key derived at this session's first epoch, without
// dropping the confirmed one.
func (s *Server) Advance(next Key) { s.Next = &next }

// Device is a server's record of a remembered device.
type Device struct {
	ID       ID        `json:"id"`
	Cur      Key       `json:"cur"`               // the key the device last confirmed
	Next     []Key     `json:"next,omitempty"`    // successors of Cur the device may hold, newest last
	Retired  []Key     `json:"retired,omitempty"` // keys replaced since, newest last: kept only to recognise a copy
	Pending  *Key      `json:"pending,omitempty"` // records from before 2026-11-29 (one successor): read into Next
	Created  time.Time `json:"created"`
	LastSeen time.Time `json:"last_seen"`
}

// MaxRetired bounds how many replaced keys a device record remembers, and
// MaxNext how many unconfirmed successors.
const (
	MaxRetired = 8
	MaxNext    = 4
)

// migrate reads a record from before 2026-11-29 (one pending key).
func (d *Device) migrate() {
	if d.Pending != nil {
		d.Next = append(d.Next, *d.Pending)
		d.Pending = nil
	}
}

// KeyState says which of a device's keys a RESUME's tag belongs to.
type KeyState int

const (
	KeyUnknown KeyState = iota // no key of this device
	KeyCurrent                 // the confirmed key, or a successor the device may hold
	KeyRetired                 // a key that has been replaced: a copy of an old record
)

// Classify finds the key whose tag is t.
func (d *Device) Classify(t Tag) (*Key, KeyState) {
	for _, k := range d.Keys() {
		if TagOf(k) == t {
			return k, KeyCurrent
		}
	}
	for i := len(d.Retired) - 1; i >= 0; i-- {
		if TagOf(&d.Retired[i]) == t {
			return &d.Retired[i], KeyRetired
		}
	}
	return nil, KeyUnknown
}

func (d *Device) retire(k Key) {
	d.Retired = append(d.Retired, k)
	if len(d.Retired) > MaxRetired {
		d.Retired = d.Retired[len(d.Retired)-MaxRetired:]
	}
}

// FindByTag finds the device and key of a RESUME's tag among the devices.
func FindByTag(ds []*Device, t Tag) (*Device, *Key, KeyState) {
	for _, d := range ds {
		if k, st := d.Classify(t); st != KeyUnknown {
			return d, k, st
		}
	}
	return nil, nil, KeyUnknown
}

// Short is the device id as the user sees it (first 8 hex digits).
func (d *Device) Short() string { return hex.EncodeToString(d.ID[:4]) }

// DefaultDir is where records live: a system folder only root can read on
// Linux and macOS; the account's own application data on Windows (the
// shared ProgramData folder is readable by all users).
func DefaultDir() string {
	switch runtime.GOOS {
	case "windows":
		if d, err := os.UserConfigDir(); err == nil {
			return filepath.Join(d, "PostQPN")
		}
		return "PostQPN"
	case "darwin":
		return "/Library/Application Support/PostQPN"
	default:
		return "/var/lib/postqpn"
	}
}

func write(dir, name string, v any) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	if err := tmp.Chmod(0o600); err != nil && runtime.GOOS != "windows" {
		tmp.Close()
		os.Remove(tmp.Name())
		return err
	}
	_, werr := tmp.Write(b)
	cerr := tmp.Close()
	if werr != nil || cerr != nil {
		os.Remove(tmp.Name())
		return errors.Join(werr, cerr)
	}
	return os.Rename(tmp.Name(), filepath.Join(dir, name))
}

func fileName(id ID) string { return hex.EncodeToString(id[:]) + ".json" }

// SaveServer writes (or replaces) a client's server record.
func SaveServer(dir string, s *Server) error {
	return write(filepath.Join(dir, "servers"), fileName(s.ID), s)
}

// Servers lists a client's remembered servers, oldest first.
func Servers(dir string) ([]*Server, error) {
	var out []*Server
	err := each(filepath.Join(dir, "servers"), func(b []byte) {
		var s Server
		if json.Unmarshal(b, &s) == nil && s.Addr.IsValid() {
			out = append(out, &s)
		}
	})
	sort.Slice(out, func(i, j int) bool { return out[i].Created.Before(out[j].Created) })
	return out, err
}

// FindServer picks a remembered server by name (its address), or the only
// one when name is empty.
func FindServer(dir, name string) (*Server, []*Server, error) {
	all, err := Servers(dir)
	if err != nil {
		return nil, nil, err
	}
	for _, s := range all {
		if name == "" && len(all) == 1 || name != "" && (s.Name() == name || s.Addr.String() == name) {
			return s, all, nil
		}
	}
	return nil, all, nil
}

// SaveDevice writes (or replaces) a server's device record.
func SaveDevice(dir string, d *Device) error {
	return write(filepath.Join(dir, "devices"), fileName(d.ID), d)
}

// LoadDevice reads a server's record of device id; nil if there is none.
func LoadDevice(dir string, id ID) (*Device, error) {
	b, err := os.ReadFile(filepath.Join(dir, "devices", fileName(id)))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var d Device
	if err := json.Unmarshal(b, &d); err != nil {
		return nil, err
	}
	d.migrate()
	return &d, nil
}

// Devices lists a server's remembered devices, oldest first.
func Devices(dir string) ([]*Device, error) {
	var out []*Device
	err := each(filepath.Join(dir, "devices"), func(b []byte) {
		var d Device
		if json.Unmarshal(b, &d) == nil {
			d.migrate()
			out = append(out, &d)
		}
	})
	sort.Slice(out, func(i, j int) bool { return out[i].Created.Before(out[j].Created) })
	return out, err
}

func each(dir string, f func([]byte)) error {
	es, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, e := range es {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		if b, err := os.ReadFile(filepath.Join(dir, e.Name())); err == nil {
			f(b)
		}
	}
	return nil
}

// Forget removes the records whose name or id starts with what (a server
// address on a client, a device id on a server). It returns how many.
func Forget(dir, what string) (int, error) {
	n := 0
	ss, err := Servers(dir)
	if err != nil {
		return 0, err
	}
	for _, s := range ss {
		if s.Name() == what || s.Addr.String() == what {
			if err := os.Remove(filepath.Join(dir, "servers", fileName(s.ID))); err != nil {
				return n, err
			}
			n++
		}
	}
	ds, err := Devices(dir)
	if err != nil {
		return n, err
	}
	for _, d := range ds {
		if len(what) >= 4 && strings.HasPrefix(hex.EncodeToString(d.ID[:]), strings.ToLower(what)) {
			if err := os.Remove(filepath.Join(dir, "devices", fileName(d.ID))); err != nil {
				return n, err
			}
			n++
		}
	}
	return n, nil
}

// Keys returns the keys a RESUME from this device may use: the successors,
// newest first, then the confirmed key (the device may not have derived a
// successor, or a copy of its record may have derived another).
func (d *Device) Keys() []*Key {
	out := make([]*Key, 0, len(d.Next)+1)
	for i := len(d.Next) - 1; i >= 0; i-- {
		out = append(out, &d.Next[i])
	}
	return append(out, &d.Cur)
}

// Promote records which key a RESUME used. A successor, once used, becomes
// the confirmed key; the old confirmed key and every other successor are
// retired, so a copy of an older record is refused (and recognised) from
// then on. Using the confirmed key changes nothing.
func (d *Device) Promote(used *Key) {
	for _, n := range d.Next {
		if n == *used {
			d.retire(d.Cur)
			for _, o := range d.Next {
				if o != *used {
					d.retire(o)
				}
			}
			d.Cur, d.Next = *used, nil
			return
		}
	}
}

// Ratchet adds the successor that a session derived from the key it used
// (Next of that key). Earlier successors stay valid: the device may hold
// one of them, and this session may have been a copy's.
func (d *Device) Ratchet(next Key) {
	for _, n := range d.Next {
		if n == next {
			return
		}
	}
	d.Next = append(d.Next, next)
	if len(d.Next) > MaxNext {
		d.retire(d.Next[0])
		d.Next = d.Next[1:]
	}
}
