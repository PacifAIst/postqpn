// SPDX-License-Identifier: AGPL-3.0-only

// Package mux owns the UDP socket (one per address family, same port) and
// demultiplexes every datagram into STUN, WireGuard or PostQPN control
// traffic; anything else is dropped silently (docs/PROTOCOL.md section 6).
//
// It is shaped so that it can later implement wireguard-go's conn.Bind
// without a rewrite. Arrives in Phase 2 (STUN and control only); the
// WireGuard slot is wired in Phase 3.
package mux
