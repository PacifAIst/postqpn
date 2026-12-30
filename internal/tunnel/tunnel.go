// SPDX-License-Identifier: MIT

package tunnel

import (
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"net/netip"
	"strings"
	"sync"

	"golang.zx2c4.com/wireguard/conn"
	"golang.zx2c4.com/wireguard/device"
	"golang.zx2c4.com/wireguard/tun"
)

// Config is everything WireGuard needs at the install of epoch 1
// (docs/PROTOCOL.md section 9.7).
type Config struct {
	PrivateKey [32]byte // this side's WireGuard static private key
	PeerPublic [32]byte
	PSK        [32]byte // wgpsk_1
	Endpoint   netip.AddrPort
	PeerIPs    []netip.Prefix // the peer's overlay addresses (/32, /128)
	Keepalive  int            // seconds; 25 per docs/PROTOCOL.md section 8.4

	// Initiate: this side starts the first WireGuard handshake as soon as it
	// is up. Exactly one side must, and it must be the side whose tunnel
	// starts first (R), docs/PROTOCOL.md section 9.7. When both send an
	// initiation at the same moment, each answers the other's, which discards
	// its own handshake state; both replies are rejected and nothing flows
	// until WireGuard's 5-second retry. The passive side's socket holds R's
	// early initiation until its device exists; it starts with keepalives off
	// and turns them on with EnableKeepalive.
	Initiate bool
}

// Tunnel is one running wireguard-go device with exactly one peer.
type Tunnel struct {
	mu        sync.Mutex
	dev       *device.Device
	peerHex   string
	closed    bool
	keepalive int  // interval to enable later (passive side)
	kaOn      bool // keepalives are on
}

// wireguard-go's log level. Silent in the product, so nothing it logs can
// carry key material; only debugging tests raise it.
var (
	logLevel  = device.LogLevelSilent
	logPrefix = ""
)

// ErrClosed means the tunnel was already closed.
var ErrClosed = errors.New("tunnel: closed")

// Start creates the WireGuard device on t (a TUN) and bind (the mux), with
// the peer and wgpsk_1, and brings it up. wireguard-go's own logging stays
// off, so nothing it logs can carry key material.
func Start(t tun.Device, bind conn.Bind, c *Config) (*Tunnel, error) {
	td, wb := quiet(t), bind
	if !c.Initiate {
		// Passive side: no outgoing tunnel packets before the first
		// handshake response, so this side never starts a crossing
		// handshake (gate.go).
		g := newGate(passiveGateTimeout)
		td, wb = &gatedTUN{Device: td, g: g}, &responseWatch{Bind: bind, g: g}
	}
	dev := device.NewDevice(td, wb, device.NewLogger(logLevel, logPrefix))
	var b strings.Builder
	fmt.Fprintf(&b, "private_key=%s\n", hex.EncodeToString(c.PrivateKey[:]))
	fmt.Fprintf(&b, "replace_peers=true\n")
	fmt.Fprintf(&b, "public_key=%s\n", hex.EncodeToString(c.PeerPublic[:]))
	fmt.Fprintf(&b, "preshared_key=%s\n", hex.EncodeToString(c.PSK[:]))
	fmt.Fprintf(&b, "endpoint=%s\n", c.Endpoint)
	// Keepalives make wireguard-go send a handshake initiation at Up; only
	// the initiating side may do that.
	if c.Keepalive > 0 && c.Initiate {
		fmt.Fprintf(&b, "persistent_keepalive_interval=%d\n", c.Keepalive)
	}
	fmt.Fprintf(&b, "replace_allowed_ips=true\n")
	for _, p := range c.PeerIPs {
		fmt.Fprintf(&b, "allowed_ip=%s\n", p)
	}
	// The configuration holds keys. Go strings cannot be overwritten, so it
	// simply becomes garbage after this call (best effort, PROTOCOL.md 11).
	err := dev.IpcSet(b.String())
	if err != nil {
		dev.Close()
		return nil, errors.New("tunnel: wireguard-go rejected the configuration")
	}
	if err := dev.Up(); err != nil {
		dev.Close()
		return nil, errors.New("tunnel: could not bring the WireGuard device up")
	}
	// Only now are the peers running: let the bind deliver WireGuard
	// datagrams, including any that arrived before this device existed.
	if a, ok := bind.(interface{ Activate() }); ok {
		a.Activate()
	}
	return &Tunnel{dev: dev, peerHex: hex.EncodeToString(c.PeerPublic[:]),
		keepalive: c.Keepalive, kaOn: c.Initiate && c.Keepalive > 0}, nil
}

