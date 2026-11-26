// SPDX-License-Identifier: MIT

package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"net/netip"
	"time"

	"github.com/PacifAIst/postqpn/internal/bundle"
	"github.com/PacifAIst/postqpn/internal/localstatus"
	"github.com/PacifAIst/postqpn/internal/overlay"
	"github.com/PacifAIst/postqpn/internal/session"
	"github.com/PacifAIst/postqpn/internal/stun"
	"github.com/PacifAIst/postqpn/internal/ui"
)

// netFlags are shared by invite and join.
type netFlags struct {
	stun      listFlag
	noSTUN    bool
	noLAN     bool
	port      uint
	loopback  bool   // test only (docs/TESTING.md)
	exitAfter uint64 // test only
	preTTL    uint   // test only: the joiner's pre-contact TTL (0: the protocol's value)
	noStatus  bool
	noTunnel  bool
	overlay   string
}

func (n *netFlags) register(fs *flag.FlagSet) {
	fs.Var(&n.stun, "stun", "STUN server host:port (repeatable)")
	fs.BoolVar(&n.noSTUN, "no-stun", false, "do not use STUN")
	fs.BoolVar(&n.noLAN, "no-lan", false, "do not reveal LAN addresses")
	fs.UintVar(&n.port, "port", 0, "local UDP port")
	fs.BoolVar(&n.loopback, "loopback", false, "test only: loopback addresses")
	fs.Uint64Var(&n.exitAfter, "exit-after-pings", 0, "test only: end after N answered pings")
	fs.UintVar(&n.preTTL, "test-pre-contact-ttl", 0, "test only: IPv4 TTL of the joiner's probes before it hears from the inviter (default: the protocol's 7)")
	fs.BoolVar(&n.noStatus, "no-status", false, "do not serve postqpn status")
	fs.BoolVar(&n.noTunnel, "no-tunnel", false, "connect and exchange encrypted pings only (no admin rights)")
	fs.StringVar(&n.overlay, "overlay", "", "force the tunnel's address range, for example 10.123.0.0/24")
	fs.String("report", "", "also write a redacted copy of the output to this file")
}

func (n *netFlags) options(out *ui.Printer) (session.FlowOptions, error) {
	if n.preTTL > 255 {
		return session.FlowOptions{}, ui.Usage("--test-pre-contact-ttl must be between 1 and 255.")
	}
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
	return session.FlowOptions{
		Overlay:    forced,
		Out:        out,
		STUN:       servers,
		NoLAN:      n.noLAN,
		Port:       uint16(n.port),
		Loopback:   n.loopback,
		Timing:     session.DefaultTiming(),
		UserAgent:  "postqpn/" + version,
		NoStatus:   n.noStatus,
		ExitAfter:  n.exitAfter,
		PrintPings: true,
		NoTunnel:   n.noTunnel,
		PreTTL:     int(n.preTTL),
	}, nil
}

func cmdInvite(ctx context.Context, args []string, stdin io.Reader, out *ui.Printer) error {
	fs := newFlags("invite")
	var nf netFlags
	nf.register(fs)
	folder := fs.String("url", "", "web folder the invite file will be uploaded to")
	text := fs.Bool("text", false, "print a PQN1 code instead of writing a file")
	dir := fs.String("dir", ".", "where to write the invite file")
	ttl := fs.Duration("expires", bundle.DefaultTTL, "invite lifetime")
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
	o.In, o.TTL, o.Folder, o.Text, o.Dir = stdin, *ttl, *folder, *text, *dir
	return session.RunInvite(ctx, o)
}

func cmdJoin(ctx context.Context, args []string, out *ui.Printer) error {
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
	return session.RunJoin(ctx, o, fs.Arg(0))
}

func cmdStatus(args []string, stdout io.Writer) error {
	fs := newFlags("status")
	fs.String("report", "", "also write a redacted copy of the output to this file")
	if err := parse(fs, args); err != nil {
		return err
	}
	texts, err := localstatus.Query()
	if err != nil {
		return ui.Internal("reading local status")
	}
	if len(texts) == 0 {
		fmt.Fprintln(stdout, "No PostQPN session is running on this device.")
		return nil
	}
	for i, t := range texts {
		if i > 0 {
			fmt.Fprintln(stdout)
		}
		fmt.Fprint(stdout, t)
	}
	return nil
}

func cmdDown(args []string, stdout io.Writer) error {
	if err := parse(newFlags("down"), args); err != nil {
		return err
	}
	pids, err := localstatus.Down()
	if err != nil {
		return ui.Internal("reaching the running sessions")
	}
	if len(pids) == 0 {
		fmt.Fprintln(stdout, "No PostQPN session is running on this device.")
		return nil
	}
	for _, pid := range pids {
		fmt.Fprintf(stdout, "Stopped the session in process %s: tunnel closed, keys erased.\n", pid)
	}
	return nil
}
