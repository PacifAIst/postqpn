// SPDX-License-Identifier: MIT

package daemon

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"sync"
	"time"

	"github.com/PacifAIst/postqpn/internal/control"
	"github.com/PacifAIst/postqpn/internal/ui"
)

// IO connects one invite or join to the CLI.
type IO struct {
	Stdout    io.Writer                             // the daemon's lines, printed as they come
	Stdin     io.Reader                             // invite: what the user types (the reply code)
	WriteFile func(name string, frame []byte) error // invite file mode: the CLI writes the file
	Out       *ui.Printer                           // the CLI's own lines (the detach line)
}

// dial connects, mapping transport errors to plain-English problems.
func dial(path string) (net.Conn, error) {
	c, err := control.Dial(path)
	switch {
	case err == nil:
		return c, nil
	case errors.Is(err, control.ErrDenied):
		return nil, ui.DaemonDenied
	default:
		return nil, ui.DaemonNotRunning
	}
}

// Run sends an invite or join to the daemon and relays it until the
// session is up (the daemon keeps it running) or the flow ends. It returns
// nil when the session is up, or a *ui.Problem.
func Run(ctx context.Context, path string, req Request, cio IO) error {
	c, err := dial(path)
	if err != nil {
		return err
	}
	defer c.Close()
	var wmu sync.Mutex
	enc := json.NewEncoder(c)
	send := func(m Request) error {
		wmu.Lock()
		defer wmu.Unlock()
		return enc.Encode(m)
	}
	if err := send(req); err != nil {
		return ui.DaemonNotRunning
	}
	if req.Op == "invite" && cio.Stdin != nil {
		go func() {
			sc := bufio.NewScanner(cio.Stdin)
			sc.Buffer(make([]byte, 4096), 64<<10)
			for sc.Scan() {
				if send(Request{Op: "line", Line: sc.Text()}) != nil {
					return
				}
			}
			_ = send(Request{Op: "eof"})
		}()
	}
	events := make(chan Event, 16)
	broken := make(chan struct{})
	go func() {
		defer close(broken)
		r := bufio.NewReader(c)
		for {
			line, err := readLine(r)
			if err != nil {
				return
			}
			var e Event
			if json.Unmarshal(line, &e) != nil {
				return
			}
			events <- e
		}
	}()

	var stopping <-chan time.Time // after Ctrl+C: how long to wait for the daemon's last word
	done := ctx.Done()
	for {
		select {
		case <-done:
			_ = send(Request{Op: "cancel"})
			done = nil
			stopping = time.After(5 * time.Second)
		case <-stopping:
			return ui.Interrupted
		case <-broken:
			if stopping != nil {
				return ui.Interrupted
			}
			return ui.Internal("talking to the daemon (the connection closed)")
		case e := <-events:
			switch e.Ev {
			case "out":
				_, _ = io.WriteString(cio.Stdout, e.Text)
			case "file":
				msg := ""
				if cio.WriteFile == nil {
					msg = "failed"
				} else if err := cio.WriteFile(e.Name, e.Frame); err != nil {
					msg = "failed" // the reason stays on this side: the daemon gets no paths
				}
				_ = send(Request{Op: "written", Err: msg})
			case "detached":
				if cio.Out != nil {
					cio.Out.OK(`PostQPN keeps this session running in the background: "postqpn status" shows it, "postqpn down" stops it.`)
				}
				return nil
			case "problem":
				return &ui.Problem{What: e.What, Do: e.Do, Code: ui.Code(e.Code)}
			case "done":
				return nil
			}
		}
	}
}

// query sends one request and returns the daemon's single answer.
func query(path string, req Request) (Event, error) {
	c, err := dial(path)
	if err != nil {
		return Event{}, err
	}
	defer c.Close()
	if err := json.NewEncoder(c).Encode(req); err != nil {
		return Event{}, ui.DaemonNotRunning
	}
	_ = c.SetReadDeadline(time.Now().Add(30 * time.Second))
	line, err := readLine(bufio.NewReader(c))
	if err != nil {
		return Event{}, ui.Internal("talking to the daemon")
	}
	var e Event
	if err := json.Unmarshal(line, &e); err != nil {
		return Event{}, ui.Internal("talking to the daemon")
	}
	if e.Ev == "problem" {
		return e, &ui.Problem{What: e.What, Do: e.Do, Code: ui.Code(e.Code)}
	}
	return e, nil
}

// Status returns one status text per session the daemon holds.
func Status(path string) ([]string, error) {
	e, err := query(path, Request{Op: "status"})
	return e.Texts, err
}

// Down stops every session in the daemon (keys erased, tunnels closed)
// and returns how many it stopped.
func Down(path string) (int, error) {
	e, err := query(path, Request{Op: "down"})
	return e.Count, err
}
