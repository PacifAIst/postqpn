// SPDX-License-Identifier: MIT

package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/PacifAIst/postqpn/internal/bundle"
	"github.com/PacifAIst/postqpn/internal/remember"
	"github.com/PacifAIst/postqpn/internal/session"
	"github.com/PacifAIst/postqpn/internal/stun"
	"github.com/PacifAIst/postqpn/internal/ui"
)

// The engine runs one session at a time with the same Go code as the
// command line (session.RunJoin, session.RunConnect) and tells the window
// what happens. Like the Android app (TunnelService), it reconnects by
// itself to the remembered server when a session ends without the user
// asking, with pauses from 2 s to 60 s, until Disconnect.

// State is what the window shows as the headline.
type State int

const (
	StateIdle State = iota
	StateConnecting
	StateReply // the reply code is waiting to be sent back
	StateConnected
	StateReconnecting
)

func (s State) String() string {
	switch s {
	case StateConnecting:
		return "Connecting…"
	case StateReply:
		return "Send the reply code back"
	case StateConnected:
		return "Connected"
	case StateReconnecting:
		return "Reconnecting…"
	}
	return "Not connected"
}

// View receives the engine's events, from background goroutines.
type View interface {
	Line(text string)                  // a line of the session's output, as the CLI prints it
	State(s State, detail string)      // the headline changed
	Reply(code string)                 // the reply code to send back to the inviter
	Safety(number string)              // the safety number to compare
	Ended(code ui.Code, detail string) // no session runs any more (and none will by itself)
}

// Exit codes after which reconnecting cannot help (internal/ui).
func reconnectable(c ui.Code) bool {
	return c != ui.CodeOK && c != ui.CodeUsage && c != ui.CodeInterrupted
}

const (
	firstPause = 2 * time.Second
	maxPause   = 60 * time.Second
)

// pause is the wait before reconnect attempt n+1 (n failed attempts so far).
func pause(failures int) time.Duration {
	return min(maxPause, firstPause<<min(failures, 5))
}

// flowFunc runs one flow (join or connect) with the given options.
type flowFunc func(ctx context.Context, o session.FlowOptions) error

// Engine runs the sessions. The zero value is not usable: use NewEngine.
type Engine struct {
	view    View
	dir     string // remembered servers (remember.DefaultDir, shared with the CLI)
	version string

	// Tests replace these.
	join    func(ctx context.Context, o session.FlowOptions, invite string) error
	connect func(ctx context.Context, o session.FlowOptions, name string) error
	after   func(d time.Duration) <-chan time.Time
	// counters replaces the session's byte counters in a demo build
	// (demo_windows.go, go build -tags demo); nil otherwise.
	counters func() (rx, tx uint64, ok bool)

	mu       sync.Mutex
	running  bool
	userStop bool
	cancel   context.CancelFunc
	stopped  chan struct{} // closed by Stop: ends a pending reconnect pause
	done     chan struct{} // closed when the loop has ended
	status   *session.Status
}

// NewEngine returns an engine that reports to view and keeps remembered
// servers in dir ("" for the system default, the same folder as the CLI's).
func NewEngine(view View, dir, version string) *Engine {
	if dir == "" {
		dir = remember.DefaultDir()
	}
	return &Engine{
		view: view, dir: dir, version: version,
		join: session.RunJoin, connect: session.RunConnect, after: time.After,
	}
}

// ErrRunning: a session (or a reconnect) is already running.
var ErrRunning = errors.New("a connection is already running: disconnect first")

// Join pairs with an invite (a PQN1-… code or an invite link, also inside
// other text) and runs the session. exit asks the other device to carry all
// traffic (if it offers it); remember stores the pairing (if it allows it).
func (e *Engine) Join(invite string, exit, remember bool) error {
	code := FindInvite(invite)
	if code == "" {
		return errors.New("copy the invite code (PQN1-…) or link from your messenger first")
	}
	return e.start(exit, func(ctx context.Context, o session.FlowOptions) error {
		o.Remember = remember
		return e.join(ctx, o, code)
	})
}

// Connect reconnects to the remembered server, without codes.
func (e *Engine) Connect(exit bool) error {
	if e.Remembered() == "" {
		return errors.New("no server is remembered: pair with an invite first")
	}
	return e.start(exit, e.connectFlow())
}

func (e *Engine) connectFlow() flowFunc {
	return func(ctx context.Context, o session.FlowOptions) error {
		return e.connect(ctx, o, e.Remembered())
	}
}

func (e *Engine) start(exit bool, first flowFunc) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.running {
		return ErrRunning
	}
	e.running, e.userStop = true, false
	e.stopped = make(chan struct{})
	e.done = make(chan struct{})
	go e.loop(exit, first, e.stopped, e.done)
	return nil
}

// Stop is Disconnect: it ends the session (the other device is told, the
// keys are erased) and any pending reconnect.
func (e *Engine) Stop() {
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.running || e.userStop {
		return
	}
	e.userStop = true
	close(e.stopped)
	if e.cancel != nil {
		e.cancel()
	}
}

// Wait blocks until no session runs, at most d; it reports whether it ended.
// Quit uses it so that routes and DNS settings are restored before exiting.
func (e *Engine) Wait(d time.Duration) bool {
	e.mu.Lock()
	done := e.done
	e.mu.Unlock()
	if done == nil {
		return true
	}
	select {
	case <-done:
		return true
	case <-time.After(d):
		return false
	}
}

// Running reports whether a session or a reconnect is under way.
func (e *Engine) Running() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.running
}

