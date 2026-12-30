// SPDX-License-Identifier: MIT

package session

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	// Only for the pump interval's jitter; keys and nonces use crypto/rand.
	"math/rand/v2" // nosemgrep: go.lang.security.audit.crypto.math_random.math-random-used
	"net/netip"
	"strings"
	"sync"
	"time"

	"github.com/PacifAIst/postqpn/internal/bundle"
	"github.com/PacifAIst/postqpn/internal/ctrl"
	"github.com/PacifAIst/postqpn/internal/mux"
	"github.com/PacifAIst/postqpn/internal/overlay"
	"github.com/PacifAIst/postqpn/internal/pqkex"
	"github.com/PacifAIst/postqpn/internal/punch"
	"github.com/PacifAIst/postqpn/internal/relay"
	"github.com/PacifAIst/postqpn/internal/remember"
	"github.com/PacifAIst/postqpn/internal/tunnel"
	"github.com/PacifAIst/postqpn/internal/ui"
	"golang.zx2c4.com/wireguard/tun"
)

// State is the session state shown in the terminal and by `postqpn status`
// (docs/ARCHITECTURE.md section 7.1).
type State int

// Session states.
const (
	StatePairing State = iota
	StateFindingPath
	StateWaitingPQ
	StateConnected
	StateClosed
)

// String is the stable machine name.
func (s State) String() string {
	return [...]string{"pairing", "finding-path", "waiting-pq", "connected", "closed"}[s]
}

// Describe is the plain-English state.
func (s State) Describe() string {
	switch s {
	case StatePairing:
		return "Waiting for your friend's reply code…"
	case StateFindingPath:
		return "Looking for a direct path…"
	case StateWaitingPQ:
		return "Path found. Waiting for post-quantum key exchange…"
	case StateConnected:
		return "Connected. Post-quantum key established (ML-KEM-768 + X25519)."
	}
	return "Session ended."
}

// Timing collects every timer of a session. DefaultTiming is the
// specification; selftest and tests shorten it.
type Timing struct {
	Probe          punch.Timing
	Round0Timeout  time.Duration
	PumpInterval   time.Duration
	PumpJitter     time.Duration
	RetransmitMin  time.Duration
	RetransmitMax  time.Duration
	PSKWarnAge     time.Duration
	PSKMaxAge      time.Duration
	PingInterval   time.Duration
	PeerSilence    time.Duration // nothing heard this long by the wall clock: the session ends (exit 8)
	AwakeSilence   time.Duration // joiner only: nothing heard while it ran this long: the server is gone (exit 8)
	TickGap        time.Duration // a longer gap between two ticks means this device was suspended or frozen
	SilenceWarn    time.Duration // inviter: nothing heard this long: say so once, keep the session
	SilentPing     time.Duration // the ping interval while the peer is silent
	Tick           time.Duration
	IdlePing       time.Duration // the ping interval once IdleAfter pings were answered (0: always PingInterval)
	IdleAfter      uint64
	IdleTick       time.Duration // the tick of a connected, idle session (0: always Tick); see nextTick
	HiddenTick     time.Duration // the same while the app is hidden (Link)
	CheckSilence   time.Duration // joiner: a check asked for through the Link gets no answer for this long: the session ends (exit 8)
	CloseRepeat    int
	CloseSpacing   time.Duration
	PingDataLength int
	OrderAttempt   time.Duration // probe order (order.go): how long the inviter-first attempt probes
}

// DefaultTiming returns the values of docs/PROTOCOL.md section 13.
//
// Silence is judged differently on the two sides, because only one of them
// may be a phone that sleeps: the app always joins (or reconnects), and a
// server always invites (or serves).
//
//   - The inviter keeps the session while its peer is silent, as WireGuard
//     does: a phone with its screen off stops running, and sending, for
//     minutes. It warns after SilenceWarn, pings less often, and ends only
//     when the post-quantum key would be too old anyway (PeerSilence =
//     PSKMaxAge, wall clock). Until 2026-11-29 every session ended after
//     60 s of silence, so a session to a sleeping phone ended after a minute.
//   - The joiner counts only the time it was actually running (ticks closer
//     together than TickGap), so its own sleep never counts. If it has run
//     for AwakeSilence without hearing anything, the inviter is gone (for
//     example its SSH window was closed) and the session ends, so the app
//     can reconnect to the remembered server. Without this rule (the first
//     version of the fix above) a phone kept such a dead session for 30
//     minutes.
//
// A ping every second kept a phone's radio, and through its answers the
// phone itself, awake for the whole session. So after IdleAfter answers
// both sides ping every IdlePing, the interval of WireGuard's keepalives
// (2026-12-30).
func DefaultTiming() Timing {
	return Timing{
		Probe:          punch.DefaultTiming(),
		Round0Timeout:  30 * time.Second,
		PumpInterval:   120 * time.Second,
		PumpJitter:     10 * time.Second,
		RetransmitMin:  time.Second,
		RetransmitMax:  8 * time.Second,
		PSKWarnAge:     10 * time.Minute,
		PSKMaxAge:      30 * time.Minute,
		PingInterval:   time.Second,
		PeerSilence:    30 * time.Minute,
		AwakeSilence:   60 * time.Second,
		TickGap:        2 * time.Second,
		SilenceWarn:    60 * time.Second,
		SilentPing:     25 * time.Second,
		Tick:           50 * time.Millisecond,
		IdlePing:       25 * time.Second,
		IdleAfter:      30,
		CheckSilence:   12 * time.Second,
		CloseRepeat:    3,
		CloseSpacing:   100 * time.Millisecond,
		PingDataLength: 16,
		OrderAttempt:   30 * time.Second,
	}
}

