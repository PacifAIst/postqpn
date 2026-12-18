// SPDX-License-Identifier: MIT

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
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/PacifAIst/postqpn/internal/session"
	"github.com/PacifAIst/postqpn/internal/stun"
	"github.com/PacifAIst/postqpn/internal/ui"
)

// version is overwritten at release time with -ldflags "-X main.version=...".
var version = "0.1.1-dev"

// testBuild is set to "no-tunnel" with -ldflags "-X main.testBuild=no-tunnel"
// for the owner's pairing test binaries (scripts/dist.sh, dist/phase2): they
// behave as if --no-tunnel were always given, so they never need
// administrator rights and never touch the network configuration.
var testBuild = ""

func noTunnelBuild() bool { return testBuild == "no-tunnel" }

func versionLine() string {
	if noTunnelBuild() {
		return "postqpn " + version + " (test build without the tunnel: pairing, NAT traversal and post-quantum keys only)"
	}
	return "postqpn " + version
}

const usage = `postqpn: private, post-quantum tunnels between your own devices.
Experimental, unaudited. Do not rely on it for life-critical security.

Commands:
  postqpn invite --url https://YOURDOMAIN/pq/
                                   Write an invite file, print the link, wait for the reply code
  postqpn invite --text            Print a PQN1-… invite code instead (no web space needed)
  postqpn join [flags] "<link or PQN1-… code>"
                                   Join an invite; prints a reply code, then connects
  postqpn status                   Show the sessions running on this device
  postqpn down                     Stop them: close the tunnel and erase the keys
  postqpn daemon                   Hold sessions in the background (as administrator); invite and
                                   join then work without administrator rights for members of
                                   the PostQPN group, and return once the tunnel is up
  postqpn relay [--listen :3478]   Run a relay on a server both devices can reach, for pairings
                                   that find no direct path (prints its key once; docs/RELAY.md)
  postqpn connect [NAME]           Reconnect to a remembered server, without codes (see --remember)
  postqpn serve [--offer-exit]     On a server: let remembered devices reconnect (UDP port 51900)
  postqpn devices                  List the remembered servers and devices
  postqpn forget NAME              Forget a remembered server (its address) or device (its id)
  postqpn stun                     Show your public address and network type
  postqpn selftest                 Run two peers inside this process (no network, no admin rights)
  postqpn version                  Print the version

Flags for invite and join:
  --stun host:port   STUN server (repeatable; default Google and Cloudflare)
  --no-stun          Do not ask any STUN server (only local and IPv6 addresses work)
  --no-lan           Do not reveal local network addresses to the other side
  --no-port-mapping  Do not ask the router to forward the port (UPnP, NAT-PMP, PCP)
  --port N           Local UDP port (default: random)
  --no-tunnel        Connect and exchange encrypted pings only: no network interface,
                     no administrator rights needed
  --foreground       Run the session in this window instead of the daemon (needs
                     administrator rights for the tunnel)
  --remember         Remember this pairing if the other device does too; afterwards the
                     device reconnects with postqpn connect, no codes (runs in this window)
  --overlay CIDR     Force the tunnel's address range (default: 10.77.0.0/24, or a free
                     alternative both devices agree on), for example 10.123.0.0/24
  --report FILE      Also write a redacted copy of the output to FILE (no codes,
                     secrets, domain or public IPs), safe to share; also works
                     with status and stun
Flags for invite only:
  --expires 10m      Invite lifetime (at most 60m)
  --dir PATH         Where to write the invite file (default: current folder)
  --relay HOST:PORT --relay-key-file FILE
                     Offer your relay in the invite; used only when no direct path works

The tunnel needs administrator rights (sudo on Linux/macOS, "Run as administrator"
on Windows). Inviter: 10.77.0.1, joiner: 10.77.0.2 (unless that range is in use).
Docs: https://github.com/PacifAIst/postqpn
`

func main() {
	os.Exit(int(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr)))
}

