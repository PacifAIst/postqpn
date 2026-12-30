// SPDX-License-Identifier: MIT

package session

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/PacifAIst/postqpn/internal/bundle"
	"github.com/PacifAIst/postqpn/internal/mux"
	"github.com/PacifAIst/postqpn/internal/overlay"
	"github.com/PacifAIst/postqpn/internal/remember"
	"github.com/PacifAIst/postqpn/internal/tunnel"
	"github.com/PacifAIst/postqpn/internal/ui"
)

// Remembered devices (docs/PHASE4.md P5, PROTOCOL.md 8.7, row P5). Opt-in
// on both sides: with --remember on the inviter (the server) and on the
// joiner (the client), and only then, the pairing session stores a record
// on each side once its first post-quantum epoch is installed. The client
// later reconnects with `postqpn connect`; the server answers with
// `postqpn serve`. Without --remember nothing is stored, as before.

// ResumeState is a reconnected session's link to the record it came from:
// after its first epoch the stored key is replaced (remember.Next).
type ResumeState struct {
	Dir    string
	Key    remember.Key     // the device key this reconnect used
	Server *remember.Server // on the client
	Device *remember.Device // on the server
	mu     *sync.Mutex      // the server's lock on its device records
}

func (s *Session) rememberDir() string {
	if s.cfg.RememberDir != "" {
		return s.cfg.RememberDir
	}
	return remember.DefaultDir()
}

// onFirstEpoch runs once epoch 1 is installed (s.curWG is its WireGuard
// PSK): a pairing session keeps it for the records, a reconnected one
// replaces its stored key.
func (s *Session) onFirstEpoch(now time.Time) {
	switch {
	case s.cfg.Resume != nil:
		s.ratchetRemembered(now)
	case s.cfg.Remember:
		s.remWG1, s.haveRemWG1 = s.curWG, true
		s.maybeRemember(now)
	}
}

// maybeRemember stores the records once both the first epoch and the
// peer's OVERLAY (with its remember bit) are known.
func (s *Session) maybeRemember(now time.Time) {
	if !s.cfg.Remember || s.cfg.Resume != nil || s.remDone || !s.haveRemWG1 || s.ov.peer == nil {
		return
	}
	s.remDone = true
	defer clear(s.remWG1[:])
	if !s.ov.peer.Remember {
		s.out.Info("  The other device was not started with --remember, so nothing is stored: next time needs a new invite.")
		return
	}
	if s.viaRelay() {
		s.out.Warn("Not remembered: the connection goes through your relay, so the other device cannot be reached directly for a reconnect.")
		return
	}
	id, k := remember.Initial(&s.remWG1, &s.peer.TH0)
	defer clear(k[:])
	dir := s.rememberDir()
	if s.peer.Inviter {
		d := &remember.Device{ID: id, Cur: k, Created: now, LastSeen: now}
		if err := remember.SaveDevice(dir, d); err != nil {
			s.out.Warn("Could not store the other device's record in %s: %v", dir, err)
			return
		}
		s.out.OK("The other device is remembered (device %s). It reconnects without codes while `postqpn serve` runs here (UDP port %d). To remove it: postqpn forget %s", d.Short(), remember.DefaultPort, d.Short())
		return
	}
	srv := &remember.Server{ID: id, Key: k, Addr: netip.AddrPortFrom(s.remote.Addr().Unmap(), remember.DefaultPort), Exit: s.cfg.WantExit, Created: now}
	if err := remember.SaveServer(dir, srv); err != nil {
		s.out.Warn("Could not store this server's record in %s: %v", dir, err)
		return
	}
	s.out.OK("This server is remembered (%s). Next time, connect without codes: postqpn connect. To remove it: postqpn forget %s", srv.Name(), srv.Name())
}

