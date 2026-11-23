// SPDX-License-Identifier: AGPL-3.0-only

package pqkex

import (
	"bytes"
	"errors"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/PacifAIst/postqpn/internal/ctrl"
)

// peer couples a Pump with a real control channel, applying Steps exactly as
// the session does: NewKeys, then Install, then Send.
type peer struct {
	pump *Pump
	ch   *ctrl.Channel
	out  [][]byte
	sn   []SafetyNumber
}

func newPeers(t *testing.T) (i, r *peer) {
	t.Helper()
	var psk0, th0 Key
	psk0[0], th0[0] = 0x11, 0x22
	k := DeriveEpochKeys(&psk0)
	i = &peer{pump: NewPump(Initiator, &psk0, &th0), ch: ctrl.NewChannel(true, 0, &k.I2R, &k.R2I)}
	r = &peer{pump: NewPump(Responder, &psk0, &th0), ch: ctrl.NewChannel(false, 0, &k.I2R, &k.R2I)}
	return i, r
}

func (p *peer) apply(t *testing.T, st Step, now time.Time) {
	t.Helper()
	if st.NewKeys != nil {
		k := DeriveEpochKeys(st.NewKeys)
		p.ch.AddNext(&k.I2R, &k.R2I)
		clear(st.NewKeys[:])
	}
	if st.Install && !p.ch.Install(now) {
		t.Fatal("install without next keys")
	}
	for _, m := range st.Send {
		ds, err := p.ch.Seal(m.Epoch, m.Type, m.Body)
		if err != nil {
			t.Fatalf("seal %x under epoch %d: %v", m.Type, m.Epoch, err)
		}
		p.out = append(p.out, ds...)
	}
	if st.HasSafety {
		p.sn = append(p.sn, st.SafetyNumber)
	}
}

func (p *peer) receive(t *testing.T, d []byte, now time.Time) error {
	t.Helper()
	m, complete, err := p.ch.Open(d, now)
	if err != nil || !complete {
		return nil // dropped or partial, as on a real network
	}
	p.apply(t, p.pump.Observe(m.Epoch), now)
	st, err := p.pump.Handle(Msg{Type: m.Type, Epoch: m.Epoch, Body: m.Body})
	if err != nil {
		return err
	}
	p.apply(t, st, now)
	return nil
}

type network struct {
	drop    func(from string, n int, d []byte) bool
	dup     bool
	reverse bool
	count   map[string]int
}

// deliver moves everything from a's outbox to b, through the network rules.
func (nw *network) deliver(t *testing.T, from string, a, b *peer, now time.Time) error {
	batch := a.out
	a.out = nil
	if nw.reverse {
		for i, j := 0, len(batch)-1; i < j; i, j = i+1, j-1 {
			batch[i], batch[j] = batch[j], batch[i]
		}
	}
	for _, d := range batch {
		nw.count[from]++
		if nw.drop != nil && nw.drop(from, nw.count[from], d) {
			continue
		}
		copies := 1
		if nw.dup {
			copies = 2
		}
		for c := 0; c < copies; c++ {
			if err := b.receive(t, d, now); err != nil {
				return err
			}
		}
	}
	return nil
}

