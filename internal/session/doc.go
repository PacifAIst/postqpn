// SPDX-License-Identifier: AGPL-3.0-only

// Package session runs one pairing from start to finish: it owns the socket
// mux, the control channel, path discovery, the PSK pump and the encrypted
// echo, all driven from a single event loop so protocol state needs no locks
// (docs/ARCHITECTURE.md, "Concurrency model").
//
// This package is not in the brief's original layout; it keeps the command
// line thin and gives the Phase 4 daemon one thing to host. Arrives in Phase 1
// (in-process selftest) and grows in Phase 2.
package session
