// SPDX-License-Identifier: AGPL-3.0-only

package pqkex

import (
	"bytes"
	"crypto/ecdh"
	"crypto/hpke"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"net/netip"
	"os"
	"path/filepath"
	"testing"
	"testing/cryptotest"
	"time"

	"github.com/PacifAIst/postqpn/internal/bundle"
	"github.com/PacifAIst/postqpn/internal/ctrl"
)

var update = flag.Bool("update", false, "regenerate testdata/vectors/*.json")

const vectorDir = "../../testdata/vectors"

// Hex is a byte string stored as lower-case hex in JSON.
type Hex []byte

func (h Hex) MarshalJSON() ([]byte, error) { return json.Marshal(hex.EncodeToString(h)) }
func (h *Hex) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return err
	}
	v, err := hex.DecodeString(s)
	*h = v
	return err
}

type pairingVector struct {
	Secret   Hex `json:"secret"`
	PRK      Hex `json:"prk_p"`
	KA2B     Hex `json:"k_a2b"`
	KB2A     Hex `json:"k_b2a"`
	InvitePT Hex `json:"invite_pt"`
	ReplyPT  Hex `json:"reply_pt"`
	TH0      Hex `json:"th_0"`
	PSK0     Hex `json:"psk_0"`
}

type epochVector struct {
	Epoch   uint64 `json:"epoch"`
	PSK     Hex    `json:"psk"`
	I2R     Hex    `json:"kc_i2r"`
	R2I     Hex    `json:"kc_r2i"`
	Confirm Hex    `json:"kconf"`
	WGPSK   Hex    `json:"wgpsk"`
}

type roundVector struct {
	N            uint64 `json:"n"`
	PSKn         Hex    `json:"psk_n"`
	THn          Hex    `json:"th_n"`
	XWingIKM     Hex    `json:"xwing_ikm"`
	EK           Hex    `json:"ek"`
	NonceI       Hex    `json:"nonce_i"`
	Commit       Hex    `json:"commit"`
	Info         Hex    `json:"hpke_info"`
	Enc          Hex    `json:"enc"`
	SS           Hex    `json:"ss_n"`
	THNext       Hex    `json:"th_next"`
	PSKNext      Hex    `json:"psk_next"`
	ConfR        Hex    `json:"conf_r"`
	ConfI        Hex    `json:"conf_i"`
	PumpPK       Hex    `json:"pump_pk_body"`
	PumpCT       Hex    `json:"pump_ct_body"`
	PumpACK      Hex    `json:"pump_ack_body"`
	SafetyValue  *int   `json:"safety_number_value,omitempty"`
	SafetyString string `json:"safety_number,omitempty"`
}

type pqkexVectors struct {
	Comment string        `json:"comment"`
	Pairing pairingVector `json:"pairing"`
	Epochs  []epochVector `json:"epoch_keys"`
	Rounds  []roundVector `json:"rounds"`
}

func label(s string) Key { return sha256.Sum256([]byte(s)) }

func seq(start byte, n int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = start + byte(i)
	}
	return b
}

// fixedReader returns its bytes once, then fails: generation must consume
// exactly the randomness it declares.
type fixedReader struct{ b []byte }

func (r *fixedReader) Read(p []byte) (int, error) {
	n := copy(p, r.b)
	r.b = r.b[n:]
	return n, nil
}

func wgPublic(t *testing.T, priv []byte) [32]byte {
	t.Helper()
	k, err := ecdh.X25519().NewPrivateKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	return [32]byte(k.PublicKey().Bytes())
}

