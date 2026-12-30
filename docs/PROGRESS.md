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
| 3: data plane (wireguard-go, TUN) | T1 **passed** 2026-11-25 (role-order limitation). The TTL-based role-order fix was tried and **reverted** (owner, 2026-11-26); the protocol is back at the 62f688b freeze. T5 dropped (owner, 2026-11-26). **T3 passed** 2026-11-27 (Windows-to-Windows with Wintun, guided; [owner-results/T3.md](owner-results/T3.md)). **T4 skipped** until Phase 6 (no Mac). **With T3, every Phase 3 gate item is passed or closed by an owner decision: the Phase 3 STOP is closed** (2026-11-27). Phase 4 had started on 2026-11-26 without waiting for T3/T4. Approved 2026-11-23 *on condition* of the gate items; if a gate item fails, **stop Phase 3 at once and report** | **STOP** at the end of Phase 3 |
| 4 | **Started 2026-11-26** (owner: do not block Phase 4 on T3/T4; flag them as outstanding in every Phase 4 report. T3 passed 2026-11-27; T4 skipped until Phase 6). Plan and design proposals: [PHASE4.md](PHASE4.md). Port mapping and the daemon/client split fit the frozen protocol; mailbox (with automatic probe-order retry), relay, exit node and IPv6 in the tunnel need rows P1–P4, **approved 2026-11-26** (D1 Administrators + `PostQPN Users` group; D2 P1–P4 approved with notes; D3 relay key printed once; D4 exit node Linux only). Order: port mapping → daemon split → P2 → P3 → P1 → P4. **Port mapping done** (2026-11-26). **Daemon split done** (2026-11-26; all six properties tested, PHASE4.md item B). **Coverage after P2: only mailbox mode gets the automatic probe-order retry; static-file and text modes keep the role-swap hint.** | — |
| 5–6 | Not started. **Added by the owner (2026-11-28): a simple Android app** so that the general public can connect with ease, using the logo made for the website (Phase 5). Not started; Claude proposes its design (scope, pairing by link or QR code, Android `VpnService` with the same Go core) for the owner's approval when its turn comes | — |

### Phase 4 items (order fixed by the owner, 2026-11-26)

| # | Item | Status |
|---|---|---|
| A | Port mapping (PCP, NAT-PMP, UPnP-IGD) | ✅ **Done** 2026-11-26 (commit 294496a). Lab gate `hard+pmp:hard`, fuzzer 5 min; checked on the owner's real router (UPnP mapping made, correctly not offered behind the ISP's carrier NAT) |
| B | Daemon and client (`postqpn daemon`, `--foreground`) | ✅ **Done** 2026-11-26 (commits 0eb26c3 … 9aeb358). All six properties in PHASE4.md item B are tested. CI: see the session log |
| — | T3 (Phase 3 gate, not a Phase 4 item) | ✅ **Passed** 2026-11-27 (owner-results/T3.md). Found a usability bug (a reply code pasted with messenger backticks waits silently), fixed before P2 |
| P2 | Mailbox (inviter-first probe order; retry parked) | **Status (2026-11-27): T1-like mailbox: works. Retry: parked.** Probe order done and tested: the inviter goes first, causally (it sends its first PROBE, then posts `go1`); the joiner waits for `go1` or the inviter's PROBE (`internal/session/order.go`, PROTOCOL.md 8.5, row P2). NAT lab: the T1 order connected 20 of 20 runs. **Retry parked, causal-order design kept in §8.5 for whoever picks it up:** even with the causal order it connected the mirror case only 7 of 20 runs (owner's scope bound, 2026-11-27). The mirror order relies on the role-swap hint in every mode; the relay (P3) is the general fix. **The mailbox is not blocked by the retry: an attempt-1-only mailbox is a shippable state.** Open: the mailbox itself (`extras/mailbox.php`, its client, the MAILBOX fields), which replaces the test-only file signal. **The file signal is a scaffold:** P2 is not done until the real mailbox drives the order and no shipped path depends on `--test-order-signal`. Gate: `natlab-order.yml` on every push (six cells, plus the T1-order mailbox cell 20 times). Next is P3 (owner: on the fallback, straight to P3); the mailbox comes after it, and P1 still waits for P2 |
| P3 | Relay (`postqpn relay`, HMAC tickets) | ✅ **Built 2026-11-27** (commits 9c38b4a … fe9ac0e; PROTOCOL.md 8.6 and row P3; docs/RELAY.md). Owner's conditions met and tested: the relay holds no session key and forwards only end-to-end encrypted packets; tickets are bound to the pairing's `session_id`; no, wrong and expired tickets get no answer; the key is printed once (D3). **NAT lab (CI gate, run 45987721771): `hard:hard` connected through the relay, and so did the T1 failure topology in text mode.** Open: **V1, the owner's VPS test** (below). Deviations in row P3: BOUND needed a mux rule (2 bytes); BIND repeats every 1 s until answered |
| P1 | IPv6 inside the tunnel (configure the ULA) | After P3; **must not jump ahead of P2** (owner). PROTOCOL.md must state whether it changes the wire (analysis: it does not) |
| P4 | Exit node (Linux exit first, both sides opt in, legal warning at consent and in docs/RELAY.md) | **Pulled forward by the owner (2026-11-28: "make sure it is a full VPN tunnel … like a proper VPN on the VPS").** Built (53eb337): OVERLAY flags 0x08/0x10 (PROTOCOL.md 9.8, row P4), Linux exit (`--offer-exit`, forwarding, masquerading, MSS clamping, undone at the end, the legal warning), **Android exit client** (all IPv4 and DNS through the tunnel, IPv6 kept off, the app excluded). **Owner's VPS test passed** (2026-11-28: the phone's leak test shows the VPS, no IPv6, no WebRTC leak, DNS in the VPS's country). **Desktop exit clients built** (2026-11-28, owner: "full VPN-like access for Windows, Linux etc. in the console"): `--exit-via-peer` on Windows, Linux and macOS (PHASE4.md P4 "Built"; tests TESTING.md section 6: TestRealExitClient on six CI systems, the NAT lab's exit cell). **Owner's Windows PC through the VPS passed** (2026-11-28, [owner-results/P4.md](owner-results/P4.md)): the VPS's address, DNS only Quad9 (Frankfurt), no ISP resolver, so no DNS leak on Windows 10 (brief decision #1 answered for this PC). **Open:** the Android background retest, a real Linux or Mac client. **Beginner guides** in `docs/guides/` (owner, 2026-11-28), with desktop downloads from the `desktop` workflow |
| P5 | Remembered devices, opt-in (`--remember` on both sides; one-time pairing stays the default) | **Built 2026-11-28** (owner approved the design: "--remember, your proposal"; PHASE4.md P5 "Built", PROTOCOL.md 8.7 and row P5). `postqpn serve`, `connect`, `devices`, `forget`. Unit, session and CLI tests green; NAT lab `remember` cell in CI. **Open:** the owner's test (Windows through the scripts; Android's Connect button) |
| U1, U2, L1, H1 | Scripts that check every condition (Windows, Linux, macOS, the VPS remotely); the app's speed and usage bars, graph and details box; several devices on one VPS (lab); hotspot sharing options | **Built 2026-11-28** (PHASE4.md "Status of section 3b"): `scripts/home/` in the desktop download, CI job `scripts`; the app's usage and speed; NAT lab `multi` cell; H1: owner chose (a), nothing changed. **Open:** the owner's tests |

T3 (Windows-to-Windows) **passed** on 2026-11-27, before P2 as the owner
asked, so the Phase 3 STOP is closed. T4 (Mac) is skipped until Phase 6.

**V1 is the last open P3 item; P3 closes when V1 passes** (owner,
2026-11-27), so the mailbox cannot ship on top of a relay that is
lab-green but was never run on a real server. V1 runs before the mailbox,
on the owner's VPS (IPv4 and IPv6), **over both address families**.
**V1a (IPv4) passed 2026-11-28** ([owner-results/V1.md](owner-results/V1.md)):
the T1 topology connected through the relay, tunnel up, ping 4/4 through
it (~112 ms via the VPS). **V1b (IPv6 / both families) is open**: this PC
has no IPv6, so it needs the owner's decision on how the invite carries
the relay (A: one relay candidate per family, resolved by the inviter; B:
the hostname in the invite). P3 closes when V1b passes.

