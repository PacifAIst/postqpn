// SPDX-License-Identifier: MIT

package main

import (
	"io"
	"os"
)

// isTerminal reports whether w is a terminal (a console window, or an SSH
// session with a terminal such as PuTTY's), not a pipe or a file. Output
// meant only for people (the invite's QR code) is printed only there.
func isTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	fi, err := f.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}
