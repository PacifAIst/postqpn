// SPDX-License-Identifier: MIT

package relay

import (
	"bytes"
	"errors"
	"net"
	"net/netip"
	"strings"
	"testing"
	"time"
)

var (
	sid      = [SessionIDSize]byte{1, 2, 3}
	key      = Key{9, 9, 9}
	now      = time.Unix(1_800_000_000, 0)
	inviter  = netip.MustParseAddrPort("198.51.100.10:40001")
	joiner   = netip.MustParseAddrPort("203.0.113.20:40002")
	stranger = netip.MustParseAddrPort("203.0.113.99:5555")
)

func newTestServer(c Config) (*Server, *time.Time) {
	t := now
	c.Key = key
	c.Now = func() time.Time { return t }
	return NewServer(c), &t
}

func TestTicket(t *testing.T) {
	tk := MintTicket(&key, sid, now.Add(time.Hour))
	if err := VerifyTicket(&key, sid, tk, now); err != nil {
		t.Fatal(err)
	}
	other := Key{8}
	if err := VerifyTicket(&other, sid, tk, now); !errors.Is(err, ErrBadTicket) {
		t.Fatalf("other key: %v", err)
	}
	if err := VerifyTicket(&key, [SessionIDSize]byte{7}, tk, now); !errors.Is(err, ErrBadTicket) {
		t.Fatalf("other session: %v", err)
	}
	if err := VerifyTicket(&key, sid, tk, now.Add(2*time.Hour)); !errors.Is(err, ErrExpired) {
		t.Fatalf("expired: %v", err)
	}
	if err := VerifyTicket(&key, sid, [TicketSize]byte{}, now); !errors.Is(err, ErrNoTicket) {
		t.Fatalf("no ticket: %v", err)
	}
	moved := tk
	moved[0]++ // a later expiry, same MAC
	if err := VerifyTicket(&key, sid, moved, now); !errors.Is(err, ErrBadTicket) {
		t.Fatalf("edited expiry: %v", err)
	}
	if !Expiry(tk).Equal(now.Add(time.Hour)) {
		t.Fatal("Expiry")
	}
}

// TestRelayRefusesWithoutValidTicket is the owner's condition on P3 (D2):
// anyone who merely knows the relay's address is refused. No ticket, a
// wrong ticket and an expired ticket get no answer, and nothing they send
// is forwarded.
func TestRelayRefusesWithoutValidTicket(t *testing.T) {
	s, _ := newTestServer(Config{})
	good := MintTicket(&key, sid, now.Add(time.Hour))
	// The joiner binds properly, so there is someone to forward to.
	if out, to, ok := s.Handle(Bind(sid, good, RoleJoiner), joiner); !ok || to != joiner || !bytes.Equal(out, Bound()) {
		t.Fatal("valid BIND not answered")
	}
	wrongKey := Key{1}
	for name, tk := range map[string][TicketSize]byte{
		"no ticket":      {},
		"wrong ticket":   MintTicket(&wrongKey, sid, now.Add(time.Hour)),
		"other session":  MintTicket(&key, [SessionIDSize]byte{4}, now.Add(time.Hour)),
		"expired ticket": MintTicket(&key, sid, now.Add(-time.Second)),
	} {
		if _, _, ok := s.Handle(Bind(sid, tk, RoleInviter), stranger); ok {
			t.Fatalf("%s: BIND answered", name)
		}
		if _, _, ok := s.Handle(AppendData(nil, sid, RoleInviter, []byte("x")), stranger); ok {
			t.Fatalf("%s: DATA forwarded", name)
		}
	}
	// Claiming the joiner's role from another address does not work either.
	if _, _, ok := s.Handle(AppendData(nil, sid, RoleJoiner, []byte("x")), stranger); ok {
		t.Fatal("DATA from an address that did not bind was forwarded")
	}
	if st := s.Stats(); st.Refused != 4 || st.Forwarded != 0 || st.Bound != 1 {
		t.Fatalf("stats %+v", st)
	}
}

