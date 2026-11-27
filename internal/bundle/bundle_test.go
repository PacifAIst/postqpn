// SPDX-License-Identifier: MIT

package bundle_test

import (
	"crypto/rand"
	"errors"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/PacifAIst/postqpn/internal/bundle"
)

func testInvite() *bundle.Invite {
	now := time.Unix(1795392000, 0)
	inv := &bundle.Invite{
		Created: now, Expires: now.Add(bundle.DefaultTTL), NAT: bundle.NATEasy,
		Candidates: []bundle.Candidate{{Kind: bundle.CandLAN, Addr: netip.MustParseAddrPort("192.168.0.2:1000")}},
	}
	inv.WGPublic[0] = 1
	return inv
}

func TestMaxCandidatesFit(t *testing.T) {
	inv := testInvite()
	inv.Candidates = nil
	for i := 0; i < bundle.MaxCandidates; i++ {
		a := netip.AddrFrom16([16]byte{0x20, 0x01, 0x0d, 0xb8, 15: byte(i + 1)})
		inv.Candidates = append(inv.Candidates, bundle.Candidate{Kind: bundle.CandPublic, Addr: netip.AddrPortFrom(a, 9)})
	}
	var key [32]byte
	frame, _, err := bundle.SealInvite(&key, inv, rand.Reader, bundle.Options{})
	if err != nil || len(frame) != bundle.InviteFrameSize {
		t.Fatalf("8 IPv6 candidates: %v", err)
	}
	inv.Candidates = append(inv.Candidates, inv.Candidates[0])
	if _, _, err := bundle.SealInvite(&key, inv, rand.Reader, bundle.Options{}); !errors.Is(err, bundle.ErrInvalid) {
		t.Fatalf("9 candidates accepted: %v", err)
	}
	rep := &bundle.Reply{Created: inv.Created, Candidates: inv.Candidates[:8]}
	rep.WGPublic[0] = 2
	if f, _, err := bundle.SealReply(&key, rep, rand.Reader, bundle.Options{}); err != nil || len(f) != bundle.ReplyFrameSize {
		t.Fatalf("reply with 8 IPv6 candidates: %v", err)
	}
}

