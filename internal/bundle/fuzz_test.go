// SPDX-License-Identifier: MIT

package bundle_test

import (
	"bytes"
	"testing"
	"time"

	"github.com/PacifAIst/postqpn/internal/bundle"
	"golang.org/x/crypto/chacha20poly1305"
)

// FuzzBundleParser feeds arbitrary input to every bundle parser. The first
// byte selects the entry point. The plaintext parsers are also reached
// through a correctly encrypted frame, so the fuzzer explores the parser
// behind the AEAD instead of stopping at authentication.
// Property: nothing panics, and anything accepted re-encodes to the same
// plaintext.
func FuzzBundleParser(f *testing.F) {
	v := loadVectors(f)
	f.Add(append([]byte{0}, v.Invite.Plaintext...))
	f.Add(append([]byte{1}, v.Reply.Plaintext...))
	f.Add(append([]byte{2}, v.Invite.Text...))
	f.Add(append([]byte{3}, v.Reply.Text...))
	f.Add(append([]byte{4}, v.Link.Link...))
	f.Add(append([]byte{5}, v.Invite.Frame...))
	for _, n := range v.Negative {
		f.Add(append([]byte{5}, n.Frame...))
	}
	key := [32]byte(v.KA2B)
	now := time.Unix(v.Invite.Created+30, 0)
	aead, _ := chacha20poly1305.NewX(key[:])

	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) == 0 {
			return
		}
		mode, in := data[0]%7, data[1:]
		opts := bundle.Options{AllowLoopback: data[0]&0x80 != 0}
		switch mode {
		case 0:
			if inv, err := bundle.UnmarshalInvite(in, opts); err == nil {
				pt, err := bundle.MarshalInvite(inv, opts)
				if err == nil && !bytes.Equal(pt, in) {
					t.Fatalf("invite does not round-trip")
				}
			}
		case 1:
			if r, err := bundle.UnmarshalReply(in, opts); err == nil {
				pt, err := bundle.MarshalReply(r, opts)
				if err == nil && !bytes.Equal(pt, in) {
					t.Fatalf("reply does not round-trip")
				}
			}
		// Modes 2-4 also check FindCode: its result is part of the input, and
		// a code or link that parses on its own parses the same after it.
		case 2:
			found := bundle.FindCode(string(in))
			f1, s1, err1 := bundle.ParseInviteText(string(in))
			f2, s2, err2 := bundle.ParseInviteText(found)
			if !bytes.Contains(in, []byte(found)) || err1 == nil && (err2 != nil || !bytes.Equal(f1, f2) || s1 != s2) {
				t.Fatalf("FindCode changed a valid invite code: %q", found)
			}
		case 3:
			found := bundle.FindCode(string(in))
			r1, err1 := bundle.ParseReplyText(string(in))
			r2, err2 := bundle.ParseReplyText(found)
			if !bytes.Contains(in, []byte(found)) || err1 == nil && (err2 != nil || !bytes.Equal(r1, r2)) {
				t.Fatalf("FindCode changed a valid reply code: %q", found)
			}
		case 4:
			found := bundle.FindCode(string(in))
			u, s1, err := bundle.ParseLink(string(in))
			if err == nil && bytes.ContainsRune([]byte(u), '#') {
				t.Fatalf("fetch URL keeps a fragment: %q", u)
			}
			if u2, s2, err2 := bundle.ParseLink(found); !bytes.Contains(in, []byte(found)) || err == nil && (err2 != nil || u2 != u || s2 != s1) {
				t.Fatalf("FindCode changed a valid link: %q", found)
			}
		case 5:
			_, _, _ = bundle.OpenInvite(&key, in, now, opts)
		case 6:
			// A validly encrypted invite frame around arbitrary plaintext.
			pt := make([]byte, bundle.InvitePTSize)
			copy(pt, in)
			nonce := make([]byte, bundle.NonceSize)
			hdr := []byte{'P', 'Q', 'N', '1', bundle.Version, bundle.KindInvite}
			frame := aead.Seal(append(append([]byte{}, hdr...), nonce...), nonce, pt, hdr)
			_, _, _ = bundle.OpenInvite(&key, frame, now, opts)
		}
	})
}
