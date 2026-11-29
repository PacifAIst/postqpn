// SPDX-License-Identifier: MIT

package session

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/PacifAIst/postqpn/internal/pqkex"
	"github.com/PacifAIst/postqpn/internal/remember"
	"github.com/PacifAIst/postqpn/internal/ui"
)

// rememberPair pairs A (inviter, the server) and B (the joiner) with
// in-memory tunnels; remA and remB set --remember on each side.
func rememberPair(t *testing.T, dirA, dirB string, remA, remB bool) (string, string) {
	t.Helper()
	ta, _ := MemTunnel("a")
	tb, _ := MemTunnel("b")
	var outA, outB syncBuffer
	done := func(s Snapshot) bool { return s.Tunnel == "up" && s.Pongs >= 2 }
	sa, sb := pairInProcess(t, SelftestTiming(),
		Config{Until: done, Tunnel: ta, Remember: remA, RememberDir: dirA, Out: ui.NewPrinter(&outA)},
		Config{Tunnel: tb, Remember: remB, RememberDir: dirB, Out: ui.NewPrinter(&outB)})
	errA, errB := runBoth(sa, sb)
	if errA != nil || !errors.Is(errB, ui.PeerClosed) {
		t.Fatalf("A: %v, B: %v\n%s\n%s", errA, errB, outA.String(), outB.String())
	}
	return outA.String(), outB.String()
}

// TestRememberNeedsBoth: one side alone stores nothing; the default
// (neither) stores nothing either.
func TestRememberNeedsBoth(t *testing.T) {
	for _, c := range []struct{ a, b bool }{{true, false}, {false, true}, {false, false}} {
		dirA, dirB := t.TempDir(), t.TempDir()
		_, outB := rememberPair(t, dirA, dirB, c.a, c.b)
		ds, _ := remember.Devices(dirA)
		ss, _ := remember.Servers(dirB)
		if len(ds) != 0 || len(ss) != 0 {
			t.Fatalf("A %v, B %v: stored %d devices and %d servers", c.a, c.b, len(ds), len(ss))
		}
		if c.b && !strings.Contains(outB, "was not started with --remember") {
			t.Fatalf("B asked to remember and was not told why nothing was stored:\n%s", outB)
		}
	}
}

func freeUDPPort(t *testing.T) uint16 {
	t.Helper()
	c, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	return uint16(c.LocalAddr().(*net.UDPAddr).Port)
}

func memFlow(out *ui.Printer, dir string) FlowOptions {
	return FlowOptions{
		Out: out, Loopback: true, Timing: SelftestTiming(), NoStatus: true, RememberDir: dir,
		NewTunnel: func() (*TunnelOptions, error) { t, _ := MemTunnel("mem"); return t, nil },
	}
}

// TestRememberReconnect: with --remember on both sides the pairing stores
// one record each; the client then reconnects twice without codes, the
// stored key changes each time, and a copy of the first record is refused
// once the real device has used its new key.
func TestRememberReconnect(t *testing.T) {
	dirA, dirB := t.TempDir(), t.TempDir()
	outA, outB := rememberPair(t, dirA, dirB, true, true)
	ds, _ := remember.Devices(dirA)
	ss, _ := remember.Servers(dirB)
	if len(ds) != 1 || len(ss) != 1 || ds[0].Cur != ss[0].Key || ds[0].ID != ss[0].ID {
		t.Fatalf("records: %d devices, %d servers\n%s\n%s", len(ds), len(ss), outA, outB)
	}
	if ss[0].Addr.Port() != remember.DefaultPort || !strings.Contains(outB, "This server is remembered") ||
		!strings.Contains(outA, "The other device is remembered (device "+ds[0].Short()) {
		t.Fatalf("addr %v\n%s\n%s", ss[0].Addr, outA, outB)
	}
	first := *ss[0] // a copy of the client's first record

	port := freeUDPPort(t)
	ss[0].Addr = netip.AddrPortFrom(netip.MustParseAddr("127.0.0.1"), port)
	if err := remember.SaveServer(dirB, ss[0]); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	var outS syncBuffer
	served := make(chan error, 1)
	go func() {
		served <- RunServe(ctx, ServeOptions{Flow: memFlow(ui.NewPrinter(&outS), dirA), Port: port, Dir: dirA})
	}()
	defer func() {
		cancel()
		<-served
	}()
	time.Sleep(100 * time.Millisecond) // the server's port is open

	connect := func(dir string) (string, error) {
		var out syncBuffer
		o := memFlow(ui.NewPrinter(&out), dir)
		o.ExitAfter = 3
		err := RunConnect(context.Background(), o, "")
		return out.String(), err
	}
	next := []remember.Key{first.Key} // the client's new key after each reconnect
	for i := 1; i <= 2; i++ {
		out, err := connect(dirB)
		if err != nil {
			t.Fatalf("reconnect %d: %v\n%s\nserver:\n%s", i, err, out, outS.String())
		}
		if !strings.Contains(out, "no codes needed") || !strings.Contains(out, "Post-quantum key established") {
			t.Fatalf("reconnect %d:\n%s", i, out)
		}
		s, _, _ := remember.FindServer(dirB, "")
		if s.Next == nil || *s.Next == next[len(next)-1] {
			t.Fatalf("reconnect %d: the client derived no new key", i)
		}
		if s.Key != next[len(next)-1] {
			t.Fatalf("reconnect %d: the key this reconnect used is not the client's confirmed key", i)
		}
		next = append(next, *s.Next)
		time.Sleep(200 * time.Millisecond) // the server's session ends and saves its successor
		d, _ := remember.LoadDevice(dirA, first.ID)
		if k, st := d.Classify(remember.TagOf(s.Next)); st != remember.KeyCurrent || *k != *s.Next {
			t.Fatalf("reconnect %d: the server does not accept the client's new key", i)
		}
	}
	d, _ := remember.LoadDevice(dirA, first.ID)
	if d.Cur != next[1] {
		t.Fatal("after the second reconnect, the key derived at the first one must be the confirmed key")
	}

	// A copy of the first record (its key replaced twice since) is refused.
	old := t.TempDir()
	first.Addr = netip.AddrPortFrom(netip.MustParseAddr("127.0.0.1"), port)
	if err := remember.SaveServer(old, &first); err != nil {
		t.Fatal(err)
	}
	resumeTimeout = 2 * time.Second
	defer func() { resumeTimeout = 10 * time.Second }()
	out, err := connect(old)
	var p *ui.Problem
	if !errors.As(err, &p) || p.Code != ui.CodeNoPath || !strings.Contains(p.What, "did not answer") {
		t.Fatalf("the old copy: %v\n%s", err, out)
	}
	if !strings.Contains(outS.String(), "do not open: an old copy") {
		t.Fatalf("the server did not report the old copy:\n%s", outS.String())
	}
}