// PhoneTiming is DefaultTiming for the Android app: the same protocol, with
// as few wake-ups of the processor as possible, and a lost server noticed
// after 45 s instead of 60 s of running time.
func PhoneTiming() Timing {
	t := DefaultTiming()
	t.IdleAfter = 5
	t.IdleTick, t.HiddenTick = time.Second, 5*time.Second
	t.TickGap = 12 * time.Second // above HiddenTick: those pauses are not a suspension
	t.AwakeSilence = 45 * time.Second
	return t
}

// wallSince is how long ago then was by the wall clock. Ages that decide
// whether a session lives (silence, key age) use it: Go's monotonic clock
// stops while a phone is suspended, so after a long sleep it would
// understate them and keep a dead session.
func wallSince(now, then time.Time) time.Duration {
	return now.Round(0).Sub(then.Round(0))
}

// Peer is what pairing produced: keys and the other side's addresses.
type Peer struct {
	Inviter        bool
	PSK0, TH0      pqkex.Key
	OwnWG, PeerWG  [32]byte
	OwnWGPriv      [32]byte // WireGuard static private key; used once, at the tunnel start
	PeerCandidates []bundle.Candidate
	ProbeDeadline  time.Time
	OwnNAT         bundle.NATHint
	PeerNAT        bundle.NATHint
	Relay          PeerRelay // zero: no relay (docs/PHASE4.md P3)
}

// Config configures a session.
type Config struct {
	Mux         *mux.Mux
	Out         *ui.Printer
	Timing      Timing
	PrintPings  bool                // one line per encrypted ping (Phase 2 demo)
	Until       func(Snapshot) bool // end successfully once true (selftest)
	OnState     func(Snapshot)      // called on every state change (tests)
	OnReady     func()              // once, when the session is up (the tunnel too, if any): the daemon's client may detach
	Tunnel      *TunnelOptions      // nil: no tunnel (--no-tunnel, Phase 2 behaviour)
	Overlay     netip.Prefix        // --overlay: force this range (docs/PROTOCOL.md 9.8)
	Order       OrderSignal         // who probes first (order.go; the mailbox's go1/go2). nil: static-file and text pairing
	OfferExit   bool                // --offer-exit: the peer may send all its traffic out through this device (exit.go, row P4)
	WantExit    bool                // send all of this device's traffic through the peer, if it offers (row P4)
	Remember    bool                // --remember: store the pairing if the peer does too (remember.go, row P5)
	RememberDir string              // the records' folder (remember.DefaultDir if empty)
	Resume      *ResumeState        // set for a reconnect of a remembered pairing (remember.go)
	Link        *Link               // what the platform knows about this device's network and screen (link.go); nil: nothing

	keylog       func(name string, key []byte)  // tests only: every key the session derives
	dropOut      func(d []byte) bool            // tests only: drop outgoing datagrams
	rewriteIn    func(p *mux.Packet)            // tests only: an on-path attacker rewriting incoming control datagrams
	freeze       func()                         // tests only: called at each tick; blocking in it is this device sleeping
	afterInstall func(s *Session, epoch uint64) // tests only: called after each install
	routes       func() []netip.Prefix          // tests only: fake route table
	addrs        func() []netip.Addr            // tests only: fake interface addresses
}

// TunnelOptions hand the session an interface created before pairing (so
// missing privileges show up at once). The session owns Dev from then on and
// closes it when it ends.
type TunnelOptions struct {
	Dev       tun.Device
	Name      string
	Configure func(p netip.Prefix, own, peer netip.Addr) error // nil for in-memory test interfaces
	// AllTraffic is set by the session before Configure when this device
	// sends all its traffic through the peer (exit client, row P4); Configure
	// then routes everything into the tunnel.
	AllTraffic bool
	// StartExit makes this device the peer's exit (row P4): forwarding and
	// masquerading of the overlay range p out of this device's own address.
	// It returns the function that undoes it. nil: not supported here.
	StartExit func(p netip.Prefix, iface string) (stop func(), err error)
	// RouteAll sends all of this device's traffic into the tunnel, except
	// the packets to the peer's address, for an exit client on a desktop
	// (row P4; tunnel.RouteAll). nil: Configure does it (Android).
	RouteAll func(iface string, peer netip.Addr) (Router, error)
}

// Router is a desktop exit client's routing (tunnel.AllRoutes).
type Router interface {
	Repin(peer netip.Addr) error // the peer's address changed (roaming)
	Close()                      // removes what the interface does not take with it
	Report() (dns []netip.Addr, dnsNote string, ipv6Off bool)
}

// Snapshot is the read-only status of a session. It never contains keys.
type Snapshot struct {
	State        State
	Role         string
	PumpRole     string
	Path         string
	Remote       string
	Epoch        uint64
	KeyAge       time.Duration
	SafetyNumber string
	RTT          time.Duration
	Pongs        uint64
	RxBytes      uint64
	TxBytes      uint64
	Warning      string
	Ended        string
	EndedCode    ui.Code
	Round0Left   time.Duration // time left for the first post-quantum round (waiting-pq only)
	Tunnel       string        // "", "waiting" (until the first post-quantum key) or "up"
	Overlay      string        // agreed range and why it was chosen
	TunnelName   string
	OwnIP        string
	PeerIP       string
	Handshake    time.Duration // since the last WireGuard handshake (0: none yet)
	TunnelRx     uint64
	TunnelTx     uint64
	Probes       ProbeStats // while finding a path
}

