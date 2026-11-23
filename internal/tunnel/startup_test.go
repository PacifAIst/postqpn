// SPDX-License-Identifier: AGPL-3.0-only

package tunnel

import (
	"crypto/rand"
	"os"
	"sync"
	"testing"
	"time"

	"golang.zx2c4.com/wireguard/tun"
)

// TestStartupGap reproduces the session's order: one side's WireGuard comes
// up first (R, on PUMP_ACK) and the other about half a round-trip later (I,
// on PUMP_DONE). The first side's initial handshake is dropped (the other
// device does not exist yet); the tunnel must still carry traffic quickly,
// not only after WireGuard's 5-second handshake retry.
func TestStartupGap(t *testing.T) {
	for _, gap := range []time.Duration{0, 50 * time.Millisecond, 300 * time.Millisecond} {
		t.Run(gap.String(), func(t *testing.T) {
			a, b := newSide(t, "10.77.0.1"), newSide(t, "10.77.0.2")
			var psk [32]byte
			rand.Read(psk[:])
			a.startRole(t, b, psk, true) // R: up first, starts the handshake
			time.Sleep(gap)
			b.startRole(t, a, psk, false) // I: up second, passive; its socket held R's handshake
			start := time.Now()
			if !ping(a, b, 15*time.Second) {
				t.Fatal("no traffic")
			}
			took := time.Since(start)
			t.Logf("gap %v: first packet through after %v", gap, took.Round(time.Millisecond))
			if took > 2*time.Second {
				t.Errorf("first packet took %v: the startup handshake was lost and only WireGuard's retry worked", took.Round(time.Millisecond))
			}
		})
	}
}

// flapTUN wraps an in-memory TUN and lets a test emit interface events, as
// real interfaces do when the OS changes their flags (wireguard-go then takes
// the device down and up).
type flapTUN struct {
	tun.Device
	events chan tun.Event
	once   sync.Once
}

func newFlapTUN(inner tun.Device) *flapTUN {
	f := &flapTUN{Device: inner, events: make(chan tun.Event, 8)}
	f.events <- tun.EventUp
	return f
}

func (f *flapTUN) Events() <-chan tun.Event { return f.events }
func (f *flapTUN) File() *os.File           { return nil }
func (f *flapTUN) Close() error {
	f.once.Do(func() { close(f.events) })
	return f.Device.Close()
}

// TestStartupInterfaceFlap: the first side's interface reports down/up
// shortly after the tunnel starts (as macOS and Windows interfaces may). The
// tunnel must still come up quickly.
func TestStartupInterfaceFlap(t *testing.T) {
	for _, flapAfter := range []time.Duration{0, 20 * time.Millisecond, 100 * time.Millisecond} {
		t.Run(flapAfter.String(), func(t *testing.T) {
			a, b := newSide(t, "10.77.0.1"), newSide(t, "10.77.0.2")
			var psk [32]byte
			rand.Read(psk[:])
			ft := newFlapTUN(a.tun.TUN())
			c := &Config{
				Initiate:   true,
				PrivateKey: [32]byte(a.key.Bytes()), PeerPublic: [32]byte(b.key.PublicKey().Bytes()), PSK: psk,
				Endpoint: udpLocal(b), PeerIPs: peerPrefix(b), Keepalive: 25,
			}
			ta, err := Start(ft, a.m.Bind(), c)
			if err != nil {
				t.Fatal(err)
			}
			a.t = ta
			t.Cleanup(ta.Close)
			b.startRole(t, a, psk, false)
			time.Sleep(flapAfter)
			ft.events <- tun.EventDown
			ft.events <- tun.EventUp
			start := time.Now()
			if !ping(a, b, 15*time.Second) {
				t.Fatal("no traffic")
			}
			took := time.Since(start)
			t.Logf("flap %v after start: first packet through after %v", flapAfter, took.Round(time.Millisecond))
			if took > 2*time.Second {
				t.Errorf("first packet took %v after an interface flap", took.Round(time.Millisecond))
			}
		})
	}
}
