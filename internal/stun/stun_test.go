// SPDX-License-Identifier: AGPL-3.0-only

package stun

import (
	"context"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/netip"
	"os"
	"testing"
	"time"
)

type rfcVectors struct {
	Responses []struct {
		Name    string `json:"name"`
		Message string `json:"message"`
		TxID    string `json:"transaction_id"`
		Mapped  string `json:"mapped"`
	} `json:"responses"`
}

func loadRFC(t testing.TB) rfcVectors {
	t.Helper()
	b, err := os.ReadFile("../../testdata/vectors/stun-rfc5769.json")
	if err != nil {
		t.Fatal(err)
	}
	var v rfcVectors
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

// TestRFC5769 parses the published sample responses. They carry SOFTWARE,
// MESSAGE-INTEGRITY and FINGERPRINT besides XOR-MAPPED-ADDRESS.
func TestRFC5769(t *testing.T) {
	for _, r := range loadRFC(t).Responses {
		msg, _ := hex.DecodeString(r.Message)
		if !IsResponse(msg) {
			t.Fatalf("%s: not classified as STUN", r.Name)
		}
		resp, err := ParseResponse(msg)
		if err != nil {
			t.Fatalf("%s: %v", r.Name, err)
		}
		if resp.Mapped != netip.MustParseAddrPort(r.Mapped) || hex.EncodeToString(resp.TxID[:]) != r.TxID {
			t.Fatalf("%s: got %v", r.Name, resp.Mapped)
		}
	}
}

func build(typ uint16, txid [12]byte, attrs ...[]byte) []byte {
	b := NewRequest(txid)
	binary.BigEndian.PutUint16(b[0:2], typ)
	for _, a := range attrs {
		b = append(b, a...)
	}
	binary.BigEndian.PutUint16(b[2:4], uint16(len(b)-HeaderSize))
	return b
}

func attr(typ uint16, val []byte) []byte {
	a := binary.BigEndian.AppendUint16(nil, typ)
	a = binary.BigEndian.AppendUint16(a, uint16(len(val)))
	a = append(a, val...)
	for len(a)%4 != 0 {
		a = append(a, 0)
	}
	return a
}

func TestParseRules(t *testing.T) {
	var id [12]byte
	plain := attr(attrMappedAddress, []byte{0, familyIPv4, 0x30, 0x39, 198, 51, 100, 7})
	if r, err := ParseResponse(build(typeBindingOK, id, plain)); err != nil || r.Mapped.String() != "198.51.100.7:12345" {
		t.Fatalf("MAPPED-ADDRESS fallback: %v", err)
	}
	if _, err := ParseResponse(build(typeBindingOK, id, attr(0x7777, []byte{1}))); !errors.Is(err, ErrUnknownRequired) {
		t.Fatal("unknown comprehension-required attribute accepted")
	}
	if _, err := ParseResponse(build(typeBindingOK, id, attr(0x8888, []byte{1}), plain)); err != nil {
		t.Fatal("unknown optional attribute must be ignored")
	}
	if _, err := ParseResponse(build(typeBindingErr, id, attr(0x0009, []byte{0, 0, 4, 0}))); !errors.Is(err, ErrServerError) {
		t.Fatal("error response")
	}
	if _, err := ParseResponse(build(typeBindingOK, id)); !errors.Is(err, ErrNoAddress) {
		t.Fatal("response without address")
	}
	bad := build(typeBindingOK, id, plain)
	binary.BigEndian.PutUint16(bad[2:4], 8)
	if _, err := ParseResponse(bad); !errors.Is(err, ErrMalformed) {
		t.Fatal("length mismatch accepted")
	}
	// Requests and WireGuard-shaped packets are never classified as responses.
	if IsResponse(NewRequest(id)) {
		t.Fatal("request classified as response")
	}
	wg := make([]byte, 148)
	wg[0] = 1
	binary.BigEndian.PutUint32(wg[4:8], MagicCookie) // sender index equal to the cookie
	if IsResponse(wg) {
		t.Fatal("WireGuard packet classified as STUN")
	}
}

func TestClassify(t *testing.T) {
	a := netip.MustParseAddrPort("203.0.113.5:4000")
	b := netip.MustParseAddrPort("203.0.113.5:4001")
	s1, s2 := netip.MustParseAddrPort("192.0.2.1:3478"), netip.MustParseAddrPort("192.0.2.2:3478")
	cases := []struct {
		obs   []Observation
		local []netip.Addr
		want  NATType
	}{
		{[]Observation{{Server: s1, Mapped: a}, {Server: s2, Mapped: a}}, nil, NATEasy},
		{[]Observation{{Server: s1, Mapped: a}, {Server: s2, Mapped: b}}, nil, NATHard},
		{[]Observation{{Server: s1, Mapped: a}, {Server: s2, Mapped: netip.AddrPort{}}}, nil, NATUnknownKind},
		{[]Observation{{Server: s1, Mapped: netip.AddrPort{}}}, nil, NATNoUDP},
		{nil, nil, NATNoUDP},
		{[]Observation{{Server: s1, Mapped: a}, {Server: s2, Mapped: a}}, []netip.Addr{a.Addr()}, NATNone},
	}
	for i, c := range cases {
		if got := Classify(c.obs, c.local); got != c.want {
			t.Errorf("case %d: got %d want %d", i, got, c.want)
		}
	}
}

// TestClientRetransmitsAndMatches answers the third transmission only, from
// the right source, after first sending a spoofed answer from elsewhere.
func TestClientRetransmitsAndMatches(t *testing.T) {
	server := netip.MustParseAddrPort("192.0.2.1:3478")
	var c *Client
	sends := 0
	c = NewClient(func(b []byte, to netip.AddrPort) error {
		sends++
		id := TxIDOf(b)
		x := attr(attrXORMappedAddress, xorAddr(netip.MustParseAddrPort("198.51.100.1:5000"), id))
		resp := build(typeBindingOK, id, x)
		if sends == 1 {
			go c.Handle(resp, netip.MustParseAddrPort("192.0.2.99:3478")) // wrong source
		}
		if sends == 3 {
			go c.Handle(resp, to)
		}
		return nil
	})
	m, err := c.Query(context.Background(), server)
	if err != nil || m.String() != "198.51.100.1:5000" || sends != 3 {
		t.Fatalf("got %v %v after %d sends", m, err, sends)
	}
}

func TestClientTimeout(t *testing.T) {
	if testing.Short() {
		t.Skip("takes 7.5 s")
	}
	sends := 0
	c := NewClient(func([]byte, netip.AddrPort) error { sends++; return nil })
	start := time.Now()
	_, err := c.Query(context.Background(), netip.MustParseAddrPort("192.0.2.1:3478"))
	if !errors.Is(err, ErrTimeout) || sends != 4 || time.Since(start) < giveUp {
		t.Fatalf("err %v after %d sends in %v", err, sends, time.Since(start))
	}
}

func xorAddr(ap netip.AddrPort, id [12]byte) []byte {
	v := []byte{0, familyIPv4}
	v = binary.BigEndian.AppendUint16(v, ap.Port()^MagicCookie>>16)
	a := ap.Addr().As4()
	var c [4]byte
	binary.BigEndian.PutUint32(c[:], MagicCookie)
	for i := range a {
		a[i] ^= c[i]
	}
	return append(v, a[:]...)
}
