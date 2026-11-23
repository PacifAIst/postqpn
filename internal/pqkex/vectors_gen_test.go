// SPDX-License-Identifier: AGPL-3.0-only

package pqkex

import (
	"bytes"
	"net/netip"
	"testing"
	"time"

	"golang.org/x/crypto/chacha20poly1305"

	"github.com/PacifAIst/postqpn/internal/bundle"
	"github.com/PacifAIst/postqpn/internal/ctrl"
)

// The JSON shapes below are duplicated (on purpose) in the bundle and ctrl
// tests, which parse these files independently of this generator.

type candJSON struct {
	Kind int    `json:"kind"`
	Addr string `json:"addr"`
}

type bundleJSON struct {
	Nonce      Hex        `json:"nonce"`
	SessionID  Hex        `json:"session_id"`
	Created    int64      `json:"created"`
	Expires    int64      `json:"expires,omitempty"`
	WGPublic   Hex        `json:"wg_public"`
	NAT        int        `json:"nat_hint"`
	Flags      int        `json:"flags"`
	Candidates []candJSON `json:"candidates"`
	Plaintext  Hex        `json:"plaintext"`
	Frame      Hex        `json:"frame"`
	Text       string     `json:"text"`
}

type linkJSON struct {
	Folder       string `json:"folder"`
	FileNameRand Hex    `json:"file_name_random"`
	FileName     string `json:"file_name"`
	Link         string `json:"link"`
	FetchURL     string `json:"fetch_url"`
}

type negativeJSON struct {
	Name  string `json:"name"`
	Kind  string `json:"kind"` // "invite" or "reply"
	Frame Hex    `json:"frame"`
	Now   int64  `json:"now"`
	Error string `json:"error"`
}

type bundleVectors struct {
	Comment    string         `json:"comment"`
	Secret     Hex            `json:"secret"`
	SecretText string         `json:"secret_text"`
	KA2B       Hex            `json:"k_a2b"`
	KB2A       Hex            `json:"k_b2a"`
	Invite     bundleJSON     `json:"invite"`
	Reply      bundleJSON     `json:"reply"`
	Link       linkJSON       `json:"link"`
	Negative   []negativeJSON `json:"negative"`
}

func cands(cs []bundle.Candidate) []candJSON {
	out := make([]candJSON, 0, len(cs))
	for _, c := range cs {
		out = append(out, candJSON{Kind: int(c.Kind), Addr: c.Addr.String()})
	}
	return out
}

// resealRaw encrypts an arbitrary (possibly invalid) plaintext, to build
// negative vectors that only the parser can reject.
func resealRaw(t *testing.T, key *Key, kind byte, nonce, pt []byte) []byte {
	t.Helper()
	aead, err := chacha20poly1305.NewX(key[:])
	if err != nil {
		t.Fatal(err)
	}
	hdr := []byte{'P', 'Q', 'N', '1', bundle.Version, kind}
	frame := append(bytes.Clone(hdr), nonce...)
	return aead.Seal(frame, nonce, pt, hdr)
}