// stopSignals end a session cleanly, as Ctrl+C does: the peer gets CLOSE, and
// routes, DNS rule and keys are undone. SIGTERM is a service stop, and on
// Windows closing the window (run.bat). SIGHUP is closing the terminal of an
// SSH session (PuTTY): without it, the process was killed outright, the peer
// heard nothing, and a phone kept a dead session (2026-11-29).
var stopSignals = []os.Signal{os.Interrupt, syscall.SIGTERM, syscall.SIGHUP}

// stopContext is cancelled by the first of stopSignals.
func stopContext() (context.Context, context.CancelFunc) {
	return signal.NotifyContext(context.Background(), stopSignals...)
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) ui.Code {
	if len(args) == 0 {
		fmt.Fprint(stderr, usage)
		return ui.CodeUsage
	}
	// --report FILE: everything printed also goes, redacted, to FILE
	// (docs/OWNER_TASKS.md). The flag sets accept --report too; its value is
	// read here so the final problem and exit code land in the file as well.
	if path := reportPath(args); path != "" {
		f, err := os.Create(path)
		if err != nil {
			ui.NewPrinter(stderr).Problem(ui.Usage("Could not create the --report file " + path + "."))
			return ui.CodeUsage
		}
		defer f.Close()
		rw := ui.NewRedactingWriter(f)
		fmt.Fprintf(rw, "PostQPN report (redacted: no codes, secrets, domain or public IPs)\n")
		fmt.Fprintf(rw, "Version: %s, %s/%s\n", versionLine(), runtime.GOOS, runtime.GOARCH)
		fmt.Fprintf(rw, "Time (UTC): %s\n", time.Now().UTC().Format("2006-01-02 15:04:05"))
		fmt.Fprintf(rw, "Command: postqpn %s\n\n", strings.Join(args, " "))
		stdout, stderr = io.MultiWriter(stdout, rw), io.MultiWriter(stderr, rw)
		defer func() { fmt.Fprintf(rw, "\n(report ends)\n") }()
	}
	out := ui.NewPrinter(stdout)
	ctx, stop := stopContext()
	defer stop()

	var err error
	switch args[0] {
	case "version", "--version":
		fmt.Fprintln(stdout, versionLine())
	case "help", "-h", "--help":
		fmt.Fprint(stdout, usage)
	case "selftest":
		err = cmdSelftest(ctx, args[1:], out)
	case "stun":
		err = cmdSTUN(ctx, args[1:], out)
	case "invite":
		err = cmdInvite(ctx, args[1:], stdin, stdout, out)
	case "join":
		err = cmdJoin(ctx, args[1:], stdout, out)
	case "daemon":
		err = cmdDaemon(args[1:], out)
	case "relay":
		err = cmdRelay(ctx, args[1:], out)
	case "connect":
		err = cmdConnect(ctx, args[1:], out)
	case "serve":
		err = cmdServe(ctx, args[1:], out)
	case "devices":
		err = cmdDevices(args[1:], stdout)
	case "forget":
		err = cmdForget(args[1:], stdout)
	case "status":
		err = cmdStatus(args[1:], stdout)
	case "down":
		err = cmdDown(args[1:], stdout)
	default:
		err = ui.Usage(fmt.Sprintf("Unknown command %q.", args[0]))
	}
	code := finish(err, ui.NewPrinter(stderr))
	return code
}

// reportPath finds --report FILE (or --report=FILE) for the commands that
// support it.
func reportPath(args []string) string {
	switch args[0] {
	case "invite", "join", "connect", "serve", "stun", "status":
	default:
		return ""
	}
	for i, a := range args[1:] {
		switch {
		case a == "--report" || a == "-report":
			if i+2 < len(args) {
				return args[i+2]
			}
		case strings.HasPrefix(a, "--report="):
			return strings.TrimPrefix(a, "--report=")
		case strings.HasPrefix(a, "-report="):
			return strings.TrimPrefix(a, "-report=")
		}
	}
	return ""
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
	fs.String("report", "", "also write a redacted copy of the output to this file")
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
