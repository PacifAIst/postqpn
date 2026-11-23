# Progress

Source of truth for phase status, deviations from the brief, owner decisions
and open questions between work sessions. The brief itself
(`PostQPN_brief.md`) sits in the project folder but is not tracked in git.

## Phase status

| Phase | Status | Gate |
|---|---|---|
| 0: design documents + skeleton | **Approved** by the owner on 2026-11-23 | — |
| 1: core modules, selftest | **Done** (2026-11-23), awaiting review together with Phase 2 | — |
| 2: invite/join over the Internet | **Done** (2026-11-23). **STOPPED for owner review.** Acceptance still needs: the owner's Namecheap test between two networks, and the NAT-lab matrix (needs iptables in WSL) | **STOP** |
| 3–6 | Not started. **Phase 3 needs a fresh approval** and the external protocol review | — |

## Owner decisions (locked 2026-11-23)

| Brief # | Decision |
|---|---|
| 2 | Linux package repository: **openSUSE Build Service** (Phase 5); GitHub Releases always carries the files too |
| 3 | Repository visibility: **private now**; public after the Phase 2 STOP if the owner agrees |
| 4 | Contributions: **CLA** (not DCO). CLA text still to be written; CONTRIBUTING.md says so |
| 5 | SPDX: **AGPL-3.0-only** |
| 7 | Exit-node mode: **included in Phase 4** |
| 8 | macOS: **Homebrew tap only**; Apple Developer account deferred |
| 9 | External review of PROTOCOL.md: **yes, before Phase 3**. Look for a reviewer during Phases 1–2 |
| 10 | Website: **English only** |
| 11 | Trademark/name check: **deferred to Phase 6** (reminder kept here) |
| — | Extra wireguard-go deps x/net, x/time, google/btree, Wintun loader: **approved**. gVisor: **never in the default build** (verified, DEPENDENCIES.md section 4) |
| — | Protocol changes in PROTOCOL.md section 15: **all approved** (4-message pump; commit-and-reveal safety number; tunnel only after the first PQ key, with a visible waiting state and its own error; 30-minute fail-closed with the owner's wording; 365-character reply code; 10-character file names; go1.27.4 and macOS 13+) |

Still open from brief section 14: #1 Windows full tunnel (after the Phase 5
research spike), #6 Store publisher identity.

## Open items

0. **Owner acceptance for Phase 2** (docs/TESTING.md):
   - Namecheap test between two different networks (section 3). Binaries
     for both computers are in `dist/` (not committed; `dist/SHA256SUMS`).
   - NAT lab matrix (section 4): only `none:none` could run (connected).
     The NAT scenarios need `iptables` in WSL (`sudo apt install iptables`);
     Go in WSL is optional (the script accepts prebuilt Linux binaries).
   - Approve or change PROTOCOL.md section 15 rows **#12 (triggered checks)**
     and **#13 (round-0 diagnosis and CLOSE reasons)**, added during Phase 2.

1. **The GitHub repository is PUBLIC, not private** (checked 2026-11-23: empty,
   visibility "PUBLIC"). The owner asked for private until after Phase 2.
   Nothing has been pushed (all three phases are local commits only). The owner should switch it to private (Settings →
   General → Danger Zone → Change visibility); pushing waits for the owner's
   go-ahead.
2. **Wintun linking exception: legal review.** Drafted at the end of
   `LICENSE` and summarised in the README, marked DRAFT. Must be reviewed by a
   lawyer before the repository goes public and before the first external
   contribution. The draft names only `wintun.dll`. The owner also asked to
   cover "any future non-AGPL system library", which would conflict with
   "only the named library". The draft resolves it by requiring each future
   library to be added **by name** (possible later thanks to the CLA).
3. **CLA text**: to be chosen and published (for example via CLA Assistant).
   Until then no external pull requests.