// ProbeStats counts the direct-path search (no wire meaning; diagnostics).
type ProbeStats struct {
	Sent       uint64 // probes sent
	Targets    int    // addresses probed
	In         uint64 // authenticated probes received
	Replies    uint64 // authenticated replies received
	Unreadable uint64 // control packets that failed authentication or were replays
}

// Format renders the snapshot for `postqpn status`.
func (s Snapshot) Format() string {
	var b strings.Builder
	fmt.Fprintf(&b, "State:          %s (%s)\n", s.State.Describe(), s.State)
	fmt.Fprintf(&b, "Role:           %s (post-quantum %s)\n", s.Role, s.PumpRole)
	if s.Path != "" {
		fmt.Fprintf(&b, "Path:           %s to %s\n", s.Path, s.Remote)
	}
	if s.State == StateFindingPath && s.Probes.Sent > 0 {
		fmt.Fprintf(&b, "Probes:         %s\n", s.Probes.summary())
	}
	switch {
	case s.State == StateWaitingPQ:
		b.WriteString("Post-quantum:   waiting for the first key exchange (the session is not protected yet)\n")
		fmt.Fprintf(&b, "If it fails:    the session ends in %s with exit code %d if the key-exchange packets are lost,\n"+
			"                or exit code %d if the other side never starts the exchange (one-way path)\n",
			s.Round0Left.Round(time.Second), ui.CodePQFailed, ui.CodeNoPath)
	case s.Epoch > 0:
		fmt.Fprintf(&b, "Post-quantum:   epoch %d, key age %s\n", s.Epoch, s.KeyAge.Round(time.Second))
	}
	if s.SafetyNumber != "" {
		fmt.Fprintf(&b, "Safety number:  %s\n", s.SafetyNumber)
	}
	if s.RTT > 0 {
		fmt.Fprintf(&b, "Round trip:     %s (%d encrypted pings answered)\n", s.RTT.Round(100*time.Microsecond), s.Pongs)
	}
	fmt.Fprintf(&b, "Traffic:        %d bytes in, %d bytes out\n", s.RxBytes, s.TxBytes)
	switch s.Tunnel {
	case "waiting":
		b.WriteString("Tunnel:         not started: it starts once the first post-quantum key exists and both devices agree on an address range\n")
	case "up":
		fmt.Fprintf(&b, "Tunnel:         up on %s: this device %s, peer %s\n", s.TunnelName, s.OwnIP, s.PeerIP)
		if s.Overlay != "" {
			fmt.Fprintf(&b, "Overlay:        %s\n", s.Overlay)
		}
		hs := "none yet"
		if s.Handshake > 0 {
			hs = s.Handshake.Round(time.Second).String() + " ago"
		}
		fmt.Fprintf(&b, "WireGuard:      last handshake %s; %d bytes in, %d bytes out\n", hs, s.TunnelRx, s.TunnelTx)
	}
	if s.Warning != "" {
		fmt.Fprintf(&b, "Warning:        %s\n", s.Warning)
	}
	if s.Ended != "" {
		fmt.Fprintf(&b, "Ended:          %s (exit code %d)\n", s.Ended, s.EndedCode)
	}
	return b.String()
}

func (p ProbeStats) summary() string {
	return fmt.Sprintf("sent %d to %d addresses of the other device; received %d probes and %d replies from it, %d unreadable packets",
		p.Sent, p.Targets, p.In, p.Replies, p.Unreadable)
}

// Session runs one peer session. All protocol state belongs to the goroutine
// running Run; only the snapshot is shared, under mu.
type Session struct {
	cfg  Config
	t    Timing
	peer Peer
	out  *ui.Printer

	ch     *ctrl.Channel
	pump   *pqkex.Pump
	prober *punch.Prober
	order  orderState

	relayBound bool      // the relay answered BIND (diagnostics)
	nextBind   time.Time // next BIND keepalive; zero once a direct path is locked

	state          State
	locked         bool
	path           punch.Path
	remote         netip.AddrPort
	round0Deadline time.Time
	nextRound      time.Time
	retransAt      time.Time
	retransWait    time.Duration
	epochStart     time.Time
	warned         bool
	lastHeard      time.Time
	silent         bool          // SilenceWarn passed without an authenticated packet; cleared when the peer is back
	awakeSilence   time.Duration // silence counted only while this device ran (joiner rule)
	prevTick       time.Time
	nextPing       time.Time
	lastPing       time.Time
	offline        bool   // this device has no network (Link)
	hidden         bool   // nobody can see the app (Link)
	checks         uint64 // the Link's checks seen so far
	checkSeq       uint64 // a check runs until this ping or a later one is answered (0: none)
	checkStrict    bool
	waited         bool // the user was told that the connection waits for a network
	pingSeq        uint64
	pongs          uint64
	rtt            time.Duration
	sn             string
	pumpSeen       bool
	probes         ProbeStats
	sentTo         map[netip.AddrPort]uint64 // probes per address (diagnostics)
	start          time.Time
	ended          string
	endedCode      ui.Code

	pendingWG      pqkex.Key // wgpsk of the next epoch, waiting for Install
	havePendingWG  bool
	tun            *tunnel.Tunnel
	ownIP, peerIP  netip.Addr
	tstats         tunnel.Stats
	nextStats      time.Time
	fatal          error // set by apply (which cannot return an error)
	announceTunnel bool
	readySent      bool
	tunStart       time.Time
	curWG          pqkex.Key // wgpsk of the installed epoch
	haveCurWG      bool
	ov             overlayState
	exitRole       overlay.ExitRole // decided with the overlay (row P4)
	exitStop       func()           // undoes StartExit
	allRoutes      Router           // an exit client's routing (RouteAll)
	roamRefused    uint64           // packets from unannounced addresses not followed (exit client)
	remWG1         pqkex.Key        // epoch 1's wgpsk, until the records are stored (row P5)
	haveRemWG1     bool
	remDone        bool

	stopCh   chan struct{} // closed by Stop (postqpn down)
	stopOnce sync.Once
	isShut   bool

	mu   sync.Mutex
	snap Snapshot
}