// runRounds drives rounds until the initiator has completed `rounds` of them,
// retransmitting when a tick passes without progress (like the session's
// retransmission timer). It fails if a round does not finish in maxTicks.
func runRounds(t *testing.T, nw *network, i, r *peer, rounds int) {
	t.Helper()
	if nw.count == nil {
		nw.count = map[string]int{}
	}
	now := time.Unix(1795392000, 0)
	for done := 0; done < rounds; {
		if !i.pump.Busy() {
			st, err := i.pump.StartRound()
			if err != nil {
				t.Fatal(err)
			}
			i.apply(t, st, now)
		}
		start := i.pump.Epoch()
		for tick := 0; i.pump.Epoch() == start; tick++ {
			if tick > 200 {
				t.Fatalf("round %d did not complete", start)
			}
			if tick > 0 {
				i.apply(t, i.pump.Retransmit(), now)
			}
			for k := 0; k < 4; k++ {
				if err := nw.deliver(t, "I", i, r, now); err != nil {
					t.Fatal(err)
				}
				if err := nw.deliver(t, "R", r, i, now); err != nil {
					t.Fatal(err)
				}
			}
			now = now.Add(time.Second)
		}
		done++
		// R installs before I (on the ACK), so by now both are at the same epoch.
		if r.pump.Epoch() != i.pump.Epoch() || i.pump.psk != r.pump.psk || i.pump.th != r.pump.th {
			t.Fatalf("after round %d the peers disagree (I epoch %d, R epoch %d)", start, i.pump.Epoch(), r.pump.Epoch())
		}
		if i.ch.CurrentEpoch() != i.pump.Epoch() || r.ch.CurrentEpoch() != r.pump.Epoch() {
			t.Fatal("control channel epoch out of step with the pump")
		}
	}
}

func checkSafety(t *testing.T, i, r *peer) {
	t.Helper()
	if len(i.sn) != 1 || len(r.sn) != 1 || i.sn[0] != r.sn[0] {
		t.Fatalf("safety numbers: I %v, R %v", i.sn, r.sn)
	}
}

func TestPumpThreeRounds(t *testing.T) {
	i, r := newPeers(t)
	runRounds(t, &network{}, i, r, 3)
	checkSafety(t, i, r)
	if i.pump.Epoch() != 3 {
		t.Fatalf("epoch %d", i.pump.Epoch())
	}
}

// TestPumpLosesEachMessage drops the first copy of every datagram kind in
// turn (both PUMP_PK fragments, CT, ACK, DONE): every case must recover
// through the initiator's retransmission alone (docs/PROTOCOL.md 9.4).
func TestPumpLosesEachMessage(t *testing.T) {
	for _, tc := range []struct {
		name string
		from string
		nth  int
	}{
		{"PK fragment 1", "I", 1}, {"PK fragment 2", "I", 2}, {"CT", "R", 1},
		{"ACK", "I", 3}, {"DONE", "R", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			i, r := newPeers(t)
			nw := &network{drop: func(from string, n int, _ []byte) bool { return from == tc.from && n == tc.nth }}
			runRounds(t, nw, i, r, 2)
			checkSafety(t, i, r)
		})
	}
}

func TestPumpDuplicatesAndReordering(t *testing.T) {
	i, r := newPeers(t)
	runRounds(t, &network{dup: true, reverse: true}, i, r, 3)
	checkSafety(t, i, r)
}

func TestPumpRandomLoss(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	i, r := newPeers(t)
	runRounds(t, &network{drop: func(string, int, []byte) bool { return rng.IntN(10) < 3 }}, i, r, 20)
	checkSafety(t, i, r)
}

// TestPumpNeverEncapsulatesTwice: a different PUMP_PK for a round that was
// already answered gets no answer, so a man-in-the-middle cannot choose among
// several encapsulations (docs/PROTOCOL.md section 10).
func TestPumpNeverEncapsulatesTwice(t *testing.T) {
	i, r := newPeers(t)
	st, _ := i.pump.StartRound()
	pk := st.Send[0].Body
	first, err := r.pump.Handle(Msg{Type: ctrl.TypePumpPK, Epoch: 0, Body: pk})
	if err != nil || len(first.Send) != 1 {
		t.Fatal(err)
	}
	again, _ := r.pump.Handle(Msg{Type: ctrl.TypePumpPK, Epoch: 0, Body: pk})
	if len(again.Send) != 1 || !bytes.Equal(again.Send[0].Body, first.Send[0].Body) {
		t.Fatal("duplicate PK must replay the cached CT")
	}
	other := bytes.Clone(pk)
	other[0] ^= 1
	if st, err := r.pump.Handle(Msg{Type: ctrl.TypePumpPK, Epoch: 0, Body: other}); err != nil || len(st.Send) != 0 {
		t.Fatal("a different PK for the same round must be ignored")
	}
	// And the initiator uses only the first CT it gets.
	ct := first.Send[0].Body
	_, _ = i.pump.Handle(Msg{Type: ctrl.TypePumpCT, Epoch: 0, Body: ct})
	ct2 := bytes.Clone(ct)
	ct2[5] ^= 1
	if st, err := i.pump.Handle(Msg{Type: ctrl.TypePumpCT, Epoch: 0, Body: ct2}); err != nil || st.NewKeys != nil {
		t.Fatal("a second CT must be ignored")
	}
}

