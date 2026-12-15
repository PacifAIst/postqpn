// SPDX-License-Identifier: MIT

// Package qr draws text as a QR code in a terminal, so that the Android app
// can scan an invite from the server's window instead of copying it. Only
// the encoder is here (rsc.io/qr: small, no dependencies); the app's
// decoder (gozxing) lives in package mobile, so the command line carries
// no QR reader.
package qr

import (
	"errors"
	"strings"

	"rsc.io/qr"
)

// Quiet is the quiet zone around the code, in modules. The standard asks
// for 4; 2 keeps a full text invite (a version 20 code, 97 modules) at 101
// terminal columns, and scanners read it.
const Quiet = 2

// Matrix is the code's modules, true for dark, with the quiet zone.
func Matrix(text string) ([][]bool, error) {
	if text == "" {
		return nil, errors.New("qr: empty text")
	}
	code, err := qr.Encode(text, qr.L)
	if err != nil {
		return nil, err
	}
	n := code.Size + 2*Quiet
	out := make([][]bool, n)
	for y := range out {
		out[y] = make([]bool, n)
		for x := range out[y] {
			out[y][x] = code.Black(x-Quiet, y-Quiet) // false outside the code: the quiet zone
		}
	}
	return out, nil
}

// Lines draws the code with half-block characters, two modules per text
// row, which keeps the modules square in a terminal. Terminals mostly show
// light text on a dark background, so the light modules are the drawn
// ones: on such a terminal the code appears with dark modules on light, as
// scanners expect (the app's reader also accepts the inverse).
func Lines(text string) ([]string, error) {
	m, err := Matrix(text)
	if err != nil {
		return nil, err
	}
	var lines []string
	for y := 0; y < len(m); y += 2 {
		var b strings.Builder
		for x := range m[y] {
			top := !m[y][x]
			bottom := y+1 < len(m) && !m[y+1][x] // past the last row: dark (blank)
			switch {
			case top && bottom:
				b.WriteString("█")
			case top:
				b.WriteString("▀")
			case bottom:
				b.WriteString("▄")
			default:
				b.WriteString(" ")
			}
		}
		lines = append(lines, b.String())
	}
	return lines, nil
}
