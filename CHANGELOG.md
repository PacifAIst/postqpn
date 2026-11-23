# Changelog

All notable changes to this project are recorded here. Versions will follow
semantic versioning from the first release.

## Unreleased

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
