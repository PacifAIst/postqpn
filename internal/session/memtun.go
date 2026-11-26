// SPDX-License-Identifier: MIT

package session

import (
	"encoding/binary"
	"net/netip"
	"os"
	"sync"

	"golang.zx2c4.com/wireguard/tun"
)

// memTUN is an in-memory tun.Device, so selftest can run the real WireGuard
// data path without administrator rights. To the device, ToDevice packets
// look like traffic from local applications; FromDevice receives what
// arrives through the tunnel.
type memTUN struct {
	ToDevice   chan []byte
	FromDevice chan []byte
	events     chan tun.Event
	closed     chan struct{}
	once       sync.Once
}

func newMemTUN() *memTUN {
	t := &memTUN{
		ToDevice:   make(chan []byte, 16),
		FromDevice: make(chan []byte, 64),
		events:     make(chan tun.Event, 1),
		closed:     make(chan struct{}),
	}
	t.events <- tun.EventUp
	return t
}

func (t *memTUN) File() *os.File { return nil }

func (t *memTUN) Read(bufs [][]byte, sizes []int, offset int) (int, error) {
	select {
	case <-t.closed:
		return 0, os.ErrClosed
	case p := <-t.ToDevice:
		sizes[0] = copy(bufs[0][offset:], p)
		return 1, nil
	}
}

func (t *memTUN) Write(bufs [][]byte, offset int) (int, error) {
	for i, b := range bufs {
		p := append([]byte(nil), b[offset:]...)
		select {
		case <-t.closed:
			return i, os.ErrClosed
		case t.FromDevice <- p:
		default: // nobody reading: drop, like a full interface queue
		}
	}
	return len(bufs), nil
}

func (t *memTUN) MTU() (int, error)        { return 1420, nil }
func (t *memTUN) Name() (string, error)    { return "selftest", nil }
func (t *memTUN) Events() <-chan tun.Event { return t.events }
func (t *memTUN) BatchSize() int           { return 1 }

// MemTunnel returns an in-memory tunnel interface for tests (no OS
// interface, no privileges) and a function reporting whether the session
// has closed it.
func MemTunnel(name string) (*TunnelOptions, func() bool) {
	t := newMemTUN()
	closed := func() bool {
		select {
		case <-t.closed:
			return true
		default:
			return false
		}
	}
	return &TunnelOptions{Dev: t, Name: name}, closed
}

func (t *memTUN) Close() error {
	t.once.Do(func() {
		close(t.closed)
		close(t.events)
	})
	return nil
}

// ipv4Echo builds a minimal IPv4 ICMP echo request (enough for WireGuard,
// which checks only the IP header against the allowed addresses).
func ipv4Echo(src, dst netip.Addr, seq uint16) []byte {
	p := make([]byte, 20+8+16)
	p[0] = 0x45 // IPv4, 20-byte header
	binary.BigEndian.PutUint16(p[2:4], uint16(len(p)))
	p[8] = 64 // TTL
	p[9] = 1  // ICMP
	s, d := src.As4(), dst.As4()
	copy(p[12:16], s[:])
	copy(p[16:20], d[:])
	binary.BigEndian.PutUint16(p[10:12], checksum(p[:20]))
	p[20] = 8 // echo request
	binary.BigEndian.PutUint16(p[26:28], seq)
	copy(p[28:], "postqpn selftest")
	binary.BigEndian.PutUint16(p[22:24], checksum(p[20:]))
	return p
}

func checksum(b []byte) uint16 {
	var sum uint32
	for i := 0; i+1 < len(b); i += 2 {
		sum += uint32(binary.BigEndian.Uint16(b[i:]))
	}
	if len(b)%2 == 1 {
		sum += uint32(b[len(b)-1]) << 8
	}
	for sum>>16 != 0 {
		sum = sum&0xffff + sum>>16
	}
	return ^uint16(sum)
}
