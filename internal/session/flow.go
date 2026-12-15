// SPDX-License-Identifier: MIT

package session

import (
	"bufio"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/PacifAIst/postqpn/internal/bundle"
	"github.com/PacifAIst/postqpn/internal/localstatus"
	"github.com/PacifAIst/postqpn/internal/mux"
	"github.com/PacifAIst/postqpn/internal/portmap"
	"github.com/PacifAIst/postqpn/internal/punch"
	"github.com/PacifAIst/postqpn/internal/rendezvous"
	"github.com/PacifAIst/postqpn/internal/stun"
	"github.com/PacifAIst/postqpn/internal/tunnel"
	"github.com/PacifAIst/postqpn/internal/ui"
)

// MappingRefresh is how often the inviter re-asks STUN while waiting for the
// reply, to keep its NAT mapping alive (docs/PROTOCOL.md section 5.4).
const MappingRefresh = 20 * time.Second

// FlowOptions configure `postqpn invite` and `postqpn join`.
type FlowOptions struct {
	Out         *ui.Printer
	In          io.Reader // where the inviter reads the pasted reply code
	STUN        []string  // empty: --no-stun
	NoLAN       bool
	Port        uint16
	Loopback    bool // test only: loopback sockets and candidates
	TTL         time.Duration
	Folder      string // --url: the web folder the invite file will be uploaded to
	Text        bool   // --text: print a PQN1 code instead of writing a file
	QR          bool   // invite: also draw the code or complete link as a QR code, for the app's scanner (CLI default; --no-qr)
	Dir         string // where the invite file is written
	Timing      Timing
	UserAgent   string
	NoStatus    bool
	ExitAfter   uint64 // test only: end successfully after this many answered pings
	PrintPings  bool
	NoTunnel    bool         // --no-tunnel: Phase 2 behaviour, no interface, no admin rights
	Overlay     netip.Prefix // --overlay: force the tunnel's address range
	NoPortMap   bool         // --no-port-mapping: do not ask the router to forward the port
	Order       OrderSignal  // who probes first (order.go); nil: static-file and text pairing
	Relay       *RelayConfig // invite --relay: offer this relay in the invite (relaypath.go); the joiner learns it from the invite
	OfferExit   bool         // --offer-exit: offer to be the other device's exit node (exit.go, Linux)
	WantExit    bool         // send all traffic through the other device if it offers (--exit-via-peer, the Android app)
	Remember    bool         // --remember: store the pairing if the other device does too (remember.go, row P5)
	RememberDir string       // the records' folder (remember.DefaultDir if empty; the Android app's own folder)

	// Set by the daemon (docs/PHASE4.md item B); nil in the foreground.
	Status        *Status                                         // status and down for this flow; no local status socket then
	DeliverInvite func(name string, frame []byte) (string, error) // the CLI writes the invite file; returns its path
	Preloaded     *Preloaded                                      // join: the invite the CLI already read or downloaded
	OnReady       func()                                          // the session is up: the client may detach
	NewTunnel     func() (*TunnelOptions, error)                  // tests only: instead of a real interface (MemTunnel)
}

// Preloaded is an invite the CLI has already loaded (the daemon never
// downloads or reads files).
type Preloaded struct {
	Frame  []byte
	Secret [32]byte
}

func (o FlowOptions) bundleOpts() bundle.Options { return bundle.Options{AllowLoopback: o.Loopback} }

// Status serves `postqpn status` and `postqpn down` for one flow, whatever
// phase it is in. The daemon keeps one per flow; a foreground flow serves
// its own through the local status socket.
type Status struct {
	mu     sync.Mutex
	cancel context.CancelFunc // ends the flow before a session exists
	pre    atomic.Value       // string shown before the session exists
	sess   atomic.Pointer[Session]
}

func (s *Status) setCancel(c context.CancelFunc) {
	s.mu.Lock()
	s.cancel = c
	s.mu.Unlock()
}

