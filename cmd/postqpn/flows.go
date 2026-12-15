// SPDX-License-Identifier: MIT

package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"net/netip"
	"runtime"
	"time"

	"github.com/PacifAIst/postqpn/internal/bundle"
	"github.com/PacifAIst/postqpn/internal/daemon"
	"github.com/PacifAIst/postqpn/internal/overlay"
	"github.com/PacifAIst/postqpn/internal/session"
	"github.com/PacifAIst/postqpn/internal/stun"
	"github.com/PacifAIst/postqpn/internal/ui"
)

// netFlags are shared by invite and join.
type netFlags struct {
	stun       listFlag
	noSTUN     bool
	noLAN      bool
	noPortMap  bool
	port       uint
	loopback   bool   // test only (docs/TESTING.md)
	exitAfter  uint64 // test only
	orderDir   string // test only: probe order through files (NAT lab, PHASE4.md P2)
	noStatus   bool
	noTunnel   bool
	foreground bool
	overlay    string
	offerExit  bool
	exitVia    bool
	remember   bool
	stateDir   string
}

func (n *netFlags) register(fs *flag.FlagSet) {
	fs.Var(&n.stun, "stun", "STUN server host:port (repeatable)")
	fs.BoolVar(&n.noSTUN, "no-stun", false, "do not use STUN")
	fs.BoolVar(&n.noLAN, "no-lan", false, "do not reveal LAN addresses")
	fs.BoolVar(&n.noPortMap, "no-port-mapping", false, "do not ask the router to forward the port (UPnP, NAT-PMP, PCP)")
	fs.UintVar(&n.port, "port", 0, "local UDP port")
	fs.BoolVar(&n.loopback, "loopback", false, "test only: loopback addresses")
	fs.Uint64Var(&n.exitAfter, "exit-after-pings", 0, "test only: end after N answered pings")
	fs.StringVar(&n.orderDir, "test-order-signal", "", "test only: decide who probes first through files go1/go2 in this folder (NAT lab)")
	fs.BoolVar(&n.noStatus, "no-status", false, "do not serve postqpn status")
	fs.BoolVar(&n.noTunnel, "no-tunnel", false, "connect and exchange encrypted pings only (no admin rights)")
	fs.BoolVar(&n.foreground, "foreground", false, "run the session in this window instead of the daemon")
	fs.StringVar(&n.overlay, "overlay", "", "force the tunnel's address range, for example 10.123.0.0/24")
	fs.BoolVar(&n.offerExit, "offer-exit", false, "let the other device send all its internet traffic out through this one (Linux; docs/RELAY.md)")
	fs.BoolVar(&n.remember, "remember", false, "remember this pairing if the other device does too: then reconnect without codes (postqpn serve / postqpn connect; docs/guides/vpn.md)")
	fs.StringVar(&n.stateDir, "state-dir", "", "where remembered devices are kept (default: the system folder)")
	fs.BoolVar(&n.exitVia, "exit-via-peer", false, "send all this device's internet traffic through the other device, like a VPN, when it offers it (--offer-exit; docs/guides/vpn.md)")
	fs.String("report", "", "also write a redacted copy of the output to this file")
}

