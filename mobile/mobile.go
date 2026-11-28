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
	mu     sync.Mutex
	cancel context.CancelFunc
)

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
func Join(invite string, l Listener) { run(invite, l, nil, false) }

// JoinTunnel is Join with the tunnel (stage 2): once the post-quantum key
// exists and the range is agreed, the core asks vpn for the interface and
// runs WireGuard on it. allTraffic asks the other device to be this phone's
// exit node; it takes effect only if that device offers it (--offer-exit).
func JoinTunnel(invite string, l Listener, vpn VPN, allTraffic bool) {
	run(invite, l, vpn, allTraffic)
}

func run(invite string, l Listener, vpn VPN, allTraffic bool) {
	ctx, c := context.WithCancel(context.Background())
	mu.Lock()
	if cancel != nil {
		cancel()
	}
	cancel = c
	mu.Unlock()
	defer c()

	w := &lineWriter{l: l}
	o := session.FlowOptions{
		Out:        ui.NewPrinterMode(w, false),
		STUN:       stun.DefaultServers,
		Timing:     session.DefaultTiming(),
		UserAgent:  "postqpn-android/" + version,
		NoStatus:   true, // no local status socket on a phone
		PrintPings: true,
		NoTunnel:   vpn == nil,
		NoPortMap:  true, // phones are rarely behind a router they could ask
		WantExit:   vpn != nil && allTraffic,
	}
	if vpn != nil {
		o.NewTunnel = func() (*session.TunnelOptions, error) { return androidTunnel(vpn) }
	}
	err := session.RunJoin(ctx, o, invite)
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
