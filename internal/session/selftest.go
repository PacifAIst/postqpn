// SPDX-License-Identifier: AGPL-3.0-only

package session

import (
	"context"
	"errors"
	"fmt"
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
	inviter, err := NewInviter(now, bundle.DefaultTTL, gather(muxA), bundle.NATNone, 0, opts)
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

	done := func(s Snapshot) bool { return s.Epoch >= SelftestEpochs && s.Pongs >= 3 }
	sa, err := New(Config{Mux: muxA, Out: out.WithPrefix("A: "), Timing: t, Until: done, keylog: keylog}, peerA)
	if err != nil {
		return ui.Internal("starting session A")
	}
	sb, err := New(Config{Mux: muxB, Out: out.WithPrefix("B: "), Timing: t, keylog: keylog}, peerB)
	if err != nil {
		return ui.Internal("starting session B")
	}
	errA := make(chan error, 1)
	errB := make(chan error, 1)
	go func() { errA <- sa.Run(ctx) }()
	go func() { errB <- sb.Run(ctx) }()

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
	}
	out.OK("Selftest passed: %d post-quantum epochs, %d + %d encrypted echoes, safety number %s on both sides.",
		a.Epoch, a.Pongs, b.Pongs, a.SafetyNumber)
	return nil
}