func writeBundleVectors(t *testing.T, secret Key, p *Pairing, inv *bundle.Invite, rep *bundle.Reply,
	invNonce, repNonce, invFrame, invPT, repFrame, repPT []byte) {
	nameRand := seq(0x21, 7)
	name, err := bundle.NewFileName(&fixedReader{nameRand})
	if err != nil {
		t.Fatal(err)
	}
	folder := "https://example.com/pq/"
	link, err := bundle.Link(folder, name, &secret)
	if err != nil {
		t.Fatal(err)
	}
	fetch, _, err := bundle.ParseLink(link)
	if err != nil {
		t.Fatal(err)
	}
	created, expires := inv.Created.Unix(), inv.Expires.Unix()
	now := created + 30

	mod := func(pt []byte, off int, val byte) []byte {
		b := bytes.Clone(pt)
		b[off] = val
		return b
	}
	flip := bytes.Clone(invFrame)
	flip[100] ^= 0x01
	v2 := bytes.Clone(invFrame)
	v2[4] = 0x02
	magic := bytes.Clone(invFrame)
	magic[3] = '2'
	loopInv := *inv
	loopInv.Candidates = append([]bundle.Candidate{{Kind: bundle.CandLAN, Addr: netip.MustParseAddrPort("127.0.0.1:51820")}}, inv.Candidates[1:]...)
	loopPT, err := bundle.MarshalInvite(&loopInv, bundle.Options{AllowLoopback: true})
	if err != nil {
		t.Fatal(err)
	}
	otherSession := *rep
	otherSession.SessionID[0] ^= 0xff
	otherPT, _ := bundle.MarshalReply(&otherSession, bundle.Options{})
	sameKey := *rep
	sameKey.WGPublic = inv.WGPublic
	sameKeyPT, _ := bundle.MarshalReply(&sameKey, bundle.Options{})

	neg := []negativeJSON{
		{"tampered ciphertext", "invite", flip, now, "ErrDecrypt"},
		{"unknown version", "invite", v2, now, "ErrVersion"},
		{"bad magic", "invite", magic, now, "ErrFormat"},
		{"truncated frame", "invite", invFrame[:len(invFrame)-1], now, "ErrFormat"},
		{"reply offered as invite", "invite", repFrame, now, "ErrKind"},
		{"non-zero padding", "invite", resealRaw(t, &p.A2B, bundle.KindInvite, invNonce, mod(invPT, bundle.InvitePTSize-1, 0x01)), now, "ErrInvalid"},
		{"nine candidates", "invite", resealRaw(t, &p.A2B, bundle.KindInvite, invNonce, mod(invPT, 67, 9)), now, "ErrInvalid"},
		{"unknown NAT hint", "invite", resealRaw(t, &p.A2B, bundle.KindInvite, invNonce, mod(invPT, 65, 6)), now, "ErrInvalid"},
		{"mailbox flag (Phase 4)", "invite", resealRaw(t, &p.A2B, bundle.KindInvite, invNonce, mod(invPT, 66, 0x01)), now, "ErrUnsupported"},
		{"reserved flag bit", "invite", resealRaw(t, &p.A2B, bundle.KindInvite, invNonce, mod(invPT, 66, 0x80)), now, "ErrInvalid"},
		{"wrong role byte", "invite", resealRaw(t, &p.A2B, bundle.KindInvite, invNonce, mod(invPT, 0, 0x02)), now, "ErrInvalid"},
		{"loopback candidate", "invite", resealRaw(t, &p.A2B, bundle.KindInvite, invNonce, loopPT), now, "ErrInvalid"},
		{"invite expired", "invite", invFrame, expires + int64(bundle.Skew/time.Second) + 1, "ErrExpired"},
		{"invite from the future", "invite", invFrame, created - int64(bundle.Skew/time.Second) - 1, "ErrNotYetValid"},
		{"reply for another invite", "reply", resealRaw(t, &p.B2A, bundle.KindReply, repNonce, otherPT), now, "ErrSession"},
		{"reply reuses the inviter's key", "reply", resealRaw(t, &p.B2A, bundle.KindReply, repNonce, sameKeyPT), now, "ErrInvalid"},
		{"invite offered as reply", "reply", invFrame, now, "ErrKind"},
		{"reply under the invite key", "reply", resealRaw(t, &p.A2B, bundle.KindReply, repNonce, repPT), now, "ErrDecrypt"},
	}

	v := bundleVectors{
		Comment: "PostQPN v1 invite/reply vectors (docs/PROTOCOL.md section 5). The reply is checked against the invite; 'now' is Unix seconds.",
		Secret:  secret[:], SecretText: bundle.EncodeSecret(&secret), KA2B: p.A2B[:], KB2A: p.B2A[:],
		Invite: bundleJSON{
			Nonce: invNonce, SessionID: inv.SessionID[:], Created: created, Expires: expires,
			WGPublic: inv.WGPublic[:], NAT: int(inv.NAT), Flags: int(inv.Flags), Candidates: cands(inv.Candidates),
			Plaintext: invPT, Frame: invFrame, Text: bundle.InviteText(invFrame, &secret),
		},
		Reply: bundleJSON{
			Nonce: repNonce, SessionID: rep.SessionID[:], Created: rep.Created.Unix(),
			WGPublic: rep.WGPublic[:], NAT: int(rep.NAT), Flags: int(rep.Flags), Candidates: cands(rep.Candidates),
			Plaintext: repPT, Frame: repFrame, Text: bundle.ReplyText(repFrame),
		},
		Link:     linkJSON{Folder: folder, FileNameRand: nameRand, FileName: name, Link: link, FetchURL: fetch},
		Negative: neg,
	}
	writeJSON(t, "bundle.json", v)
}

