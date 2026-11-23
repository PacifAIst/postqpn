# Progress

Source of truth for phase status, deviations from the brief, owner decisions
and open questions between work sessions. The brief itself
(`PostQPN_brief.md`) sits in the project folder but is not tracked in git.

## Phase status

| Phase | Status | Gate |
|---|---|---|
| 0: design documents + skeleton | **Accepted** 2026-11-23 | — |
| 1: core modules, selftest | **Accepted** 2026-11-23 | — |
| 2: invite/join over the Internet | **Accepted** 2026-11-23 | — |
| 3: data plane (wireguard-go, TUN) | **In progress**, approved 2026-11-23 *on condition* of the gate items below. If a gate item fails: **stop Phase 3 at once and report** | **STOP** at the end of Phase 3 |
| 4–6 | Not started | — |

### Phase 3 gate items (all must pass before Phase 3's STOP)

| Item | Who | Status |
|---|---|---|
| Namecheap test, docs/TESTING.md section 3 | Owner | Waiting for the owner's result |
| NAT-lab matrix (easy/hard combinations), results in docs/TESTING.md section 4 | Owner installs `iptables` in WSL, then the agent re-runs `scripts/natlab.sh` | Waiting for iptables. A failing cell is a Phase 3 *finding*, not a blocker |
| Race detector green in CI on Linux (`go test -race ./...`) | Agent, after the first push | **Passed.** First run (45172428672) found a data race in a *test* (localstatus) and a macOS socket-path issue; both fixed; run 45172884408 green on every job, `-race` clean on all packages |
| x/crypto → v0.59.0, rationale in DEPENDENCIES.md | Agent | Documented; switch on or after 2026-11-25 |
| Binary size per OS/arch in the Phase 3 report (brief section 9) | Agent | With wireguard-go: windows/amd64 6.87 MiB, windows/arm64 6.21, linux/amd64 6.70, linux/arm64 6.19, darwin/arm64 6.24, darwin/amd64 6.75 (Phase 1+2: 5.6–6.3 MB) |

### Phase 3 work status

| Item | Status |
|---|---|
| PSK install timing specified (PROTOCOL 9.7) + state-transition vectors | Done |
| `conn.Bind` signatures and plan (ARCHITECTURE 4.3) | Done |
| Exact pins (DEPENDENCIES 4) | Done |
| `mux.Bind`, `internal/tunnel`, session integration, `--no-tunnel` | Done |
| Linux: real interfaces in namespaces, ping, 100 MB transfer | Done (see TESTING 6) |
| Real-interface test in CI on Linux, Windows, macOS | **Done**: run 45180411781 green; handshake 10–12 ms, OS ping's first packet 12–31 ms on all three |
| 30+ minute epoch run with continuous ping | **Done**: 37.6 min, 19 epochs, 1012/1012 pings, 0 % loss |
| Overlay address agreement (PROTOCOL 9.8, row 14) | **Needs owner approval**; fixed 10.77.0.1/.2 meanwhile |
| Tests on physical Windows and macOS machines | Owner (needs admin; Windows needs wintun.dll) |
| `postqpn down` | Needs the Phase 4 daemon; Ctrl+C tears down (CLOSE, device closed, keys erased) |

## Owner decisions (locked 2026-11-23)

| Brief # | Decision |
|---|---|
| 2 | Linux package repository: **openSUSE Build Service** (Phase 5); GitHub Releases always carries the files too |
| 3 | Repository visibility: **public** (owner, 2026-11-23: "It's public — leave it") |
| 4 | Contributions: **CLA** (not DCO). Until the CLA text has passed legal review, CONTRIBUTING.md asks for no pull requests or patches |
| 5 | SPDX: **AGPL-3.0-only** |
| 7 | Exit-node mode: **included in Phase 4** |
| 8 | macOS: **Homebrew tap only**; Apple Developer account deferred |
| 9 | External review of PROTOCOL.md: **yes, before Phase 3's STOP** |
| 10 | Website: **English only** |
| 11 | Trademark/name check: **deferred to Phase 6** (reminder kept here) |
| — | Extra wireguard-go deps x/net, x/time, google/btree, Wintun loader: **approved**. gVisor: **never in the default build** (verified, DEPENDENCIES.md section 4) |
| — | Protocol changes in PROTOCOL.md section 15, rows 1–13: **all approved** (row 12, triggered checks, and row 13, round-0 diagnosis with exit 5 vs 6, approved 2026-11-23; keep the regression test that fails without triggered checks) |

Still open from brief section 14: #1 Windows full tunnel (after the Phase 5
research spike), #6 Store publisher identity.

## Outside actions (tracked here; they do not block the work)

1. **Lawyer review** of the Wintun linking exception (end of `LICENSE`,
   summarised in the README, marked DRAFT) **and of the CLA text**. Chase
   during Phase 3. The draft names only `wintun.dll`. The owner's wish to
   also cover "any future non-AGPL system library" conflicts with "only the
   named library", so the draft requires each future library to be added by
   name (possible later thanks to the CLA).
2. **External protocol reviewer**: the owner asked to book one now, so the
   review lands before Phase 3's STOP. **The agent cannot contact people.** A
   ready-to-send request is in [REVIEW_REQUEST.md](REVIEW_REQUEST.md);
   candidates and how to reach them are listed there. The owner sends it.
3. **CLA text**: choose and publish (for example via CLA Assistant), after the
   legal review. Then replace the notice at the top of CONTRIBUTING.md.
4. **Trademark check for "PostQPN"**: Phase 6 (decision #11).

## Technical notes for the next session

- **GO-2026-5932** (module-level govulncheck note on x/crypto's unused
  `openpgp` package): decided, do not re-discuss. See DEPENDENCIES.md
  section 3.
- **Race detector**: not available on the Windows dev machine (needs cgo and
  gcc); it runs in CI on Linux.

## Deviations from the brief (all approved)

See [PROTOCOL.md section 15](PROTOCOL.md#15-changes-from-the-brief-all-approved-by-the-owner-2026-11-23).
Implementation-level choices:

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
- WSL2 Ubuntu: no Go and no iptables yet (the owner installs iptables).
  Root, network namespaces and kernel NAT work; Linux binaries are
  cross-compiled on Windows for the NAT lab.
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
  sizes 5.6 to 6.3 MB.
- **2026-11-23, owner review**: Phases 1 and 2 accepted; #12 and #13
  approved; repository stays public; Phase 3 approved conditionally (gate
  above). CONTRIBUTING.md now carries the owner's "CLA not yet in effect"
  notice. Exit codes added to every printed failure and to `postqpn status`
  (waiting-pq lists exit 6 and exit 5; ended sessions show their exit code).
- **2026-11-23, Phase 3 (in progress)**: pushed Phases 1–2 (CI race gate
  passed after fixing a test race and a macOS socket-path limit). Phase 3
  design: PSK install timing (PROTOCOL 9.7) with 9 hand-written
  state-transition vectors, `conn.Bind` plan, exact pins, overlay proposal
  (row 14, awaiting approval). Code: `mux.Bind`, `internal/tunnel` (Linux,
  Windows, macOS), session integration, `--no-tunnel`, selftest over
  WireGuard. Linux in WSL namespaces: ping 0 % loss, 100 MB transfer with
  SHA-256 match (~1.4 Gbit/s), 37.6-minute run with 19 epochs and 1012/1012
  pings. CI real-interface test green on all three OSes after fixing three
  startup-delay causes (crossing handshakes, initiation lost before the
  peer existed or ran, Windows duplicate-address detection); see TESTING 6.
  Binary 6.2–6.9 MiB.
