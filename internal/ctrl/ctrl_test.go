// SPDX-License-Identifier: AGPL-3.0-only

package ctrl

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"testing"
	"time"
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

type vectors struct {
	Keys []struct {
		Epoch uint64   `json:"epoch"`
		I2R   hexBytes `json:"kc_i2r"`
		R2I   hexBytes `json:"kc_r2i"`
	} `json:"keys"`
	Packets []struct {
		Name     string     `json:"name"`
		Sender   string     `json:"sender"`
		Epoch    uint64     `json:"epoch"`
		Counter  uint64     `json:"counter"`
		Type     int        `json:"type"`
		MsgID    uint32     `json:"msg_id"`
		Body     hexBytes   `json:"body"`
		Datagram []hexBytes `json:"datagrams"`
	} `json:"packets"`
	Replay []struct {
		Name     string   `json:"name"`
		Counters []uint64 `json:"counters"`
		Accepted []bool   `json:"accepted"`
	} `json:"replay"`
}

func loadVectors(t testing.TB) vectors {
	t.Helper()
	b, err := os.ReadFile("../../testdata/vectors/ctrl.json")
	if err != nil {
		t.Fatal(err)
	}
	var v vectors
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func keysFor(t testing.TB, v vectors, epoch uint64) (i2r, r2i [32]byte) {
	for _, k := range v.Keys {
		if k.Epoch == epoch {
			return [32]byte(k.I2R), [32]byte(k.R2I)
		}
	}
	t.Fatalf("no keys for epoch %d", epoch)
	return
}

// TestVectors seals every vector packet and checks the exact bytes, then
// opens them on a receiving channel and checks the body.
func TestVectors(t *testing.T) {
	v := loadVectors(t)
	now := time.Unix(1795392000, 0)
	for _, p := range v.Packets {
		t.Run(p.Name, func(t *testing.T) {
			i2r, r2i := keysFor(t, v, p.Epoch)
			initiator := p.Sender == "initiator"
			ks := NewKeySet(p.Epoch, initiator, &i2r, &r2i)
			ks.SetCounter(p.Counter)
			ks.SetMsgID(p.MsgID)
			ds, err := ks.Seal(byte(p.Type), p.Body)
			if err != nil {
				t.Fatal(err)
			}
			if len(ds) != len(p.Datagram) {
				t.Fatalf("%d datagrams, want %d", len(ds), len(p.Datagram))
			}
			for i := range ds {
				if !bytes.Equal(ds[i], p.Datagram[i]) {
					t.Fatalf("datagram %d:\n got %x\nwant %x", i, ds[i], p.Datagram[i])
				}
			}
			rx := NewChannel(!initiator, p.Epoch, &i2r, &r2i)
			var got Message
			for i, d := range p.Datagram {
				m, complete, err := rx.Open(d, now)
				if err != nil {
					t.Fatal(err)
				}
				if complete != (i == len(p.Datagram)-1) {
					t.Fatalf("fragment %d: complete=%v", i, complete)
				}
				got = m
			}
			if got.Type != byte(p.Type) || got.Epoch != p.Epoch || !bytes.Equal(got.Body, p.Body) {
				t.Fatalf("opened message differs: type %x epoch %d", got.Type, got.Epoch)
			}
		})
	}
}

func TestReplayVectors(t *testing.T) {
	v := loadVectors(t)
	for _, r := range v.Replay {
		var w Window
		for i, c := range r.Counters {
			ok, _ := w.Accept(c)
			if ok != r.Accepted[i] {
				t.Errorf("%s: step %d counter %d accepted=%v, want %v", r.Name, i, c, ok, r.Accepted[i])
			}
		}
	}
}

func TestReplayWindowExhaustive(t *testing.T) {
	// Every counter within the window is accepted exactly once, in any
	// order, and the window boundary is exactly WindowSize.
	var w Window
	for c := uint64(0); c < 10000; c += 3 {
		if ok, _ := w.Accept(c); !ok {
			t.Fatalf("fresh %d rejected", c)
		}
	}
	for c := uint64(0); c < 10000; c++ {
		ok, _ := w.Accept(c)
		inWindow := 9999-c < WindowSize
		fresh := c%3 != 0
		if ok != (inWindow && fresh) {
			t.Fatalf("counter %d: ok=%v inWindow=%v fresh=%v", c, ok, inWindow, fresh)
		}
	}
}

func newPair(t *testing.T) (a, b *Channel) {
	var i2r, r2i [32]byte
	i2r[0], r2i[0] = 1, 2
	return NewChannel(true, 0, &i2r, &r2i), NewChannel(false, 0, &i2r, &r2i)
}

func TestTamperAndReplay(t *testing.T) {
	a, b := newPair(t)
	now := time.Now()
	ds, err := a.SealCurrent(TypeClose, []byte{0})
	if err != nil {
		t.Fatal(err)
	}
	d := ds[0]
	for i := range d {
		bad := bytes.Clone(d)
		bad[i] ^= 0x40
		if _, _, err := b.Open(bad, now); err == nil {
			t.Fatalf("flipped byte %d accepted", i)
		}
	}
	if _, _, err := b.Open(d, now); err != nil {
		t.Fatal(err)
	}
	if _, _, err := b.Open(d, now); !errors.Is(err, ErrReplay) {
		t.Fatalf("replay: %v", err)
	}
	// A packet sealed by the receiver itself (wrong direction) never opens.
	own, _ := b.SealCurrent(TypeClose, []byte{0})
	if _, _, err := b.Open(own[0], now); !errors.Is(err, ErrAuth) {
		t.Fatalf("reflected packet: %v", err)
	}
}

func TestEpochSlots(t *testing.T) {
	a, b := newPair(t)
	now := time.Now()
	var n1, n2 [32]byte
	n1[0], n2[0] = 3, 4
	old, _ := a.SealCurrent(TypeClose, []byte{0})
	a.AddNext(&n1, &n2)
	b.AddNext(&n1, &n2)
	ack, err := a.Seal(1, TypePumpACK, make([]byte, PumpACKSize))
	if err != nil {
		t.Fatal(err)
	}
	if m, _, err := b.Open(ack[0], now); err != nil || m.Epoch != 1 {
		t.Fatalf("next-epoch packet: %v", err)
	}
	b.Install(now)
	a.Install(now)
	if b.CurrentEpoch() != 1 {
		t.Fatal("install did not advance")
	}
	// A late epoch-0 packet is still accepted during PrevGrace...
	if m, _, err := b.Open(old[0], now.Add(time.Second)); err != nil || m.Epoch != 0 {
		t.Fatalf("late packet within grace: %v", err)
	}
	// ...and not after it.
	late, _ := NewKeySet(0, true, &[32]byte{1}, &[32]byte{2}).Seal(TypeClose, []byte{1})
	if _, _, err := b.Open(late[0], now.Add(PrevGrace+time.Second)); !errors.Is(err, ErrUnknownEpoch) {
		t.Fatalf("packet after grace: %v", err)
	}
	if _, err := a.Seal(0, TypeClose, []byte{0}); !errors.Is(err, ErrNoKeys) {
		t.Fatal("sealing under prev must be refused")
	}
}

func TestFragmentationLossAndReorder(t *testing.T) {
	a, b := newPair(t)
	now := time.Now()
	body := bytes.Repeat([]byte{7}, PumpPKSize)
	ds, err := a.SealCurrent(TypePumpPK, body)
	if err != nil || len(ds) != 2 || len(ds[0]) != MaxDatagram || len(ds[1]) != 116 {
		t.Fatalf("fragments: %d %v", len(ds), err)
	}
	// Second fragment first, then a duplicate of it, then the first.
	if _, done, err := b.Open(ds[1], now); done || err != nil {
		t.Fatal("incomplete message reported complete")
	}
	if _, _, err := b.Open(ds[1], now); !errors.Is(err, ErrReplay) {
		t.Fatalf("duplicate datagram: %v", err)
	}
	m, done, err := b.Open(ds[0], now)
	if err != nil || !done || !bytes.Equal(m.Body, body) {
		t.Fatalf("reassembly: %v", err)
	}
	// A lost fragment: the half message expires after ReassemblyTimeout.
	ds2, _ := a.SealCurrent(TypePumpPK, body)
	_, _, _ = b.Open(ds2[0], now)
	if len(b.reasm) != 1 {
		t.Fatal("fragment not buffered")
	}
	_, _, _ = b.Open(mustClose(t, a), now.Add(ReassemblyTimeout+time.Second))
	if len(b.reasm) != 0 {
		t.Fatal("stale reassembly not expired")
	}
	// CT is a single fragment that still uses the framing.
	ct, _ := a.SealCurrent(TypePumpCT, make([]byte, PumpCTSize))
	if len(ct) != 1 || len(ct[0]) != 1186 || ct[0][1] != FlagFrag {
		t.Fatalf("CT datagram: %d bytes", len(ct[0]))
	}
}

func mustClose(t *testing.T, c *Channel) []byte {
	ds, err := c.SealCurrent(TypeClose, []byte{0})
	if err != nil {
		t.Fatal(err)
	}
	return ds[0]
}

func TestBodySizesEnforced(t *testing.T) {
	a, _ := newPair(t)
	if _, err := a.SealCurrent(TypePumpACK, make([]byte, 63)); !errors.Is(err, ErrBadMessageSize) {
		t.Fatal("short ACK sealed")
	}
	ping := make([]byte, PingMinSize+3)
	ping[16] = 4 // claims 4 data bytes, carries 3
	if _, err := a.SealCurrent(TypePing, ping); !errors.Is(err, ErrBadMessageSize) {
		t.Fatal("inconsistent PING sealed")
	}
	if _, err := a.SealCurrent(0x5A, nil); !errors.Is(err, ErrMalformed) {
		t.Fatal("reserved type sealed")
	}
}

func TestCounterLimit(t *testing.T) {
	a, _ := newPair(t)
	a.cur.SetCounter(CounterLimit)
	if _, err := a.SealCurrent(TypeClose, []byte{0}); !errors.Is(err, ErrCounterLimit) {
		t.Fatal("sealed past the counter limit")
	}
}

// TestCloseErasesKeys: Close overwrites the raw keys of every key set.
func TestCloseErasesKeys(t *testing.T) {
	a, _ := newPair(t)
	var n1, n2 [32]byte
	n1[0], n2[0] = 3, 4
	a.AddNext(&n1, &n2)
	a.Install(time.Now())
	a.AddNext(&n2, &n1)
	sets := []*KeySet{a.prev, a.cur, a.next}
	a.Close()
	var zero [32]byte
	for i, ks := range sets {
		if ks.sendKey != zero || ks.recvKey != zero || ks.send != nil || ks.recv != nil {
			t.Fatalf("key set %d not erased", i)
		}
	}
}