// New prepares a session after pairing.
func New(cfg Config, p Peer) (*Session, error) {
	role, err := pqkex.RoleFor(&p.OwnWG, &p.PeerWG)
	if err != nil {
		return nil, err
	}
	if cfg.Out == nil {
		cfg.Out = ui.NewPrinter(nil)
	}
	k := pqkex.DeriveEpochKeys(&p.PSK0)
	defer k.Erase()
	s := &Session{
		cfg:    cfg,
		t:      cfg.Timing,
		peer:   p,
		out:    cfg.Out,
		ch:     ctrl.NewChannel(role == pqkex.Initiator, 0, &k.I2R, &k.R2I),
		pump:   pqkex.NewPump(role, &p.PSK0, &p.TH0),
		stopCh: make(chan struct{}),
		sentTo: map[netip.AddrPort]uint64{},
	}
	s.log("psk_0", p.PSK0[:])
	if p.OwnWGPriv != ([32]byte{}) {
		s.log("wireguard private key", p.OwnWGPriv[:])
	}
	clear(s.peer.PSK0[:])
	s.state = StateFindingPath
	s.publish()
	return s, nil
}

func (s *Session) log(name string, k []byte) {
	if s.cfg.keylog != nil {
		s.cfg.keylog(name, append([]byte(nil), k...))
	}
}

// Snapshot returns the current status (safe from any goroutine).
func (s *Session) Snapshot() Snapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.snap
}

func (s *Session) publish() {
	rx, tx, _ := uint64(0), uint64(0), uint64(0)
	if s.cfg.Mux != nil {
		rx, tx, _ = s.cfg.Mux.Stats()
	}
	snap := Snapshot{
		State:        s.state,
		Role:         map[bool]string{true: "inviter", false: "joiner"}[s.peer.Inviter],
		PumpRole:     s.pump.Role().String(),
		Epoch:        s.pump.Epoch(),
		SafetyNumber: s.sn,
		RTT:          s.rtt,
		Pongs:        s.pongs,
		RxBytes:      rx,
		TxBytes:      tx,
		Ended:        s.ended,
		EndedCode:    s.endedCode,
		Probes:       s.probes,
	}
	snap.Probes.Targets = len(s.sentTo)
	if s.locked {
		snap.Path, snap.Remote = s.path.Describe(), s.remote.String()
	}
	if s.pump.Epoch() > 0 {
		snap.KeyAge = time.Since(s.epochStart)
	}
	if s.warned {
		snap.Warning = "post-quantum key refresh is stalled"
	}
	if s.state == StateWaitingPQ {
		snap.Round0Left = max(0, time.Until(s.round0Deadline))
	}
	if s.cfg.Tunnel != nil {
		snap.Tunnel, snap.TunnelName = "waiting", s.cfg.Tunnel.Name
		if s.tun != nil {
			snap.Tunnel, snap.OwnIP, snap.PeerIP = "up", s.ownIP.String(), s.peerIP.String()
			snap.Overlay = s.overlayText()
			snap.TunnelRx, snap.TunnelTx = s.tstats.RxBytes, s.tstats.TxBytes
			if s.tstats.LastHandshakeSec > 0 {
				snap.Handshake = time.Since(time.Unix(s.tstats.LastHandshakeSec, 0))
			}
		}
	}
	s.mu.Lock()
	changed := s.snap.State != snap.State
	s.snap = snap
	s.mu.Unlock()
	if changed && s.cfg.OnState != nil {
		s.cfg.OnState(snap)
	}
}

// Run drives the session until it ends. It returns nil when Until is
// satisfied, otherwise a *ui.Problem explaining why it ended.
func (s *Session) Run(ctx context.Context) error {
	now := time.Now()
	s.start, s.lastHeard, s.epochStart = now, now, now
	s.prober = punch.NewProber(s.probeCandidates(), now, s.peer.ProbeDeadline, s.t.Probe)
	if r := s.peer.Relay; r.Addr.IsValid() {
		s.cfg.Mux.SetRelay(r.Addr, r.SessionID, s.relayRole())
		s.sendBind(now)
	}
	s.out.Wait("%s", StateFindingPath.Describe())
	s.adoptLink()
	next := now.Add(s.t.Tick)
	timer := time.NewTimer(s.t.Tick)
	defer timer.Stop()
	defer s.shutdown()
	if s.cfg.Order != nil {
		octx, cancel := context.WithCancel(ctx)
		defer cancel()
		s.startOrder(octx, now)
	}
	for {
		var err error
		select {
		case <-s.stopCh:
			if s.state == StateFindingPath {
				s.explainPath()
			}
			s.sendClose(0)
			s.shutdown()
			s.ended, s.endedCode = "stopped by postqpn down", ui.CodeOK
			s.out.OK("Stopped by postqpn down. The tunnel is closed and the keys were erased from memory.")
			return nil
		case <-ctx.Done():
			if s.state == StateFindingPath {
				s.explainPath()
			}
			s.sendClose(0)
			err = ui.Interrupted
		case pkt := <-s.cfg.Mux.Control():
			if s.cfg.rewriteIn != nil {
				s.cfg.rewriteIn(&pkt)
			}
			err = s.handle(pkt, time.Now())
		case a := <-s.order.signals: // nil without a signal channel
			s.onSignal(a, time.Now())
		case <-s.cfg.Link.woken():
			s.onLink(time.Now())
		case now := <-timer.C:
			err = s.tick(now)
			next = now // rearmed below
		}
		if err == nil && s.fatal != nil {
			err = s.fatal
		}
		var tp *ui.Problem
		if errors.As(err, &tp) && tp.Code == ui.CodeTunnel {
			s.sendClose(4) // tell the peer why (docs/PROTOCOL.md section 11)
		}
		if err != nil {
			s.ended, s.endedCode = err.Error(), ui.CodeInternal
			var p *ui.Problem
			if errors.As(err, &p) {
				s.endedCode = p.Code
			}
			return err
		}
		// The next tick: after a tick, or sooner than planned if there is now
		// something to wait for.
		if now := time.Now(); !next.After(now) || now.Add(s.nextTick(now)).Before(next) {
			d := s.nextTick(now)
			next = now.Add(d)
			timer.Reset(d)
		}
		s.publish()
		if s.cfg.Until != nil && s.cfg.Until(s.Snapshot()) {
			s.sendClose(3)
			s.ended = "finished"
			return nil
		}
	}
}

