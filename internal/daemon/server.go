// SPDX-License-Identifier: MIT

package daemon

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/netip"
	"sync"
	"sync/atomic"
	"time"

	"github.com/PacifAIst/postqpn/internal/bundle"
	"github.com/PacifAIst/postqpn/internal/overlay"
	"github.com/PacifAIst/postqpn/internal/relay"
	"github.com/PacifAIst/postqpn/internal/session"
	"github.com/PacifAIst/postqpn/internal/ui"
)

// Config configures the daemon.
type Config struct {
	// Base is the template for every flow: Timing and UserAgent; tests
	// also set Loopback and NewTunnel. Dir is never used: invite files are
	// written by the CLI.
	Base session.FlowOptions
}

// Server is the daemon's request handler. It holds every running flow.
type Server struct {
	cfg   Config
	ctx   context.Context
	stop  context.CancelFunc
	mu    sync.Mutex
	flows []*flow
}

type flow struct {
	st   *session.Status
	done chan struct{}
}

// NewServer returns a daemon with no sessions.
func NewServer(cfg Config) *Server {
	ctx, cancel := context.WithCancel(context.Background())
	return &Server{cfg: cfg, ctx: ctx, stop: cancel}
}

// Serve accepts clients until l is closed.
func (s *Server) Serve(l net.Listener) error {
	for {
		c, err := l.Accept()
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return nil
			}
			return err
		}
		go s.handle(c)
	}
}

// Shutdown stops every session (keys erased, tunnels closed) and returns
// how many there were.
func (s *Server) Shutdown() int {
	n := s.downAll()
	s.stop()
	return n
}

// Sessions reports how many flows the daemon holds.
func (s *Server) Sessions() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.flows)
}

func (s *Server) add(f *flow) {
	s.mu.Lock()
	s.flows = append(s.flows, f)
	s.mu.Unlock()
}

func (s *Server) remove(f *flow) {
	s.mu.Lock()
	for i, g := range s.flows {
		if g == f {
			s.flows = append(s.flows[:i], s.flows[i+1:]...)
			break
		}
	}
	s.mu.Unlock()
}

func (s *Server) snapshot() []*flow {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]*flow(nil), s.flows...)
}

func (s *Server) texts() []string {
	var out []string
	for _, f := range s.snapshot() {
		out = append(out, f.st.Text())
	}
	return out
}

// downAll is `postqpn down`: every session stops (keys erased, tunnel
// closed), and the call returns once they have ended.
func (s *Server) downAll() int {
	fs := s.snapshot()
	for _, f := range fs {
		f.st.Down()
	}
	for _, f := range fs {
		select {
		case <-f.done:
		case <-time.After(15 * time.Second):
		}
	}
	return len(fs)
}

func (s *Server) handle(c net.Conn) {
	defer c.Close()
	r := bufio.NewReader(c)
	line, err := readLine(r)
	if err != nil {
		return
	}
	enc := json.NewEncoder(c)
	var req Request
	if err := decodeStrict(line, &req); err != nil {
		_ = enc.Encode(Event{Ev: "problem", What: "The daemon could not read the request.", Code: int(ui.CodeInternal)})
		return
	}
	switch req.Op {
	case "status":
		_ = enc.Encode(Event{Ev: "status", Texts: s.texts()})
	case "down":
		_ = enc.Encode(Event{Ev: "down", Count: s.downAll()})
	case "invite", "join":
		s.runFlow(c, r, req)
	default:
		_ = enc.Encode(Event{Ev: "problem", What: "The daemon does not know this request.", Code: int(ui.CodeUsage)})
	}
}

// flowOptions turns a request into flow options. It carries no paths.
func (s *Server) flowOptions(req Request) (session.FlowOptions, error) {
	o := s.cfg.Base
	n := req.Net
	if n == nil {
		n = &NetOptions{}
	}
	o.STUN, o.NoLAN, o.Port = n.STUN, n.NoLAN, n.Port
	o.NoTunnel = o.NoTunnel || n.NoTunnel
	o.NoPortMap = o.NoPortMap || n.NoPortMap
	o.OfferExit = n.OfferExit
	o.WantExit = n.WantExit
	o.Dir = "" // invite files are written by the CLI (DeliverInvite)
	if n.Overlay != "" {
		p, err := netip.ParsePrefix(n.Overlay)
		if err != nil || overlay.CheckForced(p) != nil || o.NoTunnel {
			return o, ui.Usage("--overlay must be a private IPv4 range (inside 10.0.0.0/8, 172.16.0.0/12 or 192.168.0.0/16) from /8 to /30, and needs the tunnel.")
		}
		o.Overlay = p
	}
	if n.Relay != "" || len(n.RelayKey) != 0 {
		addr, err := netip.ParseAddrPort(n.Relay)
		if err != nil || len(n.RelayKey) != relay.KeySize || req.Op != "invite" {
			return o, ui.Usage("--relay needs an address (HOST:PORT) and --relay-key-file, on invite only.")
		}
		o.Relay = &session.RelayConfig{Addr: addr, Key: relay.Key(n.RelayKey)}
	}
	switch req.Op {
	case "invite":
		ttl := time.Duration(req.TTL) * time.Second
		if ttl < time.Minute || ttl > bundle.MaxTTL {
			return o, ui.Usage("--expires must be between 1m and 60m.")
		}
		if req.Text && req.Folder != "" {
			return o, ui.Usage("Use either --text or --url, not both.")
		}
		o.TTL, o.Text, o.Folder = ttl, req.Text, req.Folder
		o.QR = !n.NoQR
	case "join":
		if len(req.Secret) != 32 || len(req.Frame) == 0 {
			return o, ui.BadCode
		}
		p := &session.Preloaded{Frame: req.Frame}
		copy(p.Secret[:], req.Secret)
		clear(req.Secret)
		o.Preloaded = p
	}
	return o, nil
}