4. **External protocol reviewer**: to be found during Phases 1–2 (decision #9).
   Candidates to ask: the Rosenpass team, the authors of the PQ-WireGuard
   formal analysis, or a paid audit firm. Material ready: PROTOCOL.md (with
   section 16 questions), THREAT_MODEL.md, `testdata/vectors`,
   `tools/vectorcheck.py`.
5. **GO-2026-5932** (module-level govulncheck note on x/crypto's unused
   `openpgp` package): re-pin x/crypto to ≥ v0.59.0 at Phase 3.
6. **Race detector**: not available on the Windows dev machine (needs cgo and
   gcc); it runs in CI on Linux (`go test -race`). Docker Desktop was not
   running, so it was not run locally.
7. **Trademark check for "PostQPN"**: Phase 6 (decision #11).

## Deviations from the brief (all approved)

See [PROTOCOL.md section 15](PROTOCOL.md#15-changes-from-the-brief-all-approved-by-the-owner-2026-11-23).
Implementation-level choices made in Phase 1:

- `internal/mux` and `internal/punch` were built in Phase 1 (brief: Phase 2)
  because the selftest runs over real loopback sockets.
- New packages beyond the brief's layout: `internal/session` (Phase 0
  decision) and `internal/localstatus` (Phase 2, for `postqpn status`).
- Selftest uses a 250 ms pump interval (spec: 120 s) so three epochs take
  about a second. Every other value is the specification's.
- Session-level timer not in the protocol: 60 s without any authenticated
  packet from a locked peer ends the session (exit 8).

## Environment notes (dev machine)

- System Go is 1.26.5; `go.mod`'s toolchain line downloads go1.27.4
  automatically (module cache, nothing installed system-wide).
- staticcheck v0.8.2 and govulncheck v1.9.0 in `%USERPROFILE%\go\bin`.
- WSL2 Ubuntu: no Go and no iptables yet. The owner will install both before
  the natlab work.
- Git: repo-local identity `PacifAIst` /
  `226124819+PacifAIst@users.noreply.github.com`; `core.autocrlf=false` with
  `.gitattributes` forcing LF.
- Python on this machine is `python` (3.14); `python3` is the Microsoft Store
  stub.

## Session log

- **2026-11-23, Phase 0**: verified toolchain and APIs; wrote the design
  documents and skeleton. Approved by the owner with decisions (above).
- **2026-11-23, Phase 1**: implemented `pqkex`, `ctrl`, `bundle`, `stun`,
  `mux`, `punch`, `ui`, `session`; `postqpn selftest` and `postqpn stun`
  (tested against Google's and Cloudflare's STUN servers: easy NAT
  detected). Test vectors generated (deterministic) and cross-checked by an
  independent stdlib-only Python script. Fuzzing: bundle 22.0 M, STUN 23.1 M,
  control 13.0 M executions in 6 minutes each, no crashes. Session tests:
  selftest with a secret-leak scan of all output and status, round-0 failure
  visibility, 30-minute fail-closed (shortened timers), no-path; 10 repeated
  runs pass. staticcheck clean; govulncheck: 0 affecting vulnerabilities.
- **2026-11-23, Phase 2**: `invite` (file and text), `join` (link and
  text), `status`; `rendezvous`, `localstatus`; STUN mapping refresh and
  change detection; wrapped-paste tolerance. End-to-end tests run the real
  command code for text mode and for file mode through a local web server
  (which proves the `#k=` fragment never reaches it); an opt-in live test
  with real STUN servers and interfaces passed (easy NAT, LAN path). Found and
  fixed a path-discovery gap (public peer + symmetric-NAT peer) with ICE-style
  triggered checks; the regression test fails without the fix. Refined the
  round-0 diagnosis (one-way path vs large packets) and CLOSE reasons. NAT
  lab written; `none:none` connected in WSL2 (NAT scenarios wait for
  iptables). Mux classifier fuzzed 5 min (56.8 M executions, clean). Binary
  sizes 5.6 to 6.3 MB. **Stopped for owner review.**