// Stop ends the session from another goroutine (postqpn down): CLOSE to
// the peer, tunnel closed, keys erased, Run returns nil.
func (s *Session) Stop() { s.stopOnce.Do(func() { close(s.stopCh) }) }

// shutdown closes the tunnel and erases every key the session holds
// (best effort in Go, docs/PROTOCOL.md section 11). It may run twice.
func (s *Session) shutdown() {
	if s.isShut {
		return
	}
	s.isShut = true
	s.state = StateClosed
	if s.exitStop != nil {
		s.exitStop() // forwarding and masquerading off before the interface goes
		s.exitStop = nil
	}
	if s.allRoutes != nil {
		s.allRoutes.Close() // the pin to the peer; the interface takes its own routes
		s.allRoutes = nil
	}
	switch {
	case s.tun != nil:
		s.tun.Close() // also closes the interface
	case s.cfg.Tunnel != nil:
		s.cfg.Tunnel.Dev.Close()
	}
	clear(s.peer.OwnWGPriv[:])
	clear(s.pendingWG[:])
	clear(s.curWG[:])
	s.pump.Close()
	s.ch.Close()
	s.publish()
}

func (s *Session) setState(st State) {
	s.state = st
	s.publish()
}

func (s *Session) lock(p punch.Path, now time.Time) {
	s.locked, s.path, s.remote = true, p, p.Addr
	s.lastHeard, s.awakeSilence = now, 0
	if s.viaRelay() {
		s.out.OK("No direct path answered, so the connection goes through your relay (it forwards only encrypted packets).")
	} else {
		s.out.OK("Direct path found (%s).", p.Describe())
	}
	s.setState(StateWaitingPQ)
	s.out.Wait("%s", StateWaitingPQ.Describe())
	s.round0Deadline = now.Add(s.t.Round0Timeout)
	s.nextRound = now
}

func (s *Session) tick(now time.Time) error {
	if s.cfg.freeze != nil {
		s.cfg.freeze() // tests only: this device sleeps (its loop stops)
	}
	// The time this device actually ran since the last tick: a longer gap
	// means it was suspended or frozen, which must not count as the peer's
	// silence (see DefaultTiming).
	if !s.prevTick.IsZero() {
		switch gap := wallSince(now, s.prevTick); {
		case s.offline: // no network: silence says nothing about the peer
		case gap > 0 && gap <= s.t.TickGap:
			s.awakeSilence += gap
		case gap > 0 && s.cfg.Link != nil && s.checkSeq == 0 && wallSince(now, s.lastHeard) > s.t.IdlePing:
			s.check(now, false) // awake again after a long sleep: is everything still there?
		}
	}
	s.prevTick = now
	s.bindTick(now)
	if s.state == StateFindingPath && s.order.on {
		if err := s.orderTick(now); err != nil {
			return err
		}
	} else if s.state == StateFindingPath {
		for _, pr := range s.prober.Due(now) {
			s.sendProbe(pr)
		}
		if p, ok := s.prober.Decide(now); ok {
			s.lock(p, now)
		} else if s.prober.Expired(now) {
			s.explainPath()
			return s.noPath()
		}
	}
	if !s.locked {
		return nil
	}
	if s.pump.Role() == pqkex.Initiator && !(s.offline && s.state == StateConnected) {
		switch {
		case !s.pump.Busy() && !now.Before(s.nextRound):
			st, err := s.pump.StartRound()
			if err != nil {
				return ui.Internal("starting a key exchange round")
			}
			s.apply(st, now)
			s.armRetransmit(now)
		case s.pump.Busy() && !now.Before(s.retransAt):
			s.apply(s.pump.Retransmit(), now)
			s.retransWait = min(2*s.retransWait, s.t.RetransmitMax)
			s.retransAt = now.Add(s.retransWait)
		}
	}
	if s.state == StateWaitingPQ && now.After(s.round0Deadline) {
		s.sendClose(2)
		if s.pump.Role() == pqkex.Responder && !s.pumpSeen {
			// Not one key-exchange packet arrived, not even the small second
			// fragment of PUMP_PK: the initiator never started, so the
			// problem is the path back, not packet size.
			return ui.OneWayPath
		}
		return ui.PQRound0Failed
	}
	if s.state == StateConnected {
		age := wallSince(now, s.epochStart)
		if age > s.t.PSKMaxAge {
			s.sendClose(1)
			return ui.PQStale
		}
		if age > s.t.PSKWarnAge && !s.warned {
			s.warned = true
			s.out.Warn("The post-quantum key has not been refreshed for %s. The session stops at %s.",
				s.t.PSKWarnAge.Round(time.Second), s.t.PSKMaxAge.Round(time.Second))
		}
		if s.pingDue(now) {
			s.ping(now)
		}
	}
	if s.tun != nil && !now.Before(s.nextStats) {
		if st, err := s.tun.Stats(); err == nil {
			s.tstats = st
		}
		s.nextStats = now.Add(250 * time.Millisecond)
		// The passive side turns keepalives on once the first handshake is
		// done (or after 3 s), so they can never start a crossing handshake.
		// (Only after a handshake: a fallback timer could start a crossing
		// handshake when R's tunnel starts late, docs/PROTOCOL.md 9.7.)
		if !s.tun.KeepaliveOn() && s.tstats.LastHandshakeSec > 0 {
			_ = s.tun.EnableKeepalive()
		}
	}
	if err := s.overlayTick(now); err != nil {
		return err
	}
	silence := wallSince(now, s.lastHeard)
	if silence > s.t.PeerSilence {
		return ui.ConnectionLost
	}
	if !s.peer.Inviter {
		// The joiner (a phone, or a desktop that connected to a server): its
		// own sleep does not count, so silence while it ran means the
		// inviter is gone (DefaultTiming).
		limit := s.t.AwakeSilence
		if s.checkSeq != 0 && s.checkStrict && s.t.CheckSilence > 0 {
			limit = min(limit, s.t.CheckSilence)
		}
		if s.locked && limit > 0 && s.awakeSilence > limit {
			return ui.ConnectionLostAwake
		}
		return nil
	}
	if s.state == StateConnected && s.t.SilenceWarn > 0 && silence > s.t.SilenceWarn && !s.silent {
		s.silent = true
		s.out.Warn("Nothing heard from the other device for %s (a phone with its screen off sends nothing). The session stays up and continues when it is back; it ends if it stays silent for %s.",
			s.t.SilenceWarn.Round(time.Second), s.t.PeerSilence.Round(time.Second))
	}
	return nil
}