// Text is the flow's `postqpn status` text.
func (s *Status) Text() string {
	if sess := s.sess.Load(); sess != nil {
		return sess.Snapshot().Format()
	}
	if v, ok := s.pre.Load().(string); ok {
		return v
	}
	return "State:          starting\n"
}

// Snapshot is the running session's status, if a session exists yet (the
// Android app's speed, usage and details).
func (s *Status) Snapshot() (Snapshot, bool) {
	if sess := s.sess.Load(); sess != nil {
		return sess.Snapshot(), true
	}
	return Snapshot{}, false
}

// Down is `postqpn down`: stop the session (keys erased, tunnel closed), or
// end the flow if it is still pairing.
func (s *Status) Down() {
	if sess := s.sess.Load(); sess != nil {
		sess.Stop()
		return
	}
	s.mu.Lock()
	c := s.cancel
	s.mu.Unlock()
	if c != nil {
		c()
	}
}

// startStatus returns st (or a new Status) and, in the foreground, serves
// it on the local status socket until the returned stop is called.
func startStatus(o FlowOptions) (*Status, func()) {
	if o.Status != nil {
		return o.Status, func() {}
	}
	st := &Status{}
	if o.NoStatus {
		return st, func() {}
	}
	srv, err := localstatus.Serve(st.Text, st.Down)
	if err != nil {
		o.Out.Warn("`postqpn status` will not work for this session (could not open its local status socket).")
		return st, func() {}
	}
	return st, srv.Close
}

// prepare opens the socket, asks STUN, asks the router for a port mapping
// (in parallel), and gathers candidates. The caller closes the mapping
// (n.PortMap) when the session ends.
func prepare(ctx context.Context, o FlowOptions) (*mux.Mux, *stun.Client, NetInfo, []bundle.Candidate, error) {
	m, client, err := OpenMux(o.Port, o.Loopback)
	if err != nil {
		return nil, nil, NetInfo{}, nil, ui.Usage("Could not open the UDP port (is it already in use?).")
	}
	pmDone := make(chan *portmap.Mapping, 1)
	if o.NoPortMap || o.Loopback || !m.HasIPv4() {
		pmDone <- nil
	} else {
		go func() {
			pm, _ := portmap.Map(ctx, portmap.Options{Port: m.Port()})
			pmDone <- pm
		}()
	}
	var n NetInfo
	if len(o.STUN) > 0 && !o.Loopback {
		o.Out.Wait("Checking your network…")
		n = Discover(ctx, m, client, o.STUN)
		if ctx.Err() != nil {
			go func() { // a mapping may still arrive: remove it from the router
				if pm := <-pmDone; pm != nil {
					pm.Close()
				}
			}()
			m.Close()
			return nil, nil, n, nil, ui.Interrupted
		}
		if n.NAT == stun.NATNoUDP {
			o.Out.Warn("No STUN server answered: only your local and IPv6 addresses can be offered.")
		} else {
			o.Out.OK("%s", n.NAT.Describe())
		}
		for _, a := range n.Srflx {
			o.Out.Info("Public address seen by the STUN servers: %s", a)
		}
	}
	var mapped netip.AddrPort
	if pm := <-pmDone; pm != nil {
		if pm.Public() {
			n.PortMap, mapped = pm, pm.External
			o.Out.OK("Your router forwards a port to this device (%s): %s", pm.Method, pm.External)
		} else {
			pm.Close()
			o.Out.Info("Your router opened a port (%s), but your provider puts it behind a second NAT (%s), so it is not reachable from the Internet.", pm.Method, pm.External.Addr())
		}
	}
	cands := punch.Gather(punch.GatherOptions{
		Port: m.Port(), HasIPv4: m.HasIPv4(), HasIPv6: m.HasIPv6(),
		NoLAN: o.NoLAN, Loopback: o.Loopback, Srflx: n.Srflx, Mapped: mapped,
	})
	if len(cands) == 0 {
		n.closePortMap()
		m.Close()
		return nil, nil, n, nil, &ui.Problem{
			What: "This device has no network address the other side could reach.",
			Do:   "Check that you are connected to a network. If you used --no-lan and --no-stun together, drop one of them.",
			Code: ui.CodeNoPath,
		}
	}
	return m, client, n, cands, nil
}

