// SPDX-License-Identifier: MIT

package main

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/PacifAIst/postqpn/internal/ui"
)

// runRelayBriefly runs postqpn relay for a moment and returns its output.
func runRelayBriefly(t *testing.T, keyFile string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	var out bytes.Buffer
	if err := cmdRelay(ctx, []string{"--listen", "127.0.0.1:0", "--key-file", keyFile}, ui.NewPrinter(&out)); err != nil {
		t.Fatalf("relay: %v\n%s", err, out.String())
	}
	return out.String()
}

// TestRelayKeyPrintedOnce: the relay key is created on the first start,
// saved, and printed only that once (owner's decision D3).
func TestRelayKeyPrintedOnce(t *testing.T) {
	keyFile := filepath.Join(t.TempDir(), "relay.key")
	first := runRelayBriefly(t, keyFile)
	b, err := os.ReadFile(keyFile)
	if err != nil {
		t.Fatal(err)
	}
	key := strings.TrimSpace(string(b))
	if len(key) != 52 || !strings.Contains(first, key) || !strings.Contains(first, "shown only this once") {
		t.Fatalf("first start:\n%s", first)
	}
	second := runRelayBriefly(t, keyFile)
	if strings.Contains(second, key) || !strings.Contains(second, "Relay listening") {
		t.Fatalf("second start printed the key again:\n%s", second)
	}
	k, err := readRelayKey(keyFile)
	if err != nil || k == [32]byte{} {
		t.Fatalf("key file unreadable: %v", err)
	}
}

// TestInviteRelayFlags: --relay and --relay-key-file go together, and a bad
// key file is a plain usage error, before anything else happens.
func TestInviteRelayFlags(t *testing.T) {
	dir := t.TempDir()
	bad := filepath.Join(dir, "bad.key")
	os.WriteFile(bad, []byte("not a key\n"), 0o600)
	for name, args := range map[string][]string{
		"relay without key": {"invite", "--text", "--no-stun", "--relay", "198.51.100.7:3478"},
		"key without relay": {"invite", "--text", "--no-stun", "--relay-key-file", bad},
		"missing key file":  {"invite", "--text", "--no-stun", "--relay", "198.51.100.7:3478", "--relay-key-file", filepath.Join(dir, "none.key")},
		"bad key file":      {"invite", "--text", "--no-stun", "--relay", "198.51.100.7:3478", "--relay-key-file", bad},
	} {
		var errOut bytes.Buffer
		if c := run(args, strings.NewReader(""), io.Discard, &errOut); c != ui.CodeUsage || !strings.Contains(errOut.String(), "relay") {
			t.Fatalf("%s: exit %d: %s", name, c, errOut.String())
		}
	}
}
