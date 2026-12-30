// SPDX-License-Identifier: MIT

package session

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/netip"
	"sync/atomic"
	"time"

	"github.com/PacifAIst/postqpn/internal/bundle"
	"github.com/PacifAIst/postqpn/internal/mux"
	"github.com/PacifAIst/postqpn/internal/punch"
	"github.com/PacifAIst/postqpn/internal/ui"
)

// SelftestEpochs is how many pump rounds selftest requires.
const SelftestEpochs = 3

// SelftestTiming is DefaultTiming with fast pump and ping intervals, so three
// epochs take about a second instead of six minutes.
func SelftestTiming() Timing {
	t := DefaultTiming()
	t.PumpInterval = 250 * time.Millisecond
	t.PumpJitter = 0
	t.PingInterval = 50 * time.Millisecond
	t.IdlePing = 0 // always ping fast
	t.Round0Timeout = 10 * time.Second
	t.Probe.Settle = 50 * time.Millisecond
	return t
}

// Selftest runs two in-process peers over loopback UDP through the whole
// stack: invite → reply → path → three post-quantum epochs → encrypted echo.
// It needs no admin rights and no Internet.
func Selftest(ctx context.Context, out *ui.Printer) error {
	return runSelftest(ctx, out, SelftestTiming(), nil)
}

func runSelftest(ctx context.Context, out *ui.Printer, t Timing, keylog func(string, []byte)) error {
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	opts := bundle.Options{AllowLoopback: true}
	muxA, err := mux.Listen(mux.Options{Loopback: true})
	if err != nil {
		return ui.Internal("opening a loopback UDP socket")
	}
	defer muxA.Close()
	muxB, err := mux.Listen(mux.Options{Loopback: true})
	if err != nil {
		return ui.Internal("opening a loopback UDP socket")
	}
	defer muxB.Close()
	gather := func(m *mux.Mux) []bundle.Candidate {
		return punch.Gather(punch.GatherOptions{Port: m.Port(), HasIPv4: m.HasIPv4(), HasIPv6: m.HasIPv6(), Loopback: true})
	}

	now := time.Now()
	inviter, err := NewInviter(now, bundle.DefaultTTL, gather(muxA), bundle.NATNone, 0, opts, nil)
	if err != nil {
		return ui.Internal("creating the invite")
	}
	if keylog != nil {
		keylog("pairing secret", inviter.secret[:])
		keylog("k_a2b", inviter.pairing.A2B[:])
		keylog("k_b2a", inviter.pairing.B2A[:])
	}
	out.OK("A: invite created (%d bytes, encrypted with XChaCha20-Poly1305).", len(inviter.Frame))
	text := bundle.InviteText(inviter.Frame, inviter.Secret())
	frame, secret, err := bundle.ParseInviteText(text)
	if err != nil {
		return ui.Internal("parsing the text invite")
	}
	joiner, peerB, err := Join(&secret, frame, time.Now(), gather(muxB), bundle.NATNone, 0, opts)
	clear(secret[:])
	if err != nil {
		return err
	}
	replyText := bundle.ReplyText(joiner.ReplyFrame)
	out.OK("B: invite decrypted; reply code created (%d characters).", len(replyText))
	rframe, err := bundle.ParseReplyText(replyText)
	if err != nil {
		return ui.Internal("parsing the reply code")
	}
	peerA, err := inviter.AcceptReply(rframe, time.Now())
	if err != nil {
		return err
	}
	if _, err := inviter.AcceptReply(rframe, time.Now()); !errors.Is(err, ui.AlreadyUsed) {
		return ui.Internal("single-use check")
	}
	out.OK("A: reply accepted; the invite can no longer be used.")

	// Each peer gets an in-memory interface, so the real WireGuard data path
	// runs without administrator rights.
	tunA, tunB := newMemTUN(), newMemTUN()
	var tunnelOK atomic.Bool
	done := func(s Snapshot) bool { return s.Epoch >= SelftestEpochs && s.Pongs >= 3 && tunnelOK.Load() }
	sa, err := New(Config{Mux: muxA, Out: out.WithPrefix("A: "), Timing: t, Until: done, keylog: keylog,
		Tunnel: &TunnelOptions{Dev: tunA, Name: "selftest-a (in memory)"}}, peerA)
	if err != nil {
		return ui.Internal("starting session A")
	}
	sb, err := New(Config{Mux: muxB, Out: out.WithPrefix("B: "), Timing: t, keylog: keylog,
		Tunnel: &TunnelOptions{Dev: tunB, Name: "selftest-b (in memory)"}}, peerB)
	if err != nil {
		return ui.Internal("starting session B")
	}
	errA := make(chan error, 1)
	errB := make(chan error, 1)
	go func() { errA <- sa.Run(ctx) }()
	go func() { errB <- sb.Run(ctx) }()
	go func() {
		if tunnelPings(ctx, sa, sb, tunA, tunB, SelftestTunnelPackets) {
			tunnelOK.Store(true)
		}
	}()

	if err := <-errA; err != nil {
		cancel()
		<-errB
		return err
	}
	// A finished and sent CLOSE: B must end with "peer closed".
	select {
	case err := <-errB:
		if !errors.Is(err, ui.PeerClosed) {
			return fmt.Errorf("session B: %w", err)
		}
	case <-time.After(5 * time.Second):
		cancel()
		<-errB
		return ui.Internal("session B did not see the close")
	}

	a, b := sa.Snapshot(), sb.Snapshot()
	switch {
	case a.SafetyNumber == "" || a.SafetyNumber != b.SafetyNumber:
		return ui.Internal("safety numbers differ")
	case a.Epoch < SelftestEpochs || b.Epoch < SelftestEpochs:
		return ui.Internal("too few post-quantum epochs")
	case a.Pongs < 3 || b.Pongs < 3:
		return ui.Internal("encrypted echo")
	case !tunnelOK.Load():
		return ui.Internal("WireGuard tunnel")
	}
	out.OK("Selftest passed: %d post-quantum epochs, %d + %d encrypted echoes, %d packets each way through the WireGuard tunnel, safety number %s on both sides.",
		a.Epoch, a.Pongs, b.Pongs, SelftestTunnelPackets, a.SafetyNumber)
	return nil
}