// TestRelayForwardsUnchanged: with both roles bound, DATA reaches the other
// role byte for byte. The relay strips its header and reads nothing else:
// it holds no key that could open the inner datagram.
func TestRelayForwardsUnchanged(t *testing.T) {
	s, _ := newTestServer(Config{})
	tk := MintTicket(&key, sid, now.Add(time.Hour))
	s.Handle(Bind(sid, tk, RoleInviter), inviter)
	s.Handle(Bind(sid, tk, RoleJoiner), joiner)
	inner := []byte{4, 0, 0, 0, 0xde, 0xad, 0xbe, 0xef} // a WireGuard-looking datagram
	out, to, ok := s.Handle(AppendData(nil, sid, RoleInviter, inner), inviter)
	if !ok || to != joiner || !bytes.Equal(out, inner) {
		t.Fatalf("inviter → joiner: %v %v %x", ok, to, out)
	}
	out, to, ok = s.Handle(AppendData(nil, sid, RoleJoiner, inner), joiner)
	if !ok || to != inviter || !bytes.Equal(out, inner) {
		t.Fatalf("joiner → inviter: %v %v %x", ok, to, out)
	}
	// Roaming: a new BIND with the ticket moves the role.
	moved := netip.MustParseAddrPort("203.0.113.21:40002")
	s.Handle(Bind(sid, tk, RoleJoiner), moved)
	if _, to, _ := s.Handle(AppendData(nil, sid, RoleInviter, inner), inviter); to != moved {
		t.Fatalf("after roaming: %v", to)
	}
}

func TestRelayLimits(t *testing.T) {
	s, clock := newTestServer(Config{MaxSessions: 2, MaxBytes: 10})
	for i := byte(0); i < 3; i++ {
		id := [SessionIDSize]byte{i}
		_, _, ok := s.Handle(Bind(id, MintTicket(&key, id, now.Add(time.Hour)), RoleInviter), inviter)
		if ok != (i < 2) {
			t.Fatalf("session %d: bound %v with a limit of 2", i, ok)
		}
	}
	// Byte cap: 10 bytes per session.
	id := [SessionIDSize]byte{0}
	s.Handle(Bind(id, MintTicket(&key, id, now.Add(time.Hour)), RoleJoiner), joiner)
	if _, _, ok := s.Handle(AppendData(nil, id, RoleInviter, make([]byte, 8)), inviter); !ok {
		t.Fatal("8 bytes refused")
	}
	if _, _, ok := s.Handle(AppendData(nil, id, RoleInviter, make([]byte, 8)), inviter); ok {
		t.Fatal("16 bytes forwarded with a cap of 10")
	}
	// Idle expiry frees the slots.
	*clock = clock.Add(IdleExpiry + 2*time.Second)
	id = [SessionIDSize]byte{7}
	if _, _, ok := s.Handle(Bind(id, MintTicket(&key, id, clock.Add(time.Hour)), RoleInviter), inviter); !ok {
		t.Fatal("idle sessions were not dropped")
	}
	if st := s.Stats(); st.Sessions != 1 {
		t.Fatalf("sessions after idle expiry: %d", st.Sessions)
	}
}

func TestRelayRate(t *testing.T) {
	s, clock := newTestServer(Config{MaxRate: 100})
	tk := MintTicket(&key, sid, now.Add(time.Hour))
	s.Handle(Bind(sid, tk, RoleInviter), inviter)
	s.Handle(Bind(sid, tk, RoleJoiner), joiner)
	if _, _, ok := s.Handle(AppendData(nil, sid, RoleInviter, make([]byte, 100)), inviter); !ok {
		t.Fatal("first 100 bytes refused")
	}
	if _, _, ok := s.Handle(AppendData(nil, sid, RoleInviter, make([]byte, 50)), inviter); ok {
		t.Fatal("over the rate")
	}
	*clock = clock.Add(time.Second)
	if _, _, ok := s.Handle(AppendData(nil, sid, RoleInviter, make([]byte, 50)), inviter); !ok {
		t.Fatal("refused after a second")
	}
}

func TestParseStrict(t *testing.T) {
	tk := MintTicket(&key, sid, now)
	good := Bind(sid, tk, RoleInviter)
	for name, d := range map[string][]byte{
		"short bind": good[:BindSize-1],
		"long bind":  append(append([]byte{}, good...), 0),
		"role 0":     Bind(sid, tk, 0),
		"role 3":     Bind(sid, tk, 3),
		"empty data": AppendData(nil, sid, RoleJoiner, nil),
		"unknown op": {MsgType, 0x09},
		"not relay":  {0x50, OpBind},
		"long bound": {MsgType, OpBound, 0},
	} {
		if _, err := Parse(d); err == nil {
			t.Fatalf("%s accepted", name)
		}
	}
}