// EnableKeepalive turns on persistent keepalives on the passive side, once
// the first handshake has completed (or after a fallback delay). Keepalives
// hold the NAT mapping open (docs/PROTOCOL.md section 8.4).
func (t *Tunnel) EnableKeepalive() error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed {
		return ErrClosed
	}
	if t.kaOn || t.keepalive <= 0 {
		return nil
	}
	conf := fmt.Sprintf("public_key=%s\nupdate_only=true\npersistent_keepalive_interval=%d\n", t.peerHex, t.keepalive)
	if err := t.dev.IpcSet(conf); err != nil {
		return errors.New("tunnel: wireguard-go rejected the keepalive setting")
	}
	t.kaOn = true
	return nil
}

// KeepaliveOn reports whether persistent keepalives are on.
func (t *Tunnel) KeepaliveOn() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.kaOn
}

// Refresh makes WireGuard use the network as it is now, after this device's
// network changed or it slept: a keepalive from the new address, which the
// peer then answers to; or, with restart (the session keys are too old to be
// accepted), a new handshake at once, without wireguard-go's pause of up to
// 5 s after an attempt that went out while there was no network.
func (t *Tunnel) Refresh(restart bool) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed {
		return ErrClosed
	}
	if !restart {
		t.dev.SendKeepalivesToPeersWithCurrentKeypair()
		return nil
	}
	if err := t.dev.Down(); err != nil {
		return err
	}
	return t.dev.Up()
}

// quietTUN hides the interface's own up/down events from wireguard-go.
// wireguard-go follows them by taking the device down and up; on a freshly
// created interface (macOS utun, Linux) that "flap" makes it send a second
// handshake initiation that collides with the peer's. PostQPN decides itself
// when the device is up (Start, Close). MTU updates still pass through.
type quietTUN struct {
	tun.Device
	events chan tun.Event
}

func quiet(t tun.Device) tun.Device {
	q := &quietTUN{Device: t, events: make(chan tun.Event, 4)}
	go func() {
		defer close(q.events)
		for e := range t.Events() {
			if e&tun.EventMTUUpdate != 0 {
				q.events <- tun.EventMTUUpdate
			}
		}
	}()
	return q
}

// Events returns only MTU updates.
func (q *quietTUN) Events() <-chan tun.Event { return q.events }

// SetPSK installs a new pre-shared key (docs/PROTOCOL.md section 9.7: epoch
// k ≥ 2). wireguard-go uses it from the next handshake on; the current session
// keys keep working.
func (t *Tunnel) SetPSK(psk *[32]byte) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed {
		return ErrClosed
	}
	conf := "public_key=" + t.peerHex + "\nupdate_only=true\npreshared_key=" + hex.EncodeToString(psk[:]) + "\n"
	err := t.dev.IpcSet(conf)
	if err != nil {
		return errors.New("tunnel: wireguard-go rejected the new pre-shared key")
	}
	return nil
}

// PSKMatches reports, in constant time, whether WireGuard currently holds
// psk as the peer's pre-shared key. It never returns the key itself; tests
// use it to check the install timing of docs/PROTOCOL.md section 9.7.
func (t *Tunnel) PSKMatches(psk *[32]byte) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed {
		return false
	}
	text, err := t.dev.IpcGet()
	if err != nil {
		return false
	}
	want := hex.EncodeToString(psk[:])
	for line := range strings.Lines(text) {
		if v, ok := strings.CutPrefix(strings.TrimSpace(line), "preshared_key="); ok {
			return subtle.ConstantTimeCompare([]byte(v), []byte(want)) == 1
		}
	}
	return false
}

// Stats are the counters `postqpn status` shows. They are read through
// wireguard-go's UAPI, whose output also contains keys; only these fields
// are kept.
type Stats struct {
	LastHandshakeSec int64
	RxBytes, TxBytes uint64
}

// Stats reads the peer's counters.
func (t *Tunnel) Stats() (Stats, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed {
		return Stats{}, ErrClosed
	}
	var s Stats
	text, err := t.dev.IpcGet()
	if err != nil {
		return s, err
	}
	for line := range strings.Lines(text) {
		k, v, _ := strings.Cut(strings.TrimSpace(line), "=")
		switch k {
		case "last_handshake_time_sec":
			fmt.Sscan(v, &s.LastHandshakeSec)
		case "rx_bytes":
			fmt.Sscan(v, &s.RxBytes)
		case "tx_bytes":
			fmt.Sscan(v, &s.TxBytes)
		}
	}
	return s, nil
}

// Down stops the device without removing it (tests use it to force a new
// handshake). Up starts it again.
func (t *Tunnel) Down() error { return t.dev.Down() }

// Up starts the device again after Down.
func (t *Tunnel) Up() error { return t.dev.Up() }

// Close stops WireGuard and removes the interface. wireguard-go keeps its
// own copies of the keys until its device is garbage-collected; that is the
// limit of erasure in Go (docs/PROTOCOL.md section 11).
func (t *Tunnel) Close() {
	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.closed {
		t.closed = true
		t.dev.Close()
	}
}
