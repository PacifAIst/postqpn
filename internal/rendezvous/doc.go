// SPDX-License-Identifier: MIT

// Package rendezvous moves already-encrypted bundles between the two peers:
// a local file to upload, an HTTPS GET of the invite link (the #k= fragment is
// never sent), a text code for copy and paste, and later (Phase 4) the
// optional mailbox.php transport.
//
// It never sees the pairing secret and never carries tunnel traffic.
// Arrives in Phase 2.
package rendezvous
