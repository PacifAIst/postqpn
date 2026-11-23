// SPDX-License-Identifier: AGPL-3.0-only

package mux

import (
	"net"
	"net/netip"
	"sync"

	"golang.zx2c4.com/wireguard/conn"
)

// wgQueueSize bounds the WireGuard receive queue (docs/ARCHITECTURE.md 4.3).
const wgQueueSize = 1024

// Endpoint is a WireGuard endpoint: just the peer's address. PostQPN does not
// pin a source address.
type Endpoint struct {
	netip.AddrPort
}

// ClearSrc does nothing: no source pinning.
func (*Endpoint) ClearSrc() {}

// SrcToString is empty: no source pinning.
func (*Endpoint) SrcToString() string { return "" }

// DstToString is the peer's ip:port.
func (e *Endpoint) DstToString() string { return e.AddrPort.String() }

// DstToBytes is the same encoding as wireguard-go's StdNetEndpoint (used in
// mac2 cookies).
func (e *Endpoint) DstToBytes() []byte {
	b, _ := e.AddrPort.MarshalBinary()
	return b
}

// DstIP is the peer's IP.
func (e *Endpoint) DstIP() netip.Addr { return e.AddrPort.Addr() }

// SrcIP is the zero address: no source pinning.
func (*Endpoint) SrcIP() netip.Addr { return netip.Addr{} }

// Bind lets wireguard-go use the mux's socket (docs/ARCHITECTURE.md 4.3).
// Closing it stops WireGuard's receive function but never the sockets: the
// control channel and STUN keep working while wireguard-go reopens its bind.
type Bind struct {
	m *Mux

	mu        sync.Mutex
	open      bool
	activated bool // the WireGuard device is fully up (see Activate)
	closed    chan struct{}
}

var _ conn.Bind = (*Bind)(nil)

// Bind returns the mux's WireGuard binding. There is one per mux.
func (m *Mux) Bind() *Bind {
	m.bindOnce.Do(func() { m.bind = &Bind{m: m} })
	return m.bind
}

// Open starts delivering WireGuard datagrams. The port argument is ignored:
// the mux already owns the socket STUN and path discovery used.
func (b *Bind) Open(uint16) ([]conn.ReceiveFunc, uint16, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.open {
		return nil, 0, conn.ErrBindAlreadyOpen
	}
	select {
	case <-b.m.done:
		return nil, 0, net.ErrClosed
	default:
	}
	b.open = true
	closed := make(chan struct{})
	b.closed = closed
	if b.activated {
		b.m.wgOpen.Store(true)
		b.m.releaseEarly() // datagrams held while the bind was closed
	}
	// Otherwise WireGuard datagrams keep being held until Activate:
	// wireguard-go opens the bind *before* it starts its peers, and it drops
	// a handshake initiation for a peer that is not running yet
	// (device/noise-protocol.go, ConsumeMessageInitiation).
	recv := func(packets [][]byte, sizes []int, eps []conn.Endpoint) (int, error) {
		return b.receive(closed, packets, sizes, eps)
	}
	return []conn.ReceiveFunc{recv}, b.m.Port(), nil
}

// Activate is called once the WireGuard device is fully up (its peers are
// running). From then on WireGuard datagrams are delivered, starting with
// the ones held while there was no device (docs/PROTOCOL.md section 9.7).
func (b *Bind) Activate() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.activated = true
	if b.open {
		b.m.wgOpen.Store(true)
		b.m.releaseEarly()
	}
}

// receive blocks for one datagram, then takes whatever else is queued, up to
// len(packets), without blocking.
func (b *Bind) receive(closed chan struct{}, packets [][]byte, sizes []int, eps []conn.Endpoint) (int, error) {
	var p Packet
	select {
	case <-closed:
		return 0, net.ErrClosed
	case <-b.m.done:
		return 0, net.ErrClosed
	case p = <-b.m.wg:
	}
	n := 0
	for {
		sizes[n] = copy(packets[n], p.Data)
		eps[n] = &Endpoint{AddrPort: p.From}
		n++
		if n == len(packets) {
			return n, nil
		}
		select {
		case p = <-b.m.wg:
		default:
			return n, nil
		}
	}
}

// Close stops the receive function (it returns net.ErrClosed) and drops
// queued WireGuard datagrams. The sockets stay open.
func (b *Bind) Close() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if !b.open {
		return nil
	}
	b.open = false
	b.m.wgOpen.Store(false)
	close(b.closed)
	for {
		select {
		case <-b.m.wg:
		default:
			return nil
		}
	}
}

// SetMark does nothing: PostQPN does not use fwmark routing.
func (*Bind) SetMark(uint32) error { return nil }

// Send writes each buffer to the endpoint through the mux.
func (b *Bind) Send(bufs [][]byte, ep conn.Endpoint) error {
	e, ok := ep.(*Endpoint)
	if !ok {
		return conn.ErrWrongEndpointType
	}
	for _, buf := range bufs {
		if err := b.m.WriteTo(buf, e.AddrPort); err != nil {
			return err
		}
	}
	return nil
}

// ParseEndpoint parses "ip:port", as wireguard-go's StdNetBind does.
func (*Bind) ParseEndpoint(s string) (conn.Endpoint, error) {
	ap, err := netip.ParseAddrPort(s)
	if err != nil {
		return nil, err
	}
	return &Endpoint{AddrPort: netip.AddrPortFrom(ap.Addr().Unmap(), ap.Port())}, nil
}

// BatchSize is wireguard-go's ideal batch size.
func (*Bind) BatchSize() int { return conn.IdealBatchSize }