// heard records an authenticated packet from the peer.
func (s *Session) heard(now time.Time) {
	s.lastHeard, s.awakeSilence = now, 0
	if s.hidden && s.checkSeq == 0 && s.quiet() {
		s.nextPing = now.Add(s.t.IdlePing) // the peer is there: no need to ask
	}
	if s.silent {
		s.silent = false
		s.out.OK("The other device is back.")
		s.nextPing = now // back to the normal ping interval at once
	}
}

func (s *Session) armRetransmit(now time.Time) {
	s.retransWait = s.t.RetransmitMin
	s.retransAt = now.Add(s.retransWait)
}

func (s *Session) handle(pkt mux.Packet, now time.Time) error {
	if remember.IsMsg(pkt.Data) {
		return nil // a retransmitted RESUMED that arrived after the session started (PROTOCOL.md 8.7)
	}
	if relay.IsMsg(pkt.Data) { // the relay's own messages, never encrypted (PROTOCOL.md 8.6)
		if m, err := relay.Parse(pkt.Data); err == nil && m.Op == relay.OpBound && pkt.From == s.peer.Relay.Addr {
			s.relayBound = true
		}
		return nil
	}
	m, complete, err := s.ch.Open(pkt.Data, now)
	if err != nil {
		s.probes.Unreadable++
		return nil // unauthenticated or replayed: silently dropped
	}
	if t := pkt.Data[0]; t >= ctrl.TypePumpPK && t <= ctrl.TypePumpDone {
		s.pumpSeen = true // an authenticated pump packet or fragment arrived
	}
	if !complete {
		return nil // fragment of a message that is not complete yet
	}
	s.heard(now)
	if s.locked && m.Newest && pkt.From != s.remote && m.Type != ctrl.TypeProbe && m.Type != ctrl.TypeProbeReply {
		s.roam(pkt.From) // roaming (docs/PROTOCOL.md section 7.5)
	}
	s.apply(s.pump.Observe(m.Epoch), now)

	switch m.Type {
	case ctrl.TypeProbe:
		s.probes.In++
		if s.state == StateFindingPath {
			s.onProbeWhileHolding(now)           // probe order: the other side went first
			s.prober.AddTriggered(pkt.From, now) // probe back where the peer reached us from
		}
		s.prober.OnProbeReceived(now)
		s.sendTo(ctrl.TypeProbeReply, probeReply(m.Body[:8], pkt.From), pkt.From)
	case ctrl.TypeProbeReply:
		s.probes.Replies++
		if s.state == StateFindingPath {
			s.prober.OnReply([8]byte(m.Body[:8]), pkt.From, now)
		}
	case ctrl.TypePumpPK, ctrl.TypePumpCT, ctrl.TypePumpACK, ctrl.TypePumpDone:
		if !s.locked {
			s.lock(s.prober.PathFrom(pkt.From), now) // the peer locked first
		}
		st, err := s.pump.Handle(pqkex.Msg{Type: m.Type, Epoch: m.Epoch, Body: m.Body})
		if errors.Is(err, pqkex.ErrProtocol) {
			s.sendClose(2)
			return ui.PQVerifyFailed
		}
		s.apply(st, now)
		if st.NewKeys == nil && len(st.Send) == 0 {
			break
		}
		if s.pump.Role() == pqkex.Initiator && s.pump.Busy() {
			s.armRetransmit(now) // a new message (the ACK) is now outstanding
		}
	case ctrl.TypePing:
		if s.state == StateConnected {
			s.sendTo(ctrl.TypePong, m.Body, s.remote)
		}
	case ctrl.TypePong:
		s.onPong(m.Body, now)
	case ctrl.TypeOverlay:
		return s.onOverlay(m.Body, now)
	case ctrl.TypeClose:
		switch m.Body[0] {
		case 1:
			return ui.PeerClosedStale
		case 2:
			return ui.PeerClosedPQ
		case 4:
			return ui.PeerClosedTunnel
		}
		return ui.PeerClosed
	}
	return nil
}

