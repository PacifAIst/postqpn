// SPDX-License-Identifier: MIT

package main

import (
	"image"
	"image/color"
	"math"
)

// The tray window's shapes (buttons, switches, the status ring) are drawn
// here in Go, anti-aliased, and only copied to the screen by the Windows
// code: GDI's own rounded rectangles and ellipses have jagged edges. Every
// image is opaque, already on its background colour.

// Palette: the deep sea of the logo's navy, with its teal as the one accent
// (the colours only the Windows window uses are in widgets_windows.go).
var (
	cAbyss  = color.RGBA{0x07, 0x26, 0x37, 0xFF} // window background
	cCard   = color.RGBA{0x0E, 0x3A, 0x57, 0xFF} // status and settings cards
	cRaised = color.RGBA{0x16, 0x4E, 0x70, 0xFF} // secondary buttons
	cFoam   = color.RGBA{0xEA, 0xF6, 0xF8, 0xFF} // text
	cMist   = color.RGBA{0x9F, 0xC0, 0xCC, 0xFF} // secondary text
	cTealHi = color.RGBA{0x84, 0xE2, 0xD7, 0xFF}
	cTealLo = color.RGBA{0x46, 0xB8, 0xAB, 0xFF}
	cAmber  = color.RGBA{0xF2, 0xB8, 0x4B, 0xFF} // reconnecting
	cOff    = color.RGBA{0x2A, 0x58, 0x73, 0xFF} // switch track, off
)

// shape is a filled area: inside reports whether a point (in pixels, at
// pixel centres plus sub-sample offsets) belongs to it.
type shape struct {
	inside func(x, y float64) bool
	c      color.RGBA
}

// render draws shapes over bg, later shapes on top, 4×4 samples per pixel.
func render(w, h int, bg color.RGBA, shapes ...shape) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	const ss = 4
	for py := 0; py < h; py++ {
		for px := 0; px < w; px++ {
			var r, g, b float64
			for sy := 0; sy < ss; sy++ {
				for sx := 0; sx < ss; sx++ {
					x := float64(px) + (float64(sx)+0.5)/ss
					y := float64(py) + (float64(sy)+0.5)/ss
					c := bg
					for _, s := range shapes {
						if s.inside(x, y) {
							c = s.c
						}
					}
					r += float64(c.R)
					g += float64(c.G)
					b += float64(c.B)
				}
			}
			n := float64(ss * ss)
			img.SetRGBA(px, py, color.RGBA{uint8(math.Round(r / n)), uint8(math.Round(g / n)), uint8(math.Round(b / n)), 0xFF})
		}
	}
	return img
}

func roundRect(x0, y0, w, h, radius float64) func(x, y float64) bool {
	radius = math.Min(radius, math.Min(w, h)/2)
	return func(x, y float64) bool {
		if x < x0 || y < y0 || x > x0+w || y > y0+h {
			return false
		}
		cx := math.Min(math.Max(x, x0+radius), x0+w-radius)
		cy := math.Min(math.Max(y, y0+radius), y0+h-radius)
		return math.Hypot(x-cx, y-cy) <= radius
	}
}

func disc(cx, cy, r float64) func(x, y float64) bool {
	return func(x, y float64) bool { return math.Hypot(x-cx, y-cy) <= r }
}

func annulus(cx, cy, r0, r1 float64) func(x, y float64) bool {
	return func(x, y float64) bool {
		d := math.Hypot(x-cx, y-cy)
		return d >= r0 && d <= r1
	}
}

// pillImage is a button: a rounded rectangle of fill on bg, with a ring of
// focus colour (width fw pixels) when fw > 0.
func pillImage(w, h int, radius float64, bg, fill, focus color.RGBA, fw float64) *image.RGBA {
	fw2 := fw
	shapes := []shape{}
	if fw > 0 {
		shapes = append(shapes, shape{roundRect(0, 0, float64(w), float64(h), radius), focus})
	}
	shapes = append(shapes, shape{roundRect(fw2, fw2, float64(w)-2*fw2, float64(h)-2*fw2, radius-fw2), fill})
	return render(w, h, bg, shapes...)
}

// switchImage is a toggle switch of w×h pixels: a rounded track with the
// knob at the right (on) or the left (off).
func switchImage(w, h int, bg, track, knob color.RGBA, on bool) *image.RGBA {
	fw, fh := float64(w), float64(h)
	pad := fh * 0.14
	kr := fh/2 - pad
	kx := pad + kr
	if on {
		kx = fw - pad - kr
	}
	return render(w, h, bg,
		shape{roundRect(0, 0, fw, fh, fh/2), track},
		shape{disc(kx, fh/2, kr), knob},
	)
}

// ringImage is the status mark, the logo's ring and centre dot: a ring of
// ringC around a dot, on bg.
func ringImage(size int, bg, ringC, dot color.RGBA) *image.RGBA {
	s := float64(size)
	c := s / 2
	return render(size, size, bg,
		shape{annulus(c, c, s*0.30, s*0.44), ringC},
		shape{disc(c, c, s*0.13), dot},
	)
}
