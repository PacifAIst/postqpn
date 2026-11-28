// SPDX-License-Identifier: MIT

package tunnel

import (
	"crypto/ecdh"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"net"
	"net/netip"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"golang.zx2c4.com/wireguard/conn"
	"golang.zx2c4.com/wireguard/device"
	"golang.zx2c4.com/wireguard/tun/tuntest"

	"github.com/PacifAIst/postqpn/internal/mux"
)

// TestThroughputMuxVsStdBind compares WireGuard's data path over this
// project's socket demultiplexer (mux.Bind, docs/ARCHITECTURE.md 4.1) with
// plain wireguard-go on its default bind (conn.NewDefaultBind), on loopback
// UDP with in-memory TUNs on both ends. Everything else is identical: the same
// wireguard-go, keys, PSK and packets. It measures the cost of sharing one
// UDP port with STUN and the control channel, not a real network.
//
// Opt-in (it takes a few seconds per run and prints a table):
//
//	POSTQPN_BENCH=1 go test ./internal/tunnel -run TestThroughputMuxVsStdBind -v
//
// POSTQPN_BENCH_SECONDS sets the duration per run (default 5),
// POSTQPN_BENCH_RUNS the repetitions per bind (default 3).
func TestThroughputMuxVsStdBind(t *testing.T) {
	if os.Getenv("POSTQPN_BENCH") == "" {
		t.Skip("set POSTQPN_BENCH=1 to run the throughput comparison")
	}
	secs, runs := 5, 3
	if v := os.Getenv("POSTQPN_BENCH_SECONDS"); v != "" {
		fmt.Sscan(v, &secs)
	}
	if v := os.Getenv("POSTQPN_BENCH_RUNS"); v != "" {
		fmt.Sscan(v, &runs)
	}
	const size = 1400 // bytes of IP packet, near the tunnel MTU of 1420
	for _, kind := range []string{"mux", "std"} {
		for r := 0; r < runs; r++ {
			mbps, loss := throughputRun(t, kind, size, time.Duration(secs)*time.Second)
			t.Logf("RESULT bind=%s run=%d packet=%dB goodput=%.0f Mbit/s lost=%.2f%%", kind, r+1, size, mbps, loss)
		}
	}
}

// throughputRun sends as many packets as the pipeline accepts from A to B
// for d and returns B's goodput and the share of packets that never arrived.
func throughputRun(t *testing.T, kind string, size int, d time.Duration) (mbps, lossPct float64) {
	t.Helper()
	ipA, ipB := netip.MustParseAddr("10.77.0.1"), netip.MustParseAddr("10.77.0.2")
	ka, kb := mustKey(t), mustKey(t)
	var psk [32]byte
	rand.Read(psk[:])
	ta, tb := tuntest.NewChannelTUN(), tuntest.NewChannelTUN()

	switch kind {
	case "mux":
		ma, err := mux.Listen(mux.Options{Loopback: true})
		if err != nil {
			t.Fatal(err)
		}
		defer ma.Close()
		mb, err := mux.Listen(mux.Options{Loopback: true})
		if err != nil {
			t.Fatal(err)
		}
		defer mb.Close()
		lo := netip.MustParseAddr("127.0.0.1")
		a, err := Start(ta.TUN(), ma.Bind(), &Config{PrivateKey: [32]byte(ka.Bytes()), PeerPublic: [32]byte(kb.PublicKey().Bytes()),
			PSK: psk, Endpoint: netip.AddrPortFrom(lo, mb.Port()), PeerIPs: []netip.Prefix{netip.PrefixFrom(ipB, 32)}, Keepalive: 25, Initiate: true})
		if err != nil {
			t.Fatal(err)
		}
		defer a.Close()
		b, err := Start(tb.TUN(), mb.Bind(), &Config{PrivateKey: [32]byte(kb.Bytes()), PeerPublic: [32]byte(ka.PublicKey().Bytes()),
			PSK: psk, Endpoint: netip.AddrPortFrom(lo, ma.Port()), PeerIPs: []netip.Prefix{netip.PrefixFrom(ipA, 32)}, Keepalive: 25})
		if err != nil {
			t.Fatal(err)
		}
		defer b.Close()
	case "std":
		pa, pb := freePort(t), freePort(t)
		da := stdDevice(t, ta, ka, kb, psk, pa, pb, ipB)
		defer da.Close()
		db := stdDevice(t, tb, kb, ka, psk, pb, pa, ipA)
		defer db.Close()
	}

	// The first packet triggers the handshake; wait until one arrives.
	warm := udpPacket(ipA, ipB, size)
	deadline := time.Now().Add(10 * time.Second)
	for got := false; !got; {
		if time.Now().After(deadline) {
			t.Fatalf("%s: no packet crossed the tunnel", kind)
		}
		select {
		case ta.Outbound <- warm:
		case <-time.After(100 * time.Millisecond):
		}
		select {
		case <-tb.Inbound:
			got = true
		case <-time.After(200 * time.Millisecond):
		}
	}

	var recv atomic.Int64
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			select {
			case <-tb.Inbound:
				recv.Add(1)
			case <-stop:
				return
			}
		}
	}()
	pkt := udpPacket(ipA, ipB, size)
	var sent int64
	start := time.Now()
	for time.Since(start) < d {
		ta.Outbound <- pkt
		sent++
	}
	// Let the packets in flight arrive, then stop counting.
	time.Sleep(300 * time.Millisecond)
	elapsed := time.Since(start)
	close(stop)
	<-done
	n := recv.Load()
	return float64(n*int64(size)*8) / elapsed.Seconds() / 1e6, 100 * float64(sent-n) / float64(sent)
}

