// SPDX-License-Identifier: MIT

//go:build windows && demo

// A demo build for the website's and the store's screenshots:
//
//	go build -tags demo ./cmd/postqpn-tray
//
// It never opens a tunnel, never touches the firewall and never reads or
// writes the real settings: before main runs, it points %AppData% at a new
// temporary folder, where it puts an example remembered server
// (203.0.113.10, an address reserved for documentation) and some usage.
// Its sessions are scripted: they print the lines a real session prints
// (except the exit line, which would start the kill switch) and count
// made-up traffic. POSTQPN_DEMO chooses what it shows:
//
//	fresh      nothing remembered: Paste invite and connect
//	ready      a remembered server: Connect to 203.0.113.10 (the default)
//	connected  as ready, then it connects by itself
//
// It runs next to the real app (its own instance name).

package main

import (
	"context"
	"net/netip"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"

	"github.com/PacifAIst/postqpn/internal/remember"
	"github.com/PacifAIst/postqpn/internal/session"
)

const demoServer = "203.0.113.10:51900"

func init() {
	dir, err := os.MkdirTemp("", "postqpn-demo-")
	if err != nil {
		panic(err)
	}
	if err := os.Setenv("APPDATA", dir); err != nil {
		panic(err)
	}
	instanceName = "PostQPN-tray-demo"
	mode := os.Getenv("POSTQPN_DEMO")
	home := filepath.Join(dir, "PostQPN")
	if mode != "fresh" {
		s := &remember.Server{
			ID:      remember.ID{1},
			Addr:    netip.MustParseAddrPort(demoServer),
			Exit:    true,
			Created: time.Now().Add(-72 * time.Hour),
		}
		if err := remember.SaveServer(home, s); err != nil {
			panic(err)
		}
		now := time.Now()
		used := Usage{
			Day: now.Format("2006-01-02"), DayBytes: 1_840_000_000,
			Month: now.Format("2006-01"), MonthBytes: 37_200_000_000,
		}
		if err := used.Save(filepath.Join(home, "tray-usage.json")); err != nil {
			panic(err)
		}
	}
	demo = func(a *app) { startDemo(a, mode) }
}

func startDemo(a *app, mode string) {
	var up atomic.Bool
	var rx, tx atomic.Uint64
	e := a.eng
	e.counters = func() (uint64, uint64, bool) {
		if !up.Load() {
			return 0, 0, false
		}
		// About 38 Mbit/s down and 3 Mbit/s up, with some jitter (from the
		// clock: nothing here needs real randomness).
		j := uint64(time.Now().UnixNano() / 1000)
		return rx.Add(4_200_000 + j%1_400_000), tx.Add(300_000 + j%200_000), true
	}
	script := func(ctx context.Context, o session.FlowOptions) error {
		say := func(d time.Duration, format string, args ...any) bool {
			select {
			case <-ctx.Done():
				return false
			case <-time.After(d):
			}
			o.Out.OK(format, args...)
			return true
		}
		if !say(300*time.Millisecond, "The server knows this device: starting a new session (no codes needed).") ||
			!say(500*time.Millisecond, "Post-quantum key established (ML-KEM-768 + X25519).") ||
			!say(100*time.Millisecond, "Safety number: 482 913. Compare it with your peer by phone: it must be the same on both screens.") ||
			!say(300*time.Millisecond, "Tunnel up on PostQPN: this device is 10.77.0.2, your peer is 10.77.0.1.") ||
			// Not the real exit line (exitLine), so that the kill switch stays off.
			!say(200*time.Millisecond, "All internet traffic of this device goes through your server (exit node): websites see its address.") {
			return nil
		}
		up.Store(true)
		<-ctx.Done()
		up.Store(false)
		return nil
	}
	e.connect = func(ctx context.Context, o session.FlowOptions, _ string) error { return script(ctx, o) }
	e.join = func(ctx context.Context, o session.FlowOptions, _ string) error { return script(ctx, o) }
	if mode == "connected" {
		go func() {
			time.Sleep(1500 * time.Millisecond)
			onUI(a.onConnect)
		}()
	}
}
