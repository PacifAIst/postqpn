// SPDX-License-Identifier: MIT

package session

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/PacifAIst/postqpn/internal/bundle"
	"github.com/PacifAIst/postqpn/internal/relay"
	"github.com/PacifAIst/postqpn/internal/ui"
)

// startRelay runs a relay with key k on loopback for the test.
func startRelay(t *testing.T, k relay.Key) (netip.AddrPort, *relay.Server) {
	t.Helper()
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	srv := relay.NewServer(relay.Config{Key: k})
	go srv.Serve(conn)
	t.Cleanup(func() { conn.Close() })
	return conn.LocalAddr().(*net.UDPAddr).AddrPort(), srv
}

// relayPair pairs two in-process sessions whose direct candidates are dead,
// so that only the relay can connect them. The ticket is minted with mint.
func relayPair(t *testing.T, addr netip.AddrPort, mint relay.Key, outA, outB *syncBuffer) (*Session, *Session) {
	sid := [relay.SessionIDSize]byte{0x42}
	ticket := relay.MintTicket(&mint, sid, time.Now().Add(time.Hour))
	dead := []bundle.Candidate{{Kind: bundle.CandLAN, Addr: netip.MustParseAddrPort("127.0.0.1:9")}}
	done := func(s Snapshot) bool { return s.State == StateConnected && s.Pongs >= 2 }
	return pairInProcess(t, SelftestTiming(), Config{Until: done, Out: ui.NewPrinter(outA)}, Config{Out: ui.NewPrinter(outB)},
		func(a, b *Peer) {
			a.PeerCandidates, b.PeerCandidates = dead, dead
			a.ProbeDeadline, b.ProbeDeadline = time.Now().Add(3*time.Second), time.Now().Add(3*time.Second)
			a.Relay = PeerRelay{Addr: addr, SessionID: sid, Ticket: ticket}
			b.Relay = a.Relay
		})
}

// TestRelayPathConnects: no direct path, a relay with a valid ticket: the
// two sessions connect through the relay, the post-quantum exchange and
// the pings run through it, and the relay forwarded the traffic.
func TestRelayPathConnects(t *testing.T) {
	key := relay.Key{7, 7, 7}
	addr, srv := startRelay(t, key)
	var outA, outB syncBuffer
	sa, sb := relayPair(t, addr, key, &outA, &outB)
	errA, errB := runBoth(sa, sb)
	if errA != nil || !errors.Is(errB, ui.PeerClosed) {
		t.Fatalf("A: %v, B: %v\n%s\n%s", errA, errB, outA.String(), outB.String())
	}
	if !sa.viaRelay() || !strings.Contains(outA.String(), "goes through your relay") {
		t.Fatalf("not through the relay:\n%s", outA.String())
	}
	if st := srv.Stats(); st.Bound < 2 || st.Forwarded == 0 {
		t.Fatalf("relay stats %+v", st)
	}
}

// TestRelayWrongTicketNoPath: a ticket minted with another key is refused
// by the relay, so nothing is forwarded and the search ends with exit 5.
func TestRelayWrongTicketNoPath(t *testing.T) {
	addr, srv := startRelay(t, relay.Key{7, 7, 7})
	var outA, outB syncBuffer
	sa, sb := relayPair(t, addr, relay.Key{1}, &outA, &outB)
	errA, errB := runBoth(sa, sb)
	for _, err := range []error{errA, errB} {
		var p *ui.Problem
		if !errors.As(err, &p) || p.Code != ui.CodeNoPath {
			t.Fatalf("A: %v, B: %v", errA, errB)
		}
	}
	if st := srv.Stats(); st.Bound != 0 || st.Forwarded != 0 || st.Refused == 0 {
		t.Fatalf("relay stats %+v", st)
	}
	if sa.relayBound || sb.relayBound {
		t.Fatal("a session counts itself bound")
	}
}

// TestRelayCarriesWireGuard: the tunnel itself through the relay. No direct
// path; WireGuard's handshake and data go through the relay (the mux wraps
// them like control packets), and pings cross the in-memory tunnels both
// ways (owner test V1 runs the same on real machines).
func TestRelayCarriesWireGuard(t *testing.T) {
	key := relay.Key{7, 7, 7}
	addr, srv := startRelay(t, key)
	sid := [relay.SessionIDSize]byte{0x43}
	ticket := relay.MintTicket(&key, sid, time.Now().Add(time.Hour))
	dead := []bundle.Candidate{{Kind: bundle.CandLAN, Addr: netip.MustParseAddrPort("127.0.0.1:9")}}
	ta, tb := newMemTUN(), newMemTUN()
	var passed atomic.Bool
	done := func(Snapshot) bool { return passed.Load() }
	a, b := pairInProcess(t, SelftestTiming(),
		Config{Until: done, Tunnel: &TunnelOptions{Dev: ta, Name: "a"}},
		Config{Tunnel: &TunnelOptions{Dev: tb, Name: "b"}},
		func(pa, pb *Peer) {
			pa.PeerCandidates, pb.PeerCandidates = dead, dead
			pa.Relay = PeerRelay{Addr: addr, SessionID: sid, Ticket: ticket}
			pb.Relay = pa.Relay
		})
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	go func() { passed.Store(tunnelPings(ctx, a, b, ta, tb, 2)) }()
	errA, errB := runBoth(a, b)
	if errA != nil || !errors.Is(errB, ui.PeerClosed) || !passed.Load() {
		t.Fatalf("A: %v, B: %v, pings through the tunnel: %v", errA, errB, passed.Load())
	}
	if !a.viaRelay() || !b.viaRelay() || srv.Stats().Forwarded == 0 {
		t.Fatalf("not through the relay: %v %v %+v", a.viaRelay(), b.viaRelay(), srv.Stats())
	}
}
