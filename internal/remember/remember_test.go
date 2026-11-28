// SPDX-License-Identifier: MIT

package remember

import (
	"errors"
	"net/netip"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func keys(t *testing.T) (ID, Key) {
	t.Helper()
	var wg1, th0 Key
	wg1[0], th0[0] = 1, 2
	return Initial(&wg1, &th0)
}

// TestResumeRoundTrip: both sides derive the same session keys; the
// messages have their fixed sizes.
func TestResumeRoundTrip(t *testing.T) {
	id, k := keys(t)
	now := time.Unix(1_800_000_000, 0)
	wgC, wgS := [32]byte{3}, [32]byte{4}
	req, err := SealResume(&k, id, now, wgC)
	if err != nil {
		t.Fatal(err)
	}
	if len(req.Frame()) != ResumeSize {
		t.Fatalf("RESUME is %d bytes, want %d", len(req.Frame()), ResumeSize)
	}
	if got, ok := ResumeID(req.Frame()); !ok || got != id {
		t.Fatal("ResumeID")
	}
	gotReq, err := OpenResume(&k, req.Frame(), now.Add(30*time.Second))
	if err != nil || gotReq.WG != wgC || gotReq.Nonce != req.Nonce {
		t.Fatalf("OpenResume: %v", err)
	}
	resp, err := SealResumed(&k, gotReq, wgS, 40123)
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Frame()) != ResumedSize || !IsResumed(resp.Frame()) {
		t.Fatalf("RESUMED is %d bytes, want %d", len(resp.Frame()), ResumedSize)
	}
	gotResp, err := OpenResumed(&k, req, resp.Frame())
	if err != nil || gotResp.WG != wgS || gotResp.Port != 40123 {
		t.Fatalf("OpenResumed: %v %+v", err, gotResp)
	}
	pC, thC := SessionKeys(&k, req, gotResp)
	pS, thS := SessionKeys(&k, gotReq, resp)
	if pC != pS || thC != thS || pC == k {
		t.Fatal("the two sides derive different session keys")
	}
}

// TestResumeRejects: a wrong key, a changed byte, a clock outside the skew,
// an answer to another request: all refused.
func TestResumeRejects(t *testing.T) {
	id, k := keys(t)
	other := Next(&k, &Key{9})
	now := time.Unix(1_800_000_000, 0)
	req, _ := SealResume(&k, id, now, [32]byte{3})
	if _, err := OpenResume(&other, req.Frame(), now); !errors.Is(err, ErrAuth) {
		t.Errorf("wrong key: %v", err)
	}
	bad := append([]byte(nil), req.Frame()...)
	bad[5] ^= 1 // inside the device id (associated data)
	if _, err := OpenResume(&k, bad, now); !errors.Is(err, ErrAuth) {
		t.Errorf("changed header: %v", err)
	}
	if _, err := OpenResume(&k, req.Frame(), now.Add(MaxSkew+time.Second)); !errors.Is(err, ErrSkew) {
		t.Errorf("clock skew: %v", err)
	}
	if _, err := OpenResume(&k, req.Frame()[:ResumeSize-1], now); !errors.Is(err, ErrMalformed) {
		t.Errorf("short: %v", err)
	}
	resp, _ := SealResumed(&k, req, [32]byte{4}, 1000)
	req2, _ := SealResume(&k, id, now, [32]byte{3})
	if _, err := OpenResumed(&k, req2, resp.Frame()); !errors.Is(err, ErrAuth) {
		t.Errorf("answer to another request: %v", err)
	}
	if _, err := OpenResumed(&other, req, resp.Frame()); !errors.Is(err, ErrAuth) {
		t.Errorf("answer under another key: %v", err)
	}
}

// TestDeviceRatchet: the server accepts the pending key and the confirmed
// one; once the pending key is used, the old one is gone.
func TestDeviceRatchet(t *testing.T) {
	id, k := keys(t)
	d := &Device{ID: id, Cur: k}
	if ks := d.Keys(); len(ks) != 1 || *ks[0] != k {
		t.Fatal("a new device has one key")
	}
	n := Next(&k, &Key{7})
	d.Ratchet(n)
	if ks := d.Keys(); len(ks) != 2 || *ks[0] != n || *ks[1] != k {
		t.Fatal("pending first, then the confirmed key")
	}
	d.Promote(&k) // the device could not save n: nothing changes
	if d.Pending == nil || d.Cur != k {
		t.Fatal("using the confirmed key must keep the pending one")
	}
	d.Promote(&n)
	if ks := d.Keys(); len(ks) != 1 || *ks[0] != n {
		t.Fatal("after the pending key is used, the old key must stop working")
	}
}

// TestStore: records survive a reload, are private files, and are found
// and forgotten by name or id prefix.
func TestStore(t *testing.T) {
	dir := t.TempDir()
	id, k := keys(t)
	s := &Server{ID: id, Key: k, Addr: netip.MustParseAddrPort("203.0.113.10:51900"), Exit: true, Created: time.Now()}
	if err := SaveServer(dir, s); err != nil {
		t.Fatal(err)
	}
	got, all, err := FindServer(dir, "")
	if err != nil || got == nil || len(all) != 1 || got.Key != k || !got.Exit || got.Name() != "203.0.113.10" {
		t.Fatalf("FindServer: %v %+v", err, got)
	}
	if got, _, _ := FindServer(dir, "198.51.100.1"); got != nil {
		t.Fatal("found a server that was never saved")
	}
	d := &Device{ID: id, Cur: k, Created: time.Now()}
	if err := SaveDevice(dir, d); err != nil {
		t.Fatal(err)
	}
	if got, err := LoadDevice(dir, id); err != nil || got == nil || got.Cur != k {
		t.Fatalf("LoadDevice: %v", err)
	}
	if got, err := LoadDevice(dir, ID{1}); err != nil || got != nil {
		t.Fatal("an unknown device must load as nil")
	}
	if runtime.GOOS != "windows" {
		fi, err := os.Stat(filepath.Join(dir, "devices", fileName(id)))
		if err != nil || fi.Mode().Perm() != 0o600 {
			t.Fatalf("device record mode %v (%v), want 0600", fi.Mode().Perm(), err)
		}
	}
	if n, err := Forget(dir, d.Short()); err != nil || n != 1 {
		t.Fatalf("Forget device: %d %v", n, err)
	}
	if n, err := Forget(dir, "203.0.113.10"); err != nil || n != 1 {
		t.Fatalf("Forget server: %d %v", n, err)
	}
	if ds, _ := Devices(dir); len(ds) != 0 {
		t.Fatal("device still there")
	}
}
