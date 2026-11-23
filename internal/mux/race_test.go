// SPDX-License-Identifier: AGPL-3.0-only

package mux

import (
	"sync/atomic"
	"testing"
)

// TestEarlyHandoverRace: WireGuard datagrams that arrive while Activate runs
// must reach the WireGuard queue, never stay stranded in the early buffer
// (CI run 45182142713, macOS: the first handshake initiation was stranded
// and only WireGuard's 5 s retry completed the handshake).
func TestEarlyHandoverRace(t *testing.T) {
	stranded := 0
	for i := 0; i < 500; i++ {
		m, err := Listen(Options{Loopback: true})
		if err != nil {
			t.Fatal(err)
		}
		b := m.Bind()
		if _, _, err := b.Open(0); err != nil {
			t.Fatal(err)
		}
		var stop atomic.Bool
		running, done := make(chan struct{}), make(chan struct{})
		go func() {
			close(running)
			for !stop.Load() {
				m.deliverWG(Packet{Data: []byte{1, 0, 0, 0}})
				for len(m.wg) > 0 { // keep the queue from filling up
					<-m.wg
				}
			}
			close(done)
		}()
		<-running
		b.Activate()
		stop.Store(true)
		<-done
		m.earlyMu.Lock()
		stranded += len(m.early)
		m.earlyMu.Unlock()
		m.Close()
	}
	if stranded != 0 {
		t.Fatalf("%d datagrams stranded in the early buffer after Activate", stranded)
	}
}