// Remembered is the newest remembered server's name, or "".
func (e *Engine) Remembered() string {
	ss, err := remember.Servers(e.dir)
	if err != nil || len(ss) == 0 {
		return ""
	}
	return ss[len(ss)-1].Name()
}

// Forget removes the remembered servers.
func (e *Engine) Forget() {
	ss, _ := remember.Servers(e.dir)
	for _, s := range ss {
		_, _ = remember.Forget(e.dir, s.Name())
	}
}

// Counters are the running tunnel's received and sent bytes.
func (e *Engine) Counters() (rx, tx uint64, ok bool) {
	if e.counters != nil {
		return e.counters()
	}
	e.mu.Lock()
	st := e.status
	e.mu.Unlock()
	if st == nil {
		return 0, 0, false
	}
	snap, ok := st.Snapshot()
	return snap.TunnelRx, snap.TunnelTx, ok
}

// Details is the running session's `postqpn status` text.
func (e *Engine) Details() string {
	e.mu.Lock()
	st := e.status
	e.mu.Unlock()
	if st == nil {
		return ""
	}
	return st.Text()
}

func (e *Engine) loop(exit bool, flow flowFunc, stopped, done chan struct{}) {
	defer close(done)
	failures := 0
	for {
		up, code, detail := e.runOnce(exit, flow)
		if up {
			failures = 0
		}
		e.mu.Lock()
		userStop := e.userStop
		e.mu.Unlock()
		if userStop || !reconnectable(code) || e.Remembered() == "" {
			e.finish(code, detail)
			return
		}
		wait := pause(failures)
		failures++
		why := detail
		if why == "" {
			why = fmt.Sprintf("exit code %d", code)
		}
		e.view.State(StateReconnecting, fmt.Sprintf("The connection ended (%s). Reconnecting to the remembered server in %d s…", why, int(wait/time.Second)))
		select {
		case <-e.after(wait):
		case <-stopped:
			e.finish(ui.CodeInterrupted, "")
			return
		}
		flow = e.connectFlow()
	}
}

func (e *Engine) finish(code ui.Code, detail string) {
	e.mu.Lock()
	e.running, e.cancel, e.status = false, nil, nil
	e.mu.Unlock()
	e.view.Ended(code, detail)
}

// runOnce runs one flow to its end: whether the tunnel came up, the exit
// code and the problem's text.
func (e *Engine) runOnce(exit bool, flow flowFunc) (bool, ui.Code, string) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	st := &session.Status{}
	e.mu.Lock()
	if e.userStop {
		e.mu.Unlock()
		return false, ui.CodeInterrupted, ""
	}
	e.cancel, e.status = cancel, st
	e.mu.Unlock()

	e.view.State(StateConnecting, "")
	w := &lineWriter{e: e}
	o := session.FlowOptions{
		Out:       ui.NewPrinterMode(w, false),
		STUN:      stun.DefaultServers,
		Timing:    session.DefaultTiming(),
		UserAgent: "postqpn-tray/" + e.version,
		NoStatus:  true, // the window shows the status; no local status socket
		WantExit:  exit,
		Status:    st,
		// Remembered servers in the CLI's folder: run.bat and the tray share them.
		RememberDir: e.dir,
	}
	err := flow(ctx, o)
	w.flush()
	code, detail := result(err)
	return w.up, code, detail
}

// result turns a flow's error into an exit code and the text to show.
func result(err error) (ui.Code, string) {
	if err == nil {
		return ui.CodeOK, ""
	}
	var p *ui.Problem
	if errors.As(err, &p) {
		text := p.What
		if p.Do != "" {
			text += " " + p.Do
		}
		return p.Code, text
	}
	return ui.CodeInternal, err.Error()
}

var (
	replyCode = regexp.MustCompile(`PQR1-[A-Za-z0-9_-]+`)
	safetyNum = regexp.MustCompile(`Safety number: (\d{3} \d{3})`)
)

// lineWriter turns the printer's output into View calls, one per line, and
// reads the headline from the lines, as the Android app does (MainActivity
// onLine).
type lineWriter struct {
	e        *Engine
	mu       sync.Mutex
	buf      bytes.Buffer
	up       bool
	viaRelay bool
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
	v := w.e.view
	v.Line(line)
	if m := replyCode.FindString(line); m != "" {
		v.Reply(m)
	}
	if m := safetyNum.FindStringSubmatch(line); m != nil {
		v.Safety(m[1])
	}
	switch {
	// Short texts: the panel's status card has room for one or two lines.
	case strings.Contains(line, "Invite decrypted"):
		v.State(StateReply, "Reply code copied: send it to the other device.")
	case strings.Contains(line, "no codes needed"):
		v.State(StateConnecting, "Known server: no codes needed.")
	case strings.Contains(line, "goes through your relay"):
		w.viaRelay = true
	case strings.Contains(line, "Tunnel up"):
		w.up = true
		detail := "Private tunnel is up."
		if w.viaRelay {
			detail = "Connected through your relay."
		}
		v.State(StateConnected, detail)
	case strings.Contains(line, "All internet traffic of this device goes through"):
		v.State(StateConnected, "All traffic goes through your server.")
	case strings.Contains(line, "does not offer to be an exit node"):
		v.State(StateConnected, "Private tunnel only: the server is no exit.")
	}
}

// FindInvite finds the invite code or link in pasted text (messengers add
// words and formatting around it) with the CLI's own bundle.FindCode, or
// returns "" if the text holds none. The join flow still parses it
// strictly.
func FindInvite(s string) string {
	code := bundle.FindCode(strings.TrimSpace(s))
	for _, p := range []string{bundle.InviteTextPrefix, "https://", "http://"} {
		if strings.HasPrefix(code, p) {
			return code
		}
	}
	return ""
}
