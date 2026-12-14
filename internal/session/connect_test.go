// SPDX-License-Identifier: MIT

package session

import (
	"context"
	"net"
	"net/netip"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/PacifAIst/postqpn/internal/remember"
	"github.com/PacifAIst/postqpn/internal/ui"
)

// TestConnectSendsNoSTUN: reconnecting to a remembered server needs no
// network discovery. The server answers the address the RESUME came from,
// and the client offers no candidates, so STUN (up to 7.5 s per address
// family when a server does not answer, the usual case for IPv6 on mobile
// networks) only delayed every reconnect. Without the fix the client asks
// the STUN server below, which never answers, and connects seconds late.
func TestConnectSendsNoSTUN(t *testing.T) {
	dirA, dirB := t.TempDir(), t.TempDir()
	rememberPair(t, dirA, dirB, true, true)
	ss, _ := remember.Servers(dirB)
	if len(ss) != 1 {
		t.Fatalf("%d remembered servers", len(ss))
	}
	port := freeUDPPort(t)
	ss[0].Addr = netip.AddrPortFrom(netip.MustParseAddr("127.0.0.1"), port)
	if err := remember.SaveServer(dirB, ss[0]); err != nil {
		t.Fatal(err)
	}

	// A STUN server that counts requests and never answers.
	stunConn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer stunConn.Close()
	var asked atomic.Int64
	go func() {
		buf := make([]byte, 1500)
		for {
			if _, _, err := stunConn.ReadFromUDP(buf); err != nil {
				return
			}
			asked.Add(1)
		}
	}()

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

	var out syncBuffer
	o := memFlow(ui.NewPrinter(&out), dirB)
	o.Loopback = false // as on a real device: STUN is not skipped for loopback here
	o.NoPortMap = true
	o.STUN = []string{stunConn.LocalAddr().String()}
	o.ExitAfter = 3
	start := time.Now()
	if err := RunConnect(context.Background(), o, ""); err != nil {
		t.Fatalf("reconnect: %v\n%s\nserver:\n%s", err, out.String(), outS.String())
	}
	took := time.Since(start)
	if !strings.Contains(out.String(), "no codes needed") {
		t.Fatalf("not reconnected:\n%s", out.String())
	}
	if n := asked.Load(); n != 0 {
		t.Fatalf("the reconnect sent %d STUN requests (took %s); it needs none", n, took.Round(time.Millisecond))
	}
	if took > 5*time.Second {
		t.Fatalf("the reconnect took %s", took.Round(time.Millisecond))
	}
}
