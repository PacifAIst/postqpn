// SPDX-License-Identifier: AGPL-3.0-only

package stun

import (
	"context"
	"crypto/rand"
	"errors"
	"net"
	"net/netip"
	"sync"
	"time"
)

// Retransmission schedule: sends at 0, 0.5, 1.5 and 3.5 s, gives up at 7.5 s
// (RFC 8489's 500 ms doubling RTO with 4 instead of 7 transmissions, to keep
// the command line responsive; docs/PROTOCOL.md section 8.1).
var schedule = []time.Duration{0, 500 * time.Millisecond, 1500 * time.Millisecond, 3500 * time.Millisecond}

const giveUp = 7500 * time.Millisecond

// DefaultServers are used unless --stun or --no-stun is given.
var DefaultServers = []string{"stun.l.google.com:19302", "stun.cloudflare.com:3478"}

// ErrTimeout means the server did not answer.
var ErrTimeout = errors.New("stun: no answer")

// Client runs STUN transactions over a socket it does not own: it sends
// through the given function and is fed responses through Handle.
type Client struct {
	send func(b []byte, to netip.AddrPort) error

	mu      sync.Mutex
	pending map[[TxIDSize]byte]*txn
}

type txn struct {
	server netip.AddrPort
	done   chan result
}

type result struct {
	mapped netip.AddrPort
	err    error
}

// NewClient returns a client that sends with send.
func NewClient(send func(b []byte, to netip.AddrPort) error) *Client {
	return &Client{send: send, pending: map[[TxIDSize]byte]*txn{}}
}

// Handle is called by the socket reader for every datagram classified as
// STUN. Responses that match no outstanding transaction are ignored, so a
// stranger cannot inject answers without guessing a 96-bit transaction ID.
func (c *Client) Handle(d []byte, from netip.AddrPort) {
	if !IsResponse(d) {
		return
	}
	id := TxIDOf(d)
	c.mu.Lock()
	t := c.pending[id]
	if t != nil && sameEndpoint(t.server, from) {
		delete(c.pending, id)
	} else {
		t = nil
	}
	c.mu.Unlock()
	if t == nil {
		return
	}
	r, err := ParseResponse(d)
	res := result{err: err}
	if err == nil {
		res.mapped = r.Mapped
	}
	t.done <- res
}

func sameEndpoint(a, b netip.AddrPort) bool {
	return a.Addr().Unmap() == b.Addr().Unmap() && a.Port() == b.Port()
}

// Query runs one Binding transaction against server.
func (c *Client) Query(ctx context.Context, server netip.AddrPort) (netip.AddrPort, error) {
	var id [TxIDSize]byte
	if _, err := rand.Read(id[:]); err != nil {
		return netip.AddrPort{}, err
	}
	t := &txn{server: server, done: make(chan result, 1)}
	c.mu.Lock()
	c.pending[id] = t
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		delete(c.pending, id)
		c.mu.Unlock()
	}()

	req := NewRequest(id)
	start := time.Now()
	timer := time.NewTimer(0) // fires at once: first transmission
	defer timer.Stop()
	for sent := 0; ; {
		select {
		case r := <-t.done:
			return r.mapped, r.err
		case <-ctx.Done():
			return netip.AddrPort{}, ctx.Err()
		case <-timer.C:
			if sent == len(schedule) {
				return netip.AddrPort{}, ErrTimeout
			}
			if err := c.send(req, server); err != nil {
				return netip.AddrPort{}, err
			}
			sent++
			next := giveUp
			if sent < len(schedule) {
				next = schedule[sent]
			}
			timer.Reset(next - time.Since(start))
		}
	}
}

// Resolve looks up a host:port STUN server for one address family
// ("ip4" or "ip6").
func Resolve(ctx context.Context, hostport, network string) (netip.AddrPort, error) {
	host, portStr, err := net.SplitHostPort(hostport)
	if err != nil {
		return netip.AddrPort{}, err
	}
	port, err := net.DefaultResolver.LookupPort(ctx, "udp", portStr)
	if err != nil {
		return netip.AddrPort{}, err
	}
	if a, err := netip.ParseAddr(host); err == nil {
		if (network == "ip4") != a.Unmap().Is4() {
			return netip.AddrPort{}, errors.New("stun: server address has the wrong family")
		}
		return netip.AddrPortFrom(a.Unmap(), uint16(port)), nil
	}
	addrs, err := net.DefaultResolver.LookupNetIP(ctx, network, host)
	if err != nil {
		return netip.AddrPort{}, err
	}
	if len(addrs) == 0 {
		return netip.AddrPort{}, errors.New("stun: no address for server")
	}
	return netip.AddrPortFrom(addrs[0].Unmap(), uint16(port)), nil
}

// Discover queries every server in parallel for one family and returns one
// observation per server that resolved.
func (c *Client) Discover(ctx context.Context, servers []string, network string) []Observation {
	var wg sync.WaitGroup
	obs := make([]Observation, len(servers))
	ok := make([]bool, len(servers))
	for i, s := range servers {
		wg.Add(1)
		go func(i int, s string) {
			defer wg.Done()
			addr, err := Resolve(ctx, s, network)
			if err != nil {
				return
			}
			ok[i] = true
			obs[i].Name, obs[i].Server = s, addr
			if m, err := c.Query(ctx, addr); err == nil {
				obs[i].Mapped = m
			}
		}(i, s)
	}
	wg.Wait()
	out := obs[:0]
	for i := range obs {
		if ok[i] {
			out = append(out, obs[i])
		}
	}
	return out
}
