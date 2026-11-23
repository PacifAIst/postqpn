// SPDX-License-Identifier: AGPL-3.0-only

package bundle_test

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/netip"
	"os"
	"testing"
	"time"

	"github.com/PacifAIst/postqpn/internal/bundle"
)

type hexBytes []byte

func (h *hexBytes) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return err
	}
	v, err := hex.DecodeString(s)
	*h = v
	return err
}

type candJSON struct {
	Kind int    `json:"kind"`
	Addr string `json:"addr"`
}

type bundleJSON struct {
	Nonce      hexBytes   `json:"nonce"`
	SessionID  hexBytes   `json:"session_id"`
	Created    int64      `json:"created"`
	Expires    int64      `json:"expires"`
	WGPublic   hexBytes   `json:"wg_public"`
	NAT        int        `json:"nat_hint"`
	Flags      int        `json:"flags"`
	Candidates []candJSON `json:"candidates"`
	Plaintext  hexBytes   `json:"plaintext"`
	Frame      hexBytes   `json:"frame"`
	Text       string     `json:"text"`
}

type vectors struct {
	Secret     hexBytes   `json:"secret"`
	SecretText string     `json:"secret_text"`
	KA2B       hexBytes   `json:"k_a2b"`
	KB2A       hexBytes   `json:"k_b2a"`
	Invite     bundleJSON `json:"invite"`
	Reply      bundleJSON `json:"reply"`
	Link       struct {
		Folder       string   `json:"folder"`
		FileNameRand hexBytes `json:"file_name_random"`
		FileName     string   `json:"file_name"`
		Link         string   `json:"link"`
		FetchURL     string   `json:"fetch_url"`
	} `json:"link"`
	Negative []struct {
		Name  string   `json:"name"`
		Kind  string   `json:"kind"`
		Frame hexBytes `json:"frame"`
		Now   int64    `json:"now"`
		Error string   `json:"error"`
	} `json:"negative"`
}

func loadVectors(t testing.TB) vectors {
	t.Helper()
	b, err := os.ReadFile("../../testdata/vectors/bundle.json")
	if err != nil {
		t.Fatal(err)
	}
	var v vectors
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

type onceReader struct{ b []byte }

func (r *onceReader) Read(p []byte) (int, error) {
	n := copy(p, r.b)
	r.b = r.b[n:]
	return n, nil
}

func toCands(t *testing.T, cs []candJSON) []bundle.Candidate {
	out := make([]bundle.Candidate, 0, len(cs))
	for _, c := range cs {
		out = append(out, bundle.Candidate{Kind: bundle.CandKind(c.Kind), Addr: netip.MustParseAddrPort(c.Addr)})
	}
	return out
}

var errByName = map[string]error{
	"ErrFormat": bundle.ErrFormat, "ErrVersion": bundle.ErrVersion, "ErrKind": bundle.ErrKind,
	"ErrDecrypt": bundle.ErrDecrypt, "ErrInvalid": bundle.ErrInvalid, "ErrExpired": bundle.ErrExpired,
	"ErrNotYetValid": bundle.ErrNotYetValid, "ErrSession": bundle.ErrSession, "ErrUnsupported": bundle.ErrUnsupported,
}

func TestVectors(t *testing.T) {
	v := loadVectors(t)
	a2b, b2a := [32]byte(v.KA2B), [32]byte(v.KB2A)
	secret := [32]byte(v.Secret)

	inv := &bundle.Invite{
		SessionID: [16]byte(v.Invite.SessionID), Created: time.Unix(v.Invite.Created, 0), Expires: time.Unix(v.Invite.Expires, 0),
		WGPublic: [32]byte(v.Invite.WGPublic), NAT: bundle.NATHint(v.Invite.NAT), Flags: uint8(v.Invite.Flags),
		Candidates: toCands(t, v.Invite.Candidates),
	}
	frame, pt, err := bundle.SealInvite(&a2b, inv, &onceReader{v.Invite.Nonce}, bundle.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(frame, v.Invite.Frame) || !bytes.Equal(pt, v.Invite.Plaintext) {
		t.Fatal("invite frame or plaintext differs from the vector")
	}
	now := time.Unix(v.Invite.Created+30, 0)
	got, gotPT, err := bundle.OpenInvite(&a2b, v.Invite.Frame, now, bundle.Options{})
	if err != nil || !bytes.Equal(gotPT, v.Invite.Plaintext) || got.SessionID != inv.SessionID || len(got.Candidates) != 3 {
		t.Fatalf("open invite: %v", err)
	}
	if bundle.InviteText(frame, &secret) != v.Invite.Text || bundle.EncodeSecret(&secret) != v.SecretText {
		t.Fatal("text invite differs")
	}
	f2, s2, err := bundle.ParseInviteText(v.Invite.Text)
	if err != nil || !bytes.Equal(f2, frame) || s2 != secret {
		t.Fatalf("parse text invite: %v", err)
	}

	rep := &bundle.Reply{
		SessionID: [16]byte(v.Reply.SessionID), Created: time.Unix(v.Reply.Created, 0),
		WGPublic: [32]byte(v.Reply.WGPublic), NAT: bundle.NATHint(v.Reply.NAT), Flags: uint8(v.Reply.Flags),
		Candidates: toCands(t, v.Reply.Candidates),
	}
	rframe, rpt, err := bundle.SealReply(&b2a, rep, &onceReader{v.Reply.Nonce}, bundle.Options{})
	if err != nil || !bytes.Equal(rframe, v.Reply.Frame) || !bytes.Equal(rpt, v.Reply.Plaintext) {
		t.Fatalf("reply frame differs: %v", err)
	}
	if _, _, err := bundle.OpenReply(&b2a, v.Reply.Frame, inv, now, bundle.Options{}); err != nil {
		t.Fatal(err)
	}
	if bundle.ReplyText(rframe) != v.Reply.Text {
		t.Fatal("reply text differs")
	}

	name, err := bundle.NewFileName(&onceReader{v.Link.FileNameRand})
	if err != nil || name != v.Link.FileName {
		t.Fatalf("file name %q", name)
	}
	link, err := bundle.Link(v.Link.Folder, name, &secret)
	if err != nil || link != v.Link.Link {
		t.Fatalf("link %q", link)
	}
	fetch, s3, err := bundle.ParseLink(link)
	if err != nil || fetch != v.Link.FetchURL || s3 != secret {
		t.Fatalf("parse link: %q %v", fetch, err)
	}

	for _, n := range v.Negative {
		t.Run(n.Name, func(t *testing.T) {
			want := errByName[n.Error]
			if want == nil {
				t.Fatalf("unknown error name %q", n.Error)
			}
			now := time.Unix(n.Now, 0)
			var err error
			if n.Kind == "invite" {
				_, _, err = bundle.OpenInvite(&a2b, n.Frame, now, bundle.Options{})
			} else {
				_, _, err = bundle.OpenReply(&b2a, n.Frame, inv, now, bundle.Options{})
			}
			if !errors.Is(err, want) {
				t.Fatalf("got %v, want %v", err, want)
			}
		})
	}
}
