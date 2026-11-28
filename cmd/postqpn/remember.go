// SPDX-License-Identifier: MIT

package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"runtime"

	"github.com/PacifAIst/postqpn/internal/control"
	"github.com/PacifAIst/postqpn/internal/remember"
	"github.com/PacifAIst/postqpn/internal/session"
	"github.com/PacifAIst/postqpn/internal/ui"
)

// Remembered devices (docs/PHASE4.md P5): pair once with --remember on both
// devices; then `postqpn serve` on the server and `postqpn connect` on the
// device reconnect without codes. `devices` lists, `forget` removes.

const exitWarning = "Exit node offered: if the other device uses it, its internet traffic leaves through this device's public address and looks like yours to the rest of the Internet. You are responsible for that traffic; offer it only to devices you trust (docs/RELAY.md)."

// cmdConnect reconnects to a remembered server.
func cmdConnect(ctx context.Context, args []string, out *ui.Printer) error {
	fs := newFlags("connect")
	var nf netFlags
	nf.register(fs)
	if err := parseWithArgs(fs, args); err != nil {
		return err
	}
	if fs.NArg() > 1 {
		return ui.Usage("postqpn connect takes at most one name: the remembered server's address (postqpn devices lists them).")
	}
	if nf.offerExit || nf.remember {
		return ui.Usage("postqpn connect reconnects to a remembered server; --offer-exit and --remember belong to the pairing (invite and join).")
	}
	o, err := nf.options(out)
	if err != nil {
		return err
	}
	return session.RunConnect(ctx, o, fs.Arg(0))
}

// cmdServe answers remembered devices on this server.
func cmdServe(ctx context.Context, args []string, out *ui.Printer) error {
	fs := newFlags("serve")
	port := fs.Uint("port", remember.DefaultPort, "UDP port for reconnects (open it in the firewall)")
	offerExit := fs.Bool("offer-exit", false, "let remembered devices send all their internet traffic out through this server (Linux; docs/RELAY.md)")
	stateDir := fs.String("state-dir", "", "where remembered devices are kept (default: "+remember.DefaultDir()+")")
	loopback := fs.Bool("loopback", false, "test only: loopback addresses")
	noTunnel := fs.Bool("no-tunnel", false, "test only: sessions without a tunnel")
	if err := parse(fs, args); err != nil {
		return err
	}
	if *port == 0 || *port > 65535 {
		return ui.Usage("--port must be between 1 and 65535.")
	}
	if *offerExit && runtime.GOOS != "linux" {
		return ui.ExitUnsupported
	}
	if !*noTunnel && !control.IsAdmin() {
		return ui.NeedAdmin
	}
	if *offerExit {
		out.Warn("%s", exitWarning)
	}
	o := session.FlowOptions{
		Out: out, Loopback: *loopback, NoTunnel: *noTunnel, OfferExit: *offerExit, NoStatus: true,
		Timing: session.DefaultTiming(), UserAgent: "postqpn/" + version, RememberDir: *stateDir,
	}
	return session.RunServe(ctx, session.ServeOptions{Flow: o, Port: uint16(*port), Dir: *stateDir})
}

func stateDirFlag(name string, args []string) (string, []string, error) {
	fs := newFlags(name)
	dir := fs.String("state-dir", "", "where remembered devices are kept (default: "+remember.DefaultDir()+")")
	if err := parseWithArgs(fs, args); err != nil {
		return "", nil, err
	}
	if *dir == "" {
		*dir = remember.DefaultDir()
	}
	return *dir, fs.Args(), nil
}

// parseWithArgs is parse for commands that take names after their flags.
func parseWithArgs(fs *flag.FlagSet, args []string) error {
	if err := fs.Parse(args); err != nil {
		return ui.Usage(fmt.Sprintf("postqpn %s: %v.", fs.Name(), err))
	}
	return nil
}

func readProblem(err error) error {
	if errors.Is(err, fs.ErrPermission) {
		return ui.NeedAdmin
	}
	return ui.Internal("reading the remembered devices")
}

// cmdDevices lists what this device remembers.
func cmdDevices(args []string, stdout io.Writer) error {
	dir, rest, err := stateDirFlag("devices", args)
	if err != nil {
		return err
	}
	if len(rest) > 0 {
		return ui.Usage("postqpn devices takes no arguments.")
	}
	ss, err := remember.Servers(dir)
	if err != nil {
		return readProblem(err)
	}
	ds, err := remember.Devices(dir)
	if err != nil {
		return readProblem(err)
	}
	if len(ss) == 0 && len(ds) == 0 {
		fmt.Fprintln(stdout, "Nothing is remembered on this device. Pair with --remember on both devices to change that.")
		return nil
	}
	if len(ss) > 0 {
		fmt.Fprintln(stdout, "Remembered servers (this device reconnects with: postqpn connect NAME):")
		for _, s := range ss {
			exit := ""
			if s.Exit {
				exit = ", all internet traffic through it"
			}
			fmt.Fprintf(stdout, "  %-40s since %s%s\n", s.Name(), s.Created.Format("2006-01-02"), exit)
		}
	}
	if len(ds) > 0 {
		fmt.Fprintln(stdout, "Remembered devices (they reconnect while postqpn serve runs here):")
		for _, d := range ds {
			fmt.Fprintf(stdout, "  %s  since %s, last seen %s\n", d.Short(), d.Created.Format("2006-01-02"), d.LastSeen.Format("2006-01-02 15:04"))
		}
	}
	fmt.Fprintln(stdout, "To remove one: postqpn forget NAME")
	return nil
}

// cmdForget removes a remembered server or device.
func cmdForget(args []string, stdout io.Writer) error {
	dir, rest, err := stateDirFlag("forget", args)
	if err != nil {
		return err
	}
	if len(rest) != 1 {
		return ui.Usage("postqpn forget needs one name: a server's address or a device's id (postqpn devices lists them).")
	}
	n, err := remember.Forget(dir, rest[0])
	if err != nil {
		return readProblem(err)
	}
	if n == 0 {
		return ui.Usage(fmt.Sprintf("Nothing remembered is called %s (postqpn devices lists what is).", rest[0]))
	}
	fmt.Fprintf(stdout, "Forgotten: %s. Its key is deleted on this device; pair again with an invite to reconnect.\n", rest[0])
	return nil
}
