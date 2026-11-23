// SPDX-License-Identifier: AGPL-3.0-only

// Package punch gathers connection candidates (LAN, STUN server-reflexive,
// global IPv6), sends authenticated probes to the peer's candidates, and picks
// the best working path: LAN, then IPv6, then IPv4, then relay
// (docs/PROTOCOL.md section 8). Arrives in Phase 2.
package punch
