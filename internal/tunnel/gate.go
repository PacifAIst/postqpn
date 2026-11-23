// SPDX-License-Identifier: AGPL-3.0-only

package tunnel

import (
	"sync"
	"time"

	"golang.zx2c4.com/wireguard/conn"
	"golang.zx2c4.com/wireguard/tun"
)

// The passive side's gate (docs/PROTOCOL.md section 9.7: exactly one side,
// R, starts the first WireGuard handshake).
//
// wireguard-go initiates a handshake on its own as soon as it has a packet
// to send and no session key. On the passive side (I) that happens when an
// application sends to the peer before R's first initiation has arrived, and
// the two initiations cross: each side answers the other's, which discards
// its own handshake state, both replies are rejected, and nothing flows until
// WireGuard's 5-second retry, which can cross again. Found in CI under the
// race detector, where the test's first ping raced R's initiation.
//
// The gate holds the passive side's outgoing tunnel packets (reads from the
// TUN; the operating system queues them meanwhile) until its WireGuard has
// sent its first handshake response. From then on wireguard-go itself does
// not initiate for 5 s (lastSentHandshake), and R's confirmation arrives
// within one round trip. If no response is ever sent, the gate opens after
// passiveGateTimeout so the passive side can still try on its own.
const passiveGateTimeout = 10 * time.Second

type gate struct {
	ch   chan struct{}
	once sync.Once
}

// newGate returns a closed gate that opens by itself after d. The timer is
// never stopped: firing after the gate opened is a no-op (sync.Once), and an
// unfired timer holds no goroutine.
func newGate(d time.Duration) *gate {
	g := &gate{ch: make(chan struct{})}
	time.AfterFunc(d, g.open)
	return g
}

func (g *gate) open() {
	g.once.Do(func() { close(g.ch) })
}

func (g *gate) isOpen() bool {
	select {
	case <-g.ch:
		return true
	default:
		return false
	}
}

// gatedTUN blocks Read until the gate opens. Close opens it, so a blocked
// Read returns (with the underlying device's error).
type gatedTUN struct {
	tun.Device
	g *gate
}

func (t *gatedTUN) Read(bufs [][]byte, sizes []int, offset int) (int, error) {
	<-t.g.ch
	return t.Device.Read(bufs, sizes, offset)
}

func (t *gatedTUN) Close() error {
	t.g.open()
	return t.Device.Close()
}

// responseWatch opens the gate when WireGuard sends a handshake response
// (message type 2: 02 00 00 00).
type responseWatch struct {
	conn.Bind
	g *gate
}

func (w *responseWatch) Send(bufs [][]byte, ep conn.Endpoint) error {
	if !w.g.isOpen() {
		for _, b := range bufs {
			if len(b) >= 4 && b[0] == 2 && b[1] == 0 && b[2] == 0 && b[3] == 0 {
				w.g.open()
				break
			}
		}
	}
	return w.Bind.Send(bufs, ep)
}
