// SPDX-License-Identifier: MIT

package qr

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// TestLines: a full text invite fits in 101 columns (version 20 plus the
// quiet zone), every line has the same width, and the quiet zone is drawn
// light (blocks) all around.
func TestLines(t *testing.T) {
	invite := "PQN1-" + strings.Repeat("Ab3_xY9-qZ", 70) + "." + strings.Repeat("ABCDEFGHIJKLMNOPQRSTUVWXYZ", 2)
	lines, err := Lines(invite)
	if err != nil {
		t.Fatal(err)
	}
	width := utf8.RuneCountInString(lines[0])
	if width > 101 {
		t.Fatalf("%d columns, want at most 101", width)
	}
	if len(lines) != (width+1)/2 {
		t.Fatalf("%d lines for %d columns", len(lines), width)
	}
	for i, l := range lines {
		if utf8.RuneCountInString(l) != width {
			t.Fatalf("line %d: %d columns, want %d", i, utf8.RuneCountInString(l), width)
		}
		if !strings.HasPrefix(l, "██") && !strings.HasPrefix(l, "▀▀") {
			t.Fatalf("line %d does not start with the light quiet zone: %q", i, []rune(l)[:2])
		}
	}
	if lines[0] != strings.Repeat("█", width) {
		t.Fatal("the first line must be all quiet zone")
	}
	if _, err := Lines(""); err == nil {
		t.Fatal("empty text accepted")
	}

	// The drawing is exactly the code: read the half blocks back into
	// modules and compare (a block is light, a space dark).
	m, _ := Matrix(invite)
	for y, l := range lines {
		for x, r := range []rune(l) {
			top, bottom := r == '█' || r == '▀', r == '█' || r == '▄'
			if top == m[2*y][x] {
				t.Fatalf("row %d col %d: drawn light=%v, module dark=%v", 2*y, x, top, m[2*y][x])
			}
			if 2*y+1 < len(m) && bottom == m[2*y+1][x] {
				t.Fatalf("row %d col %d: drawn light=%v, module dark=%v", 2*y+1, x, bottom, m[2*y+1][x])
			}
		}
	}
}
