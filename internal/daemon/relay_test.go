// SPDX-License-Identifier: MIT

package daemon

import (
	"testing"
)

// TestRelayOptions: the daemon takes a relay only on invite, as an address
// and a 32-byte key that the CLI read (the daemon reads no files).
func TestRelayOptions(t *testing.T) {
	s := NewServer(Config{})
	defer s.Shutdown()
	key := make([]byte, 32)
	key[0] = 1
	o, err := s.flowOptions(Request{Op: "invite", TTL: 600, Text: true, Net: &NetOptions{Relay: "198.51.100.7:3478", RelayKey: key}})
	if err != nil || o.Relay == nil || o.Relay.Addr.String() != "198.51.100.7:3478" || o.Relay.Key[0] != 1 {
		t.Fatalf("valid relay: %v %+v", err, o.Relay)
	}
	for name, req := range map[string]Request{
		"on join":     {Op: "join", Net: &NetOptions{Relay: "198.51.100.7:3478", RelayKey: key}},
		"short key":   {Op: "invite", TTL: 600, Text: true, Net: &NetOptions{Relay: "198.51.100.7:3478", RelayKey: key[:31]}},
		"no address":  {Op: "invite", TTL: 600, Text: true, Net: &NetOptions{RelayKey: key}},
		"bad address": {Op: "invite", TTL: 600, Text: true, Net: &NetOptions{Relay: "relay.example.org", RelayKey: key}},
	} {
		if _, err := s.flowOptions(req); err == nil {
			t.Fatalf("%s: accepted", name)
		}
	}
}
