// SPDX-License-Identifier: AGPL-3.0-only

package ctrl

import (
	"testing"
	"time"
)

// FuzzControlParser exercises the receive path. In raw mode the input is one
// datagram (almost always rejected at authentication, which checks the
// header parser and the AEAD guard). In authenticated mode the input is a
// script of packets that are correctly sealed with the sender's keys but have
// arbitrary type, flags, epoch slot and plaintext, so the fuzzer reaches the
// fragment reassembly and body-size checks that only authenticated input can.
// Property: nothing panics, and every complete message has a legal size.
func FuzzControlParser(f *testing.F) {
	v := loadVectors(f)
	for _, p := range v.Packets {
		for _, d := range p.Datagram {
			f.Add(append([]byte{0}, d...))
		}
	}
	f.Add([]byte{1, TypePumpPK, FlagFrag, 0, 6, 0, 0, 0, 0, 0, 2, 'a'})
	f.Add([]byte{1, TypePing, 0, 0, 18, 1, 2, 3})

	i2r, r2i := keysFor(f, v, 0)
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) == 0 {
			return
		}
		now := time.Unix(1795392000, 0)
		rx := NewChannel(false, 0, &i2r, &r2i)
		check := func(m Message, complete bool, err error) {
			if err == nil && complete {
				if cerr := CheckBodySize(m.Type, m.Body); cerr != nil {
					t.Fatalf("accepted message with illegal size: type %x len %d", m.Type, len(m.Body))
				}
			}
		}
		if data[0]&1 == 0 {
			check(rx.Open(data[1:], now))
			return
		}
		tx := NewKeySet(0, true, &i2r, &r2i)
		script := data[1:]
		for len(script) >= 3 {
			typ, flags, n := script[0], script[1], int(script[2])
			script = script[3:]
			n = min(n*5, len(script))
			pt := script[:n]
			script = script[n:]
			d, err := tx.sealOne(typ, flags, pt)
			if err != nil {
				return
			}
			check(rx.Open(d, now))
			now = now.Add(time.Second)
		}
	})
}
