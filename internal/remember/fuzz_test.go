// SPDX-License-Identifier: MIT

package remember

import (
	"bytes"
	"encoding/binary"
	"errors"
	"testing"
	"time"

	"golang.org/x/crypto/chacha20poly1305"
)

// FuzzResume covers what a server parses on its only persistent listener
// (postqpn serve, PROTOCOL.md 8.7), and what a client parses from it:
//
//   - any datagram as a RESUME and as a RESUMED (ResumeTag, OpenResume,
//     IsResumed, OpenResumed), which must never panic and must accept only
//     what was sealed with the key;
//
//   - authenticated messages with fuzzed plaintexts, which reach the checks
//     after the AEAD (flags byte, timestamp and clock skew, port 0);
//
//   - the server's lookup of the tag among device records (FindByTag).
//
//     go test ./internal/remember -run '^$' -fuzz '^FuzzResume$' -fuzztime 5m
func FuzzResume(f *testing.F) {
	var wg1, th0 Key
	wg1[0], th0[0] = 1, 2
	_, k := Initial(&wg1, &th0)
	now := time.Unix(1_800_000_000, 0)
	req, _ := SealResume(&k, now, [32]byte{3})
	resp, _ := SealResumed(&k, req, [32]byte{4}, 40123)
	f.Add(req.Frame(), []byte{})
	f.Add(resp.Frame(), []byte{1, 2, 3})
	f.Add([]byte{MsgType, OpResume}, bytes.Repeat([]byte{0}, 41))
	f.Add(bytes.Repeat([]byte{0xff}, ResumeSize), bytes.Repeat([]byte{0xff}, 41))

	other := Next(&k, &Key{9})
	devs := []*Device{
		{ID: ID{1}, Cur: other},
		{ID: ID{2}, Cur: k, Next: []Key{Next(&k, &Key{1})}, Retired: []Key{{7}}},
	}

	f.Fuzz(func(t *testing.T, d, pt []byte) {
		// 1. Any datagram, as both messages.
		tag, okTag := ResumeTag(d)
		r, err := OpenResume(&k, d, now)
		if err == nil {
			if !okTag || !bytes.Equal(d, r.Frame()) || r.Tag != tag || tag != TagOf(&k) {
				t.Fatal("OpenResume accepted a datagram that is not a RESUME under this key")
			}
		} else if !errors.Is(err, ErrMalformed) && !errors.Is(err, ErrAuth) && !errors.Is(err, ErrSkew) {
			t.Fatalf("OpenResume: unexpected error %v", err)
		}
		if okTag {
			FindByTag(devs, tag) // must not panic
		}
		if rs, err := OpenResumed(&k, req, d); err == nil {
			if !IsResumed(d) || rs.Port == 0 || !bytes.Equal(d, rs.Frame()) {
				t.Fatal("OpenResumed accepted something that is not a valid RESUMED")
			}
		}

		// 2. Authenticated RESUMEs and RESUMEDs with fuzzed plaintexts reach
		// the checks behind the AEAD.
		aead, err := chacha20poly1305.NewX(aeadKey(&k))
		if err != nil {
			t.Fatal(err)
		}
		body := make([]byte, 41)
		copy(body, pt)
		var nonce [NonceSize]byte
		copy(nonce[:], d)
		tg := TagOf(&k)
		hdr := append(append([]byte{MsgType, OpResume}, tg[:]...), nonce[:]...)
		frame := aead.Seal(bytes.Clone(hdr), nonce[:], body, hdr)
		got, err := OpenResume(&k, frame, now)
		ts := time.Unix(int64(binary.LittleEndian.Uint64(body[:8])), 0)
		skewed := now.Sub(ts) > MaxSkew || now.Sub(ts) < -MaxSkew
		switch {
		case body[40] != 0:
			if !errors.Is(err, ErrMalformed) {
				t.Fatalf("a non-zero flags byte was accepted: %v", err)
			}
		case skewed:
			if !errors.Is(err, ErrSkew) {
				t.Fatalf("a timestamp outside the skew was accepted: %v", err)
			}
		case err != nil:
			t.Fatalf("a valid authenticated RESUME was refused: %v", err)
		case !bytes.Equal(got.WG[:], body[8:40]) || got.Nonce != nonce:
			t.Fatal("OpenResume returned other fields than were sealed")
		}

		rbody := make([]byte, 35)
		copy(rbody, pt)
		var sn [NonceSize]byte
		copy(sn[:], pt)
		rhdr := append(append([]byte{MsgType, OpResumed}, req.Nonce[:]...), sn[:]...)
		rframe := aead.Seal(bytes.Clone(rhdr), sn[:], rbody, rhdr)
		rs, err := OpenResumed(&k, req, rframe)
		port := binary.LittleEndian.Uint16(rbody[32:34])
		switch {
		case rbody[34] != 0 || port == 0:
			if !errors.Is(err, ErrMalformed) {
				t.Fatalf("a bad flags byte or port 0 was accepted: %v", err)
			}
		case err != nil:
			t.Fatalf("a valid authenticated RESUMED was refused: %v", err)
		case rs.Port != port || !bytes.Equal(rs.WG[:], rbody[:32]) || rs.Nonce != sn:
			t.Fatal("OpenResumed returned other fields than were sealed")
		}
	})
}
