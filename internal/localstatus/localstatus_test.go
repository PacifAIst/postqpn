// SPDX-License-Identifier: AGPL-3.0-only

package localstatus

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestServeAndQuery(t *testing.T) {
	t.Setenv("XDG_RUNTIME_DIR", t.TempDir())
	if d := t.TempDir(); os.Getenv("LOCALAPPDATA") != "" {
		t.Setenv("LOCALAPPDATA", d) // Windows: os.UserCacheDir
	}
	state := "State: waiting-pq\n"
	s, err := Serve(func() string { return state })
	if err != nil {
		t.Fatal(err)
	}
	got, err := Query()
	if err != nil || len(got) != 1 || !strings.Contains(got[0], "waiting-pq") {
		t.Fatalf("query: %v %q", err, got)
	}
	state = "State: connected\n"
	got, _ = Query()
	if !strings.Contains(got[0], "connected") {
		t.Fatal("status is not live")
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
