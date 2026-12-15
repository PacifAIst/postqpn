// SPDX-License-Identifier: MIT

package main

import (
	"image"
	"image/color"
	"math"
)

// The PostQPN logo (assets/logo.svg), drawn in Go so that the tray needs no
// image files: a rounded square with a ring, a centre dot and a tail with a
// dot, in a 108-unit square. Connected it is navy and teal; otherwise grey,
// so the tray icon shows the state at a glance.
var (
	navy  = color.RGBA{0x0B, 0x3D, 0x5C, 0xFF}
	teal  = color.RGBA{0x5F, 0xD3, 0xC6, 0xFF}
	white = color.RGBA{0xFF, 0xFF, 0xFF, 0xFF}
	slate = color.RGBA{0x6B, 0x76, 0x80, 0xFF}
	mist  = color.RGBA{0xC9, 0xD0, 0xD6, 0xFF}
)

// Logo renders the logo at size×size pixels, anti-aliased (4×4 samples per
// pixel). Outside the rounded square it is transparent.
func Logo(size int, connected bool) *image.RGBA {
	bg, accent := slate, mist
	if connected {
		bg, accent = navy, teal
	}
	return draw108(size, func(x, y float64) (color.RGBA, bool) { return logoAt(x, y, bg, accent) })
}

var (
	dotGreen = color.RGBA{0x2F, 0xBF, 0x71, 0xFF}
	dotRed   = color.RGBA{0xE5, 0x48, 0x4D, 0xFF}
	dotRim   = color.RGBA{0x06, 0x22, 0x33, 0xFF}
)

// TrayIcon is the logo with a status dot at the bottom right, green when
// connected and red otherwise, readable at the tray's 16 to 32 pixels.
func TrayIcon(size int, connected bool) *image.RGBA {
	bg, accent, dot := slate, mist, dotRed
	if connected {
		bg, accent, dot = navy, teal, dotGreen
	}
	return draw108(size, func(x, y float64) (color.RGBA, bool) {
		d := math.Hypot(x-82, y-82)
		switch {
		case d <= 21: // the dot
			return dot, true
		case d <= 27: // a dark rim that separates it from the logo
			return dotRim, true
		}
		return logoAt(x, y, bg, accent)
	})
}

// draw108 renders a picture given in the 108-unit square at size×size
// pixels, anti-aliased (4×4 samples per pixel); at points where at returns
// false it is transparent.
func draw108(size int, at func(x, y float64) (color.RGBA, bool)) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	const ss = 4
	scale := 108.0 / float64(size)
	for py := 0; py < size; py++ {
		for px := 0; px < size; px++ {
			var r, g, b, a float64
			for sy := 0; sy < ss; sy++ {
				for sx := 0; sx < ss; sx++ {
					x := (float64(px) + (float64(sx)+0.5)/ss) * scale
					y := (float64(py) + (float64(sy)+0.5)/ss) * scale
					c, ok := at(x, y)
					if !ok {
						continue
					}
					r += float64(c.R)
					g += float64(c.G)
					b += float64(c.B)
					a++
				}
			}
			if a == 0 {
				continue
			}
			n := float64(ss * ss)
			// Premultiplied, as image.RGBA stores it.
			img.SetRGBA(px, py, color.RGBA{
				R: uint8(math.Round(r / n)),
				G: uint8(math.Round(g / n)),
				B: uint8(math.Round(b / n)),
				A: uint8(math.Round(255 * a / n)),
			})
		}
	}
	return img
}

// logoAt is the logo's colour at (x, y) in the 108-unit square, and whether
// the point is inside the rounded square at all.
func logoAt(x, y float64, bg, accent color.RGBA) (color.RGBA, bool) {
	if !inRoundedSquare(x, y, 108, 24) {
		return color.RGBA{}, false
	}
	d := math.Hypot(x-50, y-50)
	switch {
	case d <= 5: // centre dot
		return accent, true
	case math.Hypot(x-69, y-69) <= 6: // the tail's dot
		return accent, true
	case d >= 12.5 && d <= 19.5: // the ring (radius 16, stroke 7)
		return white, true
	case segmentDist(x, y, 61.5, 61.5, 66, 66) <= 3.5: // the tail (stroke 7, round caps)
		return white, true
	}
	return bg, true
}

func inRoundedSquare(x, y, side, radius float64) bool {
	if x < 0 || y < 0 || x > side || y > side {
		return false
	}
	cx := math.Min(math.Max(x, radius), side-radius)
	cy := math.Min(math.Max(y, radius), side-radius)
	return math.Hypot(x-cx, y-cy) <= radius
}

// segmentDist is the distance from (x, y) to the segment (ax, ay)-(bx, by).
func segmentDist(x, y, ax, ay, bx, by float64) float64 {
	dx, dy := bx-ax, by-ay
	t := ((x-ax)*dx + (y-ay)*dy) / (dx*dx + dy*dy)
	t = math.Max(0, math.Min(1, t))
	return math.Hypot(x-(ax+t*dx), y-(ay+t*dy))
}