func TestCandidateRules(t *testing.T) {
	cases := []struct {
		kind bundle.CandKind
		addr string
		ok   bool
	}{
		{bundle.CandLAN, "192.168.1.1:5", true},
		{bundle.CandLAN, "100.64.1.1:5", true},
		{bundle.CandLAN, "[fd00::1]:5", true},
		{bundle.CandLAN, "8.8.8.8:5", false},
		{bundle.CandPublic, "8.8.8.8:5", true},
		{bundle.CandPublic, "10.0.0.1:5", false},
		{bundle.CandSrflx, "203.0.113.1:5", true},
		{bundle.CandLAN, "127.0.0.1:5", false},
		{bundle.CandLAN, "[fe80::1]:5", false},
		{bundle.CandLAN, "0.0.0.0:5", false},
		{bundle.CandSrflx, "224.0.0.1:5", false},
		{bundle.CandLAN, "192.168.1.1:0", false},
		{bundle.CandKind(6), "192.168.1.1:5", false},
	}
	var key [32]byte
	for _, c := range cases {
		inv := testInvite()
		inv.Candidates = []bundle.Candidate{{Kind: c.kind, Addr: netip.MustParseAddrPort(c.addr)}}
		_, _, err := bundle.SealInvite(&key, inv, rand.Reader, bundle.Options{})
		if (err == nil) != c.ok {
			t.Errorf("%d %s: err=%v, want ok=%v", c.kind, c.addr, err, c.ok)
		}
	}
	inv := testInvite()
	inv.Candidates = []bundle.Candidate{{Kind: bundle.CandLAN, Addr: netip.MustParseAddrPort("127.0.0.1:5")}}
	frame, _, err := bundle.SealInvite(&key, inv, rand.Reader, bundle.Options{AllowLoopback: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := bundle.OpenInvite(&key, frame, inv.Created, bundle.Options{AllowLoopback: true}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := bundle.OpenInvite(&key, frame, inv.Created, bundle.Options{}); !errors.Is(err, bundle.ErrInvalid) {
		t.Fatal("loopback accepted without AllowLoopback")
	}
}

func TestDuplicateCandidateRejected(t *testing.T) {
	inv := testInvite()
	inv.Candidates = append(inv.Candidates, inv.Candidates[0])
	var key [32]byte
	if _, _, err := bundle.SealInvite(&key, inv, rand.Reader, bundle.Options{}); !errors.Is(err, bundle.ErrInvalid) {
		t.Fatal("duplicate candidate accepted")
	}
}

func TestTextFormsTolerateWrapping(t *testing.T) {
	var key, secret [32]byte
	secret[5] = 9
	inv := testInvite()
	frame, _, _ := bundle.SealInvite(&key, inv, rand.Reader, bundle.Options{})
	text := bundle.InviteText(frame, &secret)
	wrapped := ""
	for i := 0; i < len(text); i += 60 {
		wrapped += text[i:min(i+60, len(text))] + "\r\n  "
	}
	f, s, err := bundle.ParseInviteText(wrapped)
	if err != nil || s != secret || string(f) != string(frame) {
		t.Fatalf("wrapped text invite: %v", err)
	}
	if _, err := bundle.ParseSecret(strings.ToLower(bundle.EncodeSecret(&secret))); err != nil {
		t.Fatal("lower-case secret rejected")
	}
	if _, _, err := bundle.ParseInviteText(text + "!"); err == nil {
		t.Fatal("trailing garbage accepted")
	}
	if _, err := bundle.ParseReplyText("PQR1-" + strings.Repeat("A", 359)); err == nil {
		t.Fatal("short reply accepted")
	}
}

// TestRelayField: an invite with the RELAY flag carries exactly one relay
// candidate and a non-zero 24-byte ticket after the candidates (PROTOCOL.md
// 5.6, 8.6); anything else is rejected, and replies never carry a relay.
func TestRelayField(t *testing.T) {
	relay := bundle.Candidate{Kind: bundle.CandRelay, Addr: netip.MustParseAddrPort("198.51.100.7:3478")}
	var ticket [bundle.RelayTicketSize]byte
	for i := range ticket {
		ticket[i] = byte(i + 1)
	}
	inv := testInvite()
	inv.Flags |= bundle.FlagRelay
	inv.Candidates = append(inv.Candidates, relay)
	inv.RelayTicket = ticket
	pt, err := bundle.MarshalInvite(inv, bundle.Options{})
	if err != nil {
		t.Fatal(err)
	}
	got, err := bundle.UnmarshalInvite(pt, bundle.Options{})
	if err != nil || got.RelayTicket != ticket || len(got.Candidates) != len(inv.Candidates) {
		t.Fatalf("round trip: %v %+v", err, got)
	}
	for name, mutate := range map[string]func(i *bundle.Invite){
		"flag without candidate": func(i *bundle.Invite) { i.Candidates = i.Candidates[:len(i.Candidates)-1] },
		"candidate without flag": func(i *bundle.Invite) { i.Flags &^= bundle.FlagRelay; i.RelayTicket = [bundle.RelayTicketSize]byte{} },
		"two relays": func(i *bundle.Invite) {
			i.Candidates = append(i.Candidates, bundle.Candidate{Kind: bundle.CandRelay, Addr: netip.MustParseAddrPort("198.51.100.8:3478")})
		},
		"zero ticket": func(i *bundle.Invite) { i.RelayTicket = [bundle.RelayTicketSize]byte{} },
	} {
		bad := *inv
		bad.Candidates = append([]bundle.Candidate(nil), inv.Candidates...)
		mutate(&bad)
		if _, err := bundle.MarshalInvite(&bad, bundle.Options{}); err == nil {
			t.Fatalf("%s: marshalled", name)
		}
	}
	// The parser checks the same, including the padding after the ticket.
	tampered := append([]byte(nil), pt...)
	tampered[len(tampered)-1] = 1
	if _, err := bundle.UnmarshalInvite(tampered, bundle.Options{}); err == nil {
		t.Fatal("non-zero padding after the ticket accepted")
	}
	noFlag := append([]byte(nil), pt...)
	noFlag[66] &^= bundle.FlagRelay
	if _, err := bundle.UnmarshalInvite(noFlag, bundle.Options{}); err == nil {
		t.Fatal("relay candidate without the flag accepted")
	}
	rep := &bundle.Reply{Created: time.Unix(1795392000, 0), WGPublic: [32]byte{1}, Candidates: []bundle.Candidate{relay}}
	if _, err := bundle.MarshalReply(rep, bundle.Options{}); err == nil {
		t.Fatal("reply with a relay candidate")
	}
	rep.Candidates, rep.Flags = nil, bundle.FlagRelay
	if _, err := bundle.MarshalReply(rep, bundle.Options{}); err == nil {
		t.Fatal("reply with the RELAY flag")
	}
}

// TestFindCodeDropsDecoration: owner test T3 pasted codes with the three
// backticks a messenger uses for code; FindCode finds the code inside such
// decoration, and the parsers stay strict about the code itself.
func TestFindCodeDropsDecoration(t *testing.T) {
	var key, secret [32]byte
	secret[7] = 3
	inv := testInvite()
	frame, _, _ := bundle.SealInvite(&key, inv, rand.Reader, bundle.Options{})
	invite := bundle.InviteText(frame, &secret)
	reply := bundle.ReplyText(make([]byte, bundle.ReplyFrameSize))
	link := "https://example.org/pq/invite-abcdefghij.pqn#k=" + bundle.EncodeSecret(&secret)
	for _, code := range []string{invite, reply, link} {
		for _, deco := range []string{"", "```%s```", "``` %s ```", "'%s'", "\"%s\"", "“%s”", "<%s>", "*%s*", "Here it is: %s.", "%s)"} {
			in := code
			if deco != "" {
				in = strings.Replace(deco, "%s", code, 1)
			}
			if got := bundle.FindCode(in); got != code {
				t.Errorf("FindCode(%q) = %q", in, got)
			}
		}
	}
	if f, s, err := bundle.ParseInviteText(bundle.FindCode("```" + invite + "```")); err != nil || s != secret || string(f) != string(frame) {
		t.Fatalf("decorated invite: %v", err)
	}
	// A wrong character inside a code is still an error.
	bad := invite[:200] + "`" + invite[201:]
	if _, _, err := bundle.ParseInviteText(bundle.FindCode(bad)); err == nil {
		t.Fatal("a backtick inside the code was accepted")
	}
	// Continuation lines of a wrapped code: decoration at both ends goes.
	if got := bundle.TrimDecoration("  " + reply[100:] + "```"); got != reply[100:] {
		t.Fatalf("TrimDecoration = %q", got)
	}
	if got := bundle.TrimDecoration("```"); got != "" {
		t.Fatalf("TrimDecoration(```) = %q", got)
	}
}

func TestLinkRules(t *testing.T) {
	var s [32]byte
	if _, err := bundle.Link("ftp://x/pq/", "invite-a.pqn", &s); err == nil {
		t.Fatal("ftp folder accepted")
	}
	link, err := bundle.Link("https://example.com/pq", "invite-abcdefghij.pqn", &s)
	if err != nil || link != "https://example.com/pq/invite-abcdefghij.pqn#k="+bundle.EncodeSecret(&s) {
		t.Fatalf("link %q %v", link, err)
	}
	for _, bad := range []string{
		"https://example.com/pq/invite.pqn",       // no fragment
		"https://example.com/pq/invite.pqn#k=ABC", // short secret
		"https://example.com/pq/invite.pqn#x=" + bundle.EncodeSecret(&s),
		"file:///etc/passwd#k=" + bundle.EncodeSecret(&s),
	} {
		if _, _, err := bundle.ParseLink(bad); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
	fetch, _, err := bundle.ParseLink("  " + link + "\n")
	if err != nil || strings.Contains(fetch, "#") || strings.Contains(fetch, "k=") {
		t.Fatalf("fetch URL leaks the fragment: %q %v", fetch, err)
	}
}

func TestReplyChecksInviteWindow(t *testing.T) {
	var key [32]byte
	inv := testInvite()
	rep := &bundle.Reply{SessionID: inv.SessionID, Created: inv.Expires.Add(bundle.Skew + time.Second)}
	rep.WGPublic[0] = 2
	frame, _, err := bundle.SealReply(&key, rep, rand.Reader, bundle.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := bundle.OpenReply(&key, frame, inv, inv.Created, bundle.Options{}); !errors.Is(err, bundle.ErrInvalid) {
		t.Fatalf("reply created after the invite expired: %v", err)
	}
	rep.Created = inv.Created
	frame, _, _ = bundle.SealReply(&key, rep, rand.Reader, bundle.Options{})
	if _, _, err := bundle.OpenReply(&key, frame, inv, inv.Expires.Add(bundle.Skew+time.Second), bundle.Options{}); !errors.Is(err, bundle.ErrExpired) {
		t.Fatalf("late reply accepted: %v", err)
	}
}