// ratchetRemembered derives the next key after a reconnect's first epoch,
// on both sides, so a copy of the old record stops working once this
// device reconnects again. Neither side drops a key the other may still use
// (remember/store.go): the client keeps its confirmed key beside the new
// one, and the server adds the new one to the successors it accepts. So a
// session that ends half a round trip after one side installed epoch 1 can
// no longer lock the device out.
func (s *Session) ratchetRemembered(now time.Time) {
	r := s.cfg.Resume
	next := remember.Next(&r.Key, &s.curWG)
	defer clear(next[:])
	var err error
	switch {
	case r.Server != nil:
		r.Server.Advance(next)
		err = remember.SaveServer(r.Dir, r.Server)
	case r.Device != nil:
		r.mu.Lock()
		if d, lerr := remember.LoadDevice(r.Dir, r.Device.ID); lerr == nil && d != nil {
			r.Device = d // the newest copy (another reconnect may have changed it)
		}
		r.Device.Ratchet(next)
		r.Device.LastSeen = now
		err = remember.SaveDevice(r.Dir, r.Device)
		r.mu.Unlock()
	}
	clear(r.Key[:])
	if err != nil {
		s.out.Warn("Could not update the remembered record (%v); the next reconnect still works with the old key.", err)
	}
}

// RunConnect reconnects to a remembered server (postqpn connect [NAME]).
func RunConnect(ctx context.Context, o FlowOptions, name string) error {
	dir := o.RememberDir
	if dir == "" {
		dir = remember.DefaultDir()
	}
	srv, all, err := remember.FindServer(dir, name)
	if err != nil {
		return ui.Internal("reading the remembered servers")
	}
	if srv == nil {
		return noRememberedServer(all, name)
	}
	st, stop := startStatus(o)
	defer stop()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	st.setCancel(cancel)
	st.pre.Store("State:          reconnecting\n")

	tunOpts, err := openTunnel(o)
	if err != nil {
		return err
	}
	defer closeUnused(&tunOpts)
	// Only the socket: no STUN discovery and no port mapping. The server
	// answers the address this socket's RESUME arrives from and this side
	// offers no candidates, so discovery only delayed every reconnect (up to
	// 7.5 s per address family when a STUN server does not answer).
	m, _, err := OpenMux(o.Port, o.Loopback)
	if err != nil {
		return ui.Usage("Could not open the UDP port (is it already in use?).")
	}
	defer m.Close()
	priv, pub, err := newWGKey()
	if err != nil {
		return ui.Internal("creating a WireGuard key")
	}
	var atts []resumeAttempt
	for _, k := range srv.Keys() {
		req, err := remember.SealResume(&k, time.Now(), pub)
		if err != nil {
			return ui.Internal("building the reconnect request")
		}
		atts = append(atts, resumeAttempt{key: k, req: req})
	}
	o.Out.Wait("Reconnecting to %s…", srv.Name())
	used, resp, err := awaitResumed(ctx, o, m.WriteTo, m.Control(), atts, srv.Addr)
	if err != nil {
		return err
	}
	key, req := atts[used].key, atts[used].req
	srv.Confirm(key)
	if err := remember.SaveServer(dir, srv); err != nil {
		o.Out.Warn("Could not update the remembered record (%v).", err)
	}
	o.Out.OK("The server knows this device: starting a new session (no codes needed).")
	psk0, th0 := remember.SessionKeys(&key, req, resp)
	peer := Peer{
		PSK0: psk0, TH0: th0, OwnWG: pub, PeerWG: resp.WG, OwnWGPriv: [32]byte(priv.Bytes()),
		PeerCandidates: []bundle.Candidate{{Kind: bundle.CandPublic, Addr: netip.AddrPortFrom(srv.Addr.Addr(), resp.Port)}},
		ProbeDeadline:  time.Now().Add(InviterProbeDeadline),
	}
	clear(psk0[:])
	cfg := o.sessionConfig(m, tunOpts)
	cfg.WantExit = cfg.WantExit || srv.Exit
	cfg.Remember = false
	cfg.Resume = &ResumeState{Dir: dir, Key: key, Server: srv}
	if testConnectConfig != nil {
		testConnectConfig(&cfg)
	}
	s, err := New(cfg, peer)
	if err != nil {
		var p *ui.Problem
		if errors.As(err, &p) {
			return p
		}
		return ui.Internal("starting the session")
	}
	tunOpts = nil
	st.sess.Store(s)
	return s.Run(ctx)
}

