// SPDX-License-Identifier: MIT

package main

import (
	"image/color"
	"testing"
)

// TestArt: the shapes land where the window code expects them: background
// in the corners, fill in the middle, edges blended (anti-aliased).
func TestArt(t *testing.T) {
	p := pillImage(120, 36, 18, cAbyss, cTealHi, cFoam, 0)
	if p.RGBAAt(0, 0) != cAbyss || p.RGBAAt(60, 18) != cTealHi {
		t.Fatalf("pill: corner %v, middle %v", p.RGBAAt(0, 0), p.RGBAAt(60, 18))
	}
	edge := p.RGBAAt(2, 8) // on the rounded corner's curve: a blend
	if edge == cAbyss || edge == cTealHi {
		t.Fatalf("pill corner not anti-aliased: %v", edge)
	}
	f := pillImage(120, 36, 18, cAbyss, cRaised, cFoam, 2)
	if f.RGBAAt(60, 0) != cFoam || f.RGBAAt(60, 18) != cRaised {
		t.Fatalf("focus ring: top %v, middle %v", f.RGBAAt(60, 0), f.RGBAAt(60, 18))
	}

	on := switchImage(44, 24, cCard, cTealLo, cFoam, true)
	off := switchImage(44, 24, cCard, cOff, cMist, false)
	if on.RGBAAt(32, 12) != cFoam || off.RGBAAt(12, 12) != cMist {
		t.Fatalf("switch knobs: on %v, off %v", on.RGBAAt(32, 12), off.RGBAAt(12, 12))
	}
	if on.RGBAAt(10, 12) != cTealLo || off.RGBAAt(32, 12) != cOff {
		t.Fatalf("switch tracks: on %v, off %v", on.RGBAAt(10, 12), off.RGBAAt(32, 12))
	}

	r := ringImage(100, cCard, cAmber, cFoam)
	for _, c := range []struct {
		x, y int
		want color.RGBA
	}{{50, 50, cFoam}, {50, 13, cAmber}, {50, 24, cCard}, {1, 1, cCard}} {
		if got := r.RGBAAt(c.x, c.y); got != c.want {
			t.Fatalf("ring at (%d,%d): %v, want %v", c.x, c.y, got, c.want)
		}
	}
}