// apply carries out a pump Step in the required order: NewKeys, Install, Send.
func (s *Session) apply(st pqkex.Step, now time.Time) {
	if st.NewKeys != nil {
		s.log("psk", st.NewKeys[:])
		k := pqkex.DeriveEpochKeys(st.NewKeys)
		s.ch.AddNext(&k.I2R, &k.R2I)
		s.pendingWG, s.havePendingWG = k.WGPSK, true
		k.Erase()
		clear(st.NewKeys[:])
	}
	if st.Install {
		s.ch.Install(now)
		s.epochStart = now
		s.warned = false
		// WireGuard gets the new PSK in the same step, before anything is
		// sent under the new epoch (docs/PROTOCOL.md section 9.7).
		if err := s.installWireGuard(); err != nil && s.fatal == nil {
			s.fatal = err
		}
		if s.pump.Epoch() == 1 {
			s.onFirstEpoch(now) // remembered devices (row P5)
		}
		if s.cfg.afterInstall != nil {
			s.cfg.afterInstall(s, s.pump.Epoch())
		}
	}
	for _, m := range st.Send {
		ds, err := s.ch.Seal(m.Epoch, m.Type, m.Body)
		if err != nil {
			continue
		}
		for _, d := range ds {
			s.write(d, s.remote)
		}
	}
	if st.HasSafety {
		s.sn = st.SafetyNumber.String()
	}
	if !st.Done {
		return
	}
	if s.state == StateWaitingPQ {
		s.setState(StateConnected)
		s.out.OK("Post-quantum key established (ML-KEM-768 + X25519).")
		s.out.OK("Safety number: %s. Compare it with your peer by phone: it must be the same on both screens.", s.sn)
		s.nextPing = now
		s.startOverlay(now)
		if s.cfg.Tunnel == nil {
			s.ready()
		}
	}
	if s.announceTunnel {
		s.announceTunnel = false
		s.out.OK("Tunnel up on %s: this device is %s, your peer is %s.", s.cfg.Tunnel.Name, s.ownIP, s.peerIP)
		s.ready()
	}
	if s.pump.Role() == pqkex.Initiator {
		jitter := time.Duration(0)
		if s.t.PumpJitter > 0 {
			jitter = time.Duration(rand.Int64N(int64(2*s.t.PumpJitter))) - s.t.PumpJitter
		}
		s.nextRound = now.Add(s.t.PumpInterval + jitter)
	}
}

// installWireGuard applies wgpsk of the newly installed epoch: it becomes the
// current WireGuard PSK; a running tunnel gets it at once, otherwise the
// tunnel starts with it once the overlay range is agreed (PROTOCOL.md 9.7,
// 9.8).
func (s *Session) installWireGuard() error {
	if !s.havePendingWG {
		return nil
	}
	clear(s.curWG[:])
	s.curWG, s.haveCurWG = s.pendingWG, true
	clear(s.pendingWG[:])
	s.havePendingWG = false
	if s.cfg.Tunnel == nil {
		return nil
	}
	if s.tun != nil {
		if err := s.tun.SetPSK(&s.curWG); err != nil {
			return ui.TunnelFailed
		}
		return nil
	}
	return s.tryStartTunnel()
}

// tryStartTunnel starts WireGuard at the later of "epoch 1 installed" and
// "overlay agreed".
func (s *Session) tryStartTunnel() error {
	if s.cfg.Tunnel == nil || s.tun != nil || !s.haveCurWG || s.ov.choice == nil {
		return nil
	}
	p := s.ov.choice.Prefix
	s.ownIP, s.peerIP = overlay.Host(p, 2), overlay.Host(p, 1)
	if s.peer.Inviter {
		s.ownIP, s.peerIP = overlay.Host(p, 1), overlay.Host(p, 2)
	}
	if s.cfg.Tunnel.Configure != nil {
		if err := s.cfg.Tunnel.Configure(p, s.ownIP, s.peerIP); err != nil {
			return ui.TunnelFailed
		}
	}
	t, err := tunnel.Start(s.cfg.Tunnel.Dev, s.cfg.Mux.Bind(), &tunnel.Config{
		PrivateKey: s.peer.OwnWGPriv,
		PeerPublic: s.peer.PeerWG,
		PSK:        s.curWG,
		Endpoint:   s.remote,
		PeerIPs:    s.peerIPs(), // all of IPv4 for an exit client (exit.go)
		Keepalive:  25,
		// Exactly one side starts the first WireGuard handshake: R. I's
		// socket holds R's initiation until I's tunnel is up
		// (docs/PROTOCOL.md section 9.7).
		Initiate: s.pump.Role() == pqkex.Responder,
	})
	clear(s.peer.OwnWGPriv[:])
	if err != nil {
		return ui.TunnelFailed
	}
	s.tun = t
	s.tunStart = time.Now()
	s.announceTunnel = true
	if err := s.startExit(p); err != nil {
		return ui.ExitFailed
	}
	if err := s.routeAll(); err != nil {
		if errors.Is(err, errUnannounced) {
			return ui.ExitUnannounced
		}
		return ui.ExitRoutesFailed
	}
	return nil
}

func (s *Session) sendTo(typ byte, body []byte, to netip.AddrPort) {
	ds, err := s.ch.SealCurrent(typ, body)
	if err != nil {
		return
	}
	for _, d := range ds {
		s.write(d, to)
	}
}

