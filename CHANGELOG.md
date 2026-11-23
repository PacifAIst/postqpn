# Changelog

All notable changes to this project are recorded here. Versions will follow
semantic versioning from the first release.

## Unreleased

### Phase 2: invite and join over real networks (2026-11-23)

- `postqpn invite` (file mode with `--url`, or `--text`), `postqpn join`
  (link or text code), `postqpn status`.
- `internal/rendezvous`: invite file writing; HTTP(S) download with limits
  (10 s, 3 redirects, exactly 558 bytes; the `#k=` fragment never leaves the
  device).
- `internal/localstatus`: read-only per-user status socket for
  `postqpn status`, including the waiting-for-post-quantum state.
- Inviter keeps its NAT mapping alive with STUN every 20 s and notices
  when its public address changes; pasted reply codes may be wrapped over
  several lines.
- Path discovery: ICE-style triggered checks (PROTOCOL.md 8.4), so a
  public peer and a symmetric-NAT peer still find each other.
- Round-0 diagnosis: "one-way path" (exit 5) versus "large packets dropped"
  (exit 6); CLOSE reasons are shown to the peer.
- `scripts/natlab.sh` + `tools/natlab-stun`: network-namespace NAT lab.
- `docs/TESTING.md`: the Namecheap walkthrough with the real commands, local
  tests, NAT lab, fuzzing, and a failure-reading guide.
- Binary sizes (stripped): 5.6 to 6.3 MB depending on the platform.

### Phase 1: core modules (2026-11-23)

- `internal/pqkex`: key schedule, 4-message post-quantum PSK pump (X-Wing via
  `crypto/hpke`), commit-and-reveal safety number.
- `internal/ctrl`: ChaCha20-Poly1305 control packets, 2048-packet replay
  window, fragmentation with authenticated-only reassembly.
- `internal/bundle`: invite and reply frames, padding, strict validation,
  text, link and file-name forms.
- `internal/stun`: RFC 8489 client, NAT classification; checked against the
  RFC 5769 vectors.
- `internal/mux`, `internal/punch`: shared UDP port, candidate gathering and
  probing (pulled forward from Phase 2).
- `internal/session`: event loop with visible states, including
  "waiting for post-quantum key exchange", round-0 deadline and 30-minute
  fail-closed rule.
- Commands: `postqpn selftest`, `postqpn stun`.
- Test vectors in `testdata/vectors/` and PROTOCOL.md section 14, with an
  independent Python check (`tools/vectorcheck.py`).
- Fuzzers for the bundle, STUN and control parsers (6 minutes each, clean).
- CI on Linux, Windows and macOS.
- Licence: draft Wintun linking exception (pending legal review);
  contributions under a CLA.
- Owner decisions recorded: CLA (#4), AGPL-3.0-only (#5), exit node in
  Phase 4 (#7), Homebrew only (#8), English only (#10), openSUSE Build
  Service (#2), private repo until after Phase 2 (#3).

### Phase 0: design (2026-11-23)

- Design documents: architecture, protocol v1 draft, threat model,
  dependency record with verified APIs and versions.
- Project skeleton: Go module `github.com/PacifAIst/postqpn` pinned to
  go1.27.4, empty internal packages, placeholder command (`postqpn version`).
- Licence: AGPL-3.0-only.
