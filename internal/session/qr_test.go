// SPDX-License-Identifier: MIT

package session

import (
	"bytes"
	"strings"
	"testing"

	"github.com/PacifAIst/postqpn/internal/ui"
)

// TestPrintQR: the QR code is drawn only when asked (the CLI asks only for
// a terminal) and only on a UTF-8 console.
func TestPrintQR(t *testing.T) {
	code := "PQN1-" + strings.Repeat("Ab3_xY9-qZ", 70) + ".ABCDEFGHIJKLMNOPQRSTUVWXYZ234567ABCDEFGHIJKLMNOPQRST"
	for _, tc := range []struct {
		name  string
		qr    bool
		ascii bool
		want  bool
	}{
		{"terminal", true, false, true},
		{"not asked (script, pipe, tests)", false, false, false},
		{"ASCII console", true, true, false},
	} {
		var b bytes.Buffer
		printQR(FlowOptions{QR: tc.qr, Out: ui.NewPrinterMode(&b, tc.ascii)}, code)
		got := strings.Contains(b.String(), "█")
		if got != tc.want {
			t.Errorf("%s: QR drawn %v, want %v", tc.name, got, tc.want)
		}
		if tc.want && !strings.Contains(b.String(), "Scan QR") {
			t.Errorf("%s: no hint to scan it with the app", tc.name)
		}
	}
}
