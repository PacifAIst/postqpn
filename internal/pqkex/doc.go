// SPDX-License-Identifier: AGPL-3.0-only

// Package pqkex implements PostQPN's key schedule and the post-quantum PSK
// pump: an X-Wing (ML-KEM-768 + X25519) exchange every epoch, chained into the
// next WireGuard pre-shared key, plus the commit-and-reveal safety number
// (docs/PROTOCOL.md sections 4, 9 and 10).
//
// It is a pure state machine with no I/O and no clock of its own; the session
// package feeds it messages and timer events. All primitives come from the Go
// standard library (crypto/hpke, crypto/hkdf, crypto/sha256, crypto/hmac).
// Arrives in Phase 1.
package pqkex
