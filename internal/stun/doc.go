// SPDX-License-Identifier: AGPL-3.0-only

// Package stun is a minimal RFC 8489 STUN client: it sends Binding Requests,
// parses XOR-MAPPED-ADDRESS (with MAPPED-ADDRESS as a fallback) and compares
// the answers of two servers to classify the local NAT's mapping behaviour
// (RFC 4787).
//
// It owns no socket: requests go out through the shared socket mux so the
// public port it discovers is the one the tunnel will actually use.
// No third-party STUN library is used (brief section 6.1). Arrives in Phase 1.
package stun