// TestRelayOverUDP runs Serve on loopback with two real sockets.
func TestRelayOverUDP(t *testing.T) {
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	s := NewServer(Config{Key: key})
	go s.Serve(conn)
	defer conn.Close()
	relayAddr := conn.LocalAddr().(*net.UDPAddr).AddrPort()
	a, _ := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	b, _ := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	defer a.Close()
	defer b.Close()
	tk := MintTicket(&key, sid, time.Now().Add(time.Hour))
	buf := make([]byte, 2048)
	for _, c := range []struct {
		conn *net.UDPConn
		role byte
	}{{a, RoleInviter}, {b, RoleJoiner}} {
		c.conn.WriteToUDPAddrPort(Bind(sid, tk, c.role), relayAddr)
		c.conn.SetReadDeadline(time.Now().Add(2 * time.Second))
		if n, _, err := c.conn.ReadFromUDPAddrPort(buf); err != nil || !bytes.Equal(buf[:n], Bound()) {
			t.Fatalf("role %d: no BOUND (%v)", c.role, err)
		}
	}
	a.WriteToUDPAddrPort(AppendData(nil, sid, RoleInviter, []byte("ciphertext")), relayAddr)
	b.SetReadDeadline(time.Now().Add(2 * time.Second))
	n, from, err := b.ReadFromUDPAddrPort(buf)
	if err != nil || string(buf[:n]) != "ciphertext" || from != relayAddr {
		t.Fatalf("joiner got %q from %v (%v)", buf[:n], from, err)
	}
}

// FuzzRelay: Parse and Handle never panic, and Handle answers a stranger
// only with BOUND, which needs a valid ticket.
func FuzzRelay(f *testing.F) {
	tk := MintTicket(&key, sid, now.Add(time.Hour))
	f.Add(Bind(sid, tk, RoleInviter))
	f.Add(AppendData(nil, sid, RoleJoiner, []byte{1, 2, 3}))
	f.Add(Bound())
	f.Fuzz(func(t *testing.T, d []byte) {
		_, _ = Parse(d)
		s, _ := newTestServer(Config{})
		if out, _, ok := s.Handle(d, stranger); ok && !bytes.Equal(out, Bound()) {
			t.Fatalf("a stranger's datagram was forwarded: %x", d)
		}
	})
}

// TestRelayLog: with Log set, the relay reports bindings, refusals with
// their reason, and the first packet forwarded in each direction; Summary
// counts BINDs (keepalives included) and forwarded packets, then resets.
func TestRelayLog(t *testing.T) {
	var lines []string
	s, _ := newTestServer(Config{Log: func(l string) { lines = append(lines, l) }})
	tk := MintTicket(&key, sid, now.Add(time.Hour))
	s.Handle(Bind(sid, tk, RoleInviter), inviter)
	s.Handle(Bind(sid, tk, RoleInviter), inviter) // keepalive: no new line
	s.Handle(Bind(sid, tk, RoleJoiner), joiner)
	s.Handle(Bind(sid, MintTicket(&key, sid, now.Add(-time.Minute)), RoleJoiner), stranger)
	s.Handle(AppendData(nil, sid, RoleInviter, []byte("x")), inviter)
	s.Handle(AppendData(nil, sid, RoleInviter, []byte("y")), inviter)
	all := strings.Join(lines, "\n")
	for _, want := range []string{"inviter bound from 198.51.100.10:40001", "joiner bound from 203.0.113.20:40002", "refused a BIND from 203.0.113.99:5555: expired ticket", "forwarding inviter → joiner (first packet)"} {
		if !strings.Contains(all, want) {
			t.Fatalf("missing %q in:\n%s", want, all)
		}
	}
	if len(lines) != 4 {
		t.Fatalf("%d lines (keepalives and later packets must not log):\n%s", len(lines), all)
	}
	sum := s.Summary()
	if len(sum) != 1 || sum[0].Binds != 3 || sum[0].Forwarded != 2 || sum[0].Joiner != joiner {
		t.Fatalf("summary %+v", sum)
	}
	if again := s.Summary(); again[0].Binds != 0 || again[0].Forwarded != 0 {
		t.Fatalf("not reset: %+v", again)
	}
}
