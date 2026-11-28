// SPDX-License-Identifier: MIT

package tunnel

import (
	"crypto/rand"
	"encoding/binary"
	"net/netip"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/PacifAIst/postqpn/internal/netroute"
)

// TestRealInterface creates this operating system's real tunnel interface,
// gives it 10.77.0.1 with the same code the product uses, and runs the OS's
// own ping to 10.77.0.2. The peer is a WireGuard device on an in-memory TUN in
// this process that answers ICMP echo requests. A reply proves: interface
// creation, address and route configuration, WireGuard on the mux, and the
// path back. Needs administrator rights (and wintun.dll on Windows), so it is
// opt-in: POSTQPN_TUN_TEST=1. CI runs it on Linux, Windows and macOS.
func TestRealInterface(t *testing.T) {
	if os.Getenv("POSTQPN_TUN_TEST") != "1" {
		t.Skip("set POSTQPN_TUN_TEST=1 and run with administrator rights")
	}
	iface, err := CreateInterface()
	if err != nil {
		t.Fatalf("creating the interface: %v", err)
	}
	t.Logf("interface %s", iface.Name)
	if err := iface.Configure(OverlayNet, OverlayInviter, OverlayJoiner); err != nil {
		iface.Dev.Close()
		t.Fatalf("configuring: %v", err)
	}

	a, b := newSide(t, "10.77.0.1"), newSide(t, "10.77.0.2")
	var psk [32]byte
	rand.Read(psk[:])
	ta, err := Start(iface.Dev, a.m.Bind(), &Config{
		Initiate:   true, // like R: up first, starts the handshake
		PrivateKey: [32]byte(a.key.Bytes()), PeerPublic: [32]byte(b.key.PublicKey().Bytes()), PSK: psk,
		Endpoint: netip.AddrPortFrom(netip.MustParseAddr("127.0.0.1"), b.m.Port()),
		PeerIPs:  []netip.Prefix{netip.MustParsePrefix("10.77.0.2/32")}, Keepalive: 25,
	})
	if err != nil {
		iface.Dev.Close()
		t.Fatal(err)
	}
	defer ta.Close()
	b.startRole(t, a, psk, false) // like I: up second, passive

	// 1. WireGuard: the handshake must complete within 2 s of both being up.
	hsStart := time.Now()
	for {
		if st, err := ta.Stats(); err == nil && st.LastHandshakeSec > 0 {
			break
		}
		if time.Since(hsStart) > 10*time.Second {
			t.Fatal("no WireGuard handshake within 10 s")
		}
		time.Sleep(10 * time.Millisecond)
	}
	hs := time.Since(hsStart)
	t.Logf("WireGuard handshake completed %v after both devices were up", hs.Round(time.Millisecond))
	if hs > 2*time.Second {
		t.Errorf("handshake needed %v: the startup handshake failed and only WireGuard's 5 s retry worked", hs.Round(time.Millisecond))
	}

	// 2. The operating system: its ping must reach the peer promptly.
	var answered atomic.Int32
	var firstAnswer atomic.Int64 // nanoseconds after the OS ping started
	pingStart := time.Now()
	go func() {
		for pkt := range b.tun.Inbound {
			if reply := echoReply(pkt); reply != nil {
				if answered.Add(1) == 1 {
					firstAnswer.Store(int64(time.Since(pingStart)))
				}
				select {
				case b.tun.Outbound <- reply:
				case <-time.After(time.Second):
				}
			}
		}
	}()

	args := []string{"-c", "4", "10.77.0.2"}
	if runtime.GOOS == "windows" {
		args = []string{"-n", "4", "10.77.0.2"}
	}
	out, err := exec.Command("ping", args...).CombinedOutput()
	t.Logf("ping output:\n%s", out)
	if err != nil || answered.Load() == 0 {
		t.Fatalf("the operating system's ping did not get through the tunnel (err %v, %d echo requests answered)", err, answered.Load())
	}
	first := time.Duration(firstAnswer.Load())
	t.Logf("first echo request reached the peer %v after the OS ping started", first.Round(time.Millisecond))
	if first > 2*time.Second {
		t.Errorf("the OS's first packet needed %v although WireGuard was ready: the interface was not routing yet", first.Round(time.Millisecond))
	}
}

