// SPDX-License-Identifier: MIT

package main

import (
	"bytes"
	"context"
	"io"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/PacifAIst/postqpn/internal/remember"
	"github.com/PacifAIst/postqpn/internal/ui"
)

// TestCLIRemember: invite and join with --remember store one record each;
// postqpn serve and postqpn connect then reconnect without codes;
// devices lists both sides; forget removes them.
func TestCLIRemember(t *testing.T) {
	isolateStatusDir(t)
	dirA, dirB := t.TempDir(), t.TempDir()
	common := append(append([]string{}, loopbackArgs...), "--remember", "--state-dir", dirB)
	a, b, ca, cb := pairProcesses(t, common, []string{"--text", "--state-dir", dirA}, func(s string) string { return s })
	checkPair(t, a, b, ca, cb)
	if !strings.Contains(a, "The other device is remembered") || !strings.Contains(b, "This server is remembered") {
		t.Fatalf("records not announced\n--- inviter\n%s\n--- joiner\n%s", a, b)
	}

	// The server's reconnect port: a free one instead of 51900.
	c, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	port := uint16(c.LocalAddr().(*net.UDPAddr).Port)
	c.Close()
	srv, _, err := remember.FindServer(dirB, "")
	if err != nil || srv == nil {
		t.Fatalf("no server record: %v", err)
	}
	srv.Addr = netip.AddrPortFrom(netip.MustParseAddr("127.0.0.1"), port)
	if err := remember.SaveServer(dirB, srv); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	var outS syncBuffer
	served := make(chan error, 1)
	go func() {
		served <- cmdServe(ctx, []string{"--loopback", "--no-tunnel", "--port", strconv.Itoa(int(port)), "--state-dir", dirA}, ui.NewPrinter(&outS))
	}()
	defer func() {
		cancel()
		<-served
	}()
	time.Sleep(100 * time.Millisecond)

	var out, errOut syncBuffer
	code := run([]string{"connect", "--loopback", "--no-stun", "--no-tunnel", "--exit-after-pings", "3", "--state-dir", dirB}, strings.NewReader(""), &out, &errOut)
	if code != ui.CodeOK || !strings.Contains(out.String(), "no codes needed") || !strings.Contains(out.String(), "Encrypted ping") {
		t.Fatalf("connect: code %d\n%s%s\n--- serve\n%s", code, out.String(), errOut.String(), outS.String())
	}

	var list bytes.Buffer
	if c := run([]string{"devices", "--state-dir", dirA}, nil, &list, io.Discard); c != 0 || !strings.Contains(list.String(), "Remembered devices") {
		t.Fatalf("devices on the server: %d\n%s", c, list.String())
	}
	ds, _ := remember.Devices(dirA)
	if len(ds) != 1 {
		t.Fatalf("%d devices", len(ds))
	}
	list.Reset()
	if c := run([]string{"devices", "--state-dir", dirB}, nil, &list, io.Discard); c != 0 || !strings.Contains(list.String(), "127.0.0.1") {
		t.Fatalf("devices on the client: %d\n%s", c, list.String())
	}
	if c := run([]string{"forget", "--state-dir", dirA, ds[0].Short()}, nil, io.Discard, io.Discard); c != 0 {
		t.Fatalf("forget the device: %d", c)
	}
	if c := run([]string{"forget", "--state-dir", dirB, "127.0.0.1"}, nil, io.Discard, io.Discard); c != 0 {
		t.Fatalf("forget the server: %d", c)
	}
	if c := run([]string{"forget", "--state-dir", dirB, "127.0.0.1"}, nil, io.Discard, io.Discard); c != ui.CodeUsage {
		t.Fatalf("forgetting twice: %d", c)
	}
}