// TestRememberLostWindowNoLockout reproduces the lockout found while
// preparing the paper: when the reconnecting client is the pump responder
// R, it installs epoch 1, and derives its next key, half a round trip
// before the server. Here everything the client sends from that moment on
// is lost (PUMP_DONE included), so the server never installs epoch 1 and
// never derives the key. Before the fix the client had already replaced
// its key and every later reconnect went unanswered. Now it keeps the
// confirmed key beside the new one and falls back to it.
func TestRememberLostWindowNoLockout(t *testing.T) {
	dirA, dirB := t.TempDir(), t.TempDir()
	rememberPair(t, dirA, dirB, true, true)
	ss, _ := remember.Servers(dirB)
	port := freeUDPPort(t)
	ss[0].Addr = netip.AddrPortFrom(netip.MustParseAddr("127.0.0.1"), port)
	if err := remember.SaveServer(dirB, ss[0]); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	var outS syncBuffer
	served := make(chan error, 1)
	go func() {
		served <- RunServe(ctx, ServeOptions{Flow: memFlow(ui.NewPrinter(&outS), dirA), Port: port, Dir: dirA})
	}()
	defer func() {
		cancel()
		<-served
	}()
	time.Sleep(100 * time.Millisecond)

	var drop, lost atomic.Bool
	testConnectConfig = func(c *Config) {
		c.dropOut = func([]byte) bool { return drop.Load() }
		c.afterInstall = func(s *Session, epoch uint64) {
			if epoch == 1 && s.pump.Role() == pqkex.Responder {
				drop.Store(true) // from here on, nothing the client sends arrives
				lost.Store(true)
			}
		}
	}
	defer func() { testConnectConfig = nil }()
	connect := func(timeout time.Duration) (string, error) {
		var out syncBuffer
		o := memFlow(ui.NewPrinter(&out), dirB)
		o.ExitAfter = 3
		c, stop := context.WithTimeout(context.Background(), timeout)
		defer stop()
		err := RunConnect(c, o, "")
		return out.String(), err
	}
	// The pump roles follow from fresh WireGuard keys: reconnect until the
	// client is R (each attempt as I is an ordinary, complete reconnect).
	for i := 0; i < 16 && !lost.Load(); i++ {
		drop.Store(false)
		if out, err := connect(4 * time.Second); err != nil && !lost.Load() {
			t.Fatalf("reconnect %d: %v\n%s\nserver:\n%s", i, err, out, outS.String())
		}
	}
	if !lost.Load() {
		t.Fatal("the client was never the pump responder in 16 reconnects")
	}
	testConnectConfig = nil
	drop.Store(false)
	s, _, _ := remember.FindServer(dirB, "")
	d, _ := remember.LoadDevice(dirA, s.ID)
	if s.Next == nil {
		t.Fatal("the client did not derive its next key")
	}
	if _, st := d.Classify(remember.TagOf(s.Next)); st != remember.KeyUnknown {
		t.Fatal("the server derived the client's next key although it never installed epoch 1")
	}

	out, err := connect(15 * time.Second)
	if err != nil {
		t.Fatalf("after the lost window the device is locked out: %v\n%s\nserver:\n%s", err, out, outS.String())
	}
	s, _, _ = remember.FindServer(dirB, "")
	time.Sleep(200 * time.Millisecond)
	d, _ = remember.LoadDevice(dirA, s.ID)
	if s.Key != d.Cur || s.Next == nil {
		t.Fatal("after the fallback the client's confirmed key must be the server's, with a new successor")
	}
	if _, st := d.Classify(remember.TagOf(s.Next)); st != remember.KeyCurrent {
		t.Fatal("the server does not accept the new successor")
	}
}

// TestConnectWithoutRecord: a clear message, no network activity.
func TestConnectWithoutRecord(t *testing.T) {
	err := RunConnect(context.Background(), memFlow(ui.NewPrinter(nil), t.TempDir()), "")
	var p *ui.Problem
	if !errors.As(err, &p) || !strings.Contains(p.What, "No server is remembered") {
		t.Fatalf("%v", err)
	}
}
