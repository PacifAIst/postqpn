// SPDX-License-Identifier: MIT

package mux

import (
	"errors"
	"net"
	"net/netip"
	"sync"
	"sync/atomic"
	"time"

	"github.com/PacifAIst/postqpn/internal/ctrl"
	"github.com/PacifAIst/postqpn/internal/relay"
	"github.com/PacifAIst/postqpn/internal/stun"
)

// Class is the result of demultiplexing one datagram
// (docs/PROTOCOL.md section 6).
type Class uint8

// Datagram classes, tested in this order.
const (
	ClassDrop Class = iota
	ClassSTUN
	ClassWireGuard
	ClassControl
)

// Classify decides where a datagram goes. It reads at most the first 8 bytes
// and never fails.
func Classify(d []byte) Class {
	switch {
	case stun.IsResponse(d):
		return ClassSTUN
	case len(d) >= 4 && d[0] >= 1 && d[0] <= 4 && d[1] == 0 && d[2] == 0 && d[3] == 0:
		return ClassWireGuard
	case ctrl.IsControl(d), relay.IsMsg(d): // the relay's BOUND is only 2 bytes (PROTOCOL.md 6, 8.6)
		return ClassControl
	}
	return ClassDrop
}

// Packet is one received control datagram.
type Packet struct {
	Data []byte
	From netip.AddrPort
}

// Options configure Listen.
type Options struct {
	Port      uint16                              // 0 = random
	Loopback  bool                                // bind 127.0.0.1 and ::1 only (selftest, local tests)
	OnSTUN    func(d []byte, from netip.AddrPort) // receives STUN datagrams (copied)
	CtrlQueue int                                 // control channel buffer (default 256)
}

// Mux owns one UDP socket per address family, both on the same port.
type Mux struct {
	v4, v6 *net.UDPConn
	port   uint16
	onSTUN func([]byte, netip.AddrPort)
	ctrl   chan Packet
	wg     chan Packet // WireGuard datagrams for Bind (only while it is open)
	done   chan struct{}
	once   sync.Once
	rwg    sync.WaitGroup

	wgOpen   atomic.Bool
	bind     *Bind
	bindOnce sync.Once

	earlyMu sync.Mutex
	early   []earlyPacket // WireGuard datagrams that arrived before the device

	rxBytes, txBytes, dropped atomic.Uint64

	relay atomic.Pointer[relayRoute] // SetRelay
}

// relayRoute: datagrams to addr go out wrapped in a relay DATA header
// (PROTOCOL.md 8.6); the relay strips it and forwards to the other peer.
type relayRoute struct {
	addr   netip.AddrPort
	header []byte // 0x5F 0x03 ‖ session_id ‖ role
}

// SetRelay makes every datagram to the relay's address a relay DATA
// message for this session and role. Relay messages themselves (first byte
// 0x5F: BIND) go out as they are.
func (m *Mux) SetRelay(addr netip.AddrPort, sessionID [relay.SessionIDSize]byte, role byte) {
	addr = netip.AddrPortFrom(addr.Addr().Unmap(), addr.Port())
	m.relay.Store(&relayRoute{addr: addr, header: relay.AppendData(nil, sessionID, role, nil)})
}

// ErrNoSocket means neither address family could be opened.
var ErrNoSocket = errors.New("mux: could not open a UDP socket")

// Listen opens the sockets. If IPv6 is unavailable the mux runs IPv4-only
// (and the other way round).
func Listen(o Options) (*Mux, error) {
	if o.CtrlQueue <= 0 {
		o.CtrlQueue = 256
	}
	ip4, ip6 := netip.IPv4Unspecified(), netip.IPv6Unspecified()
	if o.Loopback {
		ip4, ip6 = netip.MustParseAddr("127.0.0.1"), netip.IPv6Loopback()
	}
	var v4, v6 *net.UDPConn
	var err error
	for attempt := 0; attempt < 10; attempt++ {
		v4, v6, err = listenPair(ip4, ip6, o.Port)
		if !errors.Is(err, errRetry) {
			break
		}
	}
	if err != nil {
		return nil, err
	}
	m := &Mux{v4: v4, v6: v6, onSTUN: o.OnSTUN, ctrl: make(chan Packet, o.CtrlQueue), wg: make(chan Packet, wgQueueSize), done: make(chan struct{})}
	if v4 != nil {
		m.port = uint16(v4.LocalAddr().(*net.UDPAddr).Port)
	} else {
		m.port = uint16(v6.LocalAddr().(*net.UDPAddr).Port)
	}
	for _, c := range []*net.UDPConn{v4, v6} {
		if c != nil {
			m.rwg.Add(1)
			go m.read(c)
		}
	}
	return m, nil
}

var errRetry = errors.New("mux: port taken on one family, retry")

// listenPair binds IPv4 first (choosing the port if port is 0), then IPv6 on
// the same port. Either family may be missing on a given machine.
func listenPair(ip4, ip6 netip.Addr, port uint16) (v4, v6 *net.UDPConn, err error) {
	v4, err4 := net.ListenUDP("udp4", net.UDPAddrFromAddrPort(netip.AddrPortFrom(ip4, port)))
	p := port
	if err4 == nil {
		p = uint16(v4.LocalAddr().(*net.UDPAddr).Port)
	} else {
		v4 = nil
	}
	v6, err6 := net.ListenUDP("udp6", net.UDPAddrFromAddrPort(netip.AddrPortFrom(ip6, p)))
	if err6 != nil {
		v6 = nil
		if v4 != nil && port == 0 && errors.Is(err6, errAddrInUse) {
			v4.Close() // the random port is taken on IPv6: pick another
			return nil, nil, errRetry
		}
	}
	if v4 == nil && v6 == nil {
		return nil, nil, ErrNoSocket
	}
	return v4, v6, nil
}

