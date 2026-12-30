// SPDX-License-Identifier: MIT

package tunnel

import (
	"errors"
	"testing"
	"time"
)

// TestRefresh: either side may refresh a running tunnel, with a keepalive or
// with a new handshake (its network changed, or it slept past the age of
// WireGuard's keys). Packets must pass both ways right after it, well before
// wireguard-go's own 5-second retry, and the control channel stays.
func TestRefresh(t *testing.T) {
	a, b := newSide(t, "10.77.0.1"), newSide(t, "10.77.0.2")
	psk := [32]byte{1}
	b.startRole(t, a, psk, true)
	a.startRole(t, b, psk, false)
	if !ping(b, a, 5*time.Second) || !ping(a, b, 5*time.Second) {
		t.Fatal("the tunnel did not come up")
	}
	if err := a.t.EnableKeepalive(); err != nil {
		t.Fatal(err)
	}
	for i, s := range []*side{b, a} {
		peer := []*side{a, b}[i]
		for _, restart := range []bool{false, true} {
			// WireGuard ignores handshakes less than 20 ms apart; in the
			// product a restart comes minutes after the last one.
			time.Sleep(100 * time.Millisecond)
			before, _ := s.t.Stats()
			if err := s.t.Refresh(restart); err != nil {
				t.Fatal(err)
			}
			start := time.Now()
			// The refreshed side (the phone) sends first: a packet that the
			// other side seals with the old keys meanwhile is lost, as it
			// would be with keys that are too old.
			if !ping(s, peer, 2*time.Second) || !ping(peer, s, 2*time.Second) {
				t.Fatalf("restart %v: no packets within 2 s", restart)
			}
			t.Logf("restart %v: both ways after %v", restart, time.Since(start).Round(time.Millisecond))
			if after, _ := s.t.Stats(); after.TxBytes < before.TxBytes || after.RxBytes < before.RxBytes {
				t.Fatalf("restart %v: the counters went backwards: %+v, %+v", restart, before, after)
			}
			controlStillWorks(t, a, b)
		}
	}
	b.t.Close()
	if err := b.t.Refresh(true); !errors.Is(err, ErrClosed) {
		t.Fatalf("after Close: %v", err)
	}
}