func flags(o FlowOptions) uint8 {
	if o.NoLAN {
		return bundle.FlagNoLAN
	}
	return 0
}

// openTunnel creates the interface before anything else, so that missing
// administrator rights are reported at once and not after the invite
// exchange. It returns nil options for --no-tunnel (and for loopback tests).
func openTunnel(o FlowOptions) (*TunnelOptions, error) {
	if o.NewTunnel != nil && !o.NoTunnel {
		return o.NewTunnel() // tests: an in-memory interface (MemTunnel)
	}
	if o.NoTunnel || o.Loopback {
		return nil, nil
	}
	iface, err := tunnel.CreateInterface()
	switch {
	case err == nil:
		o.Out.OK("Tunnel interface %s created (it gets its address once the post-quantum key exists).", iface.Name)
		return &TunnelOptions{Dev: iface.Dev, Name: iface.Name, Configure: iface.Configure, StartExit: tunnel.StartExit, RouteAll: routeAll}, nil
	case errors.Is(err, tunnel.ErrPrivileges):
		return nil, ui.NeedAdmin
	case errors.Is(err, tunnel.ErrDriver):
		return nil, ui.TunnelDriverMissing
	case errors.Is(err, tunnel.ErrUnsupported):
		return nil, ui.TunnelUnsupported
	}
	return nil, ui.TunnelFailed
}

// routeAll is tunnel.RouteAll as a Router (an exit client on a desktop).
func routeAll(iface string, peer netip.Addr) (Router, error) {
	r, err := tunnel.RouteAll(iface, peer)
	if err != nil {
		return nil, err
	}
	return r, nil
}

// closeUnused closes an interface that never reached a session.
func closeUnused(t **TunnelOptions) {
	if *t != nil {
		(*t).Dev.Close()
	}
}

func (o FlowOptions) sessionConfig(m *mux.Mux, t *TunnelOptions) Config {
	c := Config{Mux: m, Out: o.Out, Timing: o.Timing, PrintPings: o.PrintPings, Tunnel: t, Overlay: o.Overlay, OnReady: o.OnReady, Order: o.Order,
		OfferExit: o.OfferExit, WantExit: o.WantExit, Remember: o.Remember, RememberDir: o.RememberDir}
	if o.ExitAfter > 0 {
		n := o.ExitAfter
		c.Until = func(s Snapshot) bool { return s.State == StateConnected && s.Pongs >= n }
	}
	return c
}

