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

// Server is a client's record of a remembered server.
type Server struct {
	ID      ID             `json:"id"`
	Key     Key            `json:"key"`
	Addr    netip.AddrPort `json:"addr"` // the server's address and its reconnect port
	Exit    bool           `json:"exit"` // send all traffic through it (as at the pairing)
	Created time.Time      `json:"created"`
}

// Name is how the user refers to a remembered server: its address.
func (s *Server) Name() string { return s.Addr.Addr().String() }

// Device is a server's record of a remembered device.
type Device struct {
	ID       ID        `json:"id"`
	Cur      Key       `json:"cur"`               // the key the device last confirmed
	Pending  *Key      `json:"pending,omitempty"` // the next key, until the device uses it
	Retired  []Key     `json:"retired,omitempty"` // keys replaced since, newest last: kept only to recognise a copy
	Created  time.Time `json:"created"`
	LastSeen time.Time `json:"last_seen"`
}

// MaxRetired bounds how many replaced keys a device record remembers.
const MaxRetired = 8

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
	return &d, nil
}

// Devices lists a server's remembered devices, oldest first.
func Devices(dir string) ([]*Device, error) {
	var out []*Device
	err := each(filepath.Join(dir, "devices"), func(b []byte) {
		var d Device
		if json.Unmarshal(b, &d) == nil {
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

// Keys returns the keys a RESUME from this device may use: the pending one
// first (the device saved it), then the confirmed one (it could not).
func (d *Device) Keys() []*Key {
	if d.Pending != nil {
		return []*Key{d.Pending, &d.Cur}
	}
	return []*Key{&d.Cur}
}

// Promote records which key a RESUME used. The pending key, once used,
// becomes the confirmed one and the old key stops working: a copy of an
// older record is refused from then on.
func (d *Device) Promote(used *Key) {
	if d.Pending != nil && *d.Pending == *used {
		d.retire(d.Cur)
		d.Cur, d.Pending = *used, nil
	}
}

// Ratchet stores the key that the device will use next time (Next of the
// key it used this time). The confirmed key stays valid until the device
// uses the new one, in case the device could not save it.
func (d *Device) Ratchet(next Key) { d.Pending = &next }
