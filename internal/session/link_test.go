// SPDX-License-Identifier: MIT

package session

import (
	"context"
	"errors"
	"net/netip"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/PacifAIst/postqpn/internal/mux"
	"github.com/PacifAIst/postqpn/internal/remember"
	"github.com/PacifAIst/postqpn/internal/ui"
)

// linkTiming is PhoneTiming scaled down: a check fails after 600 ms, the
// joiner gives up on a silent server after 1 s, idle ticks every 60 ms.
func linkTiming() Timing {
	tm := SelftestTiming()
	p := PhoneTiming()
	tm.IdleAfter = p.IdleAfter
	tm.PingInterval, tm.IdlePing = 50*time.Millisecond, 400*time.Millisecond
	tm.Tick, tm.IdleTick, tm.HiddenTick = 10*time.Millisecond, 60*time.Millisecond, 120*time.Millisecond
	tm.TickGap = 400 * time.Millisecond
	tm.AwakeSilence, tm.CheckSilence = time.Second, 600*time.Millisecond
	tm.RetransmitMin, tm.RetransmitMax = 50*time.Millisecond, 200*time.Millisecond
	return tm
}

type linkPair struct {
	sa, sb     *Session
	ta, tb     *memTUN
	link       *Link
	cut        atomic.Bool // no packet passes, either way
	outA, outB syncBuffer
	ca, cb     chan error
	cancel     context.CancelFunc
}

// startLinkPair runs an inviter A (the server) and a joiner B (the phone,
// with a Link) with in-memory tunnels, until both are connected and quiet.
func startLinkPair(t *testing.T, tm Timing) *linkPair {
	t.Helper()
	p := &linkPair{ta: newMemTUN(), tb: newMemTUN(), link: NewLink(), ca: make(chan error, 1), cb: make(chan error, 1)}
	cut := func([]byte) bool { return p.cut.Load() }
	p.sa, p.sb = pairInProcess(t, tm,
		Config{dropOut: cut, Out: ui.NewPrinter(&p.outA), Tunnel: &TunnelOptions{Dev: p.ta, Name: "a"}},
		Config{dropOut: cut, Out: ui.NewPrinter(&p.outB), Tunnel: &TunnelOptions{Dev: p.tb, Name: "b"}, Link: p.link})
	ctx, cancel := context.WithCancel(context.Background())
	p.cancel = cancel
	go func() { p.ca <- p.sa.Run(ctx) }()
	go func() { p.cb <- p.sb.Run(ctx) }()
	t.Cleanup(cancel)
	p.until(t, "connected and quiet", func() bool {
		b := p.sb.Snapshot()
		return b.Tunnel == "up" && b.Handshake > 0 && b.Pongs > tm.IdleAfter && p.sa.Snapshot().Tunnel == "up"
	})
	return p
}

func (p *linkPair) until(t *testing.T, what string, ok func() bool) time.Duration {
	t.Helper()
	start := time.Now()
	for !ok() {
		if time.Since(start) > 15*time.Second {
			t.Fatalf("not %s after 15 s\nA:\n%s\nB:\n%s\n%s", what, p.outA.String(), p.outB.String(), p.sb.Snapshot().Format())
		}
		time.Sleep(5 * time.Millisecond)
	}
	return time.Since(start)
}

// echo sends one packet from the phone through WireGuard and waits for it.
func (p *linkPair) echo(t *testing.T, seq uint16) time.Duration {
	t.Helper()
	b := p.sb.Snapshot()
	pkt := ipv4Echo(netip.MustParseAddr(b.OwnIP), netip.MustParseAddr(b.PeerIP), seq)
	start := time.Now()
	p.tb.ToDevice <- pkt
	for {
		select {
		case got := <-p.ta.FromDevice:
			if string(got) == string(pkt) {
				return time.Since(start)
			}
		case <-time.After(10 * time.Second):
			t.Fatalf("packet %d did not arrive through the tunnel", seq)
		}
	}
}

// TestNoNetworkKeepsSession: the phone has no network for far longer than
// the silence that ends a session (AwakeSilence). Told so by Android, the
// session waits, sends nothing, and continues at once when the network is
// back, with the same tunnel. Before 2026-12-30 it ended, and the app then
// reconnected with pauses of up to a minute.
func TestNoNetworkKeepsSession(t *testing.T) {
	tm := linkTiming()
	p := startLinkPair(t, tm)
	p.echo(t, 1)
	p.cut.Store(true)
	p.link.Offline()
	time.Sleep(100 * time.Millisecond)
	sent := p.sb.Snapshot().TxBytes
	select {
	case err := <-p.cb:
		t.Fatalf("the session ended without a network: %v\n%s", err, p.outB.String())
	case <-time.After(4 * tm.AwakeSilence):
	}
	if now := p.sb.Snapshot().TxBytes; now > sent+500 { // WireGuard's own keepalives only
		t.Fatalf("sent %d bytes without a network", now-sent)
	}
	epoch := p.sb.Snapshot().Epoch
	p.cut.Store(false)
	p.link.Online()
	took := p.until(t, "back", func() bool { return strings.Contains(p.outB.String(), "The network is back") })
	if took > 500*time.Millisecond {
		t.Fatalf("back only after %v", took)
	}
	if d := p.echo(t, 2); d > 2*time.Second {
		t.Fatalf("the tunnel carried nothing for %v after the network was back", d)
	}
	p.until(t, "refreshing its key again", func() bool { return p.sb.Snapshot().Epoch > epoch })
}

