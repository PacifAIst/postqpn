// SPDX-License-Identifier: MIT

// Package tunnel embeds the wireguard-go data plane: it creates the TUN
// interface, configures the single peer, and installs each new pre-shared key
// produced by the pump (docs/PROTOCOL.md section 9.7). Arrives in Phase 3.
package tunnel
