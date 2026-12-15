// SPDX-License-Identifier: MIT

package mobile

import (
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/PacifAIst/postqpn/internal/qr"
)

// picture renders a QR matrix as luminance bytes, px pixels per module,
// inside a margin of the given grey, optionally inverted and with noise, as
// a rough stand-in for a photo of a screen.
func picture(m [][]bool, px, margin int, invert bool, noise int, rng *rand.Rand) (int, int, []byte) {
	n := len(m)
	w := n*px + 2*margin
	lum := make([]byte, w*w)
	for y := 0; y < w; y++ {
		for x := 0; x < w; x++ {
			v := 128 // the margin: neither black nor white
			mx, my := (x-margin)/px, (y-margin)/px
			if x >= margin && y >= margin && mx < n && my < n {
				dark := m[my][mx]
				if invert {
					dark = !dark
				}
				v = 235
				if dark {
					v = 25
				}
			}
			if noise > 0 {
				v += rng.IntN(2*noise+1) - noise
			}
			lum[y*w+x] = byte(min(255, max(0, v)))
		}
	}
	return w, w, lum
}

// TestDecodeQR: a full-size text invite (about 800 characters, as postqpn
// invite --text prints it) drawn by package qr reads back exactly, also
// inverted (light modules on dark, as on a terminal) and with noise.
func TestDecodeQR(t *testing.T) {
	invite := "PQN1-" + strings.Repeat("Ab3_xY9-qZ", 70) + "." + strings.Repeat("ABCDEFGHIJKLMNOPQRSTUVWXYZ", 2)
	if len(invite) < 750 {
		t.Fatalf("test invite too short: %d", len(invite))
	}
	m, err := qr.Matrix(invite)
	if err != nil {
		t.Fatal(err)
	}
	rng := rand.New(rand.NewPCG(1, 2))
	for _, tc := range []struct {
		name   string
		invert bool
		noise  int
	}{
		{"printed", false, 0},
		{"terminal (inverted)", true, 0},
		{"terminal with noise", true, 30},
	} {
		w, h, lum := picture(m, 4, 40, tc.invert, tc.noise, rng)
		if got := DecodeQR(w, h, lum); got != invite {
			t.Errorf("%s: decoded %d characters, want the %d-character invite", tc.name, len(got), len(invite))
		}
	}
	if got := DecodeQR(10, 10, make([]byte, 100)); got != "" {
		t.Errorf("an empty picture decoded to %q", got)
	}
	if got := DecodeQR(10, 10, make([]byte, 5)); got != "" {
		t.Error("a short buffer must not decode")
	}
}
