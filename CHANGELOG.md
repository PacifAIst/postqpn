# Changelog

All notable changes to this project are recorded here. Versions will follow
semantic versioning from the first release.

## Unreleased

## 0.1.2 (2026-12-30)

- Android: **no more freeze after some hours connected.** The app kept a log
  line for every encrypted ping, one per second for as long as it was
  connected, and read them all again on the main thread when it was opened:
  a stuck splash screen, a hot phone, and in the end Android closed the app
  and the VPN with it. The pings are no longer logged, the log keeps its
  last 200 lines, and opening the app costs the same after a minute and
  after a week.
- Android: **back at once when the network is back.** The app now listens to
  Android's network changes. Without a network the session waits instead of
  ending after a minute; when Wi-Fi or mobile data returns, or changes, it
  continues within moments, with the same tunnel. Reconnect pauses (up to
  60 s) end when the network returns, the screen comes on or the app is
  opened.
- Android: far fewer wake-ups when nobody is looking. The core ticks every
  5 s instead of 20 times a second, the speed is sampled once a minute, and
  there is no wake lock and no alarm. If Android closes the app for lack of
  memory, it starts again and reconnects.
- Android: each reconnect left a WireGuard worker in memory; fixed.
- All systems: after the first half minute, an idle connection pings every
  25 seconds instead of every second. **Update the server too** (run
  `deploy` again): an older server keeps waking the phone every second.

## 0.1.1 (2026-12-18)

- Windows: **Start with Windows** is registered from a full task definition,
  so it also starts on a laptop running on battery and is never stopped
  after three days; when Windows' Task Scheduler service is not running,
  the panel says so plainly instead of flipping the switch back with a
  garbled error.
- Android: available on F-Droid (store texts and screenshots in
  `fastlane/metadata/android/`; `FDROID=1 bash android/build.sh` builds the
  unsigned APK F-Droid signs). The version number lives in the `VERSION`
  file.
- The Windows-only download `postqpn-windows.zip` (the tray app, the command
  line and `wintun.dll`).

## 0.1.0 (2026-12-15)

The first release: an experimental test build, not independently audited.
Downloads: the GitHub release (desktop zip for Windows, macOS and Linux
with the scripts; two Android APKs; checksums).

### Apps, kill switch, security scans, website (2026-12-14 and 15)

- Faster reconnect: `postqpn connect` skips network discovery (STUN and
  router port mapping), which it never needed; a reconnect no longer waits
  up to 30 seconds for it.
- Windows: `postqpn-tray.exe`, a panel that slides out from the clock:
  pair with an invite, connect with one click, a **kill switch** (Windows
  Filtering Platform rules that Windows removes by itself if the app
  ends), **Start with Windows**, speed and usage, and a green or red dot on
  the tray icon. No console windows flash any more.
- Android: a **Kill switch** switch and **Always-on VPN** support (the app
  connects when Android starts it); Use as VPN and Remember on by default;
  a Donate button; target API 36; a smaller arm64-only APK (3.3 MB).
- Security: CodeQL, Semgrep, Snyk and Cejel run on every change; go1.27.5
  and golang.org/x/net v0.64.0 fix four reachable standard-library
  vulnerabilities.
- The invite's QR code (added on 2026-12-14) was removed again.
- An Android App Bundle for Google Play is built in CI (not published).
- The website postqpn.com lives in `website/`.

### Phase 4, P5 and usability: remembered devices, scripts, the app's usage (2026-11-28)

- `--remember` on both devices of a pairing stores it (nothing is stored
  without it, as before). Then `postqpn serve` on the server and
  `postqpn connect` on the device reconnect without codes; `postqpn
  devices` lists, `postqpn forget` removes. Each reconnect gets fresh
  post-quantum keys and replaces the stored key, so an old copy stops
  working. Protocol: PROTOCOL.md 8.7, row P5.
- Several devices can use one server at once (Linux interfaces `pqn0`,
  `pqn1`, …; one tunnel range per session; forwarding kept on until the
  last exit session ends).
- Scripts for home users in the desktop download: `deploy.bat` and
  `run.bat` on Windows, `deploy.sh` and `run.sh` on Linux and macOS. They
  set up the VPS over SSH, pair once without copying codes, and then
  connect with a double-click.