// Port is the UDP port both sockets use.
func (m *Mux) Port() uint16 { return m.port }

// HasIPv4 and HasIPv6 report which families are open.
func (m *Mux) HasIPv4() bool { return m.v4 != nil }

// HasIPv6 reports whether the IPv6 socket is open.
func (m *Mux) HasIPv6() bool { return m.v6 != nil }

// Control delivers authenticated-candidate control datagrams (not yet
// authenticated: the session does that).
func (m *Mux) Control() <-chan Packet { return m.ctrl }

// WriteTo sends one datagram from the socket of the destination's family.
func (m *Mux) WriteTo(b []byte, to netip.AddrPort) error {
	to = netip.AddrPortFrom(to.Addr().Unmap(), to.Port())
	c := m.v6
	if to.Addr().Is4() {
		c = m.v4
	}
	if c == nil {
		return errors.New("mux: no socket for that address family")
	}
	if r := m.relay.Load(); r != nil && to == r.addr && !relay.IsMsg(b) {
		b = append(append(make([]byte, 0, len(r.header)+len(b)), r.header...), b...)
	}
	n, err := c.WriteToUDPAddrPort(b, to)
	m.txBytes.Add(uint64(n))
	return err
}

// Stats returns bytes received and sent, and datagrams dropped.
func (m *Mux) Stats() (rx, tx, dropped uint64) {
	return m.rxBytes.Load(), m.txBytes.Load(), m.dropped.Load()
}

func (m *Mux) read(c *net.UDPConn) {
	defer m.rwg.Done()
	buf := make([]byte, 65536)
	for {
		n, from, err := c.ReadFromUDPAddrPort(buf)
		if err != nil {
			select {
			case <-m.done:
				return
			default:
			}
			if errors.Is(err, net.ErrClosed) {
				return
			}
			// Transient errors (for example an ICMP "port unreachable"
			// reported on Windows) must not stop the reader.
			time.Sleep(10 * time.Millisecond)
			continue
		}
		from = netip.AddrPortFrom(from.Addr().Unmap(), from.Port())
		d := buf[:n]
		m.rxBytes.Add(uint64(n))
		switch Classify(d) {
		case ClassSTUN:
			if m.onSTUN != nil {
				m.onSTUN(append([]byte(nil), d...), from)
			}
		case ClassControl:
			select {
			case m.ctrl <- Packet{Data: append([]byte(nil), d...), From: from}:
			default:
				m.dropped.Add(1) // session busy: UDP is lossy anyway
			}
		case ClassWireGuard:
			m.deliverWG(Packet{Data: append([]byte(nil), d...), From: from})
		default:
			// Everything else: silently dropped, never answered.
			m.dropped.Add(1)
		}
	}
}

// Close stops the readers and closes the sockets.
func (m *Mux) Close() error {
	m.once.Do(func() {
		close(m.done)
		for _, c := range []*net.UDPConn{m.v4, m.v6} {
			if c != nil {
				c.Close()
			}
		}
		m.rwg.Wait()
	})
	return nil
}

// Early WireGuard datagrams (docs/PROTOCOL.md section 9.7): at most
// earlyMax, each kept at most earlyMaxAge. They are not authenticated here;
// WireGuard authenticates them once its device exists, exactly as it does
// for any other datagram. The bound keeps strangers from using it for memory.
const (
	earlyMax    = 16
	earlyMaxAge = 3 * time.Second
)

type earlyPacket struct {
	p  Packet
	at time.Time
}

// deliverWG hands a WireGuard datagram to the device, or holds it while
// there is no device yet (the peer's first handshake arrives about half a
// round-trip before our tunnel starts; PROTOCOL.md 9.7). The open check and
// the hold happen under earlyMu, the lock under which setWGOpen flips the
// state and drains the buffer: a datagram can never be held after the drain
// and stay stranded (CI run 45182142713 lost a first handshake that way).
func (m *Mux) deliverWG(p Packet) {
	m.earlyMu.Lock()
	if !m.wgOpen.Load() {
		if len(m.early) == earlyMax {
			m.early = m.early[1:] // keep the most recent
			m.dropped.Add(1)
		}
		m.early = append(m.early, earlyPacket{p: p, at: time.Now()})
		m.earlyMu.Unlock()
		return
	}
	m.earlyMu.Unlock()
	select {
	case m.wg <- p:
	default:
		m.dropped.Add(1) // WireGuard busy: like a congested UDP path
	}
}

// setWGOpen starts or stops delivery to WireGuard. Opening first moves the
// still-fresh early datagrams into the queue, in arrival order and before
// any later datagram (the sends never block, so holding the lock is fine).
func (m *Mux) setWGOpen(open bool) {
	m.earlyMu.Lock()
	defer m.earlyMu.Unlock()
	m.wgOpen.Store(open)
	if !open {
		return
	}
	for _, e := range m.early {
		if time.Since(e.at) > earlyMaxAge {
			m.dropped.Add(1)
			continue
		}
		select {
		case m.wg <- e.p:
		default:
			m.dropped.Add(1)
		}
	}
	m.early = nil
}