func noRememberedServer(all []*remember.Server, name string) *ui.Problem {
	if len(all) == 0 {
		return &ui.Problem{
			What: "No server is remembered on this device yet.",
			Do:   "Pair once with an invite, with --remember on both devices (docs/guides/vpn.md). After that, postqpn connect needs no codes.",
			Code: ui.CodeUsage,
		}
	}
	names := make([]string, len(all))
	for i, s := range all {
		names[i] = s.Name()
	}
	what := fmt.Sprintf("Several servers are remembered: %s.", strings.Join(names, ", "))
	if name != "" {
		what = fmt.Sprintf("No remembered server is called %s (remembered: %s).", name, strings.Join(names, ", "))
	}
	return &ui.Problem{What: what, Do: "Name one: postqpn connect " + names[0], Code: ui.CodeUsage}
}

// resumeTimeout is how long connect waits for the server's answer, and
// resumeFallback how long it tries only the unconfirmed next key before it
// also tries the confirmed one.
var (
	resumeTimeout  = 10 * time.Second
	resumeFallback = 3 * time.Second
)

// testConnectConfig lets tests add hooks (dropOut, afterInstall) to a
// reconnected client's session. Nil in the product.
var testConnectConfig func(*Config)

// resumeAttempt is one RESUME, made with one of the client's keys.
type resumeAttempt struct {
	key remember.Key
	req *remember.Resume
}

// awaitResumed sends a RESUME every second and waits up to resumeTimeout
// for the server's answer to any of them. With two keys (the unconfirmed
// next key first), it sends only the first for resumeFallback, which is
// enough when the server knows it, and then alternates, so a server that
// never derived the next key still answers under the confirmed one. It
// returns which attempt was answered.
func awaitResumed(ctx context.Context, o FlowOptions, write func([]byte, netip.AddrPort) error, in <-chan mux.Packet, atts []resumeAttempt, to netip.AddrPort) (int, *remember.Resumed, error) {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	deadline := time.After(resumeTimeout)
	start := time.Now()
	alt := 0
	send := func() {
		i := 0
		if len(atts) > 1 && time.Since(start) >= resumeFallback {
			i = 1 - alt%2 // the confirmed key first, then alternate
			alt++
		}
		_ = write(atts[i].req.Frame(), to)
	}
	send()
	for {
		select {
		case <-ctx.Done():
			return 0, nil, ui.Interrupted
		case <-deadline:
			return 0, nil, &ui.Problem{
				What: fmt.Sprintf("The remembered server (%s) did not answer.", to),
				Do:   fmt.Sprintf("Check that `postqpn serve` runs there and that UDP port %d is open in its firewall. If the server forgot this device, pair again with an invite.", to.Port()),
				Code: ui.CodeNoPath,
			}
		case <-tick.C:
			send()
		case <-o.Link.woken(): // the network came back or changed: do not wait for the next tick
			send()
		case p := <-in:
			if !remember.IsResumed(p.Data) {
				continue
			}
			for i := range atts {
				if resp, err := remember.OpenResumed(&atts[i].key, atts[i].req, p.Data); err == nil {
					return i, resp, nil
				}
			}
		}
	}
}

// ServeOptions configure postqpn serve.
type ServeOptions struct {
	Flow FlowOptions // network, tunnel and exit options for each session
	Port uint16      // the reconnect port (remember.DefaultPort)
	Dir  string      // the records (remember.DefaultDir)
}

