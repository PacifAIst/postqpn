// SPDX-License-Identifier: AGPL-3.0-only

package mux

import "testing"

// FuzzClassify: the classifier never panics and its classes never overlap
// (each datagram satisfies at most one class test).
func FuzzClassify(f *testing.F) {
	f.Add([]byte{1, 1, 0, 0, 0x21, 0x12, 0xa4, 0x42})
	f.Add([]byte{4, 0, 0, 0, 0x21, 0x12, 0xa4, 0x42})
	f.Add(append([]byte{0x52}, make([]byte, 40)...))
	f.Fuzz(func(t *testing.T, d []byte) {
		c := Classify(d)
		if c == ClassControl && (d[0] < 0x50 || d[0] > 0x5F) {
			t.Fatal("control class outside 0x50-0x5F")
		}
		if c == ClassSTUN && d[1] == 0 {
			t.Fatal("STUN class with a zero second byte would overlap WireGuard")
		}
	})
}