// SelftestTunnelPackets is how many packets selftest sends each way through
// the WireGuard tunnel.
const SelftestTunnelPackets = 3

// tunnelPings waits until both tunnels are up, then sends n ICMP echo
// packets each way through WireGuard and checks each arrives unchanged.
func tunnelPings(ctx context.Context, sa, sb *Session, ta, tb *memTUN, n int) bool {
	for sa.Snapshot().Tunnel != "up" || sb.Snapshot().Tunnel != "up" {
		select {
		case <-ctx.Done():
			return false
		case <-time.After(20 * time.Millisecond):
		}
	}
	a, b := sa.Snapshot(), sb.Snapshot()
	ipA, ipB := netip.MustParseAddr(a.OwnIP), netip.MustParseAddr(b.OwnIP)
	send := func(from, to *memTUN, src, dst netip.Addr, seq uint16) bool {
		pkt := ipv4Echo(src, dst, seq)
		select {
		case from.ToDevice <- pkt:
		case <-ctx.Done():
			return false
		}
		deadline := time.After(20 * time.Second)
		for {
			select {
			case got := <-to.FromDevice:
				if bytes.Equal(got, pkt) {
					return true
				}
			case <-deadline:
				return false
			case <-ctx.Done():
				return false
			}
		}
	}
	for i := 1; i <= n; i++ {
		if !send(ta, tb, ipA, ipB, uint16(i)) || !send(tb, ta, ipB, ipA, uint16(100+i)) {
			return false
		}
	}
	return true
}
