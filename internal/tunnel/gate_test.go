// SPDX-License-Identifier: AGPL-3.0-only

package tunnel

import (
	"bytes"
	"crypto/rand"
	"testing"
	"time"

	"golang.zx2c4.com/wireguard/tun/tuntest"
)

// TestPassiveSideDataBeforeHandshake: an application on the passive side (I)
// sends to the peer before R's tunnel even exists. Without the gate, I's
// WireGuard initiates on its own, the initiation waits in R's early buffer,
// and R's own initiation at start-up crosses it: both replies are rejected
// and the packet arrives only after WireGuard's 5-second retry (or later).
// With the gate the packet waits in I's TUN until I has answered R's
// initiation, and arrives at once.
func TestPassiveSideDataBeforeHandshake(t *testing.T) {
	r, i := newSide(t, "10.77.0.1"), newSide(t, "10.77.0.2")
	var psk [32]byte
	rand.Read(psk[:])
	i.startRole(t, r, psk, false) // passive, up first (as when I agrees first)
	pkt := tuntest.Ping(r.ip, i.ip)
	// The application's first packet. A real TUN queues it in the kernel
	// while the gate holds reads; the in-memory TUN is an unbuffered
	// channel, so a goroutine plays the queue.
	go func() {
		select {
		case i.tun.Outbound <- pkt:
		case <-time.After(15 * time.Second):
		}
	}()
	time.Sleep(300 * time.Millisecond) // R's tunnel starts a little later
	start := time.Now()
	r.startRole(t, i, psk, true)
	deadline := time.After(10 * time.Second)
	for {
		select {
		case got := <-r.tun.Inbound:
			if !bytes.Equal(got, pkt) {
				continue
			}
			d := time.Since(start)
			t.Logf("the passive side's first packet arrived %v after R started", d.Round(time.Millisecond))
			if d > 2*time.Second {
				t.Fatalf("first packet needed %v: the handshakes crossed and only the 5 s retry worked", d.Round(time.Millisecond))
			}
			return
		case <-deadline:
			t.Fatal("the passive side's first packet never arrived")
		}
	}
}

// TestGateOpensOnTimeout: without any handshake response the gate still
// opens after its timeout, so the passive side is never stuck forever.
func TestGateOpensOnTimeout(t *testing.T) {
	g := newGate(50 * time.Millisecond)
	if g.isOpen() {
		t.Fatal("gate open at once")
	}
	select {
	case <-g.ch:
	case <-time.After(2 * time.Second):
		t.Fatal("gate did not open after its timeout")
	}
	g.open() // idempotent
}
