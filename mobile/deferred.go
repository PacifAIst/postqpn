// SPDX-License-Identifier: MIT

package mobile

import (
	"os"
	"sync"

	"golang.zx2c4.com/wireguard/tun"
)

// deferredTUN is the tunnel device the session holds before Android has
// created the real one. Android's VpnService needs the interface's address
// before it hands over a file descriptor, and PostQPN agrees on the address
// only after the post-quantum exchange (PROTOCOL.md 9.8). The session calls
// TunnelOptions.Configure with the address just before it starts WireGuard
// on the device; Configure asks Android for the interface and sets it here.
type deferredTUN struct {
	ready  chan struct{} // closed once inner is set
	inner  tun.Device
	events chan tun.Event
	closed chan struct{}
	once   sync.Once
}

func newDeferredTUN() *deferredTUN {
	return &deferredTUN{ready: make(chan struct{}), events: make(chan tun.Event, 4), closed: make(chan struct{})}
}

// set hands over the real device (once). The event channel closes with the
// device: WireGuard's event worker waits for that, and until 2026-12-30 it
// never came, so every reconnect left a worker and its device in memory.
func (d *deferredTUN) set(dev tun.Device) {
	d.inner = dev
	close(d.ready)
	go func() {
		defer close(d.events)
		for e := range dev.Events() {
			select {
			case d.events <- e:
			case <-d.closed:
				return
			}
		}
	}()
}

func (d *deferredTUN) dev() tun.Device {
	select {
	case <-d.ready:
		return d.inner
	default:
		return nil
	}
}

func (d *deferredTUN) File() *os.File {
	if x := d.dev(); x != nil {
		return x.File()
	}
	return nil
}

func (d *deferredTUN) Read(bufs [][]byte, sizes []int, offset int) (int, error) {
	select {
	case <-d.ready:
		return d.inner.Read(bufs, sizes, offset)
	case <-d.closed:
		return 0, os.ErrClosed
	}
}

func (d *deferredTUN) Write(bufs [][]byte, offset int) (int, error) {
	if x := d.dev(); x != nil {
		return x.Write(bufs, offset)
	}
	return len(bufs), nil // nothing to deliver to yet
}

func (d *deferredTUN) MTU() (int, error) {
	if x := d.dev(); x != nil {
		return x.MTU()
	}
	return tunnelMTU, nil
}

func (d *deferredTUN) Name() (string, error)    { return "PostQPN", nil }
func (d *deferredTUN) Events() <-chan tun.Event { return d.events }

func (d *deferredTUN) BatchSize() int {
	if x := d.dev(); x != nil {
		return x.BatchSize()
	}
	return 1
}

func (d *deferredTUN) Close() error {
	var err error
	d.once.Do(func() {
		close(d.closed)
		if x := d.dev(); x != nil {
			err = x.Close()
		} else {
			close(d.events)
		}
	})
	return err
}

// tunnelMTU is the MTU the app gives Android's VPN interface.
const tunnelMTU = 1280