// TestRealExitClient is TestRealInterface for the desktop exit client
// (allroutes.go). With RouteAll on: the OS's own ping to an Internet address
// (198.51.100.7, a documentation address that nobody answers) must go into
// the tunnel and get the in-process peer's answer; the pin must keep the
// peer's address (here 203.0.113.9) on the path it had; and once the
// session ends, no route of the exit client may be left. While it runs, all
// of the machine's traffic goes into the test tunnel for a few seconds. CI
// runs it on all six systems (opt-in like TestRealInterface).
func TestRealExitClient(t *testing.T) {
	if os.Getenv("POSTQPN_TUN_TEST") != "1" {
		t.Skip("set POSTQPN_TUN_TEST=1 and run with administrator rights")
	}
	pinned := netip.MustParseAddr("203.0.113.9")
	far := netip.MustParseAddr("198.51.100.7")
	before, err := pathTo(pinned)
	if err != nil {
		t.Skipf("no default route on this machine: %v", err)
	}
	t.Logf("path to %s before: gateway %v, interface %s", pinned, before.gw, before.dev)

	iface, err := CreateInterface()
	if err != nil {
		t.Fatalf("creating the interface: %v", err)
	}
	if err := iface.Configure(OverlayNet, OverlayInviter, OverlayJoiner); err != nil {
		iface.Dev.Close()
		t.Fatalf("configuring: %v", err)
	}
	a, b := newSide(t, "10.77.0.1"), newSide(t, "10.77.0.2")
	var psk [32]byte
	rand.Read(psk[:])
	ta, err := Start(iface.Dev, a.m.Bind(), &Config{
		Initiate:   true,
		PrivateKey: [32]byte(a.key.Bytes()), PeerPublic: [32]byte(b.key.PublicKey().Bytes()), PSK: psk,
		Endpoint: netip.AddrPortFrom(netip.MustParseAddr("127.0.0.1"), b.m.Port()),
		PeerIPs:  []netip.Prefix{netip.MustParsePrefix("0.0.0.0/0")}, Keepalive: 25, // an exit client's peer
	})
	if err != nil {
		iface.Dev.Close()
		t.Fatal(err)
	}
	tunOpen := true
	defer func() {
		if tunOpen {
			ta.Close()
		}
	}()
	b.startRole(t, a, psk, false)
	for start := time.Now(); ; time.Sleep(10 * time.Millisecond) {
		if st, err := ta.Stats(); err == nil && st.LastHandshakeSec > 0 {
			break
		}
		if time.Since(start) > 10*time.Second {
			t.Fatal("no WireGuard handshake within 10 s")
		}
	}

	r, err := RouteAll(iface.Name, pinned)
	if err != nil {
		t.Fatalf("RouteAll: %v", err)
	}
	defer r.Close()
	t.Logf("DNS %v %q, IPv6 kept off: %v", r.DNS, r.DNSNote, r.IPv6Off)
	if n, ok := exitDNSRules(t); ok && n != 1 {
		t.Errorf("Windows DNS rules while connected: %d, want 1", n)
	}
	if h, err := pathTo(pinned); err != nil || h != before {
		t.Errorf("the pinned address left its path: %+v (%v), want %+v", h, err, before)
	}
	if h, err := pathTo(far); err != nil || !r.isTunnel(h) {
		t.Errorf("%s does not go into the tunnel: %+v (%v), tunnel %q", far, h, err, tunnelDev(iface.Name))
	}

	var answered atomic.Int32
	go func() {
		for pkt := range b.tun.Inbound {
			if reply := echoReply(pkt); reply != nil {
				answered.Add(1)
				select {
				case b.tun.Outbound <- reply:
				case <-time.After(time.Second):
				}
			}
		}
	}()
	args := []string{"-c", "3", far.String()}
	if runtime.GOOS == "windows" {
		args = []string{"-n", "3", far.String()}
	}
	out, err := exec.Command("ping", args...).CombinedOutput()
	t.Logf("ping output:\n%s", out)
	if err != nil || answered.Load() == 0 {
		t.Fatalf("the OS's ping to %s did not go through the tunnel (err %v, %d echo requests answered)", far, err, answered.Load())
	}

	// The end of the session: the pin removed, the halves gone with the
	// interface.
	r.Close()
	if n, ok := exitDNSRules(t); ok && n != 0 {
		t.Errorf("Windows DNS rules left after the session: %d", n)
	}
	ta.Close()
	tunOpen = false
	var left []netip.Prefix
	for start := time.Now(); time.Since(start) < 10*time.Second; time.Sleep(200 * time.Millisecond) {
		rs, err := netroute.Table()
		if err != nil {
			t.Fatalf("reading the route table: %v", err)
		}
		left = nil
		for _, rt := range rs {
			if rt.Dst == hostPrefix(pinned) || slices.Contains(halves4, rt.Dst) {
				left = append(left, rt.Dst)
			}
		}
		if len(left) == 0 {
			return
		}
	}
	t.Fatalf("routes left after the session: %v", left)
}

// echoReply turns an IPv4 ICMP echo request into its reply, or returns nil.
func echoReply(p []byte) []byte {
	if len(p) < 28 || p[0]>>4 != 4 || p[9] != 1 {
		return nil
	}
	hl := int(p[0]&0x0f) * 4
	if hl < 20 || len(p) < hl+8 || p[hl] != 8 {
		return nil
	}
	r := append([]byte(nil), p...)
	copy(r[12:16], p[16:20])
	copy(r[16:20], p[12:16])
	r[hl] = 0 // echo reply
	binary.BigEndian.PutUint16(r[hl+2:], 0)
	binary.BigEndian.PutUint16(r[hl+2:], sum16(r[hl:]))
	binary.BigEndian.PutUint16(r[10:12], 0)
	binary.BigEndian.PutUint16(r[10:12], sum16(r[:hl]))
	return r
}

func sum16(b []byte) uint16 {
	var s uint32
	for i := 0; i+1 < len(b); i += 2 {
		s += uint32(binary.BigEndian.Uint16(b[i:]))
	}
	if len(b)%2 == 1 {
		s += uint32(b[len(b)-1]) << 8
	}
	for s>>16 != 0 {
		s = s&0xffff + s>>16
	}
	return ^uint16(s)
}
