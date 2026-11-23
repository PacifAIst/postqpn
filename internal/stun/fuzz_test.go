// SPDX-License-Identifier: AGPL-3.0-only

package stun

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"testing"
)

// FuzzSTUNParser: arbitrary datagrams must never panic the classifier or the
// parser, and anything accepted must have passed the classifier and carry a
// valid address.
func FuzzSTUNParser(f *testing.F) {
	for _, r := range loadRFC(f).Responses {
		msg, _ := hex.DecodeString(r.Message)
		f.Add(msg)
	}
	var id [12]byte
	f.Add(NewRequest(id))
	f.Add(build(typeBindingErr, id, attr(0x0009, []byte{0, 0, 4, 0})))
	f.Fuzz(func(t *testing.T, d []byte) {
		// Make the fuzzer's job easier: often force a valid header so it
		// explores the attribute parser.
		d = bytes.Clone(d) // the fuzz engine owns the input
		if len(d) >= HeaderSize && d[0]&0x80 != 0 {
			binary.BigEndian.PutUint16(d[0:2], typeBindingOK)
			binary.BigEndian.PutUint16(d[2:4], uint16(len(d)-HeaderSize))
			binary.BigEndian.PutUint32(d[4:8], MagicCookie)
		}
		r, err := ParseResponse(d)
		if err == nil && (!IsResponse(d) || !r.Mapped.IsValid()) {
			t.Fatal("accepted an invalid response")
		}
	})
}
