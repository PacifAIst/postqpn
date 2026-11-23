// SPDX-License-Identifier: AGPL-3.0-only

// Command postqpn connects your own devices through a private,
// post-quantum-encrypted tunnel without accounts or servers.
//
// Commands are documented in docs/ARCHITECTURE.md section 6; exit codes in
// section 7.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/netip"
	"os"
	"os/signal"
	"strings"

	"github.com/PacifAIst/postqpn/internal/session"
	"github.com/PacifAIst/postqpn/internal/stun"
	"github.com/PacifAIst/postqpn/internal/ui"
)

// version is overwritten at release time with -ldflags "-X main.version=...".
var version = "0.1.0-dev"

const usage = `postqpn: private, post-quantum tunnels between your own devices.
Experimental, unaudited. Do not rely on it for life-critical security.

Commands:
  postqpn invite --url https://YOURDOMAIN/pq/
                                   Write an invite file, print the link, wait for the reply code
  postqpn invite --text            Print a PQN1-… invite code instead (no web space needed)
  postqpn join [flags] "<link or PQN1-… code>"
                                   Join an invite; prints a reply code, then connects
  postqpn status                   Show the sessions running on this device
  postqpn stun                     Show your public address and network type
  postqpn selftest                 Run two peers inside this process (no network, no admin rights)
  postqpn version                  Print the version

Flags for invite and join:
  --stun host:port   STUN server (repeatable; default Google and Cloudflare)
  --no-stun          Do not ask any STUN server (only local and IPv6 addresses work)
  --no-lan           Do not reveal local network addresses to the other side
  --port N           Local UDP port (default: random)
  --no-tunnel        Connect and exchange encrypted pings only: no network interface,
                     no administrator rights needed
Flags for invite only:
  --expires 10m      Invite lifetime (at most 60m)
  --dir PATH         Where to write the invite file (default: current folder)

The tunnel needs administrator rights (sudo on Linux/macOS, "Run as administrator"
on Windows). Inviter: 10.77.0.1, joiner: 10.77.0.2.
Docs: https://github.com/PacifAIst/postqpn
`

func main() {
	os.Exit(int(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr)))
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) ui.Code {
	out := ui.NewPrinter(stdout)
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return ui.CodeUsage
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	var err error
	switch args[0] {
	case "version", "--version":
		fmt.Fprintln(stdout, "postqpn", version)
	case "help", "-h", "--help":
		fmt.Fprint(stdout, usage)
	case "selftest":
		err = cmdSelftest(ctx, args[1:], out)
	case "stun":
		err = cmdSTUN(ctx, args[1:], out)
	case "invite":
		err = cmdInvite(ctx, args[1:], stdin, out)
	case "join":
		err = cmdJoin(ctx, args[1:], out)
	case "status":
		err = cmdStatus(args[1:], stdout)
	default:
		err = ui.Usage(fmt.Sprintf("Unknown command %q.", args[0]))
	}
	return finish(err, ui.NewPrinter(stderr))
}

// finish prints a problem and returns its exit code. Errors that are not a
// ui.Problem are bugs; their text is never printed (it could in theory carry
// internal details), only a generic message.
func finish(err error, errOut *ui.Printer) ui.Code {
	if err == nil {
		return ui.CodeOK
	}
	var p *ui.Problem
	if !errors.As(err, &p) {
		p = ui.Internal("unexpected error")
	}
	errOut.Problem(p)
	return p.Code
}

// listFlag collects a repeatable string flag.
type listFlag []string

func (l *listFlag) String() string     { return strings.Join(*l, ",") }
func (l *listFlag) Set(v string) error { *l = append(*l, v); return nil }

func newFlags(name string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	return fs
}

func parse(fs *flag.FlagSet, args []string) error {
	if err := fs.Parse(args); err != nil {
		return ui.Usage(fmt.Sprintf("postqpn %s: %v.", fs.Name(), err))
	}
	if fs.NArg() > 0 {
		return ui.Usage(fmt.Sprintf("postqpn %s: unexpected argument %q.", fs.Name(), fs.Arg(0)))
	}
	return nil
}

func cmdSelftest(ctx context.Context, args []string, out *ui.Printer) error {
	if err := parse(newFlags("selftest"), args); err != nil {
		return err
	}
	out.Wait("Running two PostQPN peers inside this process over loopback UDP…")
	return session.Selftest(ctx, out)
}

func cmdSTUN(ctx context.Context, args []string, out *ui.Printer) error {
	fs := newFlags("stun")
	var servers listFlag
	fs.Var(&servers, "stun", "STUN server host:port (repeatable)")
	port := fs.Uint("port", 0, "local UDP port (default: random)")
	if err := parse(fs, args); err != nil {
		return err
	}
	if len(servers) == 0 {
		servers = stun.DefaultServers
	}
	m, client, err := session.OpenMux(uint16(*port), false)
	if err != nil {
		return ui.Usage("Could not open the UDP port (is it already in use?).")
	}
	defer m.Close()
	fam := "IPv4 and IPv6"
	switch {
	case !m.HasIPv6():
		fam = "IPv4 only"
	case !m.HasIPv4():
		fam = "IPv6 only"
	}
	out.OK("UDP port %d open (%s).", m.Port(), fam)
	out.Wait("Asking %d STUN servers what your public address is…", len(servers))
	n := session.Discover(ctx, m, client, servers)
	if ctx.Err() != nil {
		return ui.Interrupted
	}
	for _, group := range [][]stun.Observation{n.V4, n.V6} {
		for _, o := range group {
			if o.Mapped.IsValid() {
				out.Info("%s (%s) says your public address is %s", o.Name, familyOf(o.Server), o.Mapped)
			} else {
				out.Info("%s (%s) did not answer", o.Name, familyOf(o.Server))
			}
		}
	}
	if n.NAT == stun.NATNoUDP {
		return ui.NoSTUNAnswer
	}
	out.OK("%s", n.NAT.Describe())
	return nil
}

func familyOf(a netip.AddrPort) string {
	if a.Addr().Is4() {
		return "IPv4"
	}
	return "IPv6"
}
