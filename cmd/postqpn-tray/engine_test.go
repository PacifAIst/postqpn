// SPDX-License-Identifier: MIT

package main

import (
	"context"
	"fmt"
	"image/color"
	"net/netip"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/PacifAIst/postqpn/internal/remember"
	"github.com/PacifAIst/postqpn/internal/session"
	"github.com/PacifAIst/postqpn/internal/ui"
)

// recorder is a View that keeps everything it is told.
type recorder struct {
	mu     sync.Mutex
	lines  []string
	states []State
	detail []string
	reply  string
	safety string
	ended  chan ui.Code
}

func newRecorder() *recorder { return &recorder{ended: make(chan ui.Code, 4)} }

func (r *recorder) Line(s string) { r.mu.Lock(); r.lines = append(r.lines, s); r.mu.Unlock() }
func (r *recorder) State(s State, d string) {
	r.mu.Lock()
	r.states = append(r.states, s)
	r.detail = append(r.detail, d)
	r.mu.Unlock()
}
func (r *recorder) Reply(c string)            { r.mu.Lock(); r.reply = c; r.mu.Unlock() }
func (r *recorder) Safety(n string)           { r.mu.Lock(); r.safety = n; r.mu.Unlock() }
func (r *recorder) Ended(c ui.Code, _ string) { r.ended <- c }
func (r *recorder) has(s State) bool          { r.mu.Lock(); defer r.mu.Unlock(); return contains(r.states, s) }
func contains(ss []State, s State) bool {
	for _, x := range ss {
		if x == s {
			return true
		}
	}
	return false
}
func (r *recorder) count(s State) (n int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, x := range r.states {
		if x == s {
			n++
		}
	}
	return
}

func remembered(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	s := &remember.Server{ID: remember.ID{1}, Addr: netip.MustParseAddrPort("203.0.113.5:51900"), Created: time.Now()}
	if err := remember.SaveServer(dir, s); err != nil {
		t.Fatal(err)
	}
	return dir
}

// testEngine has flows that print lines and end with the given errors, and
// a clock that records the pauses instead of waiting.
type testEngine struct {
	*Engine
	mu     sync.Mutex
	pauses []time.Duration
	joins  int
	conns  int
}

func newTestEngine(v View, dir string, joinErr error, connect func(n int) (lines []string, err error)) *testEngine {
	te := &testEngine{Engine: NewEngine(v, dir, "test")}
	te.join = func(ctx context.Context, o session.FlowOptions, invite string) error {
		te.mu.Lock()
		te.joins++
		te.mu.Unlock()
		o.Out.OK("Tunnel up: 10.77.0.2 ↔ 10.77.0.1")
		return joinErr
	}
	te.connect = func(ctx context.Context, o session.FlowOptions, name string) error {
		te.mu.Lock()
		te.conns++
		n := te.conns
		te.mu.Unlock()
		lines, err := connect(n)
		for _, l := range lines {
			o.Out.Info("%s", l)
		}
		if err == errWaitCancel {
			<-ctx.Done()
			return ui.Interrupted
		}
		return err
	}
	te.after = func(d time.Duration) <-chan time.Time {
		te.mu.Lock()
		te.pauses = append(te.pauses, d)
		te.mu.Unlock()
		c := make(chan time.Time, 1)
		c <- time.Now()
		return c
	}
	return te
}

var errWaitCancel = fmt.Errorf("wait for cancel")

var lost = &ui.Problem{What: "The connection to the other device was lost.", Code: ui.CodeLost}

func waitEnded(t *testing.T, r *recorder) ui.Code {
	t.Helper()
	select {
	case c := <-r.ended:
		return c
	case <-time.After(5 * time.Second):
		t.Fatal("the engine did not end")
		return 0
	}
}

