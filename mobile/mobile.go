// SPDX-License-Identifier: MIT

// Package mobile is PostQPN's core for the Android app, exported to Java
// with gomobile bind (android/build.sh). The app is a thin screen around
// it: pairing, NAT traversal, the relay and the post-quantum key exchange
// are the same code as the command line's.
//
// Stage 1 (2026-11-28): join an invite without a tunnel (pairing,
// post-quantum keys and encrypted pings), like `postqpn join --no-tunnel`.
// Stage 2 adds the tunnel through Android's VpnService.
package mobile

import (
	"bytes"
	"context"
	"errors"
	"regexp"
	"strings"
	"sync"

	"github.com/PacifAIst/postqpn/internal/remember"
	"github.com/PacifAIst/postqpn/internal/session"
	"github.com/PacifAIst/postqpn/internal/stun"
	"github.com/PacifAIst/postqpn/internal/ui"
)

// version is set by android/build.sh (-ldflags -X).
var version = "dev"

// Listener receives what the session does. The app implements it in Java;
// the calls come from a background thread.
type Listener interface {
	// Line is one line of output, exactly as the command line prints it.
	Line(text string)
	// Reply is the reply code to send back to the inviter.
	Reply(code string)
	// Done reports the end of the session: the exit code (0 on success)
	// and, on failure, the plain-English problem and what to do.
	Done(code int, text string)
}

var (
	mu       sync.Mutex
	cancel   context.CancelFunc
	status   *session.Status // the running flow (speed, usage, details)
	stateDir string          // the app's private folder for remembered servers

	link = session.NewLink() // the phone's network and screen, for the running session
)

// NetworkLost, NetworkChanged, Check and SetHidden pass on what Android
// tells the app (link.go in internal/session). None of them blocks.

// NetworkLost: the phone has no network. The session waits instead of
// ending after a while.
func NetworkLost() { link.Offline() }

// NetworkChanged: a network is there, for the first time, again or instead
// of another one. The session continues over it at once.
func NetworkChanged() { link.Online() }

// Check tests the running connection now (the screen came on, the app was
// opened): a dead one ends within seconds, so that the app reconnects.
func Check() { link.Check() }

// SetHidden: nobody can see the app. The core then wakes the processor as
// rarely as it can.
func SetHidden(hidden bool) { link.SetHidden(hidden) }

// SetStateDir tells the core where the app keeps remembered servers: its
// private files folder, which no other app can read.
func SetStateDir(dir string) {
	mu.Lock()
	stateDir = dir
	mu.Unlock()
}

// Version returns the core's version.
func Version() string { return version }

// VPN is the app's VpnService (stage 2). Establish creates Android's tunnel
// interface for the agreed address range (for example "10.77.0.0/24", this
// device's address and the peer's) and returns its file descriptor, or -1
// if it could not. The core owns the descriptor from then on.
type VPN interface {
	// all: this phone sends all its traffic through the other device (exit
	// node, row P4), so the interface takes every route, not only the
	// tunnel's range.
	Establish(prefix, own, peer string, all bool) int
}

// Join joins an invite (a PQN1-… code or an invite link) without a tunnel
// (stage 1: pairing, post-quantum keys and encrypted pings) and runs the
// session until it ends or Stop is called. It blocks, so the app calls it
// from a background thread. A running session is stopped first.
func Join(invite string, l Listener) { run(invite, l, nil, false, false) }

// JoinTunnel is Join with the tunnel (stage 2): once the post-quantum key
// exists and the range is agreed, the core asks vpn for the interface and
// runs WireGuard on it. allTraffic asks the other device to be this phone's
// exit node; it takes effect only if that device offers it (--offer-exit).
// remember stores the pairing if the other device runs with --remember too
// (row P5), so that Connect works without codes next time.
func JoinTunnel(invite string, l Listener, vpn VPN, allTraffic, remember bool) {
	run(invite, l, vpn, allTraffic, remember)
}

// Connect reconnects to the remembered server (RememberedServer), without
// codes, with the tunnel; allTraffic as in JoinTunnel.
func Connect(l Listener, vpn VPN, allTraffic bool) {
	start(l, vpn, allTraffic, false, func(ctx context.Context, o session.FlowOptions) error {
		return session.RunConnect(ctx, o, RememberedServer())
	})
}