func (s *Session) write(d []byte, to netip.AddrPort) {
	if s.cfg.dropOut != nil && s.cfg.dropOut(d) {
		return
	}
	_ = s.cfg.Mux.WriteTo(d, to)
}

func (s *Session) sendProbe(p punch.Probe) {
	body := append(p.ID[:len(p.ID):len(p.ID)], byte(p.CandIdx))
	s.sendTo(ctrl.TypeProbe, body, p.Dst)
	s.probes.Sent++
	s.sentTo[p.Dst]++
}

// explainPath prints what the direct-path search did. The outputs of both
// devices together show which direction was blocked: a device that received
// nothing while the other one sent to the right address sits behind
// whatever dropped the packets.
func (s *Session) explainPath() {
	s.out.Info("What the search for a direct path did (compare with the other device's output):")
	s.out.Info("  Sent %d probes to the other device's addresses:", s.probes.Sent)
	for _, t := range s.prober.Targets() {
		s.out.Info("    %s (%s): %d", t.Addr, targetKind(t), s.sentTo[t.Addr])
	}
	s.out.Info("  Received from the other device: %d probes and %d replies; %d unreadable packets.",
		s.probes.In, s.probes.Replies, s.probes.Unreadable)
}

// noPath picks the exit-5 message. Two hard NATs need a relay. Otherwise,
// when nothing at all came back from the other device, the role order may
// be the cause (docs/TESTING.md section 5), so the message suggests
// swapping the roles.
func (s *Session) noPath() *ui.Problem {
	if s.peer.OwnNAT == bundle.NATHard && s.peer.PeerNAT == bundle.NATHard {
		return ui.NoPath(true)
	}
	if s.probes.In == 0 && s.probes.Replies == 0 && s.probes.Unreadable == 0 {
		return ui.NoPathSwapRoles(s.peer.Inviter) // mailbox mode too: its retry is parked (order.go)
	}
	return ui.NoPath(false)
}

// ready tells the daemon once that the session is up (OnReady).
func (s *Session) ready() {
	if s.readySent {
		return
	}
	s.readySent = true
	if s.cfg.OnReady != nil {
		s.cfg.OnReady()
	}
}

func targetKind(t punch.Target) string {
	switch {
	case t.Triggered:
		return "where its probes came from"
	case t.Kind == bundle.CandSrflx:
		return "its public address, as its STUN servers saw it"
	case t.Kind == bundle.CandPublic:
		return "its public address"
	case t.Kind == bundle.CandLAN:
		return "its local network address"
	case t.Kind == bundle.CandRelay:
		return "through your relay"
	case t.Kind == bundle.CandMapped:
		return "the port its router forwards"
	}
	return "another address"
}

// probeReply builds PROBE_REPLY: probe_id ‖ family ‖ port ‖ address (16 bytes).
func probeReply(id []byte, observed netip.AddrPort) []byte {
	b := make([]byte, ctrl.ProbeReplySize)
	copy(b, id)
	a := observed.Addr().Unmap()
	b[8] = 6
	if a.Is4() {
		b[8] = 4
		v := a.As4()
		copy(b[11:], v[:])
	} else {
		v := a.As16()
		copy(b[11:], v[:])
	}
	binary.LittleEndian.PutUint16(b[9:11], observed.Port())
	return b
}

func (s *Session) ping(now time.Time) {
	s.pingSeq++
	body := make([]byte, ctrl.PingMinSize+s.t.PingDataLength)
	binary.LittleEndian.PutUint64(body[0:8], s.pingSeq)
	binary.LittleEndian.PutUint64(body[8:16], uint64(now.Sub(s.start)))
	binary.LittleEndian.PutUint16(body[16:18], uint16(s.t.PingDataLength))
	copy(body[18:], "postqpn echo test data")
	s.sendTo(ctrl.TypePing, body, s.remote)
	s.lastPing, s.nextPing = now, now.Add(s.pingInterval())
}

// pingInterval is PingInterval at the start and during a check, IdlePing
// once the connection is proven, and SilentPing while the peer is silent: do
// not wake a sleeping phone's radio every second.
func (s *Session) pingInterval() time.Duration {
	switch {
	case s.silent && s.t.SilentPing > s.t.PingInterval:
		return s.t.SilentPing
	case s.checkSeq == 0 && s.quiet():
		return s.t.IdlePing
	}
	return s.t.PingInterval
}

func (s *Session) onPong(body []byte, now time.Time) {
	sent := time.Duration(binary.LittleEndian.Uint64(body[8:16]))
	rtt := now.Sub(s.start) - sent
	if rtt < 0 || rtt > time.Minute {
		return
	}
	s.rtt = rtt
	s.pongs++
	if s.checkSeq != 0 && binary.LittleEndian.Uint64(body[0:8]) >= s.checkSeq {
		s.checked()
	}
	if s.cfg.PrintPings {
		s.out.Info("Encrypted ping %d: %s round trip (post-quantum epoch %d)", binary.LittleEndian.Uint64(body[0:8]), rtt.Round(100*time.Microsecond), s.pump.Epoch())
	}
}

func (s *Session) sendClose(reason byte) {
	if !s.locked {
		return
	}
	for i := 0; i < s.t.CloseRepeat; i++ {
		if i > 0 {
			time.Sleep(s.t.CloseSpacing)
		}
		s.sendTo(ctrl.TypeClose, []byte{reason}, s.remote)
	}
}

// Indirections so tests can fake the route table and addresses.
var (
	localRoutesFunc = tunnel.LocalRoutes
	localAddrsFunc  = tunnel.LocalAddrs
)
