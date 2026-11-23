// SPDX-License-Identifier: AGPL-3.0-only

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
}

// Tunnel is one running wireguard-go device with exactly one peer.
type Tunnel struct {
	mu      sync.Mutex
	dev     *device.Device
	peerHex string
	closed  bool
}

// ErrClosed means the tunnel was already closed.
var ErrClosed = errors.New("tunnel: closed")

// Start creates the WireGuard device on t (a TUN) and bind (the mux), with
// the peer and wgpsk_1, and brings it up. wireguard-go's own logging stays
// off, so nothing it logs can carry key material.
func Start(t tun.Device, bind conn.Bind, c *Config) (*Tunnel, error) {
	dev := device.NewDevice(t, bind, device.NewLogger(device.LogLevelSilent, ""))
	var b strings.Builder
	fmt.Fprintf(&b, "private_key=%s\n", hex.EncodeToString(c.PrivateKey[:]))
	fmt.Fprintf(&b, "replace_peers=true\n")
	fmt.Fprintf(&b, "public_key=%s\n", hex.EncodeToString(c.PeerPublic[:]))
	fmt.Fprintf(&b, "preshared_key=%s\n", hex.EncodeToString(c.PSK[:]))
	fmt.Fprintf(&b, "endpoint=%s\n", c.Endpoint)
	if c.Keepalive > 0 {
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
	return &Tunnel{dev: dev, peerHex: hex.EncodeToString(c.PeerPublic[:])}, nil
}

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
