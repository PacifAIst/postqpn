// SPDX-License-Identifier: AGPL-3.0-only

package tunnel

import (
	"bytes"
	"crypto/ecdh"
	"crypto/rand"
	"net/netip"
	"testing"
	"time"

	"golang.zx2c4.com/wireguard/conn"
	"golang.zx2c4.com/wireguard/tun/tuntest"

	"github.com/PacifAIst/postqpn/internal/mux"
)

// side is one peer: a loopback mux, an in-memory TUN and a WireGuard device.
type side struct {
	m   *mux.Mux
	tun *tuntest.ChannelTUN
	key *ecdh.PrivateKey
	ip  netip.Addr
	t   *Tunnel
}

func newSide(t *testing.T, ip string) *side {
	t.Helper()
	m, err := mux.Listen(mux.Options{Loopback: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { m.Close() })
	k, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return &side{m: m, tun: tuntest.NewChannelTUN(), key: k, ip: netip.MustParseAddr(ip)}
}

// startRole starts the device; initiate selects whether this side starts the
// first handshake (docs/PROTOCOL.md section 9.7: exactly one side does).
func (s *side) startRole(t *testing.T, peer *side, psk [32]byte, initiate bool) {
	t.Helper()
	c := &Config{
		Initiate:   initiate,
		PrivateKey: [32]byte(s.key.Bytes()),
		PeerPublic: [32]byte(peer.key.PublicKey().Bytes()),
		PSK:        psk,
		Endpoint:   netip.AddrPortFrom(netip.MustParseAddr("127.0.0.1"), peer.m.Port()),
		PeerIPs:    []netip.Prefix{netip.PrefixFrom(peer.ip, 32)},
		Keepalive:  25,
	}
	tu, err := Start(s.tun.TUN(), s.m.Bind(), c)
	if err != nil {
		t.Fatal(err)
	}
	s.t = tu
	t.Cleanup(tu.Close)
}

// ping sends one ICMP echo from a into the tunnel and reports whether b's TUN
// received exactly that packet within d.
func ping(a, b *side, d time.Duration) bool {
	pkt := tuntest.Ping(b.ip, a.ip)
	select {
	case a.tun.Outbound <- pkt:
	case <-time.After(d):
		return false
	}
	deadline := time.After(d)
	for {
		select {
		case got := <-b.tun.Inbound:
			if bytes.Equal(got, pkt) {
				return true
			}
		case <-deadline:
			return false
		}
	}
}

// controlStillWorks sends a PostQPN-control-class datagram from b to a and
// checks it arrives on a's control channel, beside WireGuard.
func controlStillWorks(t *testing.T, a, b *side) {
	t.Helper()
	d := append([]byte{0x56}, make([]byte, 40)...)
	if err := b.m.WriteTo(d, netip.AddrPortFrom(netip.MustParseAddr("127.0.0.1"), a.m.Port())); err != nil {
		t.Fatal(err)
	}
	select {
	case <-a.m.Control():
	case <-time.After(2 * time.Second):
		t.Fatal("control datagram lost while WireGuard shares the socket")
	}
}

func restart(t *testing.T, ss ...*side) {
	t.Helper()
	for _, s := range ss {
		if err := s.t.Down(); err != nil {
			t.Fatal(err)
		}
	}
	for _, s := range ss {
		if err := s.t.Up(); err != nil {
			t.Fatal(err)
		}
	}
}

// TestWireGuardOverMuxAndPSKInstall runs two real wireguard-go devices on the
// mux's Bind over loopback. It proves: data flows; the control channel keeps
// working beside WireGuard and while WireGuard's bind is closed; and the PSK
// really is in use: one side alone on a new PSK blocks the tunnel until the
// other side installs the same one (docs/PROTOCOL.md section 9.7).
func TestWireGuardOverMuxAndPSKInstall(t *testing.T) {
	a, b := newSide(t, "10.77.0.1"), newSide(t, "10.77.0.2")
	var psk1, psk2 [32]byte
	rand.Read(psk1[:])
	rand.Read(psk2[:])
	start := time.Now()
	a.startRole(t, b, psk1, true)  // R: up first, starts the handshake
	b.startRole(t, a, psk1, false) // I: up second, passive

	// A comes up first, so its first handshake hits B before B's bind is
	// open and is dropped; B's own handshake at Up must still connect them.
	// Generous timeout (the race detector slows everything); the measured
	// time is logged so a slow path (WireGuard's 5 s retry) is visible.
	if !ping(a, b, 20*time.Second) {
		t.Fatal("no traffic through the tunnel with matching PSKs")
	}
	t.Logf("first ping through the tunnel after %v", time.Since(start).Round(time.Millisecond))
	if !ping(b, a, 5*time.Second) {
		t.Fatal("no traffic in the other direction")
	}
	controlStillWorks(t, a, b)

	// While wireguard-go has its bind closed, control datagrams still arrive.
	if err := a.t.Down(); err != nil {
		t.Fatal(err)
	}
	controlStillWorks(t, a, b)
	if err := a.t.Up(); err != nil {
		t.Fatal(err)
	}

	// Only A installs psk2; a fresh handshake must fail.
	if err := a.t.SetPSK(&psk2); err != nil {
		t.Fatal(err)
	}
	restart(t, a, b)
	if ping(a, b, 1500*time.Millisecond) {
		t.Fatal("traffic passed with different PSKs on the two sides")
	}

	// B installs psk2 as well: the tunnel works again.
	if err := b.t.SetPSK(&psk2); err != nil {
		t.Fatal(err)
	}
	restart(t, a, b)
	if !ping(a, b, 8*time.Second) || !ping(b, a, 5*time.Second) {
		t.Fatal("no traffic after both sides installed the same new PSK")
	}

	st, err := a.t.Stats()
	if err != nil || st.LastHandshakeSec == 0 || st.TxBytes == 0 || st.RxBytes == 0 {
		t.Fatalf("stats %+v %v", st, err)
	}
	a.t.Close()
	if err := a.t.SetPSK(&psk1); err != ErrClosed {
		t.Fatal("SetPSK after Close must fail")
	}
}

func TestBindSemantics(t *testing.T) {
	m, err := mux.Listen(mux.Options{Loopback: true})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	b := m.Bind()
	fns, port, err := b.Open(0)
	if err != nil || len(fns) != 1 || port != m.Port() {
		t.Fatalf("open: %v %d", err, port)
	}
	if _, _, err := b.Open(0); err == nil {
		t.Fatal("double open accepted")
	}
	ep, err := b.ParseEndpoint("127.0.0.1:9")
	if err != nil || ep.DstToString() != "127.0.0.1:9" || len(ep.DstToBytes()) == 0 {
		t.Fatalf("endpoint: %v", err)
	}
	done := make(chan error, 1)
	go func() {
		bufs := [][]byte{make([]byte, 1500)}
		_, err := fns[0](bufs, make([]int, 1), make([]conn.Endpoint, 1))
		done <- err
	}()
	time.Sleep(50 * time.Millisecond)
	b.Close()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("receive after Close must return an error")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("receive did not return after Close")
	}
	if _, _, err := b.Open(0); err != nil {
		t.Fatalf("reopen: %v", err)
	}
	b.Close()
}

func udpLocal(s *side) netip.AddrPort {
	return netip.AddrPortFrom(netip.MustParseAddr("127.0.0.1"), s.m.Port())
}

func peerPrefix(s *side) []netip.Prefix { return []netip.Prefix{netip.PrefixFrom(s.ip, 32)} }