func (s *Server) runFlow(c net.Conn, r *bufio.Reader, req Request) {
	out := newOutbox(c)
	defer out.close()
	o, err := s.flowOptions(req)
	if err != nil {
		out.send(problemEvent(err))
		return
	}
	ctx, cancel := context.WithCancel(s.ctx)
	defer cancel()

	o.Out = ui.NewPrinterMode(outText{out}, req.ASCII)
	inR, inW := io.Pipe()
	defer inR.Close()
	o.In = inR
	feed := make(chan string, 64) // lines the user typed; never blocks the reader below
	go func() {
		defer inW.Close()
		for l := range feed {
			if _, err := inW.Write([]byte(l + "\n")); err != nil {
				return
			}
		}
	}()

	st := &session.Status{}
	o.Status, o.NoStatus = st, true
	var detached atomic.Bool
	o.OnReady = func() {
		out.send(Event{Ev: "detached"})
		detached.Store(true)
		out.detach() // the session runs on; nobody reads its lines now
	}
	written := make(chan string, 1)
	o.DeliverInvite = func(name string, frame []byte) (string, error) {
		out.send(Event{Ev: "file", Name: name, Frame: frame})
		select {
		case e := <-written:
			if e != "" {
				return "", errors.New("the CLI could not write the invite file")
			}
			return name, nil
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}

	f := &flow{st: st, done: make(chan struct{})}
	s.add(f)
	defer func() {
		s.remove(f)
		close(f.done)
	}()

	go func() { // the CLI's further lines
		feed := feed
		defer func() {
			if feed != nil {
				close(feed)
			}
		}()
		for {
			line, err := readLine(r)
			var m Request
			if err != nil || decodeStrict(line, &m) != nil {
				if !detached.Load() {
					cancel() // the CLI went away (Ctrl+C) before the session was up
				}
				return
			}
			switch m.Op {
			case "line":
				if feed != nil {
					select {
					case feed <- m.Line:
					default:
					}
				}
			case "eof": // no more typed lines; keep reading (written, cancel, disconnect)
				if feed != nil {
					close(feed)
					feed = nil
				}
			case "written":
				select {
				case written <- m.Err:
				default:
				}
			case "cancel":
				cancel()
			default:
				cancel()
				return
			}
		}
	}()

	if req.Op == "invite" {
		err = session.RunInvite(ctx, o)
	} else {
		err = session.RunJoin(ctx, o, "")
	}
	if err != nil {
		out.send(problemEvent(err))
	} else {
		out.send(Event{Ev: "done"})
	}
}

func problemEvent(err error) Event {
	var p *ui.Problem
	if !errors.As(err, &p) {
		p = ui.Internal("in the daemon")
	}
	return Event{Ev: "problem", What: p.What, Do: p.Do, Code: int(p.Code)}
}

// outbox writes events to the client in order, from one goroutine, so a
// slow or stopped client never stalls a session: when the queue is full,
// output is dropped. After detach, nothing more is sent.
type outbox struct {
	mu       sync.Mutex
	ch       chan Event
	closed   bool
	detached bool
	done     chan struct{}
}

func newOutbox(c net.Conn) *outbox {
	b := &outbox{ch: make(chan Event, 1024), done: make(chan struct{})}
	go func() {
		defer close(b.done)
		enc := json.NewEncoder(c)
		for e := range b.ch {
			if enc.Encode(e) != nil {
				for range b.ch { // the client is gone: drain
				}
				return
			}
		}
	}()
	return b
}

func (b *outbox) send(e Event) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed || b.detached {
		return
	}
	select {
	case b.ch <- e:
	default:
	}
}

func (b *outbox) detach() {
	b.mu.Lock()
	b.detached = true
	b.mu.Unlock()
}

func (b *outbox) close() {
	b.mu.Lock()
	if !b.closed {
		b.closed = true
		close(b.ch)
	}
	b.mu.Unlock()
	<-b.done
}

// outText is the flow's printer output: each write becomes an "out" event.
type outText struct{ b *outbox }

func (w outText) Write(p []byte) (int, error) {
	w.b.send(Event{Ev: "out", Text: string(p)})
	return len(p), nil
}
