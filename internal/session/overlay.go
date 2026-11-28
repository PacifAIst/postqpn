// SPDX-License-Identifier: MIT

package session

import (
	"errors"
	"fmt"
	"net/netip"
	"time"

	"github.com/PacifAIst/postqpn/internal/ctrl"
	"github.com/PacifAIst/postqpn/internal/overlay"
	"github.com/PacifAIst/postqpn/internal/ui"
)

// Overlay agreement (docs/PROTOCOL.md section 9.8): after round 0 each side
// sends its OVERLAY (collision bitmap, optional --overlay range), resends it
// every second until the peer confirms it has it, and both apply the same
// deterministic choice. The tunnel starts at the later of "epoch 1
// installed" and "range agreed".
const (
	OverlayTimeout = 10 * time.Second
	overlayResend  = time.Second
)

type overlayState struct {
	started     bool
	cands       [overlay.Count]netip.Prefix
	mine        overlay.Info
	peer        *overlay.Info
	peerHasMine bool // the peer confirmed it received our OVERLAY
	sentHave    bool // our last OVERLAY told the peer we have theirs
	nextSend    time.Time
	deadline    time.Time
	choice      *overlay.Choice
	note        string
}

func (s *Session) localRoutes() []netip.Prefix {
	if s.cfg.routes != nil {
		return s.cfg.routes()
	}
	r, _ := localRoutesFunc()
	return r
}

func (s *Session) localAddrs() []netip.Addr {
	if s.cfg.addrs != nil {
		return s.cfg.addrs()
	}
	return localAddrsFunc()
}

// startOverlay begins the exchange once round 0 has completed (th_1 known).
func (s *Session) startOverlay(now time.Time) {
	if s.ov.started {
		return
	}
	th1, ok := s.pump.TH1()
	if !ok {
		return
	}
	s.ov.started = true
	s.ov.cands, _ = overlay.Candidates(&th1)
	if s.cfg.Tunnel == nil {
		s.ov.mine = overlay.Info{NoTunnel: true, Remember: s.cfg.Remember && s.cfg.Resume == nil}
	} else {
		s.ov.mine = overlay.Info{
			Collide:   overlay.Bitmap(s.ov.cands, s.localAddrs(), s.localRoutes()),
			Forced:    s.cfg.Overlay,
			ExitOffer: s.cfg.OfferExit && s.cfg.Tunnel.StartExit != nil,
			ExitWant:  s.cfg.WantExit,
			Remember:  s.cfg.Remember && s.cfg.Resume == nil, // row P5: only with --remember
		}
	}
	s.ov.deadline = now.Add(OverlayTimeout)
	s.sendOverlay(now)
}

func (s *Session) sendOverlay(now time.Time) {
	m := s.ov.mine
	m.HaveYour = s.ov.peer != nil
	s.ov.sentHave = m.HaveYour
	s.sendTo(ctrl.TypeOverlay, m.Marshal(), s.remote)
	s.ov.nextSend = now.Add(overlayResend)
}

// onOverlay handles the peer's OVERLAY. It answers when the peer does not
// have ours yet, or when we have not yet told the peer we have theirs; that
// rule ends the exchange after at most three messages without loss.
func (s *Session) onOverlay(body []byte, now time.Time) error {
	info, err := overlay.Parse(body)
	if err != nil {
		return nil // malformed: dropped like any invalid packet
	}
	s.startOverlay(now)
	if !s.ov.started {
		return nil // round 0 not complete here yet; the peer resends
	}
	first := s.ov.peer == nil
	s.ov.peer = &info
	if info.HaveYour {
		s.ov.peerHasMine = true
	}
	if !info.HaveYour || !s.ov.sentHave {
		s.sendOverlay(now)
	}
	if first {
		err := s.agreeOverlay()
		s.maybeRemember(now)
		return err
	}
	return nil
}

func (s *Session) overlayTick(now time.Time) error {
	if !s.ov.started {
		return nil
	}
	if (s.ov.peer == nil || !s.ov.peerHasMine) && !now.Before(s.ov.nextSend) {
		s.sendOverlay(now)
	}
	if s.cfg.Tunnel != nil && s.ov.choice == nil && now.After(s.ov.deadline) {
		return ui.OverlayTimeout
	}
	return nil
}

// agreeOverlay applies the deterministic choice and starts the tunnel if the
// first post-quantum key is already installed.
func (s *Session) agreeOverlay() error {
	if s.cfg.Tunnel == nil {
		return nil // no tunnel here: the peer learns that from our NoTunnel flag
	}
	ch, err := overlay.Choose(s.ov.cands, s.ov.mine, *s.ov.peer)
	switch {
	case errors.Is(err, overlay.ErrNoTunnel):
		return ui.PeerNoTunnel
	case errors.Is(err, overlay.ErrForcedMismatch):
		return ui.OverlayForcedMismatch
	case errors.Is(err, overlay.ErrNoFreeRange):
		return ui.OverlayInUse
	case err != nil:
		return ui.TunnelFailed
	}
	if ch.Forced && !s.cfg.Overlay.IsValid() && overlay.Collides(ch.Prefix, s.localAddrs(), s.localRoutes()) {
		return ui.OverlayForcedInUse
	}
	switch {
	case ch.Forced && s.cfg.Overlay.IsValid():
		s.ov.note = "chosen with --overlay on this machine"
	case ch.Forced:
		s.ov.note = "chosen with --overlay on the other device"
	case ch.Index > 0 && s.ov.mine.Collide&1 != 0:
		s.ov.note = s.ov.cands[0].String() + " was in use on this machine"
	case ch.Index > 0:
		s.ov.note = s.ov.cands[0].String() + " was in use on the other device"
	}
	s.ov.choice = &ch
	n := 2
	if s.peer.Inviter {
		n = 1
	}
	own := overlay.Host(ch.Prefix, n)
	line := fmt.Sprintf("Using overlay %s/%d", own, ch.Prefix.Bits())
	if s.ov.note != "" {
		line += " (" + s.ov.note + ")"
	}
	s.out.OK("%s.", line)
	s.decideExit()
	if err := s.tryStartTunnel(); err != nil {
		return err
	}
	if s.announceTunnel {
		s.announceTunnel = false
		s.out.OK("Tunnel up on %s: this device is %s, your peer is %s.", s.cfg.Tunnel.Name, s.ownIP, s.peerIP)
		s.ready()
	}
	return nil
}

// overlayText is the status line for the agreed range.
func (s *Session) overlayText() string {
	if s.ov.choice == nil {
		return ""
	}
	t := s.ov.choice.Prefix.String()
	if s.ov.note != "" {
		t += " (" + s.ov.note + ")"
	}
	return t
}
