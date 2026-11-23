// SPDX-License-Identifier: AGPL-3.0-only

package overlay

import (
	"encoding/hex"
	"encoding/json"
	"flag"
	"net/netip"
	"os"
	"testing"
)

var update = flag.Bool("update", false, "regenerate testdata/vectors/overlay.json")

// TestGenerateVectors writes testdata/vectors/overlay.json from the th_1 of
// pqkex.json round 0. Runs only with -update.
func TestGenerateVectors(t *testing.T) {
	if !*update {
		t.Skip("run with -update to regenerate")
	}
	raw, err := os.ReadFile("../../testdata/vectors/pqkex.json")
	if err != nil {
		t.Fatal(err)
	}
	var pq struct {
		Rounds []struct {
			THNext string `json:"th_next"`
		} `json:"rounds"`
	}
	if err := json.Unmarshal(raw, &pq); err != nil {
		t.Fatal(err)
	}
	th, _ := hex.DecodeString(pq.Rounds[0].THNext)
	cands, ula := Candidates((*[32]byte)(th))
	type caseJSON struct {
		Name   string `json:"name"`
		AMsg   string `json:"a_msg"`
		BMsg   string `json:"b_msg"`
		Prefix string `json:"prefix,omitempty"`
		Error  string `json:"error,omitempty"`
	}
	mk := func(name string, a, b Info) caseJSON {
		c := caseJSON{Name: name, AMsg: hex.EncodeToString(a.Marshal()), BMsg: hex.EncodeToString(b.Marshal())}
		ch, err := Choose(cands, a, b)
		if err != nil {
			c.Error = err.Error()
		} else {
			c.Prefix = ch.Prefix.String()
		}
		return c
	}
	routesA := []netip.Prefix{netip.MustParsePrefix("10.77.0.0/24")}
	out := struct {
		Comment    string     `json:"comment"`
		TH1        string     `json:"th_1"`
		Candidates []string   `json:"candidates"`
		ULA        string     `json:"ula"`
		Cases      []caseJSON `json:"cases"`
	}{
		Comment: "PostQPN v1 overlay selection (docs/PROTOCOL.md section 9.8). th_1 is pqkex.json rounds[0].th_next. Messages are OVERLAY bodies; 'prefix' is what both peers must choose (the rule is symmetric).",
		TH1:     pq.Rounds[0].THNext,
		ULA:     ula.String(),
		Cases: []caseJSON{
			mk("nothing in use: candidate 0", Info{}, Info{HaveYour: true}),
			mk("10.77.0.0/24 in A's route table: candidate 1", Info{Collide: Bitmap(cands, nil, routesA)}, Info{}),
			mk("candidates 0-2 used on A, 3 on B: candidate 4", Info{Collide: 0x07}, Info{Collide: 0x08}),
			mk("all 10.x used (VPN on 10/8): candidate 5 in 172.16/12", Info{Collide: 0x1F}, Info{}),
			mk("--overlay on A wins", Info{Forced: netip.MustParsePrefix("10.99.0.0/24"), Collide: 0x01}, Info{Collide: 0x02}),
			mk("same --overlay on both", Info{Forced: netip.MustParsePrefix("10.99.0.0/24")}, Info{Forced: netip.MustParsePrefix("10.99.0.0/24")}),
			mk("different --overlay ranges", Info{Forced: netip.MustParsePrefix("10.99.0.0/24")}, Info{Forced: netip.MustParsePrefix("10.98.0.0/24")}),
			mk("every candidate in use", Info{Collide: 0xF0}, Info{Collide: 0x0F}),
			mk("the other side runs without a tunnel", Info{}, Info{NoTunnel: true}),
		},
	}
	for _, c := range cands {
		out.Candidates = append(out.Candidates, c.String())
	}
	b, _ := json.MarshalIndent(out, "", "  ")
	if err := os.WriteFile("../../testdata/vectors/overlay.json", append(b, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
}