// A lost connection to a remembered server is retried with growing pauses
// (2, 4, 8 s …); a successful tunnel resets them; Disconnect ends it all.
func TestEngineReconnects(t *testing.T) {
	r := newRecorder()
	te := newTestEngine(r, remembered(t), lost, func(n int) ([]string, error) {
		switch n {
		case 1, 2:
			return nil, lost // the server does not answer yet
		case 3:
			return []string{"Tunnel up: 10.77.0.2 ↔ 10.77.0.1"}, lost // up, then lost again
		}
		return nil, errWaitCancel // up until Disconnect
	})
	if err := te.Join("see PQN1-AAAA.BBBB here", true, true); err != nil {
		t.Fatal(err)
	}
	if err := te.Join("PQN1-AAAA.BBBB", true, true); err != ErrRunning {
		t.Fatalf("a second Join while running: %v", err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		te.mu.Lock()
		n := te.conns
		te.mu.Unlock()
		if n >= 4 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("only %d reconnects", n)
		}
		time.Sleep(10 * time.Millisecond)
	}
	te.Stop()
	if c := waitEnded(t, r); c != ui.CodeInterrupted {
		t.Fatalf("ended with %d", c)
	}
	te.mu.Lock()
	defer te.mu.Unlock()
	// join lost → 2 s; connect 1 lost → 4 s; connect 2 lost → 8 s; connect 3
	// was up, so the count starts again → 2 s.
	want := []time.Duration{2 * time.Second, 4 * time.Second, 8 * time.Second, 2 * time.Second}
	if fmt.Sprint(te.pauses) != fmt.Sprint(want) {
		t.Fatalf("pauses %v, want %v", te.pauses, want)
	}
	if te.joins != 1 || !r.has(StateConnected) || r.count(StateReconnecting) != 4 {
		t.Fatalf("joins %d, states %v", te.joins, r.states)
	}
	if te.Running() {
		t.Fatal("still running after Stop")
	}
}

// Nothing is retried without a remembered server, after a clean end, after
// a usage error, or after Disconnect.
func TestEngineNoReconnect(t *testing.T) {
	for _, tc := range []struct {
		name string
		dir  func(t *testing.T) string
		err  error
		want ui.Code
	}{
		{"no remembered server", func(t *testing.T) string { return t.TempDir() }, lost, ui.CodeLost},
		{"clean end", remembered, nil, ui.CodeOK},
		{"usage", remembered, ui.Usage("bad"), ui.CodeUsage},
		{"interrupted", remembered, ui.Interrupted, ui.CodeInterrupted},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newRecorder()
			te := newTestEngine(r, tc.dir(t), tc.err, func(int) ([]string, error) { return nil, lost })
			if err := te.Join("PQN1-AAAA.BBBB", false, false); err != nil {
				t.Fatal(err)
			}
			if c := waitEnded(t, r); c != tc.want {
				t.Fatalf("ended with %d, want %d", c, tc.want)
			}
			if te.conns != 0 || len(te.pauses) != 0 {
				t.Fatalf("%d reconnects, pauses %v", te.conns, te.pauses)
			}
		})
	}
}

func TestEngineConnectNeedsRememberedServer(t *testing.T) {
	te := newTestEngine(newRecorder(), t.TempDir(), nil, nil)
	if err := te.Connect(true); err == nil || !strings.Contains(err.Error(), "no server is remembered") {
		t.Fatalf("Connect without a remembered server: %v", err)
	}
	if err := te.Join("hello, no code here", true, true); err == nil {
		t.Fatal("Join accepted text without an invite")
	}
}

func TestPauses(t *testing.T) {
	var got []string
	for n := 0; n < 8; n++ {
		got = append(got, pause(n).String())
	}
	if want := "[2s 4s 8s 16s 32s 1m0s 1m0s 1m0s]"; fmt.Sprint(got) != want {
		t.Fatalf("%v, want %s", got, want)
	}
}

// The headline follows the session's lines, as on the Android app.
func TestLines(t *testing.T) {
	r := newRecorder()
	w := &lineWriter{e: &Engine{view: r}}
	for _, l := range []string{
		"✔ Invite decrypted (expires in 9 minutes).\n",
		"  PQR1-abcDEF_123-x\n",
		"✔ Safety number: 123 456 (compare it with the other screen)\n",
		"… The connection goes through your relay.\n",
		"✔ Tunnel up: 10.77.0.2 ↔ 10.77.0.1\n",
		"partial line without newline",
	} {
		if _, err := w.Write([]byte(l)); err != nil {
			t.Fatal(err)
		}
	}
	w.flush()
	if r.reply != "PQR1-abcDEF_123-x" || r.safety != "123 456" || !w.up {
		t.Fatalf("reply %q safety %q up %v", r.reply, r.safety, w.up)
	}
	if fmt.Sprint(r.states) != fmt.Sprint([]State{StateReply, StateConnected}) || !strings.Contains(r.detail[1], "relay") {
		t.Fatalf("states %v details %q", r.states, r.detail)
	}
	if len(r.lines) != 6 || r.lines[5] != "partial line without newline" {
		t.Fatalf("lines %q", r.lines)
	}
}