// RunInvite is `postqpn invite`.
func RunInvite(ctx context.Context, o FlowOptions) error {
	st, stop := startStatus(o)
	defer stop()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	st.setCancel(cancel)
	st.pre.Store("State:          " + StatePairing.Describe() + " (" + StatePairing.String() + ")\n")

	tunOpts, err := openTunnel(o)
	if err != nil {
		return err
	}
	defer closeUnused(&tunOpts)
	m, client, n, cands, err := prepare(ctx, o)
	if err != nil {
		return err
	}
	defer m.Close()
	defer n.closePortMap()
	inv, err := NewInviter(time.Now(), o.TTL, cands, n.Hint(), flags(o), o.bundleOpts(), o.Relay)
	if err != nil {
		return ui.Internal("creating the invite")
	}
	defer inv.Erase()
	if o.Relay != nil {
		o.Out.OK("The invite offers your relay %s, used only if no direct path works.", o.Relay.Addr)
		o.Out.Info("  A relay sees both devices' addresses and how much they send, never what: everything stays end-to-end encrypted.")
	}
	lifetime := fmt.Sprintf("%d minutes", int(o.TTL.Round(time.Minute)/time.Minute))
	if o.TTL.Round(time.Minute) == time.Minute {
		lifetime = "1 minute"
	}

	if o.Text {
		o.Out.OK("Invite created. Send this whole text to your friend through an end-to-end encrypted messenger (Signal, WhatsApp):")
		o.Out.Info("")
		o.Out.Info("%s", bundle.InviteText(inv.Frame, inv.Secret()))
		o.Out.Info("")
		printQR(o, bundle.InviteText(inv.Frame, inv.Secret()))
		o.Out.Info("It works once and expires in %s. Anyone who sees it can use it, so do not post it publicly.", lifetime)
	} else {
		name, err := bundle.NewFileName(rand.Reader)
		if err != nil {
			return ui.Internal("naming the invite file")
		}
		var path string
		if o.DeliverInvite != nil {
			path, err = o.DeliverInvite(name, inv.Frame) // the CLI writes it; the daemon never touches files
		} else {
			path, err = rendezvous.WriteInvite(o.Dir, name, inv.Frame)
		}
		if err != nil {
			where := o.Dir
			if o.DeliverInvite != nil {
				where = "your folder" // the CLI wrote (or failed to write) it; the daemon has no path
			}
			return &ui.Problem{What: "Could not write the invite file in " + where + ".", Do: "Run postqpn from a folder you can write to, or use --dir.", Code: ui.CodeUsage}
		}
		o.Out.OK("Invite file written: %s (%d bytes, encrypted; safe to upload).", path, len(inv.Frame))
		secret := bundle.EncodeSecret(inv.Secret())
		if o.Folder != "" {
			link, err := bundle.Link(o.Folder, name, inv.Secret())
			if err != nil {
				return ui.Usage("--url must be the http(s) address of the web folder, for example https://example.com/pq/")
			}
			o.Out.Info("1. Upload %s to your web folder %s", name, o.Folder)
			o.Out.Info("2. Send this link to your friend through an end-to-end encrypted messenger:")
			o.Out.Info("")
			o.Out.Info("   %s", link)
			o.Out.Info("")
			printQR(o, link)
		} else {
			o.Out.Info("1. Upload %s to a folder on your web space.", name)
			o.Out.Info("2. Send your friend the address of that file followed by this part (through an end-to-end encrypted messenger):")
			o.Out.Info("")
			o.Out.Info("   #k=%s", secret)
			o.Out.Info("")
			o.Out.Info("   Example: https://YOURDOMAIN/pq/%s#k=%s", name, secret)
			o.Out.Info("   Tip: use --url https://YOURDOMAIN/pq/ and PostQPN prints the complete link.")
		}
		o.Out.Info("It works once and expires in %s. Delete the file from your web space afterwards.", lifetime)
	}
	o.Out.Wait("%s Paste it here and press Enter:", StatePairing.Describe())

	peer, err := waitForReply(ctx, o, inv, client, n)
	if err != nil {
		return err
	}
	o.Out.OK("Reply code accepted. The invite can no longer be used.")
	s, err := New(o.sessionConfig(m, tunOpts), peer)
	if err != nil {
		return ui.Internal("starting the session")
	}
	tunOpts = nil // the session owns the interface now
	st.sess.Store(s)
	err = s.Run(ctx)
	recheckAfterNoPath(ctx, o, client, n, err)
	return err
}

// recheckAfterNoPath asks a STUN server again after a failed search for a
// direct path. A public address (port) that changed while the other device
// was probing it explains the failure; an unchanged one rules that out.
func recheckAfterNoPath(ctx context.Context, o FlowOptions, client *stun.Client, n NetInfo, err error) {
	var p *ui.Problem
	if client == nil || !errors.As(err, &p) || p.Code != ui.CodeNoPath || ctx.Err() != nil {
		return
	}
	for _, ob := range append(append([]stun.Observation{}, n.V4...), n.V6...) {
		if !ob.Mapped.IsValid() {
			continue
		}
		qctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		now, qerr := client.Query(qctx, ob.Server)
		cancel()
		switch {
		case qerr != nil:
			o.Out.Info("  Your public address could not be checked again (no STUN answer).")
		case now == ob.Mapped:
			o.Out.Info("  Your public address did not change during the attempt: %s", now)
		default:
			o.Out.Warn("Your public address changed during the attempt, from %s to %s: your network reassigned it, so the other device was probing an old address.", ob.Mapped, now)
		}
		return
	}
}