// RunServe answers remembered devices until ctx ends: each valid RESUME
// gets its own session (its own socket and tunnel) on this server.
func RunServe(ctx context.Context, so ServeOptions) error {
	o := so.Flow
	if so.Dir == "" {
		so.Dir = remember.DefaultDir()
	}
	if so.Port == 0 {
		so.Port = remember.DefaultPort
	}
	ip := net.IPv6unspecified
	if o.Loopback {
		ip = net.IPv4(127, 0, 0, 1)
	}
	conn, err := net.ListenUDP("udp", &net.UDPAddr{IP: ip, Port: int(so.Port)})
	if err != nil {
		return ui.Usage(fmt.Sprintf("Could not open UDP port %d (is postqpn serve already running?).", so.Port))
	}
	defer conn.Close()
	go func() { <-ctx.Done(); conn.Close() }()
	ds, _ := remember.Devices(so.Dir)
	o.Out.OK("Waiting for remembered devices on UDP port %d (%d remembered). Stop with Ctrl+C.", so.Port, len(ds))
	srv := &server{o: so, conn: conn, cache: map[[remember.NonceSize]byte]cached{}, claimed: map[netip.Prefix]bool{}}
	var wg sync.WaitGroup
	defer wg.Wait()
	buf := make([]byte, 2048)
	for {
		n, from, err := conn.ReadFromUDPAddrPort(buf)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return ui.Internal("reading the reconnect port")
		}
		srv.handle(ctx, &wg, bytes.Clone(buf[:n]), netip.AddrPortFrom(from.Addr().Unmap(), from.Port()))
	}
}

type cached struct {
	frame []byte
	until time.Time
}

type server struct {
	o       ServeOptions
	conn    *net.UDPConn
	mu      sync.Mutex // the device records and the claimed ranges
	cache   map[[remember.NonceSize]byte]cached
	claimed map[netip.Prefix]bool
	idx     []*remember.Device // the device records, as of idxMod
	idxMod  time.Time
}

// devices returns the device records, read again only when their folder
// changed (a session saved a key, postqpn forget removed a record), so a
// datagram with an unknown tag costs no disk reads. Call with sv.mu held.
func (sv *server) devices() []*remember.Device {
	fi, err := os.Stat(filepath.Join(sv.o.Dir, "devices"))
	if err != nil {
		return nil
	}
	if sv.idx == nil || !fi.ModTime().Equal(sv.idxMod) {
		if ds, err := remember.Devices(sv.o.Dir); err == nil {
			sv.idx, sv.idxMod = ds, fi.ModTime()
		}
	}
	return sv.idx
}

// claim picks a tunnel range for a new session that no running session and
// no route of this server uses: 10.77.N.0/24. Sessions that start at the
// same moment would otherwise all choose 10.77.0.0/24, because each checks
// the routes before the others have configured their interfaces.
func (sv *server) claim() netip.Prefix {
	sv.mu.Lock()
	defer sv.mu.Unlock()
	routes, _ := tunnel.LocalRoutes()
	addrs := tunnel.LocalAddrs()
	for n := 0; n < 250; n++ {
		p := netip.PrefixFrom(netip.AddrFrom4([4]byte{10, 77, byte(n), 0}), 24)
		if !sv.claimed[p] && !overlay.Collides(p, addrs, routes) {
			sv.claimed[p] = true
			return p
		}
	}
	return netip.Prefix{} // none free: the session chooses as usual
}

func (sv *server) release(p netip.Prefix) {
	sv.mu.Lock()
	delete(sv.claimed, p)
	sv.mu.Unlock()
}