func mustKey(t *testing.T) *ecdh.PrivateKey {
	t.Helper()
	k, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func freePort(t *testing.T) uint16 {
	t.Helper()
	c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	return uint16(c.LocalAddr().(*net.UDPAddr).Port)
}

// stdDevice is plain wireguard-go: the default bind on its own port.
func stdDevice(t *testing.T, tn *tuntest.ChannelTUN, own, peer *ecdh.PrivateKey, psk [32]byte, port, peerPort uint16, peerIP netip.Addr) *device.Device {
	t.Helper()
	dev := device.NewDevice(tn.TUN(), conn.NewDefaultBind(), device.NewLogger(device.LogLevelSilent, ""))
	cfg := fmt.Sprintf("private_key=%s\nlisten_port=%d\nreplace_peers=true\npublic_key=%s\npreshared_key=%s\nendpoint=127.0.0.1:%d\nreplace_allowed_ips=true\nallowed_ip=%s/32\n",
		hex.EncodeToString(own.Bytes()), port, hex.EncodeToString(peer.PublicKey().Bytes()), hex.EncodeToString(psk[:]), peerPort, peerIP)
	if err := dev.IpcSet(cfg); err != nil {
		t.Fatal(err)
	}
	if err := dev.Up(); err != nil {
		t.Fatal(err)
	}
	return dev
}

// udpPacket is an IPv4/UDP packet of exactly size bytes from src to dst
// (wireguard-go routes by the header and trims to its total length).
func udpPacket(src, dst netip.Addr, size int) []byte {
	p := make([]byte, size)
	p[0] = 0x45
	binary.BigEndian.PutUint16(p[2:], uint16(size))
	p[8] = 64
	p[9] = 17
	s4, d4 := src.As4(), dst.As4()
	copy(p[12:16], s4[:])
	copy(p[16:20], d4[:])
	var sum uint32
	for i := 0; i < 20; i += 2 {
		sum += uint32(binary.BigEndian.Uint16(p[i:]))
	}
	for sum > 0xffff {
		sum = sum>>16 + sum&0xffff
	}
	binary.BigEndian.PutUint16(p[10:], ^uint16(sum))
	binary.BigEndian.PutUint16(p[20:], 40000)
	binary.BigEndian.PutUint16(p[22:], 40001)
	binary.BigEndian.PutUint16(p[24:], uint16(size-20))
	return p
}
