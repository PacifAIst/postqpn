// SPDX-License-Identifier: MIT

package session

import "github.com/PacifAIst/postqpn/internal/qr"

// printQR draws an invite code or complete link as a QR code under it, for
// the Android app's "Scan QR" button. Only with FlowOptions.QR and a
// UTF-8 console (the half-block characters need it); a code that cannot be
// drawn is skipped silently, the text above it still works.
func printQR(o FlowOptions, text string) {
	if !o.QR || o.Out.ASCII() {
		return
	}
	lines, err := qr.Lines(text)
	if err != nil {
		return
	}
	o.Out.Info("Or scan it with the PostQPN app (Scan QR). If the code looks broken, make this window wider (about %d columns):", len([]rune(lines[0]))+2)
	for _, l := range lines {
		o.Out.Info("%s", l)
	}
	o.Out.Info("")
}
