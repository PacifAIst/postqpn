// SPDX-License-Identifier: MIT

package main

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/netip"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/PacifAIst/postqpn/internal/bundle"
	"github.com/PacifAIst/postqpn/internal/relay"
	"github.com/PacifAIst/postqpn/internal/session"
	"github.com/PacifAIst/postqpn/internal/ui"
)

// cmdRelay runs a relay (docs/RELAY.md): on a server that both devices can
// reach, for pairings that find no direct path. It forwards only packets
// that are already end-to-end encrypted, and only for pairings whose invite
// carries a ticket made with this relay's key.
func cmdRelay(ctx context.Context, args []string, out *ui.Printer) error {
	fs := newFlags("relay")
	listen := fs.String("listen", ":3478", "UDP address to listen on")
	keyFile := fs.String("key-file", "relay.key", "where the relay key is kept (created on the first start)")
	maxSessions := fs.Int("max-sessions", relay.DefaultMaxSessions, "at most this many pairings at a time")
	maxRate := fs.Int64("max-rate", 0, "bytes per second per pairing (0: no limit)")
	maxBytes := fs.Int64("max-bytes", 0, "bytes per pairing in total (0: no limit)")
	verbose := fs.Bool("verbose", false, "log each pairing's events (with the devices' addresses) and a summary every 30 s")
	if err := parse(fs, args); err != nil {
		return err
	}
	k, created, err := loadOrCreateRelayKey(*keyFile)
	if err != nil {
		return err
	}
	if created {
		out.OK("Relay key created and saved to %s (keep that file private).", *keyFile)
		out.Info("Copy this key into a file on each device that offers this relay, and use it with")
		out.Info("postqpn invite --relay THIS-SERVER:PORT --relay-key-file THAT-FILE:")
		out.Info("")
		out.Info("  %s", bundle.EncodeSecret((*[32]byte)(&k)))
		out.Info("")
		out.Info("It is shown only this once. Anyone who has it can use this relay.")
	}
	ua, err := net.ResolveUDPAddr("udp", *listen)
	if err != nil {
		return ui.Usage(fmt.Sprintf("--listen %s: not an address to listen on.", *listen))
	}
	conn, err := net.ListenUDP("udp", ua)
	if err != nil {
		return ui.Usage(fmt.Sprintf("Could not listen on UDP %s (is the port in use?).", *listen))
	}
	cfg := relay.Config{Key: k, MaxSessions: *maxSessions, MaxRate: *maxRate, MaxBytes: *maxBytes}
	var logMu sync.Mutex
	logLine := func(s string) {
		logMu.Lock()
		defer logMu.Unlock()
		out.Info("%s %s", time.Now().UTC().Format("15:04:05"), s)
	}
	if *verbose {
		cfg.Log = logLine
	}
	srv := relay.NewServer(cfg)
	out.OK("Relay listening on UDP %s, for at most %d pairings at a time.", conn.LocalAddr(), *maxSessions)
	out.Info("It forwards only encrypted packets of pairings with a valid ticket. Ctrl+C stops it.")
	go func() {
		<-ctx.Done()
		conn.Close()
	}()
	if *verbose {
		go func() {
			t := time.NewTicker(relaySummaryEvery)
			defer t.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-t.C:
					for _, p := range srv.Summary() {
						if p.Binds > 0 || p.Forwarded > 0 {
							logLine(fmt.Sprintf("pairing %s: inviter %s, joiner %s; last %s: %d BINDs, %d packets forwarded",
								p.ID, addrOrNone(p.Inviter), addrOrNone(p.Joiner), relaySummaryEvery, p.Binds, p.Forwarded))
						}
					}
				}
			}
		}()
	}
	err = srv.Serve(conn)
	st := srv.Stats()
	out.OK("Relay stopped (%d pairings bound, %d packets forwarded, %d refused).", st.Bound, st.Forwarded, st.Refused)
	return err
}

// relaySummaryEvery: how often postqpn relay --verbose summarises each
// active pairing.
const relaySummaryEvery = 30 * time.Second

func addrOrNone(a netip.AddrPort) string {
	if !a.IsValid() {
		return "not bound"
	}
	return a.String()
}

// loadOrCreateRelayKey reads the relay key, or creates it (owner-only
// permissions where the system has them) on the first start.
func loadOrCreateRelayKey(path string) (relay.Key, bool, error) {
	k, err := readRelayKey(path)
	if err == nil || !errors.Is(err, fs.ErrNotExist) {
		return k, false, err
	}
	if _, err := rand.Read(k[:]); err != nil {
		return k, false, err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return k, false, ui.Usage("Could not create the relay key file " + path + ".")
	}
	_, werr := fmt.Fprintln(f, bundle.EncodeSecret((*[32]byte)(&k)))
	if cerr := f.Close(); werr != nil || cerr != nil {
		return k, false, ui.Usage("Could not write the relay key file " + path + ".")
	}
	return k, true, nil
}

// readRelayKey reads a relay key file: the 52 characters postqpn relay printed.
func readRelayKey(path string) (relay.Key, error) {
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return relay.Key{}, err
	}
	if err != nil {
		return relay.Key{}, ui.Usage("Could not read the relay key file " + path + ".")
	}
	s, err := bundle.ParseSecret(strings.TrimSpace(string(b)))
	if err != nil {
		return relay.Key{}, ui.Usage("The relay key file " + path + " does not hold a relay key (the 52 characters postqpn relay printed).")
	}
	return relay.Key(s), nil
}

// relayOption turns invite's --relay and --relay-key-file into the relay to
// offer, or nil.
func relayOption(addr, keyFile string) (*session.RelayConfig, error) {
	if addr == "" && keyFile == "" {
		return nil, nil
	}
	if addr == "" || keyFile == "" {
		return nil, ui.Usage("--relay HOST:PORT and --relay-key-file FILE go together.")
	}
	k, err := readRelayKey(keyFile)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, ui.Usage("The relay key file " + keyFile + " does not exist.")
	}
	if err != nil {
		return nil, err
	}
	ua, err := net.ResolveUDPAddr("udp", addr)
	if err != nil || ua.Port == 0 {
		return nil, ui.Usage(fmt.Sprintf("--relay %s: give the relay's address as HOST:PORT, for example relay.example.org:3478.", addr))
	}
	ap := ua.AddrPort()
	return &session.RelayConfig{Addr: netip.AddrPortFrom(ap.Addr().Unmap(), ap.Port()), Key: k}, nil
}
