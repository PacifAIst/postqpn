// SPDX-License-Identifier: MIT

package main

import (
	"bytes"
	"flag"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

var update = flag.Bool("update", false, "rewrite winres/icon.png from Logo")

// TestIconFile: the executable's icon (winres/icon.png, embedded by
// go-winres) is the logo the tray draws. go test -run TestIconFile -update
// rewrites it after a change to Logo.
func TestIconFile(t *testing.T) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, Logo(256, true)); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join("winres", "icon.png")
	if *update {
		if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, buf.Bytes()) {
		t.Fatal("winres/icon.png differs from Logo(256, true): run go test -run TestIconFile -update")
	}
}