**Phase 4 owner task V1 — the relay on a VPS** (owner, 2026-11-27: "I'm
getting a VPS for tests later"). The Phase 4 acceptance asks for the relay
on a VPS with two real networks connecting through it. Guided session
when the VPS is ready: `postqpn relay` on the VPS (docs/RELAY.md), this PC
invites with `--relay`, the laptop joins from the phone hotspot (the T1
networks, which also exercises the role order). Steps go into
OWNER_TASKS.md once the VPS exists.

### Plan from here (owner, 2026-11-28, updated the same day)

Done today: the exit node on Windows and Android through the VPS, both
**passed** with no DNS leak (owner-results/P4.md); the stronger Windows
DNS rule (NRPT for ".") built at the owner's request (8dfdbe7), **owner
retests it**.

Built since (2026-11-28, the owner's order; details in PHASE4.md P5 and
"Status of section 3b"):

1. **P5, remembered devices** (owner: `--remember`, the proposed design,
   one-time pairing stays the default): `--remember` on both sides,
   `postqpn serve` / `connect` / `devices` / `forget`, PROTOCOL.md 8.7 and
   row P5. Several devices on one server (interfaces `pqn%d`, a range per
   session, shared forwarding).
2. **U1, the scripts** (`scripts/home/`, in the desktop download) and
   **U2, the app's** speed, usage, graph, details, remember switch and
   one-tap Connect.
3. **L1** (NAT lab `multi` cell) and the `remember` cell; **H1**: the
   owner chose (a), nothing changed ("it works, don't break it").

**Owner's tests: all passed** (2026-11-28, "all correct"): `deploy.bat`
then `run.bat` on Windows (pairs over SSH, connects, Ctrl+C ends it); the
APK on the moto g72 (works once Proton's Always-on VPN is off; remember
and one-tap Connect; speed and usage). Newbie docs updated (README quick
start, guides, the download's files, troubleshooting). Android test builds
can use one fixed key (see ANDROID.md "Signing"; the CI secrets are for the
owner to add). **State at the end of 2026-11-28: the software for the
paper is done.** Last fully green CI: 9e1662b; the later commits change
only docs, the Android build script and workflow settings.

4. **Paper: next session.** The plan, the template rules, the proposed
   title and abstract, and the anonymised artifact (uploaded, unpublished,
   with a reviewer link) are kept outside the repo (`paper/`, untracked).
   Drafting starts after the compaction (owner: not before everything
   else was finished).
5. Then, in the owner's earlier order: V1b (design A), the P2 mailbox
   (attempt 1 only, `extras/mailbox.php` on the web hosting), P1 (IPv6 in
   the tunnel; never ahead of P2).
6. **No website yet; the owner makes the repo private** after this
   session. Consequences: the guides' download links (GitHub Actions
   artifacts) then work only for people with access to the repo, and
   GitHub Actions minutes become limited (the free plan has 2000 minutes a
   month for private repos, Windows minutes count twice and macOS ten
   times): one full CI run (six systems, macOS included, plus the NAT lab)
   uses roughly 300-400 of them, so the heavy jobs should then run by hand
   (workflow_dispatch) or on a schedule rather than on every push.

## Waiting on owner

Same numbering and titles as [OWNER_TASKS.md](OWNER_TASKS.md), which has
the steps. Results go to [owner-results/](owner-results/). Resume phrase:
**"Phase 3 gate results ready"**.

| Task | Title | Status |
|---|---|---|
| T1 | Namecheap test: pairing across two networks (phase2 build) | **Passed** (owner, 2026-11-25), with the role-order limitation documented. This PC as inviter: exit 5, twice. Roles swapped (T1.5): connected, safety numbers identical (978 612), epoch 5, `status` and `down` OK. The invite download from the web host worked in every run (see "T1 first run") |
| T2 | NAT lab in WSL with iptables — NOT NEEDED | **Not needed**: CI runs the full matrix (results filled in) |
| T3 | Two Windows PCs: tunnel with Wintun (phase3 build) | **Passed** (owner, 2026-11-27; guided, build 9aeb358, `--foreground`). Same Wi-Fi, direct LAN path, safety numbers identical (899 786), `PrefixLength : 24` and ping 4/4 both ways, status at epoch 3 with WireGuard handshake, `down` erased the keys, B exit 7, adapter gone on both, no antivirus warning. Wintun installed on B for the first time without trouble. Findings in [owner-results/T3.md](owner-results/T3.md). `T3-B-join.txt` not copied (B checked on screen) |
| T4 | Real Mac: tunnel with utun | **Skipped** (owner, 2026-11-26): no Mac; physical macOS test in Phase 6. CI covers macOS (`tunnel-os`, `TestRealInterface`) |
| T5 | Send the protocol review request | **Closed, not pursued** (owner, 2026-11-26): no reviewer will spend serious time on it for free, and the MIT licence ships the code as is. REVIEW_REQUEST.md is a parked artifact, not pending. Removed from OWNER_TASKS.md |
| T6 | Legal review request — NOT NEEDED | **Not needed**: relicensed to MIT on 2026-11-24, so there is no Wintun exception and no CLA (results filled in) |

### Phase 3 gate items

| Item | Who | Status |
|---|---|---|
| Namecheap test, docs/TESTING.md section 3 | Owner (T1) | **Passed** (owner, 2026-11-25), with the role-order limitation (TESTING.md section 5). TTL fix: lab study first, then owner approval |
| NAT-lab matrix (easy/hard combinations) | CI (job `natlab`) | **Passed**: all six cells match theory (run 45199874617 onward). Found and fixed a lab-model flaw (routers without a WAN firewall turn easy:easy symmetric; TESTING.md section 4) |
| Race detector green in CI | CI (job `race`, Linux amd64 and arm64, macOS arm64) | **Passed**. It found two real startup races this session, both fixed (see the session log) |
| x/crypto → v0.59.0, rationale in DEPENDENCIES.md | Claude | **Done 2026-11-26** (with x/net v0.62.0, x/sys v0.50.0): govulncheck clean, GO-2026-5932 gone; tests, staticcheck and six-target vet clean |
| Binary sizes per OS/arch (brief section 9) | Claude | Below |
| External review of PROTOCOL.md before the STOP (decision #9) | Owner | **Closed as won't do** (owner, 2026-11-26). PROTOCOL.md stays at the 62f688b freeze |

### Phase 3 acceptance items

| Item | Status |
|---|---|
| WireGuard on the socket mux, PSK from every epoch, tunnel only after `psk_1` | Done (PROTOCOL 9.7; tests) |
| Overlay range selection (row 14, approved with conditions) | **Done**: deterministic, interface addresses + route table (Linux, macOS, Windows), logged `✔ Using overlay …`, in `status`, `--overlay` (RFC 1918 only), clear errors, fake-route-table test with two agreeing peers, vectors + Python cross-check |
| `postqpn down` with key erasure | **Done** (`TestDownErasesKeys`, `TestDownCommand`) |
| Packet capture: only WireGuard + control packets on the wire | **Done in CI** (job `natlab`, `tools/pcapcheck.py`): 90 418 WireGuard, 282 control, 4 STUN packets, nothing else but ARP/ND/ICMP-unreachable |
| `status` shows epoch, key age and WireGuard handshake age | Done (`Post-quantum:` and `WireGuard:` lines); `status --report` writes them redacted |
| go vet (six targets), staticcheck, govulncheck | Clean (CI job `checks`) |
| Fuzzers on the new parsers, ≥ 5 min each | Done: FuzzBindHandover 5 min 31 s (3.37 M executions, after the handover fix), FuzzProber 13.9 M, FuzzOverlay 28.1 M (re-run after the private-range rule), FuzzControlParser 10.3 M (with OVERLAY 0x59). 30-second runs in CI on every push |
| CI on all six targets | Done: `test` and `tunnel-os` on ubuntu-latest, ubuntu-24.04-arm, windows-latest, windows-11-arm, macos-latest, macos-15-intel |
| Real interface in CI on all six | Done (`TestRealInterface`: OS ping through `pqn0` / Wintun `PostQPN` / `utun`) |
| Physical Windows PC and Mac | T3 (Windows-to-Windows) **passed** 2026-11-27; T4 (Mac) skipped until Phase 6 |
| IPv6 inside the tunnel (ULA) | **Not done**: the ULA prefix is derived (9.8, vectors) but not configured; Phase 3 tunnels carry IPv4 only. Not required by the gate; noted for Phase 4 |

**Binary sizes** (`-trimpath -ldflags "-s -w"`, commit 9aeb358, phase2 and
phase3 builds differ only in two linker strings): windows/amd64 8.19 MiB,
windows/arm64 7.40, linux/amd64 7.99, linux/arm64 7.38, darwin/amd64 8.08,
darwin/arm64 7.45 (+0.15 to 0.18 MiB for port mapping: `net/http`, `encoding/xml`; then +0.7 to 0.8 MiB for the daemon: `encoding/json`, `internal/control`, `internal/daemon`). Plus `wintun.dll` 0.41 MiB (amd64) / 0.21 MiB (arm64)
next to the Windows binaries. Growth since the first Phase 3 build (6.2–6.9
MiB): `regexp` for report redaction, the overlay code, and macOS
`x/net/route`.

## Owner decisions (locked)

| Brief # | Decision |
|---|---|
| 2 | Linux package repository: **openSUSE Build Service** (Phase 5); GitHub Releases always carries the files too |
| 3 | Repository visibility: **public** (owner, 2026-11-23: "It's public — leave it") |
| 4 | Contributions: **under the MIT License, no CLA** (owner, 2026-11-24; replaces the earlier CLA decision). CONTRIBUTING.md accepts pull requests; larger changes start with an issue |
| 5 | Licence and SPDX: **MIT** (owner, 2026-11-24: "do all MIT, I don't want legal burden"; was AGPL-3.0-only). The draft Wintun exception is removed |
| 7 | Exit-node mode: **included in Phase 4** |
| 8 | macOS: **Homebrew tap only**; Apple Developer account deferred |
| 9 | External review of PROTOCOL.md: was "yes, before Phase 3's STOP"; **closed as won't do** (owner, 2026-11-26), and so is the brief's Phase 6 "external protocol review before announcing 1.0". PostQPN stays "experimental, unaudited" |
| 10 | Website: **English only** |
| 11 | Trademark/name check: **deferred to Phase 6** (reminder kept here) |
| — | Extra wireguard-go deps x/net, x/time, google/btree, Wintun loader: **approved**. gVisor: **never in the default build** (verified in CI) |
| — | Protocol changes in PROTOCOL.md section 15, rows 1–14: **all approved**. Row 14 (overlay selection) approved 2026-11-23 with conditions, all met |
| — | **Protocol frozen after row 14** (2026-11-23). Further changes need the owner's approval and a row in PROTOCOL.md section 15 (the "note to the reviewer" is moot: no review, 2026-11-26). No quiet rows. PROTOCOL.md's header was corrected on 2026-11-26 (6bb36c8: "frozen … No external review is planned"; section 16 retitled). Since 62f688b it has changed only there and in section 8.3 (the port-mapping candidate, 294496a); no wire change |
| — | Row 12 citation: RFC 8445 section 7.3.1.4 (triggered checks); RFC 7675 is consent freshness, not used |
| — | Binary sizes accepted |
| — | No scope creep into Phase 4 (mailbox, relay, UPnP, daemon split) |
| — | x/crypto pin: no bump before 2026-11-25 |
| — | T1 passed with the role-order limitation (2026-11-25). Fix order: role-swap hint now; TTL fix only after the owner has seen the lab results; then PROTOCOL.md update and T5 |

Still open from brief section 14: #1 Windows full tunnel (after the Phase 5
research spike), #6 Store publisher identity.

**For the owner's attention (2026-11-24):** while finishing row 14, Claude
narrowed it: forced overlay ranges (`--overlay`, and the peer's forced range
in OVERLAY) must now lie in RFC 1918 private space. Without this a paired
peer could force a public range, for example `1.1.1.0/30`, and receive this
device's traffic to that public DNS resolver. No new row; section 15 notes
it; commit 62f688b; revertible.

## T1 first run: diagnosis (2026-11-25)

**Symptom.** A (this PC, home Wi-Fi) and B (Windows, phone hotspot) were
both "easy NAT". A printed `✔ Reply code accepted`, then exit 5 `No direct
path`. No report files were saved.

**The owner's four suspects, checked:**

| Suspect | Verdict | Evidence |
|---|---|---|
| Socket reuse (STUN on one socket, probes on another) | **No** | `session.OpenMux` opens one socket pair; the STUN client writes through `Mux.WriteTo`; the session probes through the same mux |
| Invite carries the local port, not the STUN-mapped one | **No** | `punch.Gather` adds the STUN-mapped address (with its port) as server-reflexive candidates; the lab with port-changing NATs connects |
| Probe window too short | **No** | Joiner: 15 s burst, then every 2 s until the invite expires (30 min in T1). Inviter: 60 s after the paste. The lab connects with a 60 s paste delay |
| Windows firewall | **Not on A** | A has Allow rules for inbound UDP and TCP, Private and Public, for `Desktop\phase 2\postqpn-phase2-windows-amd64.exe` (netsh, 2026-11-25). B unknown; Windows' firewall is stateful, and B sends to A first anyway |

**What was found instead.** Both networks are double NATs. A's ISP adds a
carrier-grade NAT (traceroute: private 10.x hops after the router; STUN:
port 52571 → 46109), and B sits behind a phone plus the mobile carrier's
NAT. CI's lab had neither: its NATs kept the port, and it pasted the reply
at once. The new lab types `cgnat`/`cgnat-eif` and `NATLAB_PASTE_DELAY`
model T1 (TESTING.md section 4, "The T1 model"). All cells connect with
normal routers. The T1 symptom reproduces in one setup: the inviter's
carrier NAT forwards the joiner's early probes ("full cone"), and the
inviter's home router accepts them into its own stack instead of dropping
them. Its connection tracking then forces a different port for the
inviter's own packets to the joiner, so nothing gets through either way.
This is not proven for the owner's router: it is the one lab reproduction
of the symptom.

**Changed (commit 0aecfe4, no wire change):** a failed search explains
itself on both devices (probes sent per address, what came back, whether
the public address changed). `invite`/`join` print the STUN-seen address,
and `status` shows the counts. The lab and CI gained the T1 model.

**Result (2026-11-25, guided session).** The re-run failed the same way:
A probed B's STUN-seen port 123 times, received nothing, and its public
port did not change. The swapped run (T1.5: the hotspot invites, this PC
joins) **connected**, with identical safety numbers, epochs 1 to 5, and
`status` and `down` correct. **Confirmed: the order of the probes
decides.** When this PC invites, the joiner's probes arrive minutes before
this PC sends anything, and the home network (router plus the ISP's
carrier NAT) mishandles them, as in the lab model. This is a weakness of
the protocol's timing, not a coding bug. Reports: owner-results/T1-A-*.txt.

**Owner decision (2026-11-25): "1+2", and T1 passed.** (1) A role-swap
hint in the exit-5 message, done the same day with no protocol change.
(2) The TTL fix, **lab work first**: TTL selection depends on the topology,
so the double-NAT lab determines it, and the owner sees the results (which
topologies a TTL covers) **before** the protocol change is implemented.
After that, PROTOCOL.md is updated and T5 goes out with it. **T1 passed**
with the role-order limitation documented (TESTING.md section 5, "Known
limitation: role order"). Owner's rationale: the Namecheap acceptance
path worked end to end (invite download, decryption, post-quantum
exchange, matching safety numbers, 4 key rotations, `status`/`down`). The
failure was a specific double-NAT role interaction, not a failure of the
rendezvous plane.

Background, as presented to the owner: the
weakness is in the protocol's timing. The joiner probes alone for minutes,
so any router that mishandles unsolicited packets breaks pairing. Fixing
it means changing probing (PROTOCOL.md section 8.4), which the freeze
reserves for the owner, with a note to the reviewer. Options:

- (a) Before it hears from the inviter, the joiner sends its probes with a
  small IP TTL. They open its own NATs but expire before reaching the
  inviter's network, and full probes start only once the inviter is heard.
  The TTL value is the hard part; it needs a lab hop model first.
- (b) Phase 4's automatic invite exchange (mailbox) lets both sides start at
  the same moment. That shortens the window but does not close it.
- (c) Document it as a known limitation, with T1.5's swap as the
  workaround.

Chosen: (c) now, as the hint plus documentation, and (a) after the lab
study. (b) comes with Phase 4 anyway.

**Lab study done (2026-11-25), waiting for the owner's choice.** Run
45595903625: eight topologies × TTL 2 to 14 (TESTING.md section 4, "TTL
study"). One hop rule fits all 112 cells: the TTL must exceed the hop
number of the joiner's outermost NAT and stay below that of the device
that mishandles. **TTL 7 connects in all eight topologies**; 5 or 6 break
the regression check (`healthy-inviter`, which works today without the
fix), and 8 or more fail the short path. **Owner chose A (TTL 7), 2026-11-25**, after the T1 networks' tracert
agreed (TESTING.md). Implemented in commit 7c7f3b9 (PROTOCOL.md 8.4, row
15, reviewer note, question 10; refrozen after row 15). CI's natlab job
now requires the T1 failure topology and the healthy regression topology
to connect with the real binaries (run 45601153014: both connected). Next:
the owner's guided re-test in the order that failed, then T5.

**Re-test result (2026-11-25/26): TTL 7 did NOT fix the owner's networks.**
A real-network sweep with the test-only `--test-pre-contact-ttl` (build
649bc5b) gave: TTL 7 exit 5, TTL 6 connected, TTL 5 connected (TESTING.md
section 4, "Real-network sweep"). Both networks belong to one operator, so
the home router is only 7 hops from the hotspot. The hop rule holds, but
**no fixed TTL covers both this real pair and the lab's deep joiner-side
NATs**. The owner pointed this out ("ad hoc for my network"). The owner was
offered: measure the path (adaptive TTL), keep a fixed heuristic, or
revert row 15.

**Owner decision (2026-11-26): revert row 15, send T5 with the protocol
frozen at 62f688b.** Rationale: the Phase 4 relay is the real fix for
double NAT. The role-swap hint, already shipped and tested on these
networks, covers the gap. The reviewer should see the clean frozen
protocol, not a hop-count-dependent trick still being tuned. Lab time is
better spent on the relay. Reverted: the TTL code (mux TTL control, the
joiner's pre-contact TTL, the test-only `--test-pre-contact-ttl`, their
tests), PROTOCOL.md row 15 (the file equals 62f688b again), and the CI
gate (now an informational "role-order limitation" step). Kept: the
diagnostics, the role-swap hint, the NAT-lab tooling (`NATLAB_*_HOPS_*`,
`NATLAB_PRE_TTL`, `natlab-ttl.yml`) and all results.

**Deferred option, parked for Phase 4 or later: adaptive pre-contact
TTL.** Revisit only if the relay leaves a gap on a topology that matters.
What is known:

- **Rule** (fits all 112 lab cells and the real sweep): a pre-contact TTL
  works exactly when it exceeds the hop number of the joiner's outermost
  NAT and stays below that of the device on the inviter's side that
  mishandles unsolicited packets.
- **Data:** lab sweep run 45595903625 (TESTING.md section 4, "TTL
  study"). Real networks: TTL 5 and 6 connect, 7 and the normal TTL
  fail (same operator, home router 7 hops from the hotspot).
- **Design sketch:** before probing, the joiner measures the path to the
  inviter's public address with a few TTL-limited ICMP echoes, about 2
  seconds (Windows: IcmpSendEcho2, unprivileged; Linux and macOS:
  unprivileged ICMP datagram sockets). It sets the TTL to the last hop
  that answers before the inviter's network, falls back to a default
  when nothing answers, and switches to the normal TTL once the inviter
  is heard. On paper this covers all eight lab topologies and the
  owner's networks (it would pick 6).
- **Risks:** routers that do not answer; paths that change; platform
  differences in receiving ICMP. Needs a lab round, a real-network
  re-test, a protocol row, and a note to the reviewer.

## Outside actions

No external protocol review will be sought (T5 closed, 2026-11-26;
REVIEW_REQUEST.md is a parked artifact, not pending). No legal review is
needed either (T6): on 2026-11-24 the owner relicensed PostQPN to MIT, which removed
the draft Wintun exception and the CLA. The trademark check for "PostQPN" is
Phase 6 (decision #11).

**Relicensing to MIT (2026-11-24).** Asked by the owner. Valid because the
owner was the only copyright holder (no outside contributions were ever
accepted). Copies obtained earlier under the AGPL stay AGPL for whoever has
them; that changes nothing in practice. Not a protocol change; the freeze at
62f688b and the dist/ builds from 62f688b are unaffected (the binaries
contain no licence text).

## Rules every session inherits

- **No speculative fix at sign-off** (owner, 2026-11-26). If CI is red when
  the owner signs off, do not commit a guess: report the failing job, a log
  excerpt and the hypothesis, and leave the fix for the next session.
  During a session, a red job is diagnosed before it is fixed: read the log
  or reproduce the failure, name the cause, then fix it with a test that
  covers it. The pattern to follow: on 2026-11-26 the `natlab` job went red
  after the daemon split (f178156). The log showed exit 12 because the lab's
  joiners now looked for a daemon. The fix ran the lab's sessions with
  `--foreground` (9aeb358), and CI went green (run 45790690938).
- **Backslashes: file tools only.** Bash heredocs on this machine turn `\\`
  into `\` (three times on 2026-11-26). Anything containing a backslash
  (Windows paths, `\\.\pipe\postqpn`, YAML line continuations, regexes) is
  written with the Write or Edit tool, never through a heredoc or `sed`.
- **Order holds:** P1 (IPv6 in the tunnel) never moves ahead of P2, the
  mailbox (owner, 2026-11-26).

## Technical notes for the next session

- **GO-2026-5932** (module-level govulncheck note on x/crypto's unused
  `openpgp` package): decided, do not re-discuss. See DEPENDENCIES.md
  section 3.
- **x/crypto v0.59.0**: done 2026-11-26 (DEPENDENCIES.md section 3).
- **Race detector locally**: Windows has no cgo toolchain. For a local
  `-race` run, a checksum-verified portable Go 1.27.4 in WSL `/tmp` works
  (WSL has gcc); nothing needs installing. CI runs `-race` on three targets.
- **WSL stops when idle and clears `/tmp`**: chain setup and run in one
  `wsl.exe` call.
- **dist/**: `bash scripts/dist.sh` (refuses to run with uncommitted Go
  changes). The owner's documents name the build commit (`9aeb358`, with port mapping and the daemon; the protocol freeze is 62f688b); update
  OWNER_TASKS.md if the binaries are rebuilt.
- **Daemon autostart is Phase 5** (owner, 2026-11-26): the Phase 4 daemon is
  started by hand (`postqpn daemon`); a systemd unit and a Windows service
  that start it automatically come with the Phase 5 packages.
- **Release packages (Phase 5)**: every binary package must carry PostQPN's
  `LICENSE` and the notices of what is compiled in (wireguard-go MIT; Go and
  `golang.org/x/*` BSD-3-Clause; Wintun Go loader MIT), plus
  `wintun-LICENSE.txt` next to `wintun.dll`. `dist.sh` ships only the
  Wintun licence today, which is fine for the owner's own test builds.

## Deviations from the brief (all approved)

See [PROTOCOL.md section 15](PROTOCOL.md#15-changes-from-the-brief-all-approved-by-the-owner-2026-11-23).
Implementation-level choices:

- `internal/mux` and `internal/punch` were built in Phase 1 (brief: Phase 2)
  because the selftest runs over real loopback sockets.
- New packages beyond the brief's layout: `internal/session` (Phase 0),
  `internal/localstatus` (Phase 2), `internal/overlay` (Phase 3, row 14).
- Selftest uses a 250 ms pump interval (spec: 120 s) so three epochs take
  about a second. Every other value is the specification's.
- Session-level timer not in the protocol (raised to 30 minutes on 2026-11-29, see the session log): 60 s without any authenticated
  packet from a locked peer ends the session (exit 8).
- `postqpn down` exists in Phase 3 (the brief places the daemon in Phase 4):
  it reaches the running session through the local status socket.
- The passive WireGuard side holds its outgoing packets until it has
  answered R's first handshake (PROTOCOL 9.7); an implementation rule, no
  wire change.

## Environment notes (dev machine)

- System Go is 1.26.5; `go.mod`'s toolchain line downloads go1.27.4
  automatically (module cache, nothing installed system-wide).
- staticcheck v0.8.2 and govulncheck v1.9.0 in `%USERPROFILE%\go\bin`.
- WSL2 Ubuntu: no Go and no iptables (T2 is no longer needed). Root,
  network namespaces and kernel TUN work; Linux binaries are cross-compiled
  on Windows.
- Windows is in Spanish: owner instructions give Spanish UI labels and
  `ping` output too. Windows PowerShell 5.1 is the default shell.
- Git: repo-local identity `PacifAIst` /
  `226124819+PacifAIst@users.noreply.github.com`; `core.autocrlf=false` with
  `.gitattributes` forcing LF.
- Python on this machine is `python` (3.14); `python3` is the Microsoft Store
  stub.

## Session log

- **2026-11-23, Phase 0**: verified toolchain and APIs; wrote the design
  documents and skeleton. Approved by the owner with decisions (above).
- **2026-11-23, Phase 1**: implemented `pqkex`, `ctrl`, `bundle`, `stun`,
  `mux`, `punch`, `ui`, `session`; `postqpn selftest` and `postqpn stun`.
  Test vectors (deterministic) cross-checked by a stdlib-only Python script.
  Fuzzing: bundle 22.0 M, STUN 23.1 M, control 13.0 M executions, no
  crashes.
- **2026-11-23, Phase 2**: `invite` (file and text), `join`, `status`;
  `rendezvous`, `localstatus`; triggered checks (row 12); round-0 diagnosis
  (row 13); NAT lab; binary sizes 5.6 to 6.3 MB.
- **2026-11-23, owner review**: Phases 1 and 2 accepted; #12 and #13
  approved; repository public; Phase 3 approved conditionally.
- **2026-11-23, Phase 3 (part 1)**: PSK install timing with 9 hand-written
  vectors; `mux.Bind`, `internal/tunnel` (Linux, Windows, macOS), session
  integration, `--no-tunnel`; WSL namespaces: ping, 100 MB transfer, 37.6
  minutes with 19 epochs and 0 % loss; CI real-interface test green after
  fixing three startup-delay causes.
- **2026-11-23/24, Phase 3 (part 2, owner's wrap-up list)**:
  - Row 14 built as approved: `internal/overlay` (candidates, collision
    check, 8-byte OVERLAY 0x59, symmetric choice, `--overlay`), route
    tables on all three OSes, CLOSE reason 4, vectors + Python check;
    PROTOCOL.md updated and **frozen** (header, section 15 note, row 12
    citation fixed).
  - `postqpn down` (key erasure), `--report FILE` (redacted; invite, join,
    stun, status), the phase2 test build (`-X main.testBuild=no-tunnel`),
    `scripts/dist.sh`, `dist/phase2` and `dist/phase3`.
  - CI: six targets for `test` and `tunnel-os`; `race` on three; `checks`
    with vet on six targets and short fuzz runs; `natlab` with the full
    matrix, an informational no-firewall run, a real tunnel with a 100 MB
    transfer and a packet capture checked by `tools/pcapcheck.py`; results
    in the job summary and the `natlab-results` artifact.
  - Bugs found by CI and fixed: (1) a check-then-act race in the mux's early
    WireGuard buffer stranded R's first handshake initiation (macOS, 5 s
    delay); `TestEarlyHandoverRace` reproduced it (16 stranded in 500) and
    passes now. (2) Crossing handshakes when an application on the passive
    side sends before R's initiation arrives (race job on arm64);
    reproduced locally under `-race` with CPU contention, diagnosed with
    wireguard-go's verbose log; fixed by holding the passive side's
    outgoing packets until its first handshake response;
    `TestPassiveSideDataBeforeHandshake` (1–3 ms vs 5.2 s without the fix);
    0 failures in 140 contended race runs. (3) The NAT lab's routers had no
    WAN firewall, which turns easy:easy symmetric through a confirmed
    conntrack entry; fixed in the lab, the old behaviour kept as an
    informational CI run.
  - Found while writing the threat model and fixed: forced overlay ranges
    could be public (see "For the owner's attention").
  - Corrected the hard-NAT verdict text (it promised connections to easy
    NATs that the lab shows fail).
  - Owner documents: [OWNER_TASKS.md](OWNER_TASKS.md) (T1–T6),
    [owner-results/](owner-results/) templates,
    [REVIEW_REQUEST.md](REVIEW_REQUEST.md) (send-ready, verified contact
    routes), LEGAL_REVIEW_REQUEST.md (removed on 2026-11-24 with the move
    to MIT).
- **2026-11-24, licence**: Wintun's Prebuilt Binaries License re-read
  clause by clause (it allows shipping the DLL; PostQPN uses only the 14
  `wintun.h` functions). The owner then relicensed PostQPN to **MIT** to
  avoid legal work: LICENSE, 91 SPDX headers, the CI header check, README,
  CONTRIBUTING (no CLA, pull requests accepted), DEPENDENCIES section 5;
  draft Wintun exception, legal request and T6 dropped. No code or protocol
  change.
- **2026-11-25, T1 diagnosis**: the owner's first T1 run failed (exit 5,
  two "easy" NATs). The four suspected causes were ruled out (see "T1 first
  run"). Added path diagnostics (no wire change) and the NAT lab's T1 model
  (double NAT with a port-changing carrier NAT, 60 s paste delay): all
  normal cells connect, and the symptom reproduces only with a home router
  that accepts the joiner's early probes behind a "full cone" carrier NAT.
  OWNER_TASKS T1 updated (re-run, Ctrl+C on B after a failure, T1.5 swap);
  dist/ rebuilt.
- **2026-11-25/26, role order, TTL, T5, start of Phase 4**:
  - T1 passed (owner) with the role-order limitation; role-swap hint
    shipped (45c4009).
  - **Tried, then reverted:** the joiner's pre-contact TTL. A lab study
    (8 topologies × TTL 2–14) chose 7, which was implemented as protocol
    row 15 (7c7f3b9). On the owner's real networks, 7 failed while 6 and
    5 connected (same operator, home router 7 hops away). The owner
    reverted it (ccd494c). Since 62f688b, PROTOCOL.md has changed only
    in its header and section 16 title (6bb36c8) and in section 8.3's
    port-mapping sentence (294496a); no wire change. **Parked:** the adaptive-TTL design ("T1 first
    run", deferred option). Lab tooling (`NATLAB_*_HOPS_*`,
    `NATLAB_PRE_TTL`, `natlab-ttl.yml`) kept.
  - T5 dropped: no external review, ever (decision #9 and the Phase 6
    review closed as won't do); REVIEW_REQUEST.md parked. PROTOCOL.md
    header now "frozen … No external review is planned" (6bb36c8).
  - x/crypto v0.59.0 (daa059c), as decided on 2026-11-23.
  - Phase 4 plan approved (D1–D4; order A, B, P2, P3, P1, P4). **A, port
    mapping, done** (294496a). **B, daemon split, done** (0eb26c3,
    d6fba13, cf5e95d, f178156); the lab then needed `--foreground` (9aeb358),
    because tunnel-build invite/join go through the daemon by default.
  - T3 became Windows-to-Windows (both PCs are Windows); T4 skipped (no
    Mac, Phase 6). Neither blocks Phase 4.
  - **Lesson for this machine:** bash heredocs here turn `\\` into `\`.
    It hit three times today (a CI YAML line continuation, the pipe name
    `\\.\pipe\postqpn` in two docs, a test file). Write anything with
    backslashes (Windows paths, pipe names) with the Write or Edit tool.
  - **Next session starts with P2 (mailbox).** P1 must not jump ahead.
- **2026-11-26, sign-off check and new order**: CI green on the docs-only
  commits c50fb02 (run 45793802403) and b63fe7a (run 45793868980), 17 of
  17 jobs each. Owner: **T3 first** (ready — owner has hardware; guided,
  Windows-to-Windows), **then P2**, lab test first. The P2 lab test must
  show both outcomes on the T1-like topology (mailbox mode connects through
  the opposite-order retry; static-file and text modes still exit 5 with
  the role-swap hint), recorded in PHASE4.md and in the test itself. "No
  speculative fix at sign-off" is now a standing rule ("Rules every session
  inherits").
- **2026-11-27, T3 and a usability fix**: T3 **passed** (guided,
  Windows-to-Windows, build 9aeb358; owner-results/T3.md), so the Phase 3
  STOP is closed. Findings:
  - **Bug, fixed:** a reply code pasted with the ```` ``` ```` a messenger
    adds made the inviter wait silently: the prompt found `PQR1-`, could
    not parse the trailing backticks, and waited for a continuation line
    until twice a code's length. Fix: `bundle.FindCode` and
    `bundle.TrimDecoration` find the code inside decoration (`join` and the
    reply prompt), and the prompt reports an unreadable code once a whole
    code's length is in. The parsers are unchanged (PROTOCOL.md 5.8 still
    holds), no protocol change. Tests: `TestFindCodeDropsDecoration`, and
    `TestInviteJoinMessengerCodes` (hangs and fails without the fix);
    FuzzBundleParser checks that FindCode never changes a valid code.
  - **Observation, open:** the first six encrypted pings on A were answered
    together about 6 s after `Tunnel up` (then about 1 ms on Wi-Fi). Likely
    B still configuring its adapter on its first Wintun install;
    unconfirmed without B's report. If it recurs, look at whether interface
    setup on Windows holds up the session loop.
  - **Guidance lessons:** the laptop opens cmd by default; the messenger
    drops `_` outside code blocks (commands for B now avoid `$_`); and
    Claude's step "press ↑ on B" reused the first invite after A had made a
    second one (a guidance error, not a product bug). Recorded in
    OWNER_TASKS.md T3.
- **2026-11-27, P2 step 1 results (e010b9c): two failures, stopped for
  the owner.** CI on 432f1b1: 17/17 green.
  - **P2 lab, run 45957977637: 5 of 6 cells as required.** T1 order:
    mailbox connected in attempt 1 (inviter first); text and static file
    exit 5 with the role-swap hint (static file really downloaded from the
    lab web folder). Mirror: text and static file connected. **Mirror,
    mailbox: failed** (required: connects in attempt 2). The order logic
    ran as designed (attempt 1, pause, attempt 2, exit 5 without the
    hint), but neither device received a packet in either attempt. B's
    STUN check after the failure: public port 50002 → 48307. Cause not
    proven. Leading hypothesis: B's home router still held, or got back,
    the stale state from attempt 1 (the inviter's packets taken into its
    own stack), so B's attempt-2 packets left through a remapped port that
    A's filtering carrier NAT drops. Not explained yet: why a fresh STUN
    flow also came out remapped. Next step proposed: an instrumented lab
    run (conntrack tables of B's home router and both carrier NATs after
    attempt 1, at the end of the pause, and early in attempt 2), no
    product change.
  - **CI on e010b9c: red.** `race (macos-latest)`:
    `TestProbeOrderRetryConnects` failed (the other 16 jobs green, the
    other two order tests green everywhere). Reproduced in WSL with
    `-race`: 3 of 15 runs fail, no data race. **Diagnosed: a logic bug in
    order.go.** When the inviter enters the pause, a late probe from the
    joiner's still-running attempt 1 counts as "the other side went
    first", so the inviter starts attempt 2 at once, skips the pause, and
    gives up before the joiner's real attempt 2 (evidence: the inviter
    received exactly the joiner's attempt-1 probes and none of its
    attempt-2 probes). Not the cause of the lab failure (there the inviter
    received nothing). Fix proposed, not applied: during the pause an
    arriving probe is answered but starts nothing; only `go2` (inviter)
    or the end of the pause (joiner) starts attempt 2; plus a test that
    starts the joiner late on purpose, so the bug fails every time.
  - Mailbox not started (owner: only from a green P2 lab).
- **2026-11-27, owner's decisions on the two failures** (both approved, fix
  first, then one diagnostic run):
  - **Framing (owner):** "T1-like mailbox: works. Retry for mirror order:
    unproven, under investigation." Mailbox mode already fixes the owner's
    real T1 failure in attempt 1, without the retry; the retry is for the
    mirror case, which the owner never hit, so the mirror failure does not
    make the mailbox useless. P2 is still not done on 5/6: the retry is
    either proven or removed. Acceptable outcomes if it stays unproven:
    document the mirror case as a known limitation of the retry, or rely
    on the Phase 4 relay for it.
  - **Order-logic fix applied:** during the pause an incoming PROBE is
    answered but starts nothing; only `go2` (inviter) or the end of the
    pause (joiner) starts attempt 2. **Attempt 1 unchanged.** Recorded in
    PROTOCOL.md section 8.5 and row P2 (protocol-visible ordering; owner).
    New test `TestProbeOrderPauseIgnoresLateProbes` (joiner starts 300 ms
    late): failed 5 of 5 before the fix, passes after; all order tests 15
    of 15 under `-race` in WSL (before: 3 failures in 15).
  - **Diagnostic lab run, mirror cell only, one run, no product change:**
    connection tables at three moments saved as artifacts, and a STUN
    query on B's own flow (same source port) before the run, after
    attempt 1 and after attempt 2. Refutation rule (owner): the
    leftover-state hypothesis predicts that this STUN port stays the same;
    if it changes, the hypothesis is refuted, and that is recorded and not
    patched up. If the run is inconclusive: stop and report, no second
    diagnostic run.
  - **Correction before the run (Claude, recorded before any data):** the
    earlier statement "a fresh STUN flow should not come out remapped" was
    wrong. Linux NAT gives a new flow the existing mapping of the same
    source address and port (endpoint-independent mapping; nf_nat
    `find_appropriate_src`), so while B's remapped flow to A is alive, a
    fresh STUN query from 10.2.0.2:40002 leaves through B's remapped
    home-router port too, and the carrier NAT (MASQUERADE --random-fully
    for any port but 40002) gives it a random public port. The 48307 of
    the failed run is therefore consistent with the leftover state. The
    owner's criterion ("if the STUN port changes, the hypothesis is
    refuted") rests on that wrong statement. Both are reported.
    **Predictions of the leftover-state hypothesis, per moment:** M0 before
    the run: 50002. M1 after attempt 1: not 50002; pq-nat-b holds an
    unreplied entry from A's address to 100.64.2.2:40002 (A's packets taken
    into the router's own stack), and B's flow to A uses another port. M2
    end of the pause: those entries gone (they are unreplied; the run
    records the kernel's UDP timeout). M3 early attempt 2: either the
    stale entry is back (and the capture shows A's packet arriving before
    B's first one) or it never expired; **if instead the tables are clean
    and B's flow leaves through 40002 → 50002 and attempt 2 still fails,
    the hypothesis is refuted** for attempt 2. M4 after attempt 2: 50002 if
    attempt 2 used port 40002. A 50002 at M1 would refute it for attempt 1.
  - **Diagnostic run 45967101446 (9a27754, the one run): conclusive.** The
    mirror cell **connected in attempt 2** (safety 924 881). Fresh STUN
    from B's port: M0 50002, **M1 64222**, M4 50002. B's home-router
    table: M1 has the unreplied entry 198.18.1.2:50001 → 100.64.2.2:40002
    (A's packets taken into the router's own stack) and B's flow to A
    remapped to router port 20006; M2 is empty (kernel UDP timeout 30 s);
    M3 shows B's flow to A on port 40002, answered. Every prediction
    recorded before the run holds. By the owner's literal criterion (the
    STUN port changed at M1) the hypothesis would count as refuted; by the
    corrected predictions it is confirmed, and the tables show the
    leftover state directly. Capture, start of attempt 2: B's first packet
    left at 08:39:48.522, A's first packet arrived at 08:39:48.536. **B was
    first by 14 ms**, and that decided the attempt. **Explanation of the
    first run's failure (strongly supported, not observed, since run 1
    had no capture):** the start of attempt 2 is a race. The joiner posts
    `go2` and probes at the same moment, and the inviter starts as soon as
    it sees `go2`. When the inviter's first packet wins, it recreates the
    leftover state and attempt 2 fails; run 1's STUN after attempt 2
    (48307, remapped) fits exactly that. Attempt 1 has the same race in
    the other direction. **Proposed fix (protocol 8.5, needs the owner's
    approval):** the device that goes first sends its first PROBE and only
    then posts its signal, so the order follows from cause and effect, not
    from timing. This changes attempt 1 too (the inviter posts `go1` after
    its first PROBE instead of at the same time). Validation proposed:
    natlab-order with the mirror cell repeated, as a test of the fix, not
    a further diagnostic run.
- **2026-11-27, causal order (owner approved, with guardrails):** rule:
  the device that goes first sends its first PROBE, then posts its signal;
  attempt 1 is now causal too (PROTOCOL.md 8.5, row P2). Unit tests check
  it directly (the inviter's first probe precedes `go1`, the joiner's first
  attempt-2 probe precedes `go2`): 10 of 10 with the rule, 5 of 5 failing
  without it. Guardrails: the T1-like cell must stay 100% (any failure:
  revert and report); `natlab-order.yml` is now a required gate on every
  push, with the T1-like and mirror mailbox cells repeated 20 times each.
- **2026-11-27, validation of the causal order (69d0131, natlab-order
  45970782293; CI 45970782318 17/17 green): T1-like 20 of 20, mirror 7 of
  20.** The six-cell table passed; the 13 mirror failures are all real
  (exit 5 after both attempts, nothing received, B's port remapped after
  attempt 2), the same signature as the first run. The causal order did
  not make the retry deterministic, so the start race was not the whole
  cause; per the owner's scope bound it was not investigated further.
  **Fallback taken (owner's rule): retry parked, causal-order design kept
  in §8.5 for whoever picks it up.** The code now has the inviter-first
  attempt only (causal; exit 5 with the role-swap hint, as static and text
  pairing); the retry's code is in git at 69d0131. The gate repeats the
  T1-order mailbox cell 20 times; the mirror mailbox cell now requires
  exit 5 with the role-swap hint. **The mailbox is not blocked by the
  retry: an attempt-1-only mailbox is a shippable state.** Next: P3, the
  relay (owner). Gate on 3d723c8 (natlab-order 45974403173): six cells
  pass, the T1-order mailbox cell 20 of 20 with the trimmed code, the
  mirror mailbox cell exit 5 with the role-swap hint; CI 17/17.
- **2026-11-27, P3 relay built** (9c38b4a relay core and invite field,
  efd72ea sessions use the relay, 7f104a9 commands, fe9ac0e lab and CI
  gate, then the docs). `internal/relay` (tickets, `0x5F` messages, the
  server), the invite's `RELAY` flag and ticket, mux wrapping, the relay
  candidate probed at priority 4, BIND keepalive, `postqpn relay`,
  `invite --relay … --relay-key-file …`, daemon support (the CLI reads the
  key file). Tests: no, wrong and expired tickets refused with no answer;
  two in-process sessions with dead direct candidates connect through a
  real relay (and do not with a ticket from another key); FuzzRelay 5 min,
  89.1 M executions. **CI 45987721771 17/17: the NAT lab connected
  `hard:hard` and the T1 failure topology through the relay**; natlab-order
  gate green. Two deviations from the approved text, in row P3: BOUND (2
  bytes) needed a mux classification rule, and BIND repeats every 1 s
  until answered. Owner (2026-11-27): getting a VPS for tests later, so
  V1 (the relay on a VPS, two real networks) is the open P3 item. Next by
  the owner's order: P2's mailbox (attempt 1 only), then P1, then P4.
- **2026-11-28, V1a and the Android app.** V1a passed (relay on the
  owner's VPS rescued the T1 topology; tunnel and ping through it).
  Android app (owner: "let's try to have an android app running today"):
  stage 1 (join without a tunnel) and stage 2 (the tunnel through
  VpnService) built in CI (android.yml run 46122121384, APK 6.2 MB, arm64
  and armv7, test-signed). Go core via gomobile (`mobile`, x/mobile pinned
  at 1977704), plain-Java screen, no Gradle; logo `assets/logo.svg` (also
  for the website). The first CI build failed on Java lambdas against
  android.jar; fixed with anonymous classes, compiled and dexed locally
  before the second push. Next: the owner's first phone test
  (docs/ANDROID.md).
- **2026-11-28, Android app works on the owner's phone**: phone on mobile
  data joined an invite from the PC (relay offered), tunnel up, ping from
  the PC to 10.77.0.2 through it 4/4 (134-310 ms; path not reported).
  Owner: "the interface is terrible"; UI v2 proposed (docs/ANDROID.md).
  Owner asked whether "what is my IP" changes: no (only the tunnel's /24
  goes through the VPN); that is the exit node, P4.
- **2026-11-28, the phone uses the VPS as its VPN.** P4 exit node pulled
  forward (53eb337, da0e5e4; CI and android.yml green). Owner's leak test
  on the phone through the VPS exit: the VPS's address, no IPv6 address,
  no WebRTC address, DNS answered by Cloudflare in the VPS's country.
  Owner: the interface still has big fonts and no logo, and switching
  apps lost the connection. Fixed: the session runs as a foreground
  service with a notification (the screen reattaches to it), the screen
  tidied (logo header, normal sizes). Owner asked whether a PHP file on
  the Namecheap hosting could do the job: not as a VPN or relay (shared
  hosting runs PHP per web request and cannot keep UDP sessions); it is
  the planned home of the mailbox (P2), which removes the copy-paste.
  Owner (twice): desktop exit clients (Windows, Linux, …) and newbie
  tutorials for every platform in the repo; started next.
- **2026-11-28, desktop exit clients and the beginner guides.**
  `--exit-via-peer` on Windows, Linux and macOS (28dc160): all IPv4 into
  the tunnel as two /1 halves, IPv6 as ::/1 and 8000::/1 dropped in the
  tunnel, a pin (host route copying the peer's current path, follows
  roaming), DNS 1.1.1.1/9.9.9.9 via systemd-resolved (Linux) or the
  adapter plus metric 1 (Windows), a DNS note on macOS. Everything but
  the pin belongs to the tunnel interface, so a crash leaves no broken
  routing. New tests: parsers (every OS), session wiring, TestRealExitClient
  (CI, six systems: the OS's ping to 198.51.100.7 answered through the
  tunnel, the pin kept, nothing left), NAT lab `exit` (what-is-my-IP sees
  the exit while connected, B's own address before and after). Local:
  Windows path lookup checked on this PC; the lab could not run here (WSL
  has no iptables). Beginner guides `docs/guides/` (start here, install,
  VPN on a VPS, two devices, Android, troubleshooting); the `desktop`
  workflow builds the six targets as one artifact (`postqpn-desktop`,
  folders per system, the program always `postqpn`), like the APK; not a
  release. README status brought to Phase 4. The lab's exit cell failed
  its first run on two test bugs (setup's cleanup deleted B's
  resolv.conf, so resolvectl in the namespace reached the host's
  resolver; the forwarding check ignored the runner's inherited value);
  fixed in 36d7606 with a product guard (systemd-resolved only when its
  stub listens in this namespace). **CI 36d7606 all green (ci 17/17,
  android, desktop, natlab-order); lab exit cell `RESULT: PASS`.**
- **2026-11-28, owner tests and the next plan.** Windows 10 through the
  VPS exit: passed (the VPS's address, only Quad9 DNS); Android with the
  background fix: passed (only Cloudflare DNS); owner-results/P4.md. The
  owner asked for the stronger Windows DNS rule anyway: NRPT for "."
  (8dfdbe7, CI green, the rule checked on both Windows runners), owner
  retests. Owner's usability questions answered (the VPS session dies
  with SSH; hotspot traffic bypasses Android VPN apps without root; the
  app's paste did nothing because of the owner's commands). New plan,
  written before any code (owner: "only plan and update md files"): P5
  remembered devices (opt-in), U1 scripts, U2 app usage and speed, L1
  several devices on one VPS, H1 hotspot options (PHASE4.md P5 and 3b).
- **2026-11-28, P5, U1, U2, L1 built.** Owner: "--remember, your
  proposal, (a) don't touch it"; "start developing and testing, not
  overcomplicating". Remembered devices (17bdd2c): OVERLAY bit `0x20`,
  records after epoch 1, RESUME/RESUMED (`0x5E`) on `postqpn serve`'s UDP
  51900, the key replaced after each reconnect with a pending key on the
  server (an old copy is refused and reported), `connect`, `devices`,
  `forget`; PROTOCOL.md 8.7 and row P5. Found while building it: one
  server could run only one exit session (`pqn0` fixed, forwarding
  restored by the first session to end); fixed with `pqn%d`, a range per
  serve session and forwarding kept until the last one. Scripts and the
  app (4feb303): `scripts/home/`, the app's remember switch, Connect,
  speed, usage, graph, details; the CLI ends cleanly on SIGTERM. Unit,
  session and CLI tests green locally (race clean for the new code). CI:
  the first two runs' natlab job hit its time limit, because the
  `remember` cell hung at its end (my lab bug: `kill -INT` reached the
  subshell of a backgrounded `nsx`, and the wait had no bound); the
  `scripts` job failed on three shellcheck notices. Both fixed in
  c4c1bf4 (bounded waits, serve stopped by its command line, logs kept,
  per-cell timeouts, job limit 50 min).
  **CI c4c1bf4: natlab green with the new cells:** `remember` PASS (two
  reconnects without codes, the exit's address each time, an old copy
  refused and reported, nothing left) and `multi` PASS (three devices at
  once on pqn0/pqn1/pqn2 with 10.77.0/1/2.0/24, b2 left while b and c
  kept working with forwarding on, nothing left at the end); every other
  job green except `scripts` (the shellcheck directive), fixed in
  dc06dbc, where `scripts` is green (shellcheck, PowerShell parse,
  vps-setup.sh install, update and uninstall on a real VM).
- **2026-11-28, deploy.bat failed on the owner's PC** (`NativeCommandError`
  at the first, password-free SSH check). Cause, reproduced locally:
  Windows PowerShell 5.1 with `$ErrorActionPreference = 'Stop'` turns
  anything ssh.exe writes to its error output into a crash, even with
  `2>$null`, so the expected "no key yet" answer stopped the script before
  it could install the key. Fixed in both .ps1 scripts (Continue, every
  result checked explicitly). Also found: PowerShell's `-match` ignores
  case, so the user-name check now uses `-cmatch` and catches a password
  typed at the user prompt (it happened); the key is uploaded with its CR
  stripped, with single quotes only (5.1 mangles double quotes in native
  arguments). New CI job `scripts-windows` runs deploy.ps1 in PowerShell
  5.1 down that path (against github.com, which refuses every key): green
  in 9e1662b, with `scripts`. The owner was told to change the VPS
  password, which appeared in the chat.
- **2026-11-28, Android: Paste invite and connect did nothing on the
  owner's phone** (Windows through run.bat works; Ctrl+C ends it). Not
  reproduced on an emulator (Android 13, x86-64 core added to the build
  for it): the same flow there reaches "Send the reply code back". The
  code had one silent path (a session marked running) and only toasts for
  the others. New build (this commit's parent): every step is shown in the
  card and the log, errors with their trace; invites can also be shared
  from the messenger (Share > PostQPN, no clipboard); the notification
  question comes at start (on Android 13 it opened together with the VPN
  dialog); a pending invite survives Android recreating the screen.
  Waiting for the owner's retest (or the phone's log over USB).
  **Cause found over USB** (the phone is a Motorola moto g72, Android 13,
  not the Mi A1): Proton VPN is set as the phone's Always-on VPN, so
  Android's VPN dialog closed itself about 0.27 s after it opened
  (ConfirmDialog refuses a second VPN app while another is always-on), and
  the app got RESULT_CANCELED. Not a PostQPN bug, but the app said
  "allow it" when nobody had been asked. Fixed: a refusal within 1.5 s is
  explained (another app is the Always-on VPN) with an **Open VPN
  settings** button; the guide says so. **Owner: "it works now"** after turning off
  Proton's Always-on VPN; checked over USB: the phone's VPN is PostQPN's
  (tun0 10.77.0.2, DNS 1.1.1.1/9.9.9.9). owner-results/P4.md.
- **2026-11-28, wrap-up of features 1-3** (owner: "all correct, finish any
  missing developments, update the GitHub for newbies"). Android test
  builds can use one fixed key (android/build.sh with the secrets
  ANDROID_TEST_KEYSTORE_B64 / _PASS; the key on the owner's PC, outside the
  repo): checked on an emulator that a build installs over the previous one
  and keeps the VPN permission. Setting the secrets from here was refused
  by the permission settings, so CI still signs with a one-off key until
  the owner adds them; dist/android holds a build re-signed locally with
  the fixed key. Newbie docs: README quick start (deploy.bat/run.bat,
  deploy.sh/run.sh, the APK), the guides' easy way, a table of the files
  in the download, troubleshooting for the scripts and for another app's
  Always-on VPN. Downloads kept 90 days.
- **2026-11-29, five fixes from the pre-submission review** (owner: fix
  all five before the paper's final version). Each has a test that fails
  without it (checked by restoring the old behaviour):
  1. Exit-client roaming (b914a1f): a desktop exit client moved its pin to
     the source of any authenticated packet, so an on-path attacker could
     choose which address bypassed the tunnel; now only announced
     addresses (PROTOCOL 7.5). `TestExitRoamingSourceRewriteAttack`.
  2. Record identifier (c9b17f4): RESUME carried the record's fixed id;
     now a tag derived from the current key (PROTOCOL 8.7; wire change,
     same size). Reports only for authentic messages under retired keys.
     `TestResumeHidesDeviceID`.
  3. Remembered-device lockout (45e29ad): the client keeps its confirmed
     key beside the new one and falls back; the server keeps every
     successor. `TestRememberLostWindowNoLockout` (end to end),
     `TestDeviceThiefCannotLockOutDevice`. Old records migrate on load.
  4. Fuzzing the reconnect port (66586ec): `FuzzResume`, 5 min 30 s, 24.0
     million executions, no crash; in CI.
  5. Android 60-second disconnect (f3ea9a3): PeerSilence was 60 s, so a
     sleeping phone's session ended after a minute; now a warning at 60 s,
     pings every 25 s while silent, the end after 30 minutes (the key's
     maximum age), wall-clock ages. `TestDefaultTimingToleratesSleep`,
     `TestSessionSurvivesPeerSleep`.
  The RESUME format changed, so both sides of a remembered pairing need
  the new builds; old records load as they are. Benchmarks re-run on
  f3ea9a3 (TESTING.md "Costs"): sizes unchanged, times within noise.
- **2026-11-29, fix 6: a regression of fix 5, found by the owner on the
  real phone.** After pairing in PuTTY (`invite --foreground --remember`)
  and closing PuTTY, the app kept sending and received nothing. Causes: (1)
  closing the SSH window sends SIGHUP, which killed `postqpn` outright, so
  the phone was never told; (2) fix 5 made *both* sides tolerate 30 minutes
  of silence, so the phone kept the dead session; (3) the app never
  reconnected by itself. Now: SIGHUP ends a session like Ctrl+C (CLOSE to
  the peer; `TestHangupEndsSessionCleanly`, Unix: without the fix the
  process is killed, exit 129); silence is judged per side: the inviter
  (server) tolerates 30 minutes (a sleeping phone), the joiner (the app,
  `connect`) ends after 60 s without anything heard *while it ran* (its own
  sleep does not count; `TestJoinerDetectsLostInviter` fails without it:
  the joiner waited until the key expired); the Android app reconnects by
  itself to a remembered server (pauses 2 s to 60 s, for as long as it
  takes, like a commercial VPN app (owner); only Disconnect stops it; with
  the exit node a block-all interface is held meanwhile, a kill switch, so
  nothing leaks). Each reconnect is a new session with fresh post-quantum
  keys; one session still ends when its key cannot be refreshed for 30
  minutes (a security rule, kept). `TestSessionSurvivesPeerSleep` now freezes
  the joiner's event loop, as a suspended phone does. Docs: PROTOCOL 13,
  ARCHITECTURE 4.2, TESTING, troubleshooting, the Android guide.
- **2026-11-29, fix 6 confirmed and the code frozen at ae560c0.** CI on
  ae560c0: all 22 jobs green (ci 19, desktop, android, natlab-order). The
  owner tested the new builds on the real phone: after pairing over SSH and
  closing the SSH window, the app reconnects by itself to the server's
  service ("app ok"). The anonymised review artifact was rebuilt from
  ae560c0 (212 files, 521 658 bytes, SHA-256
  206aa6038048d6b5bd398e1b256a35523c227c150c1d94865d4efcb06d344c9c): vectors
  regenerated in the copy, all Go tests and the independent vector check
  pass there, identity scan 0. Where it is hosted and its link stay outside
  the repo (`paper/`, untracked), as before.
- **2026-12-14, faster reconnect and app polish (owner: "it takes a random
  2-30 seconds to go from connecting to connected, most of times around 11").**
  Cause: `RunConnect` ran the full `prepare()` before sending RESUME: STUN
  NAT discovery for IPv4 and then IPv6 (each request retries until it gives
  up after 7.5 s; IPv6 STUN often never answers on mobile networks) and, on
  desktops, a router port-mapping attempt (2.5 s). A reconnect uses none of
  it: the server answers the address the RESUME came from and the client
  offers no candidates. Now `RunConnect` opens only the socket; invite, join
  and serve are unchanged. `TestConnectSendsNoSTUN` (a STUN server that
  counts requests and never answers): without the fix 4 requests and 8.9 s,
  with it 0 requests and the whole test, pairing included, in 2.1 s.
  Android: **Remember this server** is now on by default (as **Use as VPN**
  already was); a small green **♥ Donate** button (whydonate.com page)
  replaces the "Experimental, unaudited" line, the version stays beside it
  (the README keeps its warning); target API 35 → **36** (required by
  Google Play for new apps and updates since 2026-08-31), with the screen
  kept clear of the system bars for Android 15+ edge-to-edge drawing; the
  version code now counts the commits (Play needs it to rise; the CI
  checkout fetches the full history for it); the build also makes
  `postqpn-android-arm64.apk`, 64-bit ARM only, under half the size of the
  universal APK. Java compile-checked locally against android-36.1.
- **2026-12-14, Windows tray app `postqpn-tray.exe` (owner: "leave our
  command line as it is … a new GUI near the clock … same features as the
  App").** New `cmd/postqpn-tray`; the CLI, `run.bat` and the session code
  are unchanged. `engine.go` (any OS, unit-tested) runs `session.RunJoin` /
  `session.RunConnect` like the `mobile` package does for Android, reads
  the output lines into the headline (connecting, reply code, connected,
  safety number), and reconnects to the remembered server by itself with
  the Android rules (not after exit codes 0, 2, 130; pauses 2 s doubling to
  60 s, reset after a tunnel came up; Disconnect ends it). The Windows UI
  (`main_windows.go`, tailscale/walk, native Win32): a 2-second borderless
  "Loading…" splash, then the window (Paste invite and connect, Connect to
  the remembered server, Copy reply code, Disconnect, Use as VPN and
  Remember this server both on by default, Forget, speed, data used today
  and this month in `tray-usage.json`, the details, a green ♥ Donate
  button) and a tray icon (grey, or navy and teal when connected; menu
  Open, Connect/Disconnect, Donate, Quit). Closing the window keeps it in
  the tray; Quit disconnects first (routes and DNS restored). One instance
  at a time (named mutex). The logo is drawn in Go (`logo.go`); the exe icon
  `winres/icon.png` is generated from it (`TestIconFile`). The manifest
  (administrator, common controls 6, per-monitor DPI) is embedded by
  go-winres in the `desktop` workflow, which now puts `postqpn-tray.exe`
  in both Windows folders and in SHA256SUMS (run.ps1 and run.sh match only
  `postqpn.exe`/`postqpn`, checked). Checked on this PC with a non-elevated
  preview build and screenshots: two walk quirks fixed on the way (an empty
  toolbar every MainWindow creates drew a band over the header, so it is
  hidden; `Canvas.BoundsPixels` is the screen's size, so custom painting
  uses the widget's own bounds). Known gap, in the guide: no kill switch
  between a drop and the reconnect (Android holds a block-all interface;
  Windows would need a WFP filter). Guide: `docs/guides/windows-tray.md`.
- **2026-12-14, security update: go1.27.5, x/net v0.64.0, x/crypto
  v0.60.0.** govulncheck found four standard-library vulnerabilities
  reachable with go1.27.4 (GO-2026-7052, -7051, -7049 in `net/http`,
  -7038 in `encoding/json`; two also in x/net v0.62.0). Taken at once,
  under the new exception to the two-week rule (DEPENDENCIES.md 5c). All
  tests pass, the vector check matches, govulncheck clean for Windows,
  Linux and macOS.
- **2026-12-14, security scanners and badges (owner's brief; the repo is
  public again).** `.github/workflows/security.yml`: CodeQL
  (`security-extended`; Go with autobuild, Java, Python and the workflows
  without a build), Semgrep (container 1.187.0 pinned by digest; public
  packs golang, java, secrets, github-actions; metrics off; `testdata`
  excluded, its keys are test vectors) and Snyk (CLI v1.1309.0; skipped
  with a notice while `SNYK_TOKEN` is not set), on pushes to main, pull
  requests and weekly; SARIF to the Security tab, findings do not block a
  push. Optional Cejel 0.6.12 certificate over the SARIF files: run with
  read-only rights, published by a separate job (no third-party code) to
  the `badges` branch. Every action pinned by SHA, versions at least two
  weeks old; actionlint clean. README: CodeQL, Semgrep and Snyk badges at
  the top; OpenSSF and Cejel commented until registered.
  `docs/guides/security-badges.md`: the owner's steps and the OpenSSF
  Passing form answered criterion by criterion with evidence;
  CONTRIBUTING.md gained the test policy and a bug-report section.
  **Found: private vulnerability reporting is off**, although SECURITY.md
  points to it: an owner step (guide step 1). CodeQL default setup is
  "not-configured", as the advanced setup needs.
- **2026-12-14, QR codes, the tray panel, the security line (owner: "all
  working" after the tests; then a QR on the server, a Scan QR button
  next to Paste, Donate top right, a better-looking Windows app that slides
  out from the clock like ProtonVPN, and the passed security scans shown
  in both apps and the splash).** No change to the protocol, the session
  code or the engine.
  - Server: `postqpn invite` draws the text code (or a complete `--url`
    link) as a QR code under it (`internal/qr`, rsc.io/qr, half-block
    characters, light modules drawn for dark terminals, quiet zone 2:
    a full text invite is a version 20 code, 101 columns). Only when stdout
    is a terminal (`isTerminal`): run.bat and run.sh read the output
    through a pipe and get none, which also keeps their pipe from filling
    while they wait (run.ps1 reads the VPS's output only after pairing; a
    QR code is about 15 kB). `--no-qr` turns it off; the daemon gets it as
    `no_qr` (absent means on, so an older daemon is never sent an unknown
    field by default). `TestLines` (the drawing read back equals the
    matrix), `TestPrintQR` (terminal only, never in ASCII mode).
  - Android: **Scan QR** next to **Paste invite and connect** (owner: two
    ways, not one instead of the other). The phone's camera app takes the
    photo (ACTION_IMAGE_CAPTURE, no camera permission) and writes it
    through a private `QrPhotoProvider` (FileProvider is AndroidX, which
    the Gradle-free build does not have); the photo is decoded at about
    2000 and 1000 px by `mobile.DecodeQR` (gozxing; the picture and its
    inverse). `TestDecodeQR`: what the server draws decodes back exactly,
    also inverted and with noise. Donate moved to the top right; at the
    bottom "✓ Passed CodeQL and Semgrep security scans" and the version.
  - Windows tray: redesigned with the frontend-design and ui-ux-pro-max
    skills. A borderless panel that slides up (short slide and fade, like
    the system flyouts; none with Windows animations off) next to the
    clock on the monitor where the icon was clicked, hides when another
    window is clicked or on Escape, no taskbar button, rounded corners and
    shadow on Windows 11, dark scrollbars. Dark "deep sea" palette from
    the logo (navy, one teal accent, amber while reconnecting), a status
    ring echoing the logo, drawn buttons and switches (anti-aliased in Go,
    `art.go`, `TestArt`; hover, pressed, keyboard focus shown only after
    Tab, Space/Enter, hand cursor) because Win32 controls cannot be
    coloured dark; only the buttons that apply are shown; details folded;
    Donate top right; the security line on the panel and the splash.
    Checked with preview builds and screenshots (a preview runs under its
    own instance name, `-X main.instanceName`, next to the real app).
  - Wording: the apps say "Passed CodeQL and Semgrep security scans", what
    is true today (0 open alerts). Not "audit": no human audit has taken
    place (README: unaudited). Snyk is added to the line once `SNYK_TOKEN`
    is set and it has run.
  - Console windows (owner: "when windows app run it does a lot of quick
    console pop-ups"): the tunnel's networking commands (netsh, route,
    PowerShell, through `tunnel.run` and `netroute.Table`) now start with
    CREATE_NO_WINDOW on Windows. A console program shares its console, so
    the CLI never showed them; the windowed tray app flashed one per
    command.
  - One `TestExitNode` failure in a full parallel run ("exit started …,
    stopped true"); 8 of 8 alone pass: a timing flake under load, to watch
    in CI.
- **2026-12-15, kill switch and always-on in both apps (owner: VPN review
  sites expect them).** Website, SEO plan and video kit are planned
  (plan file); the website's external leak check will be ipleak.net.
  - Windows tray: **Kill switch** (default on; only with Use as VPN):
    WireGuard for Windows' WFP firewall package (dynamic session: removed
    by Windows when the app ends or crashes) permits this process (its
    connection to the server), the tunnel interface (LUID looked up by
    the interface name PostQPN), loopback, DHCP, NDP and blocks the rest.
    Engaged when the session prints that all traffic goes through the
    server; kept between a drop and the reconnect (rebuilt for the new
    tunnel's LUID); released on Disconnect, the end, Quit or the switch.
    `TestKillSwitch` (Windows, administrator, so it runs on the CI
    runners and skips on a normal PC): another program (curl) still
    reaches loopback, its connection elsewhere is refused at once (exit 7,
    not a timeout), this process passes. **Start with Windows**: a
    scheduled task at sign-in with highest privileges (no UAC prompt each
    time) runs `postqpn-tray.exe --autostart`: no splash, no panel,
    connects to the remembered server. Switches saved in
    `tray-settings.json` (`TestSettings`). Panel height 720 (two more
    switches; it scrolls on small screens).
  - Android: **Kill switch** switch (default on): the block-all "hold"
    interface while reconnecting is now only with it (and Use as VPN), as
    before by default. **Always-on VPN…** opens Android's VPN settings with
    the steps (an app cannot turn Always-on or "Block connections without
    VPN" on itself); the line under it shows what Android reports
    (isAlwaysOn/isLockdownEnabled, API 29+). The service now accepts the
    start by Android itself (always-on, or after a restart): it connects to
    the remembered server with the saved switches (SharedPreferences
    "settings", written whenever a switch changes); before, it stopped.
    Lockdown still lets the VPN app itself reach its server.
- **2026-12-15, fixes after the owner's test of the 6707741 builds.**
  - **Windows kill switch did not work**: CI's `TestKillSwitch` (both
    Windows runners, administrator) failed with "The specified group does
    not exist": WireGuard for Windows' firewall package permits its own
    traffic by exe path AND service SID, which a desktop program does not
    have, so on the owner's PC it could not engage either (the panel would
    have said "The kill switch could not start"). Now `internal/wfp`, a
    copy of that package with `permitSelf` matching the exe path alone
    (DEPENDENCIES.md 5b-3; upstream's layout test copied too); the module
    is gone from go.mod.
  - **QR code is opt-in** (owner: in an 80-column PuTTY window it wrapped
    and broke, was taller than the screen, and mixed with the text when
    copying): `postqpn invite --qr`; without it the output is as before.
    Daemon field `qr` (absent: off).
  - **Panel** (owner: text wrapping, big buttons with small text): short
    status texts (one line), the safety number on its own line with a
    small "Compare it with the other screen" under it, button text 11 pt
    and buttons 40 px; walk ignores `Visible: false` at creation for
    labels, so the safety lines are hidden after creation (as the log).
  - **Tray icon dot** (owner): green when connected, red otherwise
    (`TrayIcon`, `TestTrayIcon`), drawn into the logo at any size.
- **2026-12-15, QR code removed from the server and the Android app**
  (owner, after `postqpn invite … --qr` failed on the VPS with "flag
  provided but not defined: -qr", because the VPS still ran the build from
  before c84df81: "remove from server and app as we said"). Gone: the
  invite's QR code and the `--qr` flag, the daemon's `qr` field,
  `internal/qr`, the session's QR printing and terminal check, the
  printer's ASCII mode, `mobile.DecodeQR`; in the app the Scan QR button,
  its photo provider and strings (the steps say "Paste invite and connect"
  again). The six server files only the QR commits had changed are back to
  their state before fad211e; `go.mod`/`go.sum` are identical to that state
  (the four QR modules are gone, DEPENDENCIES.md 5b-2). Kept: Donate top
  right, the security line, the kill switch and always-on, the panel fixes
  and the tray icon dot. A daemon from these builds refuses a `qr` field
  (strict decoding), so the command line and the daemon must come from the
  same build (they always do: one binary).
- **2026-12-15, website postqpn.com (plan part E) and the screenshots (A).**
  - `website/`: one page in English, Spanish and Chinese (`/`, `/es/`,
    `/zh/`) plus privacy and legal pages, built by `node build.mjs` without
    dependencies (the plan said Astro; a zero-dependency build fits a
    security project better and needs no npm install). Hero with the
    owner's slogan, a live "key that lives two minutes" ring (a random key
    on PostQPN's 120 s rhythm, labelled as a demonstration) and the arXiv
    whitepaper (2612.18453, title checked on arXiv); harvest now, decrypt
    later; the apps (real screenshots); the video (owner's temporary link
    g7PNS3nt2VI, youtube-nocookie, loaded only when scrolled to, or on a
    click with reduced motion); three steps with OS tabs and a copy button
    per command line, the SmartScreen "?" pop-up, the APK button; the
    connection check (Cloudflare Pages Function `/api/ip`: address,
    network, place; WebRTC in the browser; DNS explained; ipleak.net as the
    external check); FAQ with the kill switch and always-on trade-offs and
    how to turn them off (plan C); footer with hello@pacifaist.com and the
    security badges, proxied by a second Function (`/badge/NAME`) so
    visitors never contact the badge services. Self-hosted OFL fonts
    (Anybody, Atkinson Hyperlegible Next), strict CSP in `_headers`, no
    cookies or analytics. SEO: titles and descriptions per language,
    canonical + hreflang (x-default), Open Graph images per language,
    JSON-LD SoftwareApplication + FAQPage, sitemap with alternates,
    robots.txt, IndexNow key file. Downloads point to
    `releases/latest/download/…`: they work once the owner approves a
    GitHub release. Deploy steps (Cloudflare Pages, Namecheap nameservers)
    in `website/README.md`. Checked in Chrome at 1440 px and, through
    iframes, at 390 px in all three languages; the connection check
    clicked end to end against `serve.mjs`.
  - Tray: a demo build (`go build -tags demo`, `demo_windows.go`) for
    screenshots: scripted sessions with 203.0.113.10, its own %AppData%
    in a temporary folder, its own instance name, never a tunnel or the
    firewall (two dormant hooks in the normal build: `demo` and the
    engine's `counters`). Found with it: while connected, the locked
    switches were drawn grey whatever their state, so Use as VPN looked
    off during a VPN session; a locked switch that is on is now dimmed
    teal.
  - Screenshots for the video and the store in `launch/screenshots/`
    (untracked): the Windows panel connected and ready, the splash, the
    Android app ready and at the reply-code step (emulator, real
    pairing). The Android connected screen could not be made locally (no
    UDP from Windows into WSL); the owner takes it on the phone.
- **2026-12-15, Google Play kit (plan part D) and the launch kit (A, F, the
  SEO plan).**
  - **Google Play needs an Organization account for VPN apps**: Play
    Console Requirements (answer 10788890, 1.3 and 2.1.2) list "apps
    approved to use the VpnService class" among the developers who must
    register as an Organization, with a D-U-N-S number. A personal account
    cannot publish PostQPN: owner decision (D-U-N-S, organization account).
    Organization accounts skip the 12-testers-for-14-days rule.
  - App Bundle: `android/build.sh` step 8 links the resources in protobuf
    format and packs the same dex and native libraries with bundletool
    1.18.3 (SHA-256 pinned, DEPENDENCIES.md 6), validates it; signed with
    the fixed key when configured, otherwise unsigned (CI: no secrets) for
    signing with the upload key on the owner's PC. New artifact
    `postqpn-android-aab`; the APK steps are unchanged. Rehearsed locally
    with the CI APK's dex and libraries: `bundletool validate` passes, and
    the device APKs bundletool makes from it (base + x86_64 split) install
    on the emulator and start, the Go core loads (version line shown).
  - `docs/play/`: listing in English, Spanish and Chinese (within Play's
    limits, `check_lengths.py`), every Console form answered
    (`declarations.md`: data safety "no data collected", VpnService and
    foreground-service declarations, reviewer note, content rating,
    18+), process and signing (`README.md`), graphics (icon 512, feature
    graphic, two captioned phone screenshots per language).
  - `launch/` (untracked, owner's drafts): 30-second video script with shot
    list and Spanish voice-over, console stills rendered from the scripts'
    own messages (deploy, run, invite; 203.0.113.10, a random invite),
    LinkedIn post (EN/ES; LaLiga only as collateral damage to legitimate
    sites), SEO plan (keywords per language, five guide pages, backlinks,
    Search Console/Bing/IndexNow steps, measuring without tracking).
- **2026-12-15, website changes after the owner's review; Google Play not
  for now.** Sections closer together (the vertical band about 40% smaller);
  the video section hidden until the video exists (`SHOW_VIDEO` in
  `website/src/site.mjs`, which also hides the privacy page's video
  paragraph); "One tap, on your PC and your phone" now before "Recorded
  today, decrypted tomorrow"; "FAQ" instead of "Questions" (Spanish
  "Preguntas frecuentes"); in the hero, the whitepaper card above the live
  key demonstration. LaLiga, always as collateral damage to legitimate
  websites: the hero's lead, the meta description in all three languages,
  the Spanish title, a keywords tag, and the FAQ entry (now named for
  LaLiga, with "rent the server outside Spain" and the lawful-use line).
  New section under the three steps: "Connect two computers directly" (PC
  A invites, PC B joins, A pastes the reply code; OS tabs with copy
  buttons; from docs/guides/two-devices.md). Owner: no Google Play for now:
  "coming soon" removed from the site, the Play kit stays for later.
- **2026-12-15, first release: v0.1.0** (owner: "publish the release").
  https://github.com/PacifAIst/postqpn/releases/tag/v0.1.0, tag at
  776f00f (all five workflows green), full release (not a pre-release, so
  that the website's `releases/latest/download/…` links work; all four
  checked, and the files downloaded from GitHub match `SHA256SUMS`).
  Assets: `postqpn-desktop.zip` (the CI artifact as built, `postqpn
  version` = `0.1.0+776f00f`), `postqpn-android-arm64.apk` and
  `postqpn-android.apk` (CI builds re-signed with the fixed key, SHA-256
  903d76bf…f418db), `SHA256SUMS`. CHANGELOG: "Unreleased" became 0.1.0 with
  a December summary. install.md, android.md and the README now send people
  to the release (Actions stays for builds between releases).
- **2026-12-15, website for the general public (owner).** Step 2's Windows
  tab starts with a **Download the Windows app** button: a new release
  asset `postqpn-windows.zip` (added to v0.1.0 with the owner's request for
  the button; made from the same 776f00f build: `postqpn-tray.exe`,
  `postqpn.exe`, `wintun.dll` and both licences in a `PostQPN` folder, with
  a README; `SHA256SUMS` in the release now covers four files, all checked
  after download), then three numbered steps (open the panel; pair once:
  `run.bat` on the step-1 PC, or an invite with `--remember` from the
  server; then Connect). Step 1's Windows tab starts with the zip download
  and "double-click deploy.bat", PowerShell as the alternative. Windows is
  the first tab for everyone; only Android phones and Macs get their own
  tab first (the owner saw Linux first: browsers in virtual machines and
  tools report Linux). PC to PC: `--remember` on the invite and the join,
  and a fourth step "Next time: no codes" (`serve` on A, `connect` on B;
  B must reach A on UDP 51900: same network, or a forwarded port).
- **2026-12-15, step 2 (Windows) after the owner's phone check.** On
  phones the numbered steps ran outside their box (the long server command
  widened the list; now `minmax(0, 1fr)`). The "on any other PC" invite
  path is gone from the Windows steps (owner: repetitive, the PC-to-PC
  section covers it): pair once with `run.bat`, then Connect. A note under
  the steps: `run.bat` alone also connects; it is a command-line window,
  not an app, so no SmartScreen warning; keep it open (closing it
  disconnects); no kill switch, no start with Windows. All three languages.
- **2026-12-15, postqpn.com is live** (owner, Cloudflare Pages from GitHub
  with the Claude app; Namecheap nameservers moved to Cloudflare; www
  redirects to the root). Checked: all 9 pages, `/api/ip`, robots.txt,
  sitemap.xml and the IndexNow key answer 200; pushes to `website/`
  publish within about a minute. SEO: the 9 URLs submitted to IndexNow
  (202 Accepted: Bing, Yandex, Seznam, Naver); repository topics added
  (wireguard, self-hosted, post-quantum, ml-kem, x-wing, quantum-safe,
  kill-switch, golang, android, windows; the owner had set the homepage and
  four topics). Google Search Console and Bing Webmaster Tools: owner, with
  the Claude app (a DNS TXT record in Cloudflare).
- **2026-12-16, tray: "Start with Windows" could not be switched on**
  (owner). On the owner's PC the Task Scheduler service ("Schedule") is
  stopped (start type automatic), so `schtasks` failed ("La dirección de
  red no es válida", RPC_S_INVALID_NET_ADDR) and the switch flipped back at
  once, with a garbled error in the status card. Fix: the app checks the
  service first and says so plainly (one line in the card, the reason in
  Details and in a Windows notification); schtasks output is decoded from
  the OEM code page; and the task is now registered from an XML definition
  (user's own token, highest privileges, no stored password, starts on
  battery, no three-day limit, one instance) instead of schtasks' short
  options, whose defaults skip laptops on battery and stop the app after
  three days. Tests: `TestTaskXML` (well formed, escaped, settings),
  `TestAutostartTask` (administrator CI runners: a real task is created,
  read back and deleted). On the owner's PC: restart, then turn it on.
- **2026-12-16, website: tested VPS offer; Linux first in step 1** (owner).
  Step 1's tabs are Linux, Windows, macOS, and Linux stays selected for
  everyone (that tab set is excluded from the system detection). The setup
  intro says "from $2.99 a month with our special offer on the tested
  VenoCloud VPS": hover, keyboard focus or a tap opens a small white card
  with both plans (specs and prices read from VenoCloud's order pages on
  2026-12-16: PostQPN Lite 1 vCPU, 1 GB, 20 GB, 4.9 TB, 10 Gbps, IPv4 +
  IPv6, Frankfurt, $2.99/month or $27/year; PostQPN Plus 2 vCPU, 2 GB,
  40 GB, $4.99/month or $45/year; code POSTQPN applied by the links), the
  affiliate links behind the plan names (`rel="sponsored"`) and an
  affiliate notice. FAQ "Which VPS do you recommend?" with the same, in all
  three languages; links in `website/src/site.mjs` (`VENO`).
- **2026-12-18, header "Deploy help" button; CodeQL/Semgrep badges grey.**
  A button before Donate opens an e-mail to hello@pacifaist.com with a
  subject in the page's language ("Deploy help" / "Ayuda para instalar" /
  "部署协助"; the envelope alone below 1100 px). The CodeQL and Semgrep
  badges showed "no check runs": every workflow run after 2026-11-29 had
  been deleted from the history (deleting a run deletes its check runs; the
  security job had run on 2026-12-17, it pushed the badge branch), so the
  newest commit had none. A manual security run and this push put them
  back. Keep at least the newest run of each workflow.
- **2026-12-18, Cejel score (2.8/4, conditional): the two gaps we can
  close.** Cejel marked Dependencies (no dependency automation) and
  "documentation claims against the code" (no record) as warnings, and
  pull-request history (commits pushed straight to main). Added
  `.github/dependabot.yml` (Go modules and Actions, weekly, grouped, a
  14-day cooldown that keeps the two-week rule; pull requests are merged
  by hand after CI) and `docs/CLAIMS.md` (each README and website claim
  with the code and the test or CI job that backs it), linked from the
  README. Pull-request history only improves if changes go through pull
  requests: owner's choice.
- **2026-12-18, why the badges went grey: run retention.** The owner had
  set the repository's artifact and log retention to 1 day (storage was at
  95%); GitHub then deletes each run with its check runs after a day, so
  the CodeQL and Semgrep badges found none on the newest commit. Now the
  build artifacts expire after 3 days in the workflows (`retention-days:
  3`; the GitHub release holds the downloads) and the repository keeps
  runs and logs for 90 days again (set through the API), so the badges
  keep their results and storage stays low.
- **2026-12-18, F-Droid and release 0.1.1 prepared** (owner: "do all
  yourself"). IzzyOnDroid is ruled out: its inclusion policy rejects apps
  whose code was written fully or partly with generative AI, and this
  project says so openly in its commits. Official F-Droid has no such rule.
  Added: the `VERSION` file (0.1.1; the Android build and the desktop
  workflow read it), `FDROID=1 bash android/build.sh` (unsigned APK named
  after VERSION, no App Bundle: bundletool is a prebuilt jar F-Droid would
  reject), a CI step that builds and checks it, `fastlane/metadata/android/`
  (texts, icon, feature graphic, screenshots, changelogs in English, Spanish
  and Chinese), and `docs/fdroid/` (the recipe for fdroiddata, versionCode
  169 = this commit, anti-feature NonFreeNet for the STUN servers). The
  website's Android tab has an F-Droid button ("coming soon" until
  `FDROID_URL` is set). The merge request to fdroiddata needs a GitLab
  account: the owner, with the Claude app.
- **2026-12-18, release v0.1.1 published** (owner: "publish 0.1.1"), tag at
  a03384d (versionCode 169, the F-Droid recipe's): desktop zip, Windows zip,
  both APKs re-signed with the fixed key, SHA256SUMS; the latest-download
  links answer 200. Android, desktop, security and natlab-order were green;
  `ci` was still queued. Next: the fdroiddata merge request (owner, with the
  Claude app); when F-Droid lists the app, set `FDROID_URL` in
  `website/src/site.mjs`.
- **2026-12-18, F-Droid merge request green.**
  https://gitlab.com/fdroid/fdroiddata/-/merge_requests/62934 (fork
  PacifAIst/fdroiddata, branch org.pacifaist.postqpn): pipeline #3219715556
  passed (F-Droid's server builds the app from tag v0.1.1; rewritemeta,
  lint, checkupdates, schema all pass). Lessons: GitLab's "Edit single
  file" page saves CRLF (the browser form), so use the Web IDE with "LF";
  `docs/fdroid/org.pacifaist.postqpn.yml` is now byte-identical to what
  `fdroid rewritemeta` writes; `UpdateCheckMode: None` (the version code is
  the commit count, not readable from the source). Waiting for an F-Droid
  reviewer; then set `FDROID_URL` on the website.
- **TODO (open): F-Droid listing.** On the owner's request, check
  https://gitlab.com/fdroid/fdroiddata/-/merge_requests/62934 (public API:
  `/api/v4/projects/fdroid%2Ffdroiddata/merge_requests/62934` for state and
  comments; job logs at `https://gitlab.com/PacifAIst/fdroiddata/-/jobs/ID/raw`).
  When it is merged and https://f-droid.org/packages/org.pacifaist.postqpn/
  exists: set `FDROID_URL` in `website/src/site.mjs` (the badge becomes a
  link in all three languages), replace "F-Droid is coming soon" in the
  README with the link, and tell the forum thread. Each later release needs
  a new build block in fdroiddata (docs/fdroid/README.md).
- **2026-12-18, F-Droid merge request closed by a reviewer (linsui):** the
  app must be maintained for more than 6 months, and the merge request
  template was not followed. Resubmit from about **late May 2027** with the
  template kept exactly (all boxes answered), from the then-current release
  (`docs/fdroid/`). The website badge is hidden meanwhile (`SHOW_FDROID =
  false`) and the README no longer mentions F-Droid. This replaces the
  F-Droid to-do above.
- **2026-12-19, website: the PostQPN video, self-hosted; new header.** The
  owner's video (`website/static/img/video.mp4`, 23 MiB, under Cloudflare
  Pages' 25 MiB file limit) plays above "One tap, on your PC and your
  phone": it loads and plays muted when it scrolls into view (paused when
  it leaves; with reduced motion it waits), with only a sound button and a
  full-screen button, like mullvad.net. No YouTube embed (the old
  `SHOW_VIDEO` section stays off). Header: the visitor's city and country
  with a pin icon (from `/api/ip` when the page opens; hidden below 1320 px;
  the privacy page says so), "Check for leaks" with a drop icon, "GitHub
  Code" with the GitHub icon, the help button as an envelope below 1600 px,
  and a wider header row; one line at 1280, 1366 and 1440 px in all three
  languages.
- **2026-12-19, video back on YouTube, full width; header "Request
  support".** The self-hosted file loaded slowly and its full-screen exit
  misbehaved (owner), so the section above "One tap" embeds the owner's
  YouTube video 6RGPlvZHIVw from youtube-nocookie.com (no cookies, no
  banner), edge to edge, loaded muted when it comes into view (a click with
  reduced motion); YouTube's own controls do sound and full screen. The mp4
  is removed from `website/static/`. The privacy page's video paragraph is
  back. Header: the support button always reads "Request support" /
  "Solicitar soporte" / "请求支持" (an envelope only on phones), GitHub is an
  icon; one line at 1280-1440 px.
- **2026-12-19, video card and "Code".** The YouTube video sits inside the
  page width again with rounded corners (full width showed black side
  bars), under the title "Quick tutorial reel" / "Tutorial rápido" /
  "快速教程", with its thumbnail self-hosted (`img/video-thumb.webp`, so no
  request to YouTube before it plays) and a note under it: privacy-enhanced
  mode, no cookies before playing, YouTube may store data once it plays,
  link to the privacy page. Header: the GitHub icon with "Code" / "Código"
  / "源代码"; one line at 1280-1440 px.
- **2026-12-30, release 0.1.2: the Android app froze after some hours and
  reconnected slowly** (owner: stuck splash screen, hot phone, the app
  closed and the VPN with it; after Wi-Fi came back "Reconnecting…" for 1
  to 60 s; battery saver always on). Two causes.
  (1) `PrintPings` was on in the app: one log line per second, kept for the
  whole session, and an opened screen appended all of them to a TextView on
  the main thread. With an accessibility service on (password managers and
  others), Android also copies the whole text for each append. Now: no ping
  lines, and `Board` holds the state and the last 200 lines.
  (2) Nothing listened to the network: the session ended after 60 s of
  silence and the retries paused up to 60 s, whatever the network did. Now
  `session.Link` carries Android's network, screen and app state into the
  core. Lesson: `registerDefaultNetworkCallback` reports a VPN app's own VPN
  as its default network even when the app is excluded from it; the service
  watches non-VPN networks with internet instead.
  Also: idle ticks (1 s, 5 s hidden, instead of 50 ms), idle pings every
  25 s on both sides, WireGuard restarted after a sleep past its key age,
  `START_STICKY`, and the event channel of `deferredTUN` closes (each
  reconnect left a goroutine).
  Compared on GitHub's Android emulator, battery saver on, real server,
  0.1.1 against the fix: opening the app after about 72,000 ping lines (20
  hours, accelerated) 1.1 s against 0.26 s, with accessibility on 3.7 s
  against 0.29 s (a desktop processor; a phone is several times slower);
  idle CPU 605 against 50 ms per minute, wake-ups 15,488 against 1,264 per
  minute; VPN traffic after Wi-Fi returned from a 100 s and a 200 s outage:
  17 s and 29 s against 0.1-0.3 s and 0.1-1.6 s (Android 11, 14 and 16),
  and 1.4 s after 33 minutes without a network;
  process killed: not back within 60 s against 2 s. Soak: 40 of 40 minutes
  connected, 15 of them in forced Doze. Not measured: battery use on a real
  phone.
