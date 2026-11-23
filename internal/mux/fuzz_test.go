// SPDX-License-Identifier: AGPL-3.0-only

package mux

import (
	"net/netip"
	"testing"

	"golang.zx2c4.com/wireguard/conn"
)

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

// FuzzBindHandover drives the early-datagram buffer and the bind through any
// order of hold / Open / Activate / Close / receive. Invariants: at most
// earlyMax datagrams held; WireGuard datagrams are delivered only while the
// bind is open AND activated (wireguard-go drops initiations for peers that
// are not running yet); nothing stays held once delivery is possible; Close
// empties the queue.
func FuzzBindHandover(f *testing.F) {
	f.Add([]byte{0, 0, 1, 2, 4, 3, 0, 1, 4})
	f.Add([]byte{2, 0, 0, 0, 1, 4, 3, 1, 4})
	f.Fuzz(func(t *testing.T, ops []byte) {
		m, err := Listen(Options{Loopback: true})
		if err != nil {
			t.Skip("no loopback socket")
		}
		defer m.Close()
		b := m.Bind()
		var recv func([][]byte, []int, []conn.Endpoint) (int, error)
		open := false
		bufs := [][]byte{make([]byte, 64), make([]byte, 64)}
		for i, op := range ops {
			switch op % 5 {
			case 0:
				pkt := Packet{Data: []byte{1, 0, 0, 0, byte(i)}, From: netip.MustParseAddrPort("127.0.0.1:9")}
				if m.wgOpen.Load() {
					select {
					case m.wg <- pkt:
					default:
					}
				} else {
					m.holdEarly(pkt)
				}
			case 1:
				if fns, _, err := b.Open(0); err == nil {
					recv, open = fns[0], true
				} else if !open {
					t.Fatal("Open failed on a closed bind")
				}
			case 2:
				b.Activate()
			case 3:
				b.Close()
				open = false
				if len(m.wg) != 0 {
					t.Fatal("queue not emptied by Close")
				}
			case 4:
				if open && len(m.wg) > 0 {
					if n, err := recv(bufs, make([]int, 2), make([]conn.Endpoint, 2)); err != nil || n == 0 {
						t.Fatalf("receive: %d %v", n, err)
					}
				}
			}
			m.earlyMu.Lock()
			held := len(m.early)
			m.earlyMu.Unlock()
			b.mu.Lock()
			activated := b.activated
			b.mu.Unlock()
			if held > earlyMax {
				t.Fatal("early buffer over its bound")
			}
			if m.wgOpen.Load() != (open && activated) {
				t.Fatalf("delivery state wrong: wgOpen=%v open=%v activated=%v", m.wgOpen.Load(), open, activated)
			}
			if open && activated && held != 0 {
				t.Fatal("datagrams still held although delivery is possible")
			}
		}
	})
}