func writeJSON(t *testing.T, name string, v any) {
	t.Helper()
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(vectorDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(vectorDir, name), append(b, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readJSON(t *testing.T, name string, v any) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(vectorDir, name))
	if err != nil {
		t.Fatalf("missing test vectors (run go test ./internal/pqkex -run TestGenerateVectors -update): %v", err)
	}
	if err := json.Unmarshal(b, v); err != nil {
		t.Fatal(err)
	}
}

// vectorBundles builds the fixed invite and reply used by every vector file.
func vectorBundles(t *testing.T) (*bundle.Invite, *bundle.Reply) {
	created := time.Unix(1795392000, 0) // 2026-11-23T00:00:00Z
	inv := &bundle.Invite{
		Created:  created,
		Expires:  created.Add(bundle.DefaultTTL),
		WGPublic: wgPublic(t, seq(0x40, 32)),
		NAT:      bundle.NATEasy,
		Candidates: []bundle.Candidate{
			{Kind: bundle.CandLAN, Addr: netip.MustParseAddrPort("192.168.1.20:51820")},
			{Kind: bundle.CandPublic, Addr: netip.MustParseAddrPort("[2001:db8::20]:51820")},
			{Kind: bundle.CandSrflx, Addr: netip.MustParseAddrPort("203.0.113.7:40001")},
		},
	}
	copy(inv.SessionID[:], seq(0xa0, 16))
	rep := &bundle.Reply{
		SessionID: inv.SessionID,
		Created:   created.Add(95 * time.Second),
		WGPublic:  wgPublic(t, seq(0x60, 32)),
		NAT:       bundle.NATHard,
		Candidates: []bundle.Candidate{
			{Kind: bundle.CandLAN, Addr: netip.MustParseAddrPort("10.0.0.5:51821")},
			{Kind: bundle.CandSrflx, Addr: netip.MustParseAddrPort("198.51.100.9:62000")},
		},
	}
	return inv, rep
}

// TestGenerateVectors regenerates every file in testdata/vectors. It runs
// only with -update; normal runs check the committed files instead.
func TestGenerateVectors(t *testing.T) {
	if !*update {
		t.Skip("run with -update to regenerate")
	}
	secret := Key(seq(0x00, 32))
	p := NewPairing(&secret)
	inv, rep := vectorBundles(t)
	invNonce, repNonce := seq(0xc0, 24), seq(0xe0, 24)
	invFrame, invPT, err := bundle.SealInvite(&p.A2B, inv, &fixedReader{invNonce}, bundle.Options{})
	if err != nil {
		t.Fatal(err)
	}
	repFrame, repPT, err := bundle.SealReply(&p.B2A, rep, &fixedReader{repNonce}, bundle.Options{})
	if err != nil {
		t.Fatal(err)
	}
	th0, psk0 := p.Finish(invPT, repPT)

	v := pqkexVectors{
		Comment: "PostQPN v1 key schedule and pump vectors (docs/PROTOCOL.md sections 4, 9, 10, 14). Inputs are fixed test values, never real keys. " +
			"xwing_ikm feeds hpke.MLKEM768X25519().DeriveKeyPair; enc was produced under testing/cryptotest.SetGlobalRandom and is an input to the checks.",
		Pairing: pairingVector{
			Secret: secret[:], PRK: p.prk[:], KA2B: p.A2B[:], KB2A: p.B2A[:],
			InvitePT: invPT, ReplyPT: repPT, TH0: th0[:], PSK0: psk0[:],
		},
	}
	psk, th := psk0, th0
	for n := uint64(0); n < 2; n++ {
		ek := DeriveEpochKeys(&psk)
		v.Epochs = append(v.Epochs, epochVector{Epoch: n, PSK: Hex(bytes.Clone(psk[:])), I2R: Hex(bytes.Clone(ek.I2R[:])), R2I: Hex(bytes.Clone(ek.R2I[:])), Confirm: Hex(bytes.Clone(ek.Confirm[:])), WGPSK: Hex(bytes.Clone(ek.WGPSK[:]))})

		ikm := label("postqpn vector xwing ikm " + string(rune('0'+n)))
		nonce := label("postqpn vector nonce_i " + string(rune('0'+n)))
		sk, err := hpke.MLKEM768X25519().DeriveKeyPair(ikm[:])
		if err != nil {
			t.Fatal(err)
		}
		ekBytes := sk.PublicKey().Bytes()
		info := pumpInfo(n, &th)
		var enc []byte
		t.Run("encap", func(t *testing.T) {
			cryptotest.SetGlobalRandom(t, 0x506f737451504e00+n) // "PostQPN\0" + n
			e, _, err := hpke.NewSender(sk.PublicKey(), hpke.HKDFSHA256(), hpke.ExportOnly(), info)
			if err != nil {
				t.Fatal(err)
			}
			enc = e
		})
		r, err := hpke.NewRecipient(enc, sk, hpke.HKDFSHA256(), hpke.ExportOnly(), info)
		if err != nil {
			t.Fatal(err)
		}
		ss, _ := r.Export(labelPumpSS, 32)
		commit := commitTo(&nonce)
		thNext := nextTranscript(&th, n, &commit, ekBytes, enc)
		pskNext := nextPSK(&psk, ss, &thNext)
		kconf := DeriveEpochKeys(&pskNext).Confirm
		cr := confirmR(&kconf, &thNext)
		ci := confirmI(&kconf, &thNext, &nonce)
		rv := roundVector{
			N: n, PSKn: Hex(bytes.Clone(psk[:])), THn: Hex(bytes.Clone(th[:])), XWingIKM: ikm[:], EK: ekBytes,
			NonceI: nonce[:], Commit: commit[:], Info: info, Enc: enc, SS: ss,
			THNext: thNext[:], PSKNext: pskNext[:], ConfR: cr[:], ConfI: ci[:],
			PumpPK:  append(bytes.Clone(commit[:]), ekBytes...),
			PumpCT:  append(bytes.Clone(enc), cr[:]...),
			PumpACK: append(bytes.Clone(nonce[:]), ci[:]...),
		}
		if n == 0 {
			sn := safetyNumber(&thNext, &nonce)
			val := int(sn)
			rv.SafetyValue, rv.SafetyString = &val, sn.String()
		}
		v.Rounds = append(v.Rounds, rv)
		psk, th = pskNext, thNext
	}
	writeJSON(t, "pqkex.json", v)
	writeBundleVectors(t, secret, p, inv, rep, invNonce, repNonce, invFrame, invPT, repFrame, repPT)
	writeCtrlVectors(t, psk0, v.Rounds[0].PumpPK)
}

// TestVectors checks the implementation against testdata/vectors/pqkex.json.
func TestVectors(t *testing.T) {
	var v pqkexVectors
	readJSON(t, "pqkex.json", &v)
	eq := func(name string, got, want []byte) {
		t.Helper()
		if !bytes.Equal(got, want) {
			t.Errorf("%s:\n got %x\nwant %x", name, got, want)
		}
	}

	secret := Key(v.Pairing.Secret)
	p := NewPairing(&secret)
	eq("prk_p", p.prk[:], v.Pairing.PRK)
	eq("k_a2b", p.A2B[:], v.Pairing.KA2B)
	eq("k_b2a", p.B2A[:], v.Pairing.KB2A)
	th0, psk0 := p.Finish(v.Pairing.InvitePT, v.Pairing.ReplyPT)
	eq("th_0", th0[:], v.Pairing.TH0)
	eq("psk_0", psk0[:], v.Pairing.PSK0)

	for _, e := range v.Epochs {
		psk := Key(e.PSK)
		k := DeriveEpochKeys(&psk)
		eq("kc_i2r", k.I2R[:], e.I2R)
		eq("kc_r2i", k.R2I[:], e.R2I)
		eq("kconf", k.Confirm[:], e.Confirm)
		eq("wgpsk", k.WGPSK[:], e.WGPSK)
	}
	if len(v.Rounds) < 2 || !bytes.Equal(v.Rounds[0].PSKn, v.Pairing.PSK0) || !bytes.Equal(v.Rounds[1].PSKn, v.Rounds[0].PSKNext) {
		t.Fatal("round vectors do not chain from psk_0")
	}
	for _, r := range v.Rounds {
		psk, th, nonce := Key(r.PSKn), Key(r.THn), Key(r.NonceI)
		sk, err := hpke.MLKEM768X25519().DeriveKeyPair(r.XWingIKM)
		if err != nil {
			t.Fatal(err)
		}
		eq("ek", sk.PublicKey().Bytes(), r.EK)
		commit := commitTo(&nonce)
		eq("commit", commit[:], r.Commit)
		eq("hpke_info", pumpInfo(r.N, &th), r.Info)
		rcp, err := hpke.NewRecipient(r.Enc, sk, hpke.HKDFSHA256(), hpke.ExportOnly(), r.Info)
		if err != nil {
			t.Fatal(err)
		}
		ss, _ := rcp.Export(labelPumpSS, 32)
		eq("ss_n", ss, r.SS)
		thNext := nextTranscript(&th, r.N, &commit, r.EK, r.Enc)
		eq("th_next", thNext[:], r.THNext)
		pskNext := nextPSK(&psk, ss, &thNext)
		eq("psk_next", pskNext[:], r.PSKNext)
		kconf := DeriveEpochKeys(&pskNext).Confirm
		cr, ci := confirmR(&kconf, &thNext), confirmI(&kconf, &thNext, &nonce)
		eq("conf_r", cr[:], r.ConfR)
		eq("conf_i", ci[:], r.ConfI)
		eq("pump_pk_body", append(commit[:], r.EK...), r.PumpPK)
		eq("pump_ct_body", append(bytes.Clone(r.Enc), cr[:]...), r.PumpCT)
		eq("pump_ack_body", append(nonce[:], ci[:]...), r.PumpACK)
		if r.N == 0 {
			sn := safetyNumber(&thNext, &nonce)
			if r.SafetyValue == nil || int(sn) != *r.SafetyValue || sn.String() != r.SafetyString {
				t.Errorf("safety number: got %v", sn)
			}
		}
	}
}

// TestVectorPumpResponderMatchesSpec feeds the vector's PUMP_PK to a real
// responder Pump and checks that its psk_1 and safety number follow the
// specified derivations. This ties the state machine, not just the helper
// functions, to the specification.
func TestVectorPumpResponderMatchesSpec(t *testing.T) {
	var v pqkexVectors
	readJSON(t, "pqkex.json", &v)
	r0 := v.Rounds[0]
	psk, th := Key(r0.PSKn), Key(r0.THn)
	resp := NewPump(Responder, &psk, &th)
	st, err := resp.Handle(Msg{Type: ctrl.TypePumpPK, Epoch: 0, Body: r0.PumpPK})
	if err != nil {
		t.Fatal(err)
	}
	// The responder encapsulates with fresh randomness, so enc differs from
	// the vector; recompute the expected values for its enc and check the
	// state machine used the specified derivations.
	ct := st.Send[0].Body
	enc := ct[:EncSize]
	sk, _ := hpke.MLKEM768X25519().DeriveKeyPair(r0.XWingIKM)
	rcp, err := hpke.NewRecipient(enc, sk, hpke.HKDFSHA256(), hpke.ExportOnly(), r0.Info)
	if err != nil {
		t.Fatal(err)
	}
	ss, _ := rcp.Export(labelPumpSS, 32)
	commit := Key(r0.Commit)
	thNext := nextTranscript(&th, 0, &commit, r0.EK, enc)
	pskNext := nextPSK(&psk, ss, &thNext)
	if *st.NewKeys != pskNext {
		t.Fatal("responder's psk_1 does not follow the specified derivation")
	}
	kconf := DeriveEpochKeys(&pskNext).Confirm
	nonce := Key(r0.NonceI)
	ci := confirmI(&kconf, &thNext, &nonce)
	done, err := resp.Handle(Msg{Type: ctrl.TypePumpACK, Epoch: 1, Body: append(nonce[:], ci[:]...)})
	if err != nil || !done.Install || !done.HasSafety {
		t.Fatalf("responder did not install: %+v %v", done, err)
	}
	if done.SafetyNumber != safetyNumber(&thNext, &nonce) {
		t.Fatal("safety number does not follow the specification")
	}
}
