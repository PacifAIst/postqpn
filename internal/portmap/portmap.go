// SPDX-License-Identifier: MIT

// Package portmap asks the local router to forward PostQPN's UDP port, with
// PCP (RFC 6887), NAT-PMP (RFC 6886) or UPnP-IGD, and keeps the mapping
// alive until Close (docs/PHASE4.md item A). The mapped address becomes a
// kind 4 candidate (docs/PROTOCOL.md 5.4) when it is public.
package portmap

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"sync"
	"time"

	"github.com/PacifAIst/postqpn/internal/netroute"
)

// Options configure Map. Zero values select the defaults.
type Options struct {
	Port     uint16        // our UDP port; the external port asked for is the same
	Lifetime time.Duration // asked-for lifetime (default 1 hour)
	Timeout  time.Duration // discovery budget (default 2.5 s)

	// Tests only.
	Gateway       netip.AddrPort // PCP/NAT-PMP server (default: default gateway, port 5351)
	SSDPAddr      string         // SSDP target (default 239.255.255.250:1900)
	noPMP, noUPnP bool
	allowLoopback bool // accept UPnP devices on 127.0.0.1
}

// Mapping is a port forwarding on the router, renewed until Close.
type Mapping struct {
	External netip.AddrPort // the router's external address and port
	Method   string         // "PCP", "NAT-PMP" or "UPnP"

	lifetime time.Duration                                // 0: permanent (UPnP without lease support)
	renew    func(context.Context) (time.Duration, error) // nil: nothing to renew
	del      func(context.Context)
	stop     chan struct{}
	once     sync.Once
	done     sync.WaitGroup
}

var cgnat = netip.MustParsePrefix("100.64.0.0/10")

// Public reports whether the external address can be reached from the
// Internet. A home router behind a carrier-grade NAT gets a private or
// 100.64/10 external address, and its mapping is useless to the peer.
func (m *Mapping) Public() bool {
	a := m.External.Addr()
	return a.IsGlobalUnicast() && !a.IsPrivate() && !cgnat.Contains(a)
}

// ErrNone means no method produced a mapping.
var ErrNone = errors.New("portmap: no port mapping available")

// Map asks the router for a mapping: PCP, then NAT-PMP, and in parallel
// UPnP-IGD. The first success wins; a later one is removed again.
func Map(ctx context.Context, o Options) (*Mapping, error) {
	if o.Port == 0 {
		return nil, errors.New("portmap: no port")
	}
	if o.Lifetime <= 0 {
		o.Lifetime = time.Hour
	}
	if o.Timeout <= 0 {
		o.Timeout = 2500 * time.Millisecond
	}
	if o.SSDPAddr == "" {
		o.SSDPAddr = ssdpAddr
	}
	if !o.Gateway.IsValid() && !o.noPMP {
		if gw, err := netroute.DefaultGateway(); err == nil {
			o.Gateway = netip.AddrPortFrom(gw, pmpPort)
		}
	}
	ctx, cancel := context.WithTimeout(ctx, o.Timeout)
	defer cancel()

	type result struct {
		m   *Mapping
		err error
	}
	results := make(chan result, 2)
	running := 0
	if !o.noPMP && o.Gateway.IsValid() {
		running++
		go func() {
			m, err := mapPMP(ctx, o.Gateway, o.Port, uint32(o.Lifetime/time.Second))
			results <- result{m, err}
		}()
	}
	if !o.noUPnP {
		local, err := localToward(o.SSDPAddr, o.Gateway)
		if err == nil {
			running++
			go func() {
				m, err := mapUPnP(ctx, o, local)
				results <- result{m, err}
			}()
		}
	}
	var won *Mapping
	for ; running > 0; running-- {
		r := <-results
		if r.err != nil || r.m == nil {
			continue
		}
		if won == nil {
			won = r.m
			cancel() // stop the other method
			continue
		}
		r.m.remove() // a second success: not needed
	}
	if won == nil {
		return nil, ErrNone
	}
	won.start()
	return won, nil
}

// localToward returns this device's address on the route to the gateway
// (or, without one, to the SSDP group). UDP "dial" sends nothing.
func localToward(ssdp string, gw netip.AddrPort) (netip.Addr, error) {
	target := ssdp
	if gw.IsValid() {
		target = gw.String()
	}
	c, err := net.Dial("udp4", target)
	if err != nil {
		return netip.Addr{}, err
	}
	defer c.Close()
	return c.LocalAddr().(*net.UDPAddr).AddrPort().Addr().Unmap(), nil
}

// start renews the mapping at half its lifetime until Close.
func (m *Mapping) start() {
	m.stop = make(chan struct{})
	if m.renew == nil || m.lifetime <= 0 {
		return
	}
	m.done.Add(1)
	go func() {
		defer m.done.Done()
		next := m.lifetime / 2
		for {
			select {
			case <-m.stop:
				return
			case <-time.After(next):
			}
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			lt, err := m.renew(ctx)
			cancel()
			switch {
			case err != nil:
				next = 30 * time.Second // try again soon; the old lease may still run
			case lt > 0:
				next = lt / 2
			}
		}
	}()
}

// Close stops renewing and removes the mapping from the router (best
// effort, at most a few seconds).
func (m *Mapping) Close() {
	m.once.Do(func() {
		if m.stop != nil {
			close(m.stop)
		}
		m.done.Wait()
		m.remove()
	})
}

func (m *Mapping) remove() {
	if m.del == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	m.del(ctx)
}
