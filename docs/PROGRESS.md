# Progress

Source of truth for phase status, deviations from the brief, and open
questions between work sessions. The brief itself (`PostQPN_brief.md`) sits in
the project folder but is not tracked in git.

## Phase status

| Phase | Status | Gate |
|---|---|---|
| 0: design documents + skeleton | **Done, awaiting owner review** | STOP: owner replies "approved" |
| 1: core modules, selftest | Not started | — |
| 2: invite/join over the Internet | Not started | STOP after Phase 2 |
| 3–6 | Not started | — |

## Deviations from the brief (need owner approval)

Protocol changes are listed in detail in [PROTOCOL.md section 15](PROTOCOL.md#15-changes-from-the-brief-for-owner-approval).
In short:

1. Pump has **4 messages** (adds `PUMP_DONE`), only the initiator
   retransmits, as in Rosenpass.
2. Safety number uses **commit–reveal** against grinding.
3. WireGuard starts with **`psk_1`**, not `psk_0`.
4. `psk_0` binds the pairing transcript; per-epoch keys are derived from a
   chain key (separate WireGuard and control keys).
5. STUN classification narrowed to Binding responses.
6. Reply code is 365 characters (brief estimated ~300); invite file names
   have 10 random characters (brief: 6).
7. Fail closed after 30 minutes without a completed pump round (number is
   the owner's call).
8. New package `internal/session`.
9. Toolchain **go1.27.4** (latest stable); the brief expected 1.26.

## Open items for the owner

1. **The GitHub repository `PacifAIst/postqpn` does not exist yet** (checked
   2026-11-23). The brief says it already exists. Nothing has been pushed;
   create it when you decide on visibility (brief decision #3), and enable
   private vulnerability reporting (SECURITY.md links to it).
2. **wireguard-go pulls in more modules than the brief lists** (x/net, x/time,
   google/btree, wintun Go loader, gVisor). All are AGPL-compatible. Needed
   from Phase 3. OK? ([DEPENDENCIES.md section 4](DEPENDENCIES.md#-transitive-dependencies-not-listed-in-the-brief))
3. **`wintun.dll` and AGPL**: redistribution is allowed alongside software
   that uses it via `wintun.h`, but it is not AGPL-compatible. Shipping the
   full Windows tunnel probably needs an AGPL section 7 "linking exception" in
   the licence notice, best added before outside contributions (ties in with
   decision #4). Needed before Phase 3. ([DEPENDENCIES.md section 5](DEPENDENCIES.md#5-wintundll-planned-phase-3-windows-full-build-only))
4. Approve or change the protocol deviations above, and decide whether
   PROTOCOL.md goes to an external reviewer before Phase 3 (decision #9).
5. Still open from brief section 14: #1 Windows full tunnel, #2 Linux package
   repository, #3 repo visibility, #4 DCO or CLA, #5 SPDX `-only` vs
   `-or-later` (default `-only` used), #6 Store identity, #7 exit node,
   #8 macOS signing, #10 website languages, #11 name/trademark check.

## Environment notes (dev machine)

- System Go is 1.26.5; `go.mod`'s toolchain line downloads go1.27.4
  automatically (module cache, nothing installed system-wide).
- staticcheck v0.8.2 and govulncheck v1.9.0 installed in `%USERPROFILE%\go\bin`
  (built with go1.27.4).
- WSL2 Ubuntu is available but has **no Go and no iptables**. Phase 2's
  `natlab.sh` needs both (or nftables) inside WSL or a Linux VM.
- Git: repo-local identity `PacifAIst` /
  `226124819+PacifAIst@users.noreply.github.com`; `core.autocrlf=false` with
  `.gitattributes` forcing LF.

## Session log

- **2026-11-23**: Phase 0. Verified toolchain and APIs (crypto/hpke X-Wing
  sizes and exporter, wireguard-go `conn.Bind` and UAPI PSK, wintun licence,
  runtime/secret status). Wrote ARCHITECTURE, PROTOCOL, THREAT_MODEL,
  DEPENDENCIES, README, SECURITY, CHANGELOG; skeleton builds and passes
  vet/staticcheck/govulncheck. One local commit, not pushed. **Stopped for
  owner review.**