func (n *netFlags) options(out *ui.Printer) (session.FlowOptions, error) {
	if n.port > 65535 {
		return session.FlowOptions{}, ui.Usage("--port must be between 0 and 65535.")
	}
	servers := []string(n.stun)
	switch {
	case n.noSTUN && len(servers) > 0:
		return session.FlowOptions{}, ui.Usage("Use either --stun or --no-stun, not both.")
	case n.noSTUN:
		servers = nil
	case len(servers) == 0:
		servers = stun.DefaultServers
	}
	if noTunnelBuild() {
		if n.overlay != "" {
			return session.FlowOptions{}, ui.Usage("This test build has no tunnel, so --overlay is not available. Use the phase3 binary for tunnel tests.")
		}
		n.noTunnel = true
	}
	var forced netip.Prefix
	if n.overlay != "" {
		p, err := netip.ParsePrefix(n.overlay)
		if err != nil || overlay.CheckForced(p) != nil {
			return session.FlowOptions{}, ui.Usage("--overlay must be a private IPv4 range (inside 10.0.0.0/8, 172.16.0.0/12 or 192.168.0.0/16) from /8 to /30, written as its network address, for example 10.123.0.0/24.")
		}
		if n.noTunnel {
			return session.FlowOptions{}, ui.Usage("--overlay has no effect with --no-tunnel; use one or the other.")
		}
		forced = p
	}
	var order session.OrderSignal
	if n.orderDir != "" {
		order = session.FileSignal{Dir: n.orderDir}
	}
	if n.offerExit {
		switch {
		case runtime.GOOS != "linux":
			return session.FlowOptions{}, ui.ExitUnsupported
		case n.noTunnel:
			return session.FlowOptions{}, ui.Usage("--offer-exit needs the tunnel; it does not work with --no-tunnel.")
		}
		if n.exitVia {
			return session.FlowOptions{}, ui.Usage("Use either --offer-exit (this device is the exit) or --exit-via-peer (the other device is), not both.")
		}
		// The legal warning, at the moment of consent (owner, D2 on P4).
		out.Warn("%s", exitWarning)
	}
	if n.exitVia && n.noTunnel {
		return session.FlowOptions{}, ui.Usage("--exit-via-peer needs the tunnel; it does not work with --no-tunnel.")
	}
	return session.FlowOptions{
		OfferExit:   n.offerExit,
		WantExit:    n.exitVia,
		Remember:    n.remember,
		RememberDir: n.stateDir,
		Order:       order,
		Overlay:     forced,
		Out:         out,
		STUN:        servers,
		NoLAN:       n.noLAN,
		Port:        uint16(n.port),
		Loopback:    n.loopback,
		Timing:      session.DefaultTiming(),
		UserAgent:   "postqpn/" + version,
		NoStatus:    n.noStatus,
		ExitAfter:   n.exitAfter,
		PrintPings:  true,
		NoTunnel:    n.noTunnel,
		NoPortMap:   n.noPortMap,
	}, nil
}

func cmdInvite(ctx context.Context, args []string, stdin io.Reader, stdout io.Writer, out *ui.Printer) error {
	fs := newFlags("invite")
	var nf netFlags
	nf.register(fs)
	folder := fs.String("url", "", "web folder the invite file will be uploaded to")
	text := fs.Bool("text", false, "print a PQN1 code instead of writing a file")
	qr := fs.Bool("qr", false, "also draw the code (or the complete link) as a QR code for the app's Scan QR (needs a terminal about 105 columns wide)")
	dir := fs.String("dir", ".", "where to write the invite file")
	ttl := fs.Duration("expires", bundle.DefaultTTL, "invite lifetime")
	relayAddr := fs.String("relay", "", "offer this relay (HOST:PORT) in the invite")
	relayKey := fs.String("relay-key-file", "", "the relay's key, as postqpn relay printed it")
	if err := parse(fs, args); err != nil {
		return err
	}
	if *ttl < time.Minute || *ttl > bundle.MaxTTL {
		return ui.Usage("--expires must be between 1m and 60m.")
	}
	if *text && *folder != "" {
		return ui.Usage("Use either --text or --url, not both.")
	}
	o, err := nf.options(out)
	if err != nil {
		return err
	}
	if o.Relay, err = relayOption(*relayAddr, *relayKey); err != nil {
		return err
	}
	// The QR code only when asked (--qr) and for a terminal (PuTTY, a console): a
	// script that reads the output (run.bat, run.sh) gets none, so its pipe
	// never fills up while it waits for the code's reply.
	o.QR = *qr && isTerminal(stdout)
	if nf.useDaemon() {
		return inviteViaDaemon(ctx, o, daemon.Request{TTL: int(ttl.Seconds()), Text: *text, Folder: *folder}, *dir, stdin, stdout, out)
	}
	o.In, o.TTL, o.Folder, o.Text, o.Dir = stdin, *ttl, *folder, *text, *dir
	return session.RunInvite(ctx, o)
}

func cmdJoin(ctx context.Context, args []string, stdout io.Writer, out *ui.Printer) error {
	fs := newFlags("join")
	var nf netFlags
	nf.register(fs)
	if err := fs.Parse(args); err != nil {
		return ui.Usage(fmt.Sprintf("postqpn join: %v.", err))
	}
	if fs.NArg() != 1 {
		return ui.Usage(`postqpn join needs exactly one link or invite code, in quotes: postqpn join "https://…#k=…"`)
	}
	o, err := nf.options(out)
	if err != nil {
		return err
	}
	if nf.useDaemon() {
		return joinViaDaemon(ctx, o, fs.Arg(0), stdout, out)
	}
	return session.RunJoin(ctx, o, fs.Arg(0))
}
