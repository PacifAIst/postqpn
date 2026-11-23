// SPDX-License-Identifier: AGPL-3.0-only

package pqkex

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/PacifAIst/postqpn/internal/ctrl"
)

type installVectors struct {
	Scenarios []struct {
		Name  string `json:"name"`
		Steps []struct {
			Do     string            `json:"do"`
			Expect map[string]string `json:"expect"`
			Sent   []string          `json:"sent"`
		} `json:"steps"`
	} `json:"scenarios"`
}

var typeNames = map[byte]string{
	ctrl.TypePumpPK: "PK", ctrl.TypePumpCT: "CT", ctrl.TypePumpACK: "ACK", ctrl.TypePumpDone: "DONE",
}

// installHarness moves pump messages between a real initiator and a real
// responder, tracking which epoch each side has installed (the moment a Step
// says Install, the session switches its control keys and WireGuard PSK).
type installHarness struct {
	i, r       *Pump
	toR, toI   []Msg
	last       map[string]Msg
	installedI uint64
	installedR uint64
	sent       []string
}

func (h *installHarness) apply(fromI bool, st Step) {
	if st.Install {
		if fromI {
			h.installedI++
		} else {
			h.installedR++
		}
	}
	for _, m := range st.Send {
		h.sent = append(h.sent, typeNames[m.Type])
		if fromI {
			h.toR = append(h.toR, m)
		} else {
			h.toI = append(h.toI, m)
		}
	}
}

func pop(q *[]Msg, name string) (Msg, bool) {
	for k, m := range *q {
		if typeNames[m.Type] == name {
			*q = append((*q)[:k], (*q)[k+1:]...)
			return m, true
		}
	}
	return Msg{}, false
}

func (h *installHarness) deliver(m Msg) error {
	h.last[typeNames[m.Type]] = m
	if m.Type == ctrl.TypePumpPK || m.Type == ctrl.TypePumpACK {
		st, err := h.r.Handle(m)
		h.apply(false, st)
		return err
	}
	h.apply(true, h.i.Observe(m.Epoch))
	st, err := h.i.Handle(m)
	h.apply(true, st)
	return err
}

func (h *installHarness) step(do string) error {
	verb, arg, _ := strings.Cut(do, " ")
	queue := &h.toR
	if arg == "CT" || arg == "DONE" {
		queue = &h.toI
	}
	switch verb {
	case "I.start":
		st, err := h.i.StartRound()
		h.apply(true, st)
		return err
	case "I.retransmit":
		h.apply(true, h.i.Retransmit())
	case "R.any":
		h.apply(true, h.i.Observe(h.r.Epoch()))
	case "deliver", "drop":
		m, ok := pop(queue, arg)
		if !ok {
			return fmt.Errorf("no queued %s", arg)
		}
		if verb == "deliver" {
			return h.deliver(m)
		}
	case "redeliver":
		m, ok := h.last[arg]
		if !ok {
			return fmt.Errorf("no earlier %s", arg)
		}
		return h.deliver(m)
	default:
		return fmt.Errorf("unknown event %q", do)
	}
	return nil
}

// TestInstallTimingVectors checks docs/PROTOCOL.md section 9.7 against the
// hand-written state-transition vectors in testdata/vectors/pump-install.json.
func TestInstallTimingVectors(t *testing.T) {
	var v installVectors
	readJSON(t, "pump-install.json", &v)
	if len(v.Scenarios) < 8 {
		t.Fatalf("only %d scenarios", len(v.Scenarios))
	}
	for _, sc := range v.Scenarios {
		t.Run(sc.Name, func(t *testing.T) {
			var psk0, th0 Key
			psk0[0], th0[0] = 7, 9
			h := &installHarness{i: NewPump(Initiator, &psk0, &th0), r: NewPump(Responder, &psk0, &th0), last: map[string]Msg{}}
			for n, s := range sc.Steps {
				h.sent = nil
				if err := h.step(s.Do); err != nil {
					t.Fatalf("step %d %q: %v", n, s.Do, err)
				}
				gotI := fmt.Sprintf("%s/%d", h.i.StateName(), h.installedI)
				gotR := fmt.Sprintf("%s/%d", h.r.StateName(), h.installedR)
				if gotI != s.Expect["I"] || gotR != s.Expect["R"] {
					t.Fatalf("step %d %q: I %s R %s, want I %s R %s", n, s.Do, gotI, gotR, s.Expect["I"], s.Expect["R"])
				}
				if !slices.Equal(h.sent, s.Sent) && !(len(h.sent) == 0 && len(s.Sent) == 0) {
					t.Fatalf("step %d %q: sent %v, want %v", n, s.Do, h.sent, s.Sent)
				}
				// Installed epochs and pump epochs must always agree, and the
				// two sides may differ by at most one (the key-switch window).
				if h.installedI != h.i.Epoch() || h.installedR != h.r.Epoch() || h.installedR > h.installedI+1 || h.installedI > h.installedR {
					t.Fatalf("step %d: inconsistent epochs I %d/%d R %d/%d", n, h.installedI, h.i.Epoch(), h.installedR, h.r.Epoch())
				}
			}
		})
	}
}
