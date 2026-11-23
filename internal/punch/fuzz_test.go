// SPDX-License-Identifier: AGPL-3.0-only

package punch

import (
	"net/netip"
	"testing"
	"time"

	"github.com/PacifAIst/postqpn/internal/bundle"
)

// FuzzProber drives the prober with arbitrary events: probe ticks, replies
// (to real and invented probe IDs, from any address), triggered checks and
// probes from the peer. Invariants: no panic; triggered addresses stay
// bounded; a decided path always comes from a reply to a probe we sent.
func FuzzProber(f *testing.F) {
	f.Add([]byte{0, 1, 5, 7, 2, 3, 9, 0, 4, 1, 1})
	f.Fuzz(func(t *testing.T, ops []byte) {
		now := time.Unix(1000, 0)
		peer := []bundle.Candidate{
			{Kind: bundle.CandLAN, Addr: netip.MustParseAddrPort("192.168.1.5:4000")},
			{Kind: bundle.CandSrflx, Addr: netip.MustParseAddrPort("203.0.113.9:40000")},
		}
		p := NewProber(peer, now, now.Add(time.Minute), DefaultTiming())
		var sent []Probe
		replied := map[netip.AddrPort]bool{}
		for i := 0; i+1 < len(ops); i += 2 {
			op, arg := ops[i], ops[i+1]
			now = now.Add(time.Duration(arg) * 10 * time.Millisecond)
			addr := netip.AddrPortFrom(netip.AddrFrom4([4]byte{198, 51, 100, arg}), uint16(arg)+1)
			switch op % 5 {
			case 0:
				sent = append(sent, p.Due(now)...)
			case 1:
				if len(sent) > 0 {
					pr := sent[int(arg)%len(sent)]
					from := pr.Dst
					if arg%2 == 1 {
						from = addr // the reply came from another port (peer-reflexive)
					}
					p.OnReply(pr.ID, from, now)
					replied[from] = true
				}
			case 2:
				p.OnReply([8]byte{arg, op}, addr, now) // unknown ID: must be ignored
			case 3:
				p.AddTriggered(addr, now)
			case 4:
				p.OnProbeReceived(now)
			}
			if len(p.cands) > len(peer)+maxTriggered {
				t.Fatal("triggered addresses not bounded")
			}
			if path, ok := p.Decide(now); ok && !replied[path.Addr] {
				t.Fatalf("decided on %v without a reply to our probe", path.Addr)
			}
		}
	})
}
