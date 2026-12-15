// SPDX-License-Identifier: MIT

package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSettings(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tray-settings.json")
	if got := LoadSettings(path); got != DefaultSettings() {
		t.Fatalf("missing file: %+v, want the defaults", got)
	}
	s := Settings{UseVPN: true, Remember: false, KillSwitch: false}
	if err := s.Save(path); err != nil {
		t.Fatal(err)
	}
	if got := LoadSettings(path); got != s {
		t.Fatalf("read back %+v, want %+v", got, s)
	}
	if err := os.WriteFile(path, []byte("{damaged"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := LoadSettings(path); got != DefaultSettings() {
		t.Fatalf("damaged file: %+v, want the defaults", got)
	}
}
