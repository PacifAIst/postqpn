// SPDX-License-Identifier: MIT

package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"runtime"
	"syscall"

	"github.com/PacifAIst/postqpn/internal/control"
	"github.com/PacifAIst/postqpn/internal/daemon"
	"github.com/PacifAIst/postqpn/internal/localstatus"
	"github.com/PacifAIst/postqpn/internal/rendezvous"
	"github.com/PacifAIst/postqpn/internal/session"
	"github.com/PacifAIst/postqpn/internal/ui"
)

// controlPath is the daemon's endpoint for this CLI. POSTQPN_CONTROL
// points the client elsewhere (tests); the daemon itself always listens on
// the default endpoint with its group permissions.
func controlPath() string { return os.Getenv("POSTQPN_CONTROL") }

// useDaemon decides whether invite/join go through the daemon: only for a
// real tunnel in a tunnel build. --foreground, --no-tunnel, the test flags
// and the phase2 build run the session in this process, as before.
func (n *netFlags) useDaemon() bool {
	return !n.foreground && !n.remember && !n.noTunnel && !n.loopback && n.exitAfter == 0 && n.orderDir == "" && !noTunnelBuild()
}

// netOptions are the flags the daemon gets (no paths).
func netOptions(o session.FlowOptions) *daemon.NetOptions {
	n := &daemon.NetOptions{STUN: o.STUN, NoLAN: o.NoLAN, Port: o.Port, NoTunnel: o.NoTunnel, NoPortMap: o.NoPortMap, OfferExit: o.OfferExit, WantExit: o.WantExit, NoQR: !o.QR}
	if o.Overlay.IsValid() {
		n.Overlay = o.Overlay.String()
	}
	if o.Relay != nil {
		n.Relay, n.RelayKey = o.Relay.Addr.String(), o.Relay.Key[:]
	}
	return n
}

// inviteViaDaemon runs an invite in the daemon. The CLI writes the invite
// file and forwards the pasted reply code.
func inviteViaDaemon(ctx context.Context, o session.FlowOptions, req daemon.Request, dir string, stdin io.Reader, stdout io.Writer, out *ui.Printer) error {
	req.Op, req.ASCII, req.Net = "invite", ui.ASCIIConsole(), netOptions(o)
	return daemon.Run(ctx, controlPath(), req, daemon.IO{
		Stdout: stdout, Stdin: stdin, Out: out,
		WriteFile: func(name string, frame []byte) error {
			_, err := rendezvous.WriteInvite(dir, name, frame)
			if err != nil {
				out.Warn("%v", err)
			}
			return err
		},
	})
}

// joinViaDaemon loads (downloads) the invite here and hands the daemon the
// bytes: the daemon never downloads or reads files.
func joinViaDaemon(ctx context.Context, o session.FlowOptions, link string, stdout io.Writer, out *ui.Printer) error {
	frame, secret, err := session.LoadInvite(ctx, o, link)
	if err != nil {
		return err
	}
	defer clear(secret[:])
	req := daemon.Request{Op: "join", ASCII: ui.ASCIIConsole(), Net: netOptions(o), Frame: frame, Secret: secret[:]}
	return daemon.Run(ctx, controlPath(), req, daemon.IO{Stdout: stdout, Out: out})
}

// groupHowTo is the one-time setup that creates the access group.
func groupHowTo(group string) string {
	if runtime.GOOS == "windows" {
		return fmt.Sprintf(`As administrator, once: net localgroup "%s" /add — then add each person who may create tunnels: net localgroup "%s" <user> /add (they sign out and in afterwards).`, group, group)
	}
	return fmt.Sprintf("Once: sudo groupadd %s — then add each person who may create tunnels: sudo usermod -aG %s <user> (they sign out and in afterwards).", group, group)
}

// cmdDaemon is `postqpn daemon`: it holds sessions and tunnels for
// unprivileged clients until Ctrl+C (or a service stop), then ends them
// all, erasing the keys. Nothing starts it automatically in Phase 4.
func cmdDaemon(args []string, out *ui.Printer) error {
	if err := parse(newFlags("daemon"), args); err != nil {
		return err
	}
	if !control.IsAdmin() {
		return ui.DaemonNeedsAdmin
	}
	l, err := control.Listen(control.ListenConfig{})
	var gm *control.GroupMissingError
	switch {
	case errors.As(err, &gm):
		return ui.DaemonGroupMissing(gm.Group, groupHowTo(gm.Group))
	case errors.Is(err, control.ErrAlreadyRunning):
		return ui.DaemonAlreadyRunning
	case err != nil:
		return ui.Internal("opening the daemon's control socket")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	srv := daemon.NewServer(daemon.Config{Base: session.FlowOptions{
		Timing: session.DefaultTiming(), UserAgent: "postqpn/" + version,
	}})
	go func() { _ = srv.Serve(l) }()
	out.OK("PostQPN daemon running. Members of the %q group can now use invite, join, status and down. Stop it with Ctrl+C.", control.DefaultGroup)
	<-ctx.Done()
	l.Close()
	n := srv.Shutdown()
	out.OK("Daemon stopped: %d session(s) ended, tunnels closed, keys erased.", n)
	return nil
}

// cmdStatus asks the daemon, then the sessions running in the foreground.
func cmdStatus(args []string, stdout io.Writer) error {
	fs := newFlags("status")
	fs.String("report", "", "also write a redacted copy of the output to this file")
	if err := parse(fs, args); err != nil {
		return err
	}
	texts, err := daemon.Status(controlPath())
	if err != nil && !errors.Is(err, ui.DaemonNotRunning) {
		return err
	}
	daemonUp := err == nil
	fg, ferr := localstatus.Query()
	if ferr == nil {
		texts = append(texts, fg...)
	}
	if len(texts) == 0 {
		if !daemonUp && !noTunnelBuild() {
			return ui.DaemonNotRunning
		}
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

// cmdDown stops the daemon's sessions and those running in the foreground.
func cmdDown(args []string, stdout io.Writer) error {
	if err := parse(newFlags("down"), args); err != nil {
		return err
	}
	n, err := daemon.Down(controlPath())
	if err != nil && !errors.Is(err, ui.DaemonNotRunning) {
		return err
	}
	daemonUp := err == nil
	if n > 0 {
		fmt.Fprintf(stdout, "Stopped %d session(s) in the PostQPN daemon: tunnels closed, keys erased.\n", n)
	}
	pids, ferr := localstatus.Down()
	if ferr != nil && n == 0 {
		return ui.Internal("reaching the running sessions")
	}
	for _, pid := range pids {
		fmt.Fprintf(stdout, "Stopped the session in process %s: tunnel closed, keys erased.\n", pid)
	}
	if n == 0 && len(pids) == 0 {
		if !daemonUp && !noTunnelBuild() {
			return ui.DaemonNotRunning
		}
		fmt.Fprintln(stdout, "No PostQPN session is running on this device.")
	}
	return nil
}
