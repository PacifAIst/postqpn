// SPDX-License-Identifier: MIT

package mux

import (
	"encoding/binary"
	"net/netip"
	"testing"
	"time"

	"golang.zx2c4.com/wireguard/conn"

	"github.com/PacifAIst/postqpn/internal/stun"
)

func TestClassify(t *testing.T) {
	var id [12]byte
	stunOK := stun.NewRequest(id)
	binary.BigEndian.PutUint16(stunOK[0:2], 0x0101)
	stunErr := stun.NewRequest(id)
	binary.BigEndian.PutUint16(stunErr[0:2], 0x0111)
	wgInit := make([]byte, 148)
	wgInit[0] = 1
	wgCookie := make([]byte, 148) // WireGuard index that equals the STUN cookie
	wgCookie[0] = 4
	binary.BigEndian.PutUint32(wgCookie[4:8], stun.MagicCookie)
	ctrlPkt := make([]byte, 28)
	ctrlPkt[0] = 0x55
	cases := []struct {
		name string
		d    []byte
		want Class
	}{
		{"STUN success", stunOK, ClassSTUN},
		{"STUN error", stunErr, ClassSTUN},
		{"STUN request (never accepted)", stun.NewRequest(id), ClassDrop},
		{"WireGuard initiation", wgInit, ClassWireGuard},
		{"WireGuard data whose index equals the cookie", wgCookie, ClassWireGuard},
		{"control", ctrlPkt, ClassControl},
		{"control too short", ctrlPkt[:27], ClassDrop},
		{"control type 0x5F", append([]byte{0x5F}, make([]byte, 27)...), ClassControl},
		{"type 0x60", append([]byte{0x60}, make([]byte, 27)...), ClassDrop},
		{"WireGuard type 5", append([]byte{5, 0, 0, 0}, make([]byte, 28)...), ClassDrop},
		{"WireGuard with non-zero reserved", append([]byte{1, 0, 1, 0}, make([]byte, 28)...), ClassDrop},
		{"empty", nil, ClassDrop},
		{"invite bundle (starts with P = 0x50) is never sent, but is short", []byte("PQN1"), ClassDrop},
	}
	for _, c := range cases {
		if got := Classify(c.d); got != c.want {
			t.Errorf("%s: got %d, want %d", c.name, got, c.want)
		}
	}
}

func TestLoopbackDemux(t *testing.T) {
	gotSTUN := make(chan netip.AddrPort, 1)
	a, err := Listen(Options{Loopback: true, OnSTUN: func(_ []byte, from netip.AddrPort) { gotSTUN <- from }})
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	b, err := Listen(Options{Loopback: true})
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	if !a.HasIPv4() || a.Port() == 0 {
		t.Fatal("no IPv4 socket")
	}
	dst := netip.AddrPortFrom(netip.MustParseAddr("127.0.0.1"), a.Port())
	junk := []byte("hello, are you there?")
	ctrlPkt := append([]byte{0x56}, make([]byte, 40)...)
	var id [12]byte
	resp := stun.NewRequest(id)
	binary.BigEndian.PutUint16(resp[0:2], 0x0101)
	for _, d := range [][]byte{junk, ctrlPkt, resp} {
		if err := b.WriteTo(d, dst); err != nil {
			t.Fatal(err)
		}
	}
	select {
	case p := <-a.Control():
		if p.Data[0] != 0x56 || p.From.Port() != b.Port() {
			t.Fatalf("control packet: %+v", p)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("control packet not delivered")
	}
	select {
	case from := <-gotSTUN:
		if from.Port() != b.Port() {
			t.Fatal("STUN source")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("STUN packet not delivered")
	}
	time.Sleep(50 * time.Millisecond)
	if _, _, dropped := a.Stats(); dropped < 1 {
		t.Fatal("junk was not dropped")
	}
	if a.HasIPv6() {
		dst6 := netip.AddrPortFrom(netip.IPv6Loopback(), a.Port())
		if err := b.WriteTo(ctrlPkt, dst6); err != nil {
			t.Fatal(err)
		}
		select {
		case p := <-a.Control():
			if !p.From.Addr().Is6() {
				t.Fatal("IPv6 packet arrived with an IPv4 source")
			}
		case <-time.After(2 * time.Second):
			t.Fatal("IPv6 control packet not delivered")
		}
	}
}

// TestEarlyWireGuardDatagrams: WireGuard datagrams that arrive before the
// device exists are held (at most earlyMax, at most earlyMaxAge old) and
// handed to WireGuard when its bind opens (docs/PROTOCOL.md section 9.7).
func TestEarlyWireGuardDatagrams(t *testing.T) {
	m, err := Listen(Options{Loopback: true})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	from := netip.MustParseAddrPort("127.0.0.1:9")
	for i := 0; i < earlyMax+5; i++ {
		m.deliverWG(Packet{Data: []byte{1, 0, 0, 0, byte(i)}, From: from})
	}
	m.earlyMu.Lock()
	m.early[0].at = time.Now().Add(-earlyMaxAge - time.Second) // one stale datagram
	n := len(m.early)
	m.earlyMu.Unlock()
	if n != earlyMax {
		t.Fatalf("%d held, want %d", n, earlyMax)
	}
	fns, _, err := m.Bind().Open(0)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Bind().Close()
	// Open alone must not deliver: wireguard-go starts its peers only after
	// opening the bind, and drops initiations for peers not yet running.
	m.earlyMu.Lock()
	held := len(m.early)
	m.earlyMu.Unlock()
	if held != earlyMax || m.wgOpen.Load() {
		t.Fatalf("datagrams released before Activate (%d still held, open=%v)", held, m.wgOpen.Load())
	}
	m.Bind().Activate()
	bufs := make([][]byte, 64)
	for i := range bufs {
		bufs[i] = make([]byte, 64)
	}
	got, err := fns[0](bufs, make([]int, 64), make([]conn.Endpoint, 64))
	if err != nil || got != earlyMax-1 {
		t.Fatalf("delivered %d (err %v), want %d fresh ones", got, err, earlyMax-1)
	}
	if bufs[0][4] != 6 { // the oldest kept was #5 (stale, dropped), so #6 comes first
		t.Fatalf("wrong order: first delivered #%d", bufs[0][4])
	}
}

// TestSetTTL: the joiner's pre-contact TTL (docs/PROTOCOL.md section 8.4)
// can be set on the IPv4 socket and restored to the system default.
func TestSetTTL(t *testing.T) {
	m, err := Listen(Options{Loopback: true})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	ttl0 := m.TTL()
	if ttl0 <= 0 {
		t.Fatalf("default TTL %d", ttl0)
	}
	if err := m.SetTTL(7); err != nil || m.TTL() != 7 {
		t.Fatalf("SetTTL(7): %v, TTL now %d", err, m.TTL())
	}
	if err := m.SetTTL(0); err != nil || m.TTL() != ttl0 {
		t.Fatalf("SetTTL(0): %v, TTL now %d, want %d", err, m.TTL(), ttl0)
	}
}