- Android: "Remember this server" and one-tap Connect; speed, data used
  today and this month, a graph, and a details box.
- The command line also ends cleanly on SIGTERM (a service stop, or
  closing the window on Windows).

### Phase 4, P4: the exit node, your own VPN (2026-11-28)

- `postqpn invite --offer-exit` (Linux, root) lets the other device send
  all its internet traffic out through this one, with a legal warning at
  consent. The other device opts in: `postqpn join --exit-via-peer` on
  Windows, Linux and macOS, or the Android app's "Use as VPN" switch.
- The client routes all IPv4 into the tunnel, keeps IPv6 off (dropped in
  the tunnel, so it cannot leak around it), and sends DNS to 1.1.1.1 and
  9.9.9.9 through the tunnel where the system allows it (Linux with
  systemd-resolved, Windows, Android); macOS keeps its DNS servers and
  says so. A crash cannot leave the device without Internet.
- Protocol: OVERLAY flags `0x08`/`0x10` (PROTOCOL.md 9.8, row P4).
- Android app: runs as a foreground service with a notification, so the
  connection survives switching apps; a tidier screen with the logo.
- Desktop downloads: the `desktop` workflow builds all six targets into
  one artifact (`postqpn-desktop`). Step-by-step guides for beginners in
  `docs/guides/`.

### Phase 4, P3: your own relay (2026-11-27)

- `postqpn relay` runs a relay on a server both devices can reach
  (docs/RELAY.md). It creates its key on the first start and prints it
  once. `postqpn invite --relay HOST:PORT --relay-key-file FILE` offers it
  in the invite; the joiner needs nothing.
- Used only when no direct path answers. The relay forwards only
  end-to-end encrypted packets and holds no key to open them; it forwards
  nothing for anyone without a ticket made with its key and bound to the
  pairing (no, wrong and expired tickets get no answer).
- Protocol: PROTOCOL.md section 8.6 and row P3 (invite flag `RELAY` with a
  relay candidate and a 24-byte ticket; messages `0x5F` BIND / BOUND /
  DATA). Invites with a relay are rejected by builds from before this
  change ("made by a newer PostQPN").
- NAT lab: `NATLAB_RELAY=1`; CI requires `hard:hard` and the T1 failure
  topology to connect through the relay. New fuzzer `FuzzRelay`.

### Phase 4, P2: probe order for the mailbox (2026-11-27, not shipped yet)

- With a signal channel (the coming mailbox; today a test-only file
  signal), the inviter probes first: it sends its first probe, then posts
  `go1`, and the joiner waits for it (PROTOCOL.md 8.5, row P2). This fixes
  the owner's T1 failure in the lab (20 of 20 runs). No wire change.
- The opposite-order retry was built, tested and parked: it connected the
  mirror order in only 7 of 20 lab runs. That order relies on the
  role-swap hint in every mode; the relay (P3) is the general fix.
- NAT lab: static-file pairing through a lab web folder
  (`NATLAB_INVITE=file`), the order signal (`NATLAB_ORDER_SIGNAL=1`),
  one-off diagnostics (`NATLAB_DIAG`, `tools/natlab_stunprobe.py`).
  `natlab-order.yml` is a required gate on every push.

### T3 passed; codes pasted from a messenger (2026-11-27)

- Owner test T3 passed: two physical Windows PCs, a tunnel through Wintun
  (first install on one of them), direct LAN path, identical safety numbers,
  ping both ways, post-quantum epochs 1 to 4, `down` removed both adapters.
  Every Phase 3 gate item is now passed or closed by an owner decision.
- `join` and the inviter's reply prompt find a code inside the decoration a
  messenger or a sentence adds (```` ```code``` ````, quotes, a full stop).
  In T3 a reply code pasted with its backticks made the inviter wait
  silently. The parsers themselves are unchanged (PROTOCOL.md 5.8): a wrong
  character inside a code is still an error.
- The reply prompt says `That reply code could not be read` as soon as a
  whole code's length has been pasted, instead of waiting for more lines.

### Phase 4: daemon and client (2026-11-26)