// handle answers one datagram on the reconnect port. Anything that is not
// a valid RESUME from a remembered device gets no answer.
//
// The RESUME carries a tag derived from the key it was made with, not the
// device's ID (PROTOCOL.md 8.7), so the server finds the device and the key
// by the tag. Only an authentic, fresh RESUME made with a key that has
// already been replaced is reported: that needs a copy of an old record.
// Garbage, a copied tag with a forged body, or the replay of an old message
// gets no answer and no report.
func (sv *server) handle(ctx context.Context, wg *sync.WaitGroup, d []byte, from netip.AddrPort) {
	tag, ok := remember.ResumeTag(d)
	if !ok {
		return
	}
	now := time.Now()
	for n, c := range sv.cache {
		if now.After(c.until) {
			delete(sv.cache, n)
		}
	}
	var nonce [remember.NonceSize]byte
	copy(nonce[:], d[2+remember.TagSize:])
	if c, ok := sv.cache[nonce]; ok {
		_, _ = sv.conn.WriteToUDPAddrPort(c.frame, from) // a retransmitted RESUME: the same answer
		return
	}
	sv.mu.Lock()
	found, k, state := remember.FindByTag(sv.devices(), tag)
	var key remember.Key
	if k != nil {
		key = *k
	}
	sv.mu.Unlock()
	if found == nil {
		return // no device has a key with this tag: silence
	}
	req, err := remember.OpenResume(&key, d, now)
	out := sv.o.Flow.Out
	switch {
	case err == nil && state == remember.KeyRetired:
		out.Warn("Device %s reconnected with a key it had already replaced, which its current keys do not open: an old copy of its record is in use (or two devices share one record). If you did not expect it: postqpn forget %s", found.Short(), found.Short())
		return
	case errors.Is(err, remember.ErrSkew) && state == remember.KeyCurrent:
		out.Warn("Device %s: its clock is more than 2 minutes off, so its reconnect was refused. Fix the clock on that device.", found.Short())
		return
	case err != nil:
		return // damaged, forged under a copied tag, or an old message replayed: silence
	}
	sv.mu.Lock()
	dev, lerr := remember.LoadDevice(sv.o.Dir, found.ID) // the newest copy of the record
	if lerr != nil || dev == nil {
		dev = found
	}
	dev.Promote(&key)
	dev.LastSeen = now
	err = remember.SaveDevice(sv.o.Dir, dev)
	sv.mu.Unlock()
	if err != nil {
		out.Warn("Device %s: could not update its record: %v", dev.Short(), err)
	}
	if err := sv.start(ctx, wg, dev, key, req, from, nonce); err != nil {
		out.Warn("Device %s: could not start its session: %v", dev.Short(), err)
	}
}

// start opens the session's socket and tunnel, answers RESUMED with the
// socket's port, and runs the session in the background.
func (sv *server) start(ctx context.Context, wg *sync.WaitGroup, dev *remember.Device, key remember.Key, req *remember.Resume, from netip.AddrPort, nonce [remember.NonceSize]byte) error {
	o := sv.o.Flow
	o.Out = o.Out.WithPrefix("[" + dev.Short() + "] ")
	tunOpts, err := openTunnel(o)
	if err != nil {
		return err
	}
	m, _, err := OpenMux(0, o.Loopback)
	if err != nil {
		closeUnused(&tunOpts)
		return err
	}
	priv, pub, err := newWGKey()
	if err != nil {
		m.Close()
		closeUnused(&tunOpts)
		return err
	}
	resp, err := remember.SealResumed(&key, req, pub, m.Port())
	if err != nil {
		m.Close()
		closeUnused(&tunOpts)
		return err
	}
	sv.cache[nonce] = cached{frame: resp.Frame(), until: time.Now().Add(5 * time.Minute)}
	_, _ = sv.conn.WriteToUDPAddrPort(resp.Frame(), from)
	psk0, th0 := remember.SessionKeys(&key, req, resp)
	peer := Peer{
		Inviter: true, PSK0: psk0, TH0: th0, OwnWG: pub, PeerWG: req.WG, OwnWGPriv: [32]byte(priv.Bytes()),
		PeerCandidates: []bundle.Candidate{{Kind: bundle.CandPublic, Addr: from}},
		ProbeDeadline:  time.Now().Add(InviterProbeDeadline),
	}
	clear(psk0[:])
	cfg := o.sessionConfig(m, tunOpts)
	cfg.Remember = false
	cfg.Resume = &ResumeState{Dir: sv.o.Dir, Key: key, Device: dev, mu: &sv.mu}
	var claimed netip.Prefix
	if tunOpts != nil {
		claimed = sv.claim()
		cfg.Overlay = claimed // the device uses this range (PROTOCOL.md 9.8, forced by one side)
	}
	s, err := New(cfg, peer)
	if err != nil {
		m.Close()
		closeUnused(&tunOpts)
		return err
	}
	o.Out.OK("Device %s reconnected from %s.", dev.Short(), from)
	wg.Add(1)
	go func() {
		defer wg.Done()
		defer m.Close()
		defer sv.release(claimed)
		if err := s.Run(ctx); err != nil {
			var p *ui.Problem
			if errors.As(err, &p) {
				o.Out.Info("Session ended: %s", p.What)
				return
			}
		}
		o.Out.Info("Session ended.")
	}()
	return nil
}