// waitForReply reads pasted lines until they add up to a valid reply code,
// keeping the NAT mapping alive with STUN and watching the invite's expiry.
func waitForReply(ctx context.Context, o FlowOptions, inv *Inviter, client *stun.Client, n NetInfo) (Peer, error) {
	lines := make(chan string)
	readErr := make(chan error, 1)
	go func() {
		sc := bufio.NewScanner(o.In)
		sc.Buffer(make([]byte, 4096), 64<<10)
		for sc.Scan() {
			select {
			case lines <- sc.Text():
			case <-ctx.Done():
				return
			}
		}
		readErr <- io.EOF
	}()

	var stunServer, firstMapped netip.AddrPort
	for _, ob := range n.V4 {
		if ob.Mapped.IsValid() {
			stunServer, firstMapped = ob.Server, ob.Mapped
			break
		}
	}
	refresh := time.NewTicker(MappingRefresh)
	defer refresh.Stop()
	expiry := time.NewTimer(time.Until(inv.Invite.Expires.Add(bundle.Skew)))
	defer expiry.Stop()

	var buf strings.Builder
	for {
		select {
		case <-ctx.Done():
			return Peer{}, ui.Interrupted
		case <-expiry.C:
			return Peer{}, ui.InviteExpired
		case <-readErr:
			return Peer{}, &ui.Problem{
				What: "The input closed before a reply code was pasted.",
				Do:   "Run `postqpn invite` in an interactive terminal, and paste the PQR1-… code when it arrives.",
				Code: ui.CodeUsage,
			}
		case <-refresh.C:
			if !stunServer.IsValid() {
				continue
			}
			qctx, cancel := context.WithTimeout(ctx, 8*time.Second)
			now, err := client.Query(qctx, stunServer)
			cancel()
			if err == nil && now != firstMapped {
				return Peer{}, ui.MappingChanged
			}
		case line := <-lines:
			line = strings.TrimSpace(line)
			if i := strings.Index(line, bundle.ReplyTextPrefix); i >= 0 {
				buf.Reset()
				line = bundle.FindCode(line[i:]) // drops ``` and quotes a messenger adds
			} else if buf.Len() == 0 {
				if line != "" {
					o.Out.Warn("That does not look like a reply code. It starts with %s. Paste the whole code:", bundle.ReplyTextPrefix)
				}
				continue
			} else {
				line = bundle.TrimDecoration(line) // continuation of a wrapped code
			}
			buf.WriteString(line)
			frame, err := bundle.ParseReplyText(buf.String())
			if err != nil {
				// A wrapped code continues on the next line. Once the pasted
				// text is as long as a whole code and still unreadable, say
				// so at once instead of waiting quietly (owner test T3).
				if len(strings.Join(strings.Fields(buf.String()), "")) >= len(bundle.ReplyText(make([]byte, bundle.ReplyFrameSize))) {
					buf.Reset()
					o.Out.Warn("That reply code could not be read. Paste it again, complete:")
				}
				continue
			}
			buf.Reset()
			peer, err := inv.AcceptReply(frame, time.Now())
			if err == nil {
				return peer, nil
			}
			var p *ui.Problem
			if errors.As(err, &p) && (p == ui.InviteExpired || p == ui.AlreadyUsed) {
				return Peer{}, p
			}
			if errors.As(err, &p) {
				o.Out.Problem(p)
			}
			o.Out.Wait("Still waiting for a valid reply code. Paste it here and press Enter:")
		}
	}
}

