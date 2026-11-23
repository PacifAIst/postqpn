// SPDX-License-Identifier: AGPL-3.0-only

// Package bundle builds and parses the encrypted rendezvous messages: the
// invite (inviter to joiner) and the reply (joiner to inviter), in their
// binary, link and text forms (docs/PROTOCOL.md section 5).
//
// Bundles are fixed-size, padded, XChaCha20-Poly1305-encrypted under keys
// derived from the pairing secret, and short-lived. The parser is strict: any
// deviation from the specified layout is rejected. Arrives in Phase 1.
package bundle