// TestNetworkChangeChecksAtOnce: after a change of network the server must
// learn the phone's new address now, not with the next idle ping (here a
// minute away). It learns it from the first packet of the check.
func TestNetworkChangeChecksAtOnce(t *testing.T) {
	tm := linkTiming()
	tm.IdlePing, tm.AwakeSilence = time.Minute, 2*time.Minute // no idle ping can help
	tm.PumpInterval = time.Minute
	p := startLinkPair(t, tm)
	pongs := p.sb.Snapshot().Pongs
	p.link.Online()
	p.until(t, "checked", func() bool { return p.sb.Snapshot().Pongs > pongs })
	if strings.Contains(p.outB.String(), "The network is back") {
		t.Fatal("a mere change of network was reported as an outage")
	}
}

// TestCheckFindsDeadServer: the server is gone, although the network is
// fine. A check (the user opened the app) must end the session after
// CheckSilence, so that the app reconnects, not after AwakeSilence.
func TestCheckFindsDeadServer(t *testing.T) {
	tm := linkTiming()
	tm.AwakeSilence, tm.IdlePing = time.Minute, 30*time.Second
	p := startLinkPair(t, tm)
	p.cut.Store(true)
	p.link.Check()
	start := time.Now()
	select {
	case err := <-p.cb:
		if !errors.Is(err, ui.ConnectionLostAwake) {
			t.Fatalf("got %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the dead server was not noticed")
	}
	// Silence is counted from tick to tick, so up to one idle tick from
	// before the check is part of it.
	if d := time.Since(start); d < tm.CheckSilence-tm.IdleTick {
		t.Fatalf("gave up after %v, before CheckSilence %v", d, tm.CheckSilence)
	}
}

// TestIdleJoinerStillFindsDeadServer: also with idle pings and idle ticks,
// and nobody looking, a joiner whose server is gone ends after AwakeSilence.
func TestIdleJoinerStillFindsDeadServer(t *testing.T) {
	tm := linkTiming()
	tm.AwakeSilence, tm.IdlePing = 5*time.Second, 200*time.Millisecond
	p := startLinkPair(t, tm)
	p.link.SetHidden(true)
	p.cut.Store(true)
	select {
	case err := <-p.cb:
		if !errors.Is(err, ui.ConnectionLostAwake) {
			t.Fatalf("got %v", err)
		}
	case <-time.After(3 * tm.AwakeSilence):
		t.Fatal("the dead server was not noticed")
	}
}

// TestIdleSessionIsQuiet: on a phone, with the real timers, an idle session
// that nobody watches wakes up every few seconds and pings about twice a
// minute; and it never prints a line per ping.
func TestIdleSessionIsQuiet(t *testing.T) {
	if testing.Short() {
		t.Skip("runs for 30 s")
	}
	tm := PhoneTiming()
	var ticks atomic.Int64
	link := NewLink()
	var outB syncBuffer
	sa, sb := pairInProcess(t, tm, Config{Tunnel: &TunnelOptions{Dev: newMemTUN(), Name: "a"}},
		Config{Out: ui.NewPrinter(&outB), Link: link, freeze: func() { ticks.Add(1) }, Tunnel: &TunnelOptions{Dev: newMemTUN(), Name: "b"}})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = sa.Run(ctx) }()
	go func() { _ = sb.Run(ctx) }()
	time.Sleep(12 * time.Second)
	link.SetHidden(true)
	time.Sleep(6 * time.Second)
	n, pongs, lines := ticks.Load(), sb.Snapshot().Pongs, strings.Count(outB.String(), "\n")
	time.Sleep(20 * time.Second)
	if d := ticks.Load() - n; d < 3 || d > 8 {
		t.Fatalf("%d ticks in 20 s hidden, want about 4 (it was 400)", d)
	}
	if d := sb.Snapshot().Pongs - pongs; d > 2 {
		t.Fatalf("%d pings in 20 s, want at most 2", d)
	}
	if d := strings.Count(outB.String(), "\n") - lines; d != 0 {
		t.Fatalf("%d lines printed while idle", d)
	}
	if sb.Snapshot().State != StateConnected {
		t.Fatalf("no longer connected:\n%s", outB.String())
	}
}

// TestPhoneTiming: the phone's timers fit together.
func TestPhoneTiming(t *testing.T) {
	p := PhoneTiming()
	if p.TickGap <= 2*p.HiddenTick {
		t.Fatalf("TickGap %v: a hidden app's own pauses (%v) would look like a suspension", p.TickGap, p.HiddenTick)
	}
	if p.AwakeSilence < p.IdlePing+lateAnswer+5*p.PingInterval {
		t.Fatalf("AwakeSilence %v leaves no time to ask again after an unanswered ping", p.AwakeSilence)
	}
	if p.CheckSilence <= 0 || p.CheckSilence >= p.AwakeSilence {
		t.Fatalf("CheckSilence %v", p.CheckSilence)
	}
}

// TestResumeAsksAgainWhenOnline: a reconnect that waits for the server's
// answer asks again as soon as the network is back.
func TestResumeAsksAgainWhenOnline(t *testing.T) {
	link := NewLink()
	var sent atomic.Int64
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _, _ = awaitResumed(ctx, FlowOptions{Link: link}, func([]byte, netip.AddrPort) error { sent.Add(1); return nil },
			make(chan mux.Packet), []resumeAttempt{{req: dummyResume(t)}}, netip.MustParseAddrPort("127.0.0.1:1"))
	}()
	time.Sleep(100 * time.Millisecond)
	link.Online()
	time.Sleep(200 * time.Millisecond)
	cancel()
	<-done
	if n := sent.Load(); n != 2 {
		t.Fatalf("%d requests in 300 ms, want the first and one for the network", n)
	}
}

func dummyResume(t *testing.T) *remember.Resume {
	t.Helper()
	var k remember.Key
	req, err := remember.SealResume(&k, time.Now(), [32]byte{})
	if err != nil {
		t.Fatal(err)
	}
	return req
}
