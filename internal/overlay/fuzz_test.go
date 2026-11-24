// SPDX-License-Identifier: AGPL-3.0-only

package overlay

import "testing"

// FuzzOverlay: arbitrary OVERLAY bodies and transcripts never panic; accepted
// messages re-encode to the same bytes; selection is symmetric (both peers
// agree) and never picks a candidate that either side reported in use.
func FuzzOverlay(f *testing.F) {
	f.Add(make([]byte, 32), []byte{0, 0, 0, 0, 0, 0, 0, 0}, []byte{1, 2, 0, 0, 0, 0, 0, 0})
	f.Add(make([]byte, 32), []byte{0xff, 1, 10, 88, 0, 0, 24, 0}, []byte{0, 0, 0, 0, 0, 0, 0, 0})
	f.Fuzz(func(t *testing.T, th, ma, mb []byte) {
		if len(th) < 32 {
			return
		}
		cands, _ := Candidates((*[32]byte)(th[:32]))
		a, errA := Parse(ma)
		b, errB := Parse(mb)
		if errA == nil && string(a.Marshal()) != string(ma) {
			t.Fatal("re-encoding differs")
		}
		if errA != nil || errB != nil {
			return
		}
		for _, i := range []Info{a, b} {
			if i.Forced.IsValid() && CheckForced(i.Forced) != nil {
				t.Fatalf("parsed a forced range that is not allowed: %v", i.Forced)
			}
		}
		c1, e1 := Choose(cands, a, b)
		c2, e2 := Choose(cands, b, a)
		if (e1 == nil) != (e2 == nil) || c1.Prefix != c2.Prefix {
			t.Fatalf("peers disagree: %v/%v %v/%v", c1.Prefix, e1, c2.Prefix, e2)
		}
		if e1 == nil && !c1.Forced {
			if (a.Collide|b.Collide)&(1<<c1.Index) != 0 || c1.Prefix != cands[c1.Index] {
				t.Fatal("picked a range in use")
			}
			for _, s := range c1.Skipped {
				if (a.Collide|b.Collide)&(1<<s) == 0 {
					t.Fatal("skipped a free range")
				}
			}
		}
		if e1 == nil && (!c1.Prefix.Contains(Host(c1.Prefix, 1)) || !c1.Prefix.Contains(Host(c1.Prefix, 2))) {
			t.Fatal("host addresses outside the range")
		}
	})
}