// RunJoin is `postqpn join <link or PQN1 code>`.
func RunJoin(ctx context.Context, o FlowOptions, invite string) error {
	st, stop := startStatus(o)
	defer stop()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	st.setCancel(cancel)
	st.pre.Store("State:          joining\n")

	var frame []byte
	var secret [32]byte
	if o.Preloaded != nil {
		frame, secret = o.Preloaded.Frame, o.Preloaded.Secret // read by the CLI
		clear(o.Preloaded.Secret[:])
	} else {
		var err error
		if frame, secret, err = LoadInvite(ctx, o, invite); err != nil {
			return err
		}
	}
	defer clear(secret[:])
	tunOpts, err := openTunnel(o)
	if err != nil {
		return err
	}
	defer closeUnused(&tunOpts)
	m, client, n, cands, err := prepare(ctx, o)
	if err != nil {
		return err
	}
	defer m.Close()
	defer n.closePortMap()
	j, peer, err := Join(&secret, frame, time.Now(), cands, n.Hint(), flags(o), o.bundleOpts())
	clear(secret[:])
	if err != nil {
		return err
	}
	o.Out.OK("Invite decrypted. It expires at %s.", j.Invite.Expires.Format("15:04"))
	o.Out.Info("Send this reply code back to your friend (same messenger). They paste it into their PostQPN window:")
	o.Out.Info("")
	o.Out.Info("%s", bundle.ReplyText(j.ReplyFrame))
	o.Out.Info("")
	s, err := New(o.sessionConfig(m, tunOpts), peer)
	if err != nil {
		var p *ui.Problem
		if errors.As(err, &p) {
			return p
		}
		return ui.Internal("starting the session")
	}
	tunOpts = nil // the session owns the interface now
	st.sess.Store(s)
	err = s.Run(ctx)
	recheckAfterNoPath(ctx, o, client, n, err)
	return err
}

// LoadInvite accepts a link (downloaded) or a PQN1 text invite. The CLI
// calls it in daemon mode, so the daemon never downloads anything itself.
func LoadInvite(ctx context.Context, o FlowOptions, s string) ([]byte, [32]byte, error) {
	var zero [32]byte
	s = bundle.FindCode(s) // drops ``` and quotes a messenger adds
	switch {
	case bundle.IsLink(s):
		fetchURL, secret, err := bundle.ParseLink(s)
		if err != nil {
			return nil, zero, &ui.Problem{
				What: "This link is not a complete PostQPN invite link: it needs the part after #k= as well.",
				Do:   "Copy the whole link, including everything after #k=.",
				Code: ui.CodeBadCode,
			}
		}
		o.Out.Wait("Downloading the invite…")
		frame, err := rendezvous.Fetch(ctx, fetchURL, o.UserAgent)
		var fe *rendezvous.FetchError
		switch {
		case errors.As(err, &fe):
			return nil, zero, ui.DownloadFailed(fe.Host, fe.Detail)
		case err != nil && ctx.Err() != nil:
			return nil, zero, ui.Interrupted
		case err != nil:
			return nil, zero, ui.Internal("downloading the invite")
		}
		o.Out.OK("Invite downloaded (%d bytes).", len(frame))
		return frame, secret, nil
	case strings.HasPrefix(strings.TrimSpace(s), bundle.InviteTextPrefix):
		frame, secret, err := bundle.ParseInviteText(s)
		if err != nil {
			return nil, zero, ui.BadCode
		}
		return frame, secret, nil
	case strings.HasPrefix(strings.TrimSpace(s), bundle.ReplyTextPrefix):
		return nil, zero, ui.WrongKind
	}
	return nil, zero, &ui.Problem{
		What: "That is neither an invite link nor a PQN1-… invite code.",
		Do:   fmt.Sprintf("Paste the link your friend sent (it starts with https://) or the code that starts with %s, in quotes.", bundle.InviteTextPrefix),
		Code: ui.CodeBadCode,
	}
}