type packetJSON struct {
	Name     string `json:"name"`
	Sender   string `json:"sender"`
	Epoch    uint64 `json:"epoch"`
	Counter  uint64 `json:"counter"`
	Type     int    `json:"type"`
	MsgID    uint32 `json:"msg_id,omitempty"`
	Body     Hex    `json:"body"`
	Datagram []Hex  `json:"datagrams"`
}

type replayJSON struct {
	Name     string   `json:"name"`
	Counters []uint64 `json:"counters"`
	Accepted []bool   `json:"accepted"`
}

type ctrlKeysJSON struct {
	Epoch uint64 `json:"epoch"`
	PSK   Hex    `json:"psk"`
	I2R   Hex    `json:"kc_i2r"`
	R2I   Hex    `json:"kc_r2i"`
}

type ctrlVectors struct {
	Comment string         `json:"comment"`
	Keys    []ctrlKeysJSON `json:"keys"`
	Packets []packetJSON   `json:"packets"`
	Replay  []replayJSON   `json:"replay"`
}

func writeCtrlVectors(t *testing.T, psk0 Key, pkBody []byte) {
	var v pqkexVectors
	readJSON(t, "pqkex.json", &v)
	psk1 := Key(v.Rounds[0].PSKNext)
	k0, k1 := DeriveEpochKeys(&psk0), DeriveEpochKeys(&psk1)
	cv := ctrlVectors{
		Comment: "PostQPN v1 control packet vectors (docs/PROTOCOL.md section 7). Datagrams are complete UDP payloads. Replay expectations were computed by hand from section 7.3.",
		Keys: []ctrlKeysJSON{
			{Epoch: 0, PSK: psk0[:], I2R: k0.I2R[:], R2I: k0.R2I[:]},
			{Epoch: 1, PSK: psk1[:], I2R: k1.I2R[:], R2I: k1.R2I[:]},
		},
	}
	keys := map[uint64]EpochKeys{0: k0, 1: k1}
	add := func(name string, initiator bool, epoch, ctr uint64, msgID uint32, typ byte, body []byte) {
		k := keys[epoch]
		ks := ctrl.NewKeySet(epoch, initiator, &k.I2R, &k.R2I)
		ks.SetCounter(ctr)
		ks.SetMsgID(msgID)
		ds, err := ks.Seal(typ, body)
		if err != nil {
			t.Fatal(name, err)
		}
		sender := "responder"
		if initiator {
			sender = "initiator"
		}
		hd := make([]Hex, len(ds))
		for i, d := range ds {
			hd[i] = d
		}
		cv.Packets = append(cv.Packets, packetJSON{name, sender, epoch, ctr, int(typ), msgID, body, hd})
	}
	ping := append(append(seq(0x01, 8), seq(0x10, 8)...), 0x05, 0x00, 'h', 'e', 'l', 'l', 'o')
	add("probe", true, 0, 0, 0, ctrl.TypeProbe, append(seq(0x31, 8), 0x02))
	add("probe reply", false, 0, 0, 0, ctrl.TypeProbeReply, append(append(seq(0x31, 8), 4, 0x2b, 0xca), append([]byte{203, 0, 113, 7}, make([]byte, 12)...)...))
	add("ping", true, 0, 7, 0, ctrl.TypePing, ping)
	add("pong", false, 0, 3, 0, ctrl.TypePong, ping)
	add("pump pk, two fragments", true, 0, 5, 3, ctrl.TypePumpPK, pkBody)
	add("pump done under epoch 1", false, 1, 0, 0, ctrl.TypePumpDone, []byte{})
	add("close", false, 1, 1, 0, ctrl.TypeClose, []byte{0})

	cv.Replay = []replayJSON{
		{
			Name:     "window edges and limit",
			Counters: []uint64{0, 0, 1, 2047, 2048, 0, 1, 2, 3000, 952, 953, 2999, 3000, 1<<60 - 1, 1 << 60},
			Accepted: []bool{true, false, true, true, true, false, false, true, true, false, true, true, false, true, false},
		},
		{
			Name:     "reordering inside the window",
			Counters: []uint64{100, 50, 99, 101, 50, 2147, 99, 100},
			Accepted: []bool{true, true, true, true, false, true, false, false},
		},
	}
	writeJSON(t, "ctrl.json", cv)
}