// The CLI's bundle.FindCode semantics: from the prefix to the last code
// character (a wrapped code may span lines, so text is not cut at spaces).
func TestFindInvite(t *testing.T) {
	for in, want := range map[string]string{
		"PQN1-abc.DEF":                               "PQN1-abc.DEF",
		"Here: ```PQN1-abc_-x.ABC234```":             "PQN1-abc_-x.ABC234",
		"“PQN1-abc_-x.ABC234”.":                      "PQN1-abc_-x.ABC234",
		"open https://example.org/i/ab12#k=ABCDEF2 ": "https://example.org/i/ab12#k=ABCDEF2",
		"PQR1-reply":                                 "", // a reply code is not an invite
		"nothing":                                    "",
	} {
		if got := FindInvite(in); got != want {
			t.Errorf("FindInvite(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestUsage(t *testing.T) {
	path := filepath.Join(t.TempDir(), "usage.json")
	u := LoadUsage(path) // missing file: zero
	d1 := time.Date(2026, 12, 31, 23, 0, 0, 0, time.Local)
	u.Add(1500, d1)
	u.Add(500, d1)
	if err := u.Save(path); err != nil {
		t.Fatal(err)
	}
	u = LoadUsage(path)
	if u.Today(d1) != 2000 || u.ThisMonth(d1) != 2000 {
		t.Fatalf("%+v", u)
	}
	d2 := d1.Add(2 * time.Hour) // a new day and a new month
	if u.Today(d2) != 0 || u.ThisMonth(d2) != 0 {
		t.Fatal("old totals shown for a new day")
	}
	u.Add(7, d2)
	if u.DayBytes != 7 || u.MonthBytes != 7 {
		t.Fatalf("%+v", u)
	}
	for n, want := range map[uint64]string{0: "0 B", 999: "999 B", 1500: "1.5 kB", 2_340_000: "2.3 MB", 5e9: "5.0 GB"} {
		if got := HumanBytes(n); got != want {
			t.Errorf("HumanBytes(%d) = %q, want %q", n, got, want)
		}
	}
	if got := HumanRate(125_000); got != "1.0 Mbit/s" {
		t.Errorf("HumanRate = %q", got)
	}
}

// TestTrayIcon: the status dot at the bottom right is green when connected
// and red otherwise; the logo's centre is unchanged.
func TestTrayIcon(t *testing.T) {
	for _, tc := range []struct {
		connected bool
		dot       color.RGBA
	}{{true, dotGreen}, {false, dotRed}} {
		img := TrayIcon(108, tc.connected)
		if got := img.RGBAAt(82, 82); got != tc.dot {
			t.Fatalf("connected %v: dot %v, want %v", tc.connected, got, tc.dot)
		}
		if got := img.RGBAAt(50, 50); got != Logo(108, tc.connected).RGBAAt(50, 50) {
			t.Fatalf("connected %v: the logo's centre changed to %v", tc.connected, got)
		}
	}
}

func TestLogo(t *testing.T) {
	for _, connected := range []bool{true, false} {
		img := Logo(64, connected)
		if img.Bounds().Dx() != 64 || img.RGBAAt(0, 0).A != 0 {
			t.Fatal("the corner must be transparent")
		}
		centre := img.RGBAAt(30, 30) // (50, 50) of 108 units: the centre dot
		accent := teal
		if !connected {
			accent = mist
		}
		if centre != accent {
			t.Fatalf("connected %v: centre %v, want %v", connected, centre, accent)
		}
		bg := img.RGBAAt(5, 32) // left edge, inside the square
		want := navy
		if !connected {
			want = slate
		}
		if bg != want {
			t.Fatalf("connected %v: background %v, want %v", connected, bg, want)
		}
	}
	_ = color.RGBA{}
}