func TestPumpFailsClosed(t *testing.T) {
	t.Run("bad conf_R", func(t *testing.T) {
		i, r := newPeers(t)
		st, _ := i.pump.StartRound()
		resp, _ := r.pump.Handle(Msg{Type: ctrl.TypePumpPK, Epoch: 0, Body: st.Send[0].Body})
		body := bytes.Clone(resp.Send[0].Body)
		body[len(body)-1] ^= 1
		if _, err := i.pump.Handle(Msg{Type: ctrl.TypePumpCT, Epoch: 0, Body: body}); !errors.Is(err, ErrProtocol) {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("broken commitment", func(t *testing.T) {
		i, r := newPeers(t)
		st, _ := i.pump.StartRound()
		resp, _ := r.pump.Handle(Msg{Type: ctrl.TypePumpPK, Epoch: 0, Body: st.Send[0].Body})
		ack, err := i.pump.Handle(Msg{Type: ctrl.TypePumpCT, Epoch: 0, Body: resp.Send[0].Body})
		if err != nil {
			t.Fatal(err)
		}
		body := bytes.Clone(ack.Send[0].Body)
		body[0] ^= 1 // a different nonce_I than the one committed to
		if _, err := r.pump.Handle(Msg{Type: ctrl.TypePumpACK, Epoch: 1, Body: body}); !errors.Is(err, ErrProtocol) {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("invalid X-Wing key", func(t *testing.T) {
		_, r := newPeers(t)
		if _, err := r.pump.Handle(Msg{Type: ctrl.TypePumpPK, Epoch: 0, Body: make([]byte, ctrl.PumpPKSize)}); !errors.Is(err, ErrProtocol) {
			t.Fatalf("all-zero ek: %v", err)
		}
	})
}

func TestRoleFor(t *testing.T) {
	a, b := Key{1}, Key{2}
	if r, _ := RoleFor(&a, &b); r != Initiator {
		t.Fatal("lower key must be initiator")
	}
	if r, _ := RoleFor(&b, &a); r != Responder {
		t.Fatal("higher key must be responder")
	}
	if _, err := RoleFor(&a, &a); !errors.Is(err, ErrSameKey) {
		t.Fatal("equal keys accepted")
	}
}

func TestSafetyNumberFormat(t *testing.T) {
	for v, want := range map[SafetyNumber]string{0: "000 000", 42917: "042 917", 999999: "999 999", 740819: "740 819"} {
		if v.String() != want {
			t.Errorf("%d → %q, want %q", v, v.String(), want)
		}
	}
}

// TestPumpCloseErases: after Close the pump holds no key material
// (postqpn down, fail-closed and normal teardown all end in Close).
func TestPumpCloseErases(t *testing.T) {
	i, r := newPeers(t)
	st, _ := i.pump.StartRound()
	resp, _ := r.pump.Handle(Msg{Type: ctrl.TypePumpPK, Epoch: 0, Body: st.Send[0].Body})
	_, _ = i.pump.Handle(Msg{Type: ctrl.TypePumpCT, Epoch: 0, Body: resp.Send[0].Body})
	for _, p := range []*Pump{i.pump, r.pump} {
		p.Close()
		var zero Key
		if p.psk != zero || p.th != zero || p.nextPSK != zero || p.nextTH != zero || p.nonce != zero || p.kconf != zero {
			t.Fatal("key material left after Close")
		}
		if p.sk != nil || p.pkBody != nil || p.ctBody != nil || p.ackBod != nil {
			t.Fatal("round state left after Close")
		}
	}
}
