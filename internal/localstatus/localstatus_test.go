// SPDX-License-Identifier: AGPL-3.0-only

package localstatus

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

// ShortTempDir returns a temporary directory with a short path. Unix socket
// paths are limited to about 104 bytes, and t.TempDir() is too long on macOS.
func shortTempDir(t *testing.T) string {
	t.Helper()
	d, err := os.MkdirTemp("", "pqs")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(d) })
	return d
}

func isolate(t *testing.T) {
	d := shortTempDir(t)
	t.Setenv("XDG_RUNTIME_DIR", d)
	t.Setenv("LOCALAPPDATA", d) // Windows: os.UserCacheDir
}

func TestServeAndQuery(t *testing.T) {
	isolate(t)
	var state atomic.Value // read by the server goroutine
	state.Store("State: waiting-pq\n")
	var downs atomic.Int32
	s, err := Serve(func() string { return state.Load().(string) }, func() { downs.Add(1) })
	if err != nil {
		t.Fatal(err)
	}
	got, err := Query()
	if err != nil || len(got) != 1 || !strings.Contains(got[0], "waiting-pq") {
		t.Fatalf("query: %v %q", err, got)
	}
	state.Store("State: connected\n")
	got, _ = Query()
	if !strings.Contains(got[0], "connected") {
		t.Fatal("status is not live")
	}
	pids, err := Down()
	if err != nil || len(pids) != 1 || downs.Load() != 1 {
		t.Fatalf("down: %v %v, %d calls", pids, err, downs.Load())
	}
	s.Close()
	if got, _ := Query(); len(got) != 0 {
		t.Fatalf("closed server still listed: %q", got)
	}
	// A stale socket file (crashed process) is cleaned up.
	d, _ := Dir()
	stale := filepath.Join(d, "status-999999.sock")
	os.WriteFile(stale, nil, 0o600)
	Query()
	if _, err := os.Stat(stale); err == nil {
		t.Fatal("stale socket file not removed")
	}
}

func TestPathTooLong(t *testing.T) {
	long := filepath.Join(shortTempDir(t), strings.Repeat("d", 120))
	t.Setenv("XDG_RUNTIME_DIR", long)
	t.Setenv("LOCALAPPDATA", long)
	if _, err := Serve(func() string { return "" }, nil); !errors.Is(err, ErrPathTooLong) {
		t.Fatalf("got %v, want ErrPathTooLong", err)
	}
}
