// SPDX-License-Identifier: AGPL-3.0-only

// Package ctrl is the PostQPN control channel: ChaCha20-Poly1305 sealing and
// opening of control packets with per-direction keys and counter nonces, the
// 2048-packet anti-replay window, and fragmentation of messages larger than
// one 1200-byte datagram (docs/PROTOCOL.md section 7).
//
// Every fragment is authenticated on its own, so nothing is buffered for a
// sender that does not hold the keys. Arrives in Phase 1.
package ctrl
