// SPDX-License-Identifier: MIT

package pqkex

import (
	"crypto/hpke"
	"testing"
	"time"

	"github.com/PacifAIst/postqpn/internal/ctrl"
)

// Cost of the post-quantum pump (docs/PROTOCOL.md section 9). Run with
//
//	go test ./internal/pqkex -run '^$' -bench . -benchtime 3s
//
// BenchmarkPumpRound is one complete round as the session runs it: both
// peers' state machines and real control channels (sealing, fragmenting,
// opening and replay-checking every datagram), so it is the CPU cost of
// one epoch for the two peers together. The X-Wing benchmarks split out the
// three KEM operations of a round.

// benchPeer is the benchmark's copy of the test helper peer, without
// testing.T (the helpers in pump_test.go take *testing.T).
type benchPeer struct {
	pump  *Pump
	ch    *ctrl.Channel
	out   [][]byte
	bytes int // datagram bytes sent
}

func (p *benchPeer) apply(b *testing.B, st Step, now time.Time) {
	if st.NewKeys != nil {
		k := DeriveEpochKeys(st.NewKeys)
		p.ch.AddNext(&k.I2R, &k.R2I)
		clear(st.NewKeys[:])
	}
	if st.Install && !p.ch.Install(now) {
		b.Fatal("install without next keys")
	}
	for _, m := range st.Send {
		ds, err := p.ch.Seal(m.Epoch, m.Type, m.Body)
		if err != nil {
			b.Fatal(err)
		}
		for _, d := range ds {
			p.bytes += len(d)
		}
		p.out = append(p.out, ds...)
	}
}

func (p *benchPeer) receive(b *testing.B, d []byte, now time.Time) {
	m, complete, err := p.ch.Open(d, now)
	if err != nil || !complete {
		return
	}
	p.apply(b, p.pump.Observe(m.Epoch), now)
	st, err := p.pump.Handle(Msg{Type: m.Type, Epoch: m.Epoch, Body: m.Body})
	if err != nil {
		b.Fatal(err)
	}
	p.apply(b, st, now)
}

func deliverAll(b *testing.B, from, to *benchPeer, now time.Time) {
	batch := from.out
	from.out = nil
	for _, d := range batch {
		to.receive(b, d, now)
	}
}

func BenchmarkPumpRound(b *testing.B) {
	var psk0, th0 Key
	psk0[0], th0[0] = 0x11, 0x22
	k := DeriveEpochKeys(&psk0)
	i := &benchPeer{pump: NewPump(Initiator, &psk0, &th0), ch: ctrl.NewChannel(true, 0, &k.I2R, &k.R2I)}
	r := &benchPeer{pump: NewPump(Responder, &psk0, &th0), ch: ctrl.NewChannel(false, 0, &k.I2R, &k.R2I)}
	now := time.Unix(1795392000, 0)
	b.ResetTimer()
	for n := 0; n < b.N; n++ {
		start := i.pump.Epoch()
		st, err := i.pump.StartRound()
		if err != nil {
			b.Fatal(err)
		}
		i.apply(b, st, now)
		for i.pump.Epoch() == start {
			deliverAll(b, i, r, now)
			deliverAll(b, r, i, now)
		}
		// Each round is a new epoch: let the 30 s grace of the previous key
		// set pass, as two minutes do between real rounds.
		now = now.Add(2 * time.Minute)
	}
	b.StopTimer()
	if r.pump.Epoch() != i.pump.Epoch() || i.pump.psk != r.pump.psk {
		b.Fatal("peers disagree after the rounds")
	}
	b.ReportMetric(float64(i.bytes+r.bytes)/float64(b.N), "B/round")
}

func BenchmarkXWingGenerateKey(b *testing.B) {
	kem := hpke.MLKEM768X25519()
	for n := 0; n < b.N; n++ {
		if _, err := kem.GenerateKey(); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkXWingEncapsulate(b *testing.B) {
	sk, err := hpke.MLKEM768X25519().GenerateKey()
	if err != nil {
		b.Fatal(err)
	}
	pk := sk.PublicKey()
	info := pumpInfo(0, &Key{})
	b.ResetTimer()
	for n := 0; n < b.N; n++ {
		if _, _, err := hpke.NewSender(pk, hpke.HKDFSHA256(), hpke.ExportOnly(), info); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkXWingDecapsulate(b *testing.B) {
	sk, err := hpke.MLKEM768X25519().GenerateKey()
	if err != nil {
		b.Fatal(err)
	}
	info := pumpInfo(0, &Key{})
	enc, _, err := hpke.NewSender(sk.PublicKey(), hpke.HKDFSHA256(), hpke.ExportOnly(), info)
	if err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for n := 0; n < b.N; n++ {
		if _, err := hpke.NewRecipient(enc, sk, hpke.HKDFSHA256(), hpke.ExportOnly(), info); err != nil {
			b.Fatal(err)
		}
	}
}