- `postqpn daemon` (as administrator) holds sessions and tunnels. In tunnel
  builds, `invite` and `join` are its unprivileged clients: they return once
  the tunnel is up, and the session runs on in the daemon; `status` and
  `down` reach it. `--foreground` keeps the old behaviour (the session runs
  in the CLI's own process); the phase2 build and `--no-tunnel` stay in
  the foreground. Nothing starts the daemon automatically (Phase 5
  packaging).
- Local socket only: a Unix socket owned by root and the `postqpn` group
  (`admin` on macOS), mode 0660; on Windows the named pipe
  `\\.\pipe\postqpn` with a DACL for SYSTEM, Administrators and the
  `PostQPN Users` group (read and write, not instance creation), no remote
  clients. The daemon refuses to start without its group and prints the
  setup commands.
- The daemon never touches files: the CLI reads and downloads invites,
  writes invite files and `--report` files, and hands the daemon bytes;
  requests are decoded strictly. Keys stay in the daemon, and `down`
  erases them.
- Without a daemon, `invite`, `join`, `status` and `down` print one line
  and exit with the new code 12.

### Phase 4: port mapping (2026-11-26)

- `invite` and `join` ask the home router to forward their UDP port: PCP,
  then NAT-PMP, and in parallel UPnP-IGD. A public mapping becomes a kind 4
  candidate (PROTOCOL.md 8.3). It is renewed at half its lifetime and
  removed when the session ends; `--no-port-mapping` turns it off. A
  mapping behind a carrier-grade NAT is not advertised, and the output
  says why.
- New packages `internal/portmap` and `internal/netroute` (the route reader
  moved out of `internal/tunnel` and now also finds the default gateway).
- NAT lab: `+pmp` NAT types with a PCP/NAT-PMP test server; CI requires
  `hard+pmp:hard` and `hard:hard+pmp` to connect. New fuzzer
  `FuzzPortmapParsers` (30 s in CI).

### No external review; Phase 4 starts (2026-11-26)

- The owner dropped the protocol review request (T5): no external review
  will be sought, and PostQPN stays "experimental, unaudited". Brief
  decision #9 and the Phase 6 review item are closed as won't do.
  REVIEW_REQUEST.md is kept as a parked artifact. README, THREAT_MODEL,
  CONTRIBUTING and ARCHITECTURE no longer imply a review.
- Phase 4 started without waiting for the physical-machine tests T3 and
  T4, which stay outstanding.

### Pre-contact TTL reverted (2026-11-26)

- The joiner's pre-contact TTL (row 15, below) failed on the owner's real
  networks (TTL 7 exit 5; 6 and 5 connect). No fixed TTL fits every
  network. The owner reverted it: the Phase 4 relay is the fix, and the
  role-swap hint covers the gap. PROTOCOL.md is again the version frozen
  at 62f688b; the TTL code, the test-only `--test-pre-contact-ttl` and
  the CI gate are removed. The lab tooling and the study stay, and an
  adaptive-TTL design is parked in PROGRESS.md.

### Role-order fix: pre-contact TTL (2026-11-25, protocol row 15; reverted 2026-11-26)

- Until it has heard from the inviter, the joiner sends its IPv4 probes
  with IP TTL 7, then the normal TTL (PROTOCOL.md 8.4, row 15; approved by
  the owner after the NAT-lab TTL study, TESTING.md section 4). This fixes
  the T1 failure where some networks mishandle the joiner's early probes.
  No wire-format change; the inviter and IPv6 are unchanged.
- A failed search on the joiner's side says when its probes went out with
  the short TTL.
- CI requires the T1 failure topology (with realistic hop counts) and a
  healthy regression topology to connect with the real binaries.
- PROTOCOL.md: row 15 with a note to the reviewer, constant
  `PRE_CONTACT_TTL`, review question 10; refrozen after row 15.

### Role-swap hint and T1 result (2026-11-25)

- When a search for a direct path ends with nothing at all received from
  the other device (and the NATs are not both hard), the exit-5 message
  suggests swapping the roles, worded for this device. No protocol change.
- T1 passed (owner) with a documented limitation (TESTING.md section 5,
  "Known limitation: role order"): on some double-NAT networks pairing
  works in one role order only. A fix (low-TTL probes before contact) is
  under study in the NAT lab.

### Direct-path diagnostics (2026-11-25)

After the owner's first T1 run failed with exit 5 between two "easy NAT"
networks and left no clue why:

- A failed search for a direct path now explains itself, on exit 5 and on
  Ctrl+C or `postqpn down` while searching. It lists the probes sent per
  address of the other device and what came back (probes, replies,
  unreadable packets). `postqpn status` shows the same counts while
  searching. No wire change.
- `invite` and `join` print the public address the STUN servers saw, and
  after a failed search they ask STUN again and say whether it changed.
- NAT lab: new types `cgnat` and `cgnat-eif` (a home router behind a
  carrier NAT that maps to a different public port) and
  `NATLAB_PASTE_DELAY`. CI runs a model of the T1 networks with a 60 s
  paste delay.

### Licence: MIT (2026-11-24)

- Relicensed from AGPL-3.0-only to the **MIT License** by the owner, then
  the only copyright holder. `LICENSE`, every SPDX header, the CI header
  check, README and CONTRIBUTING updated. No code or protocol change.
- The draft Wintun linking exception is removed: MIT has no source-code
  rule for libraries shipped alongside, so it is not needed. `wintun.dll`
  still ships unmodified under its own Prebuilt Binaries License.
- No CLA: contributions are accepted under the MIT License.
- The legal review request (owner task T6) is withdrawn.

### Phase 3: the data plane (owner gate pending, 2026-11-24)

Added on 2026-11-23/24:

- Overlay range agreement (PROTOCOL.md 9.8, row 14): eight candidate /24s
  derived from the transcript, an 8-byte OVERLAY message (0x59), one
  deterministic choice on both devices, interface addresses and route tables
  on Linux, macOS and Windows, `--overlay CIDR` (private ranges only), and
  `✔ Using overlay …` with the reason in the output and in `status`.
- CLOSE reason 4 (tunnel failed): the peer stops at once.
- `postqpn down`: stops the session from another terminal, erases keys,
  removes the interface.
- `--report FILE` on `invite`, `join`, `stun` and `status`: a redacted copy
  (no codes, `#k=` secret, domain or public IPs).
- `scripts/dist.sh`: the owner's test binaries in `dist/phase2` (no tunnel)
  and `dist/phase3` (with `wintun.dll`), with README.txt and SHA256SUMS.
- CI on six targets; race detector on three; NAT-lab matrix, a real tunnel
  with a 100 MB transfer and a packet-capture check on a GitHub runner.
- Fixed: a race in the mux's early-datagram hand-over that could lose the
  first handshake; crossing handshakes when the passive side sends first; the
  NAT lab's routers lacked a WAN firewall; the hard-NAT verdict promised too
  much.
- Protocol frozen for external review (commit 62f688b).
- Binary size (stripped): 6.5 to 7.2 MiB.

Earlier in Phase 3 (2026-11-23):

- wireguard-go (pinned `b3bc704ef0ee`) runs on PostQPN's own UDP socket
  through `mux.Bind` (`conn.Bind`); closing WireGuard's bind never silences
  the control channel.
- The tunnel starts with the first post-quantum key; every later key
  becomes WireGuard's pre-shared key at the moment specified in
  PROTOCOL.md 9.7 (with state-transition vectors, `pump-install.json`).
- Real interfaces: `pqn0` (Linux), Wintun (Windows), `utun` (macOS);
  addresses via `ip` / `netsh` / `ifconfig`+`route`. Inviter 10.77.0.1,
  joiner 10.77.0.2.
- `--no-tunnel` keeps the Phase 2 behaviour without admin rights; missing
  rights fail at once (exit 9); tunnel failures use exit 11.
- `postqpn selftest` now sends packets through a real WireGuard tunnel (in
  memory, no admin rights).
- Every failure prints its exit code; `postqpn status` shows the tunnel and
  WireGuard handshake, and while waiting for the first key both possible
  failure codes.
- CONTRIBUTING.md: no pull requests until the CLA is in effect.
- Binary size (stripped): 6.2 to 6.9 MiB.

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
- Path discovery: ICE-style triggered checks (PROTOCOL.md 8.4; RFC 8445
  section 7.3.1.4), so a public peer and a symmetric-NAT peer still find
  each other.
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