// RememberedServer is the name (address) of the newest remembered server,
// or "" if there is none.
func RememberedServer() string {
	ss, err := remember.Servers(dir())
	if err != nil || len(ss) == 0 {
		return ""
	}
	return ss[len(ss)-1].Name()
}

// Forget deletes the remembered servers on this phone.
func Forget() {
	ss, _ := remember.Servers(dir())
	for _, s := range ss {
		_, _ = remember.Forget(dir(), s.Name())
	}
}

func dir() string {
	mu.Lock()
	defer mu.Unlock()
	return stateDir
}

// RxBytes and TxBytes count what the running session's tunnel received and
// sent (0 without a session); the app turns them into speed and usage.
func RxBytes() int64 { snap, _ := current(); return int64(snap.TunnelRx) }
func TxBytes() int64 { snap, _ := current(); return int64(snap.TunnelTx) }

// Details is the running session's status, as postqpn status shows it.
func Details() string {
	if snap, ok := current(); ok {
		return snap.Format()
	}
	return ""
}

func current() (session.Snapshot, bool) {
	mu.Lock()
	st := status
	mu.Unlock()
	if st == nil {
		return session.Snapshot{}, false
	}
	return st.Snapshot()
}

func run(invite string, l Listener, vpn VPN, allTraffic, remember bool) {
	start(l, vpn, allTraffic, remember, func(ctx context.Context, o session.FlowOptions) error {
		return session.RunJoin(ctx, o, invite)
	})
}

func start(l Listener, vpn VPN, allTraffic, remember bool, flow func(context.Context, session.FlowOptions) error) {
	ctx, c := context.WithCancel(context.Background())
	st := &session.Status{}
	mu.Lock()
	if cancel != nil {
		cancel()
	}
	cancel, status = c, st
	sdir := stateDir
	mu.Unlock()
	defer c()

	w := &lineWriter{l: l}
	o := session.FlowOptions{
		Out:         ui.NewPrinterMode(w, false),
		STUN:        stun.DefaultServers,
		Timing:      session.PhoneTiming(),
		UserAgent:   "postqpn-android/" + version,
		NoStatus:    true,  // no local status socket on a phone
		PrintPings:  false, // a line per ping, for hours: it filled the app's log until the screen froze
		Link:        link,
		NoTunnel:    vpn == nil,
		NoPortMap:   true, // phones are rarely behind a router they could ask
		WantExit:    vpn != nil && allTraffic,
		Status:      st,
		Remember:    vpn != nil && remember,
		RememberDir: sdir,
	}
	if vpn != nil {
		o.NewTunnel = func() (*session.TunnelOptions, error) { return androidTunnel(vpn) }
	}
	err := flow(ctx, o)
	w.flush()
	code, text := result(err)
	l.Done(code, text)
}

// Stop ends the running session, like Ctrl+C on the command line: the
// other device is told, and the keys are erased.
func Stop() {
	mu.Lock()
	defer mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// result turns a session error into an exit code and the text to show.
func result(err error) (int, string) {
	if err == nil {
		return 0, ""
	}
	var p *ui.Problem
	if errors.As(err, &p) {
		text := p.What
		if p.Do != "" {
			text += " " + p.Do
		}
		return int(p.Code), text
	}
	return int(ui.CodeInternal), err.Error()
}

var replyCode = regexp.MustCompile(`PQR1-[A-Za-z0-9_-]+`)

// lineWriter turns the printer's output into Listener calls, one per line,
// and spots the reply code.
type lineWriter struct {
	mu  sync.Mutex
	l   Listener
	buf bytes.Buffer
}

func (w *lineWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.buf.Write(p)
	for {
		i := bytes.IndexByte(w.buf.Bytes(), '\n')
		if i < 0 {
			return len(p), nil
		}
		w.emit(string(w.buf.Next(i + 1)))
	}
}

func (w *lineWriter) flush() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.buf.Len() > 0 {
		w.emit(w.buf.String())
		w.buf.Reset()
	}
}

func (w *lineWriter) emit(line string) {
	line = strings.TrimRight(line, "\r\n")
	if m := replyCode.FindString(line); m != "" {
		w.l.Reply(m)
	}
	w.l.Line(line)
}
