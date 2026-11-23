// SPDX-License-Identifier: AGPL-3.0-only

package ui

import (
	"bytes"
	"strings"
	"testing"
)

func TestRedact(t *testing.T) {
	secret := strings.Repeat("ABCDEFGH", 6) + "ABCD"
	in := []string{
		"   https://mysite.example/pq/invite-abcdefghij.pqn#k=" + secret,
		"  PQN1-UFFOMQEBwMHCw8TFxsfIycrLzM3Oz9DR0tP." + secret,
		"  PQR1-UFFOMQEC4OHi4-Tl5ufo6err7O3u7_Dx8vP",
		"  stun.l.google.com:19302 (IPv4) says your public address is 203.0.113.7:40001",
		"  peer at [2001:db8::5]:51820 and 2001:db8::5",
		"✔ Direct path found (UDP, IPv4).",
		"✔ Tunnel up on pqn0: this device is 10.77.0.1, your peer is 10.77.0.2.",
		"✔ Safety number: 740 819. Compare it with your peer by phone",
		"  LAN 192.168.1.20 and CGNAT 100.64.3.4 stay",
	}
	var buf bytes.Buffer
	w := NewRedactingWriter(&buf)
	for _, l := range in {
		w.Write([]byte(l + "\n"))
	}
	out := buf.String()
	for _, leak := range []string{secret, "mysite.example", "UFFOMQEB", "203.0.113.7", "2001:db8::5"} {
		if strings.Contains(out, leak) {
			t.Fatalf("leaked %q:\n%s", leak, out)
		}
	}
	for _, keep := range []string{"10.77.0.1", "740 819", "Direct path found (UDP, IPv4)", "192.168.1.20", "100.64.3.4", "stun.l.google.com:19302", "[your-domain]/pq/invite-abcdefghij.pqn#k=[redacted]"} {
		if !strings.Contains(out, keep) {
			t.Fatalf("lost %q:\n%s", keep, out)
		}
	}
}
