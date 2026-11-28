// SPDX-License-Identifier: MIT

package session

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"strings"
	"testing"
	"time"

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
	keys := []remember.Key{first.Key}
	for i := 1; i <= 2; i++ {
		out, err := connect(dirB)
		if err != nil {
			t.Fatalf("reconnect %d: %v\n%s\nserver:\n%s", i, err, out, outS.String())
		}
		if !strings.Contains(out, "no codes needed") || !strings.Contains(out, "Post-quantum key established") {
			t.Fatalf("reconnect %d:\n%s", i, out)
		}
		s, _, _ := remember.FindServer(dirB, "")
		if s.Key == keys[len(keys)-1] {
			t.Fatalf("reconnect %d: the client's key did not change", i)
		}
		keys = append(keys, s.Key)
		time.Sleep(200 * time.Millisecond) // the server's session ends and saves its pending key
		d, _ := remember.LoadDevice(dirA, first.ID)
		if d.Pending == nil || *d.Pending != s.Key {
			t.Fatalf("reconnect %d: the server's pending key is not the client's new key", i)
		}
	}
	d, _ := remember.LoadDevice(dirA, first.ID)
	if d.Cur != keys[1] {
		t.Fatal("after the second reconnect, the key of the first one must be the confirmed key")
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

// TestConnectWithoutRecord: a clear message, no network activity.
func TestConnectWithoutRecord(t *testing.T) {
	err := RunConnect(context.Background(), memFlow(ui.NewPrinter(nil), t.TempDir()), "")
	var p *ui.Problem
	if !errors.As(err, &p) || !strings.Contains(p.What, "No server is remembered") {
		t.Fatalf("%v", err)
	}
}
