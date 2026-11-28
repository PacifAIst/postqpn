# Phase 4 plan and design proposals

**Status: approved by the owner (2026-11-26), with the notes in section 4.** Phase 4 started on
the owner's go-ahead of 2026-11-26. **Phase 3's physical-machine tests:
T3 (Windows-to-Windows) passed on 2026-11-27**, before P2, so the Phase 3
STOP is closed; **T4 (Mac) is skipped** until Phase 6.

The brief's Phase 4: the mailbox, IPv6-first candidates, UPnP-IGD /
NAT-PMP / PCP port mapping, `postqpn relay` for a VPS, exit-node mode (owner
decision #7: included), and the split into a background service and a
client. The brief gives no acceptance criteria for Phase 4; section 7
proposes some.

PROTOCOL.md stays byte-identical to the 62f688b freeze until the owner
approves the rows proposed here. Each approved row then goes into PROTOCOL.md
section 15 together with the change itself. With no external review planned,
there is no reviewer note to send.

## 1. Two groups of work

| Item | Wire protocol | Needs the owner's approval first |
|---|---|---|
| A. Port mapping (UPnP-IGD, NAT-PMP, PCP) | Already specified: candidate kind `4` (PROTOCOL.md 5.4) | No |
| B. Daemon and client | None (local control socket only) | No (but see decision D1) |
| C. IPv6-first | Path priority already IPv6-first (5.4); **configuring the ULA** needs a small row | Row **P1** |
| D. Mailbox, with automatic probe-order retry | Flag `MAILBOX` reserved (5.6); its fields and the HTTP API are new | Row **P2** |
| E. Relay | Candidate kind `5` reserved (5.4); the relay protocol is new (docs/RELAY.md) | Row **P3** |
| F. Exit node | New OVERLAY flags | Row **P4** |

Proposed order: **A, then B** (no approval needed, so they can start
now), **then D, E, F, C** once rows P1–P4 are approved. D comes first among
them because it also fixes the role-order limitation, and E is the general
fix for networks where no direct path exists.

## 2. Items that fit the frozen protocol

### A. Port mapping (UPnP-IGD, NAT-PMP, PCP)

**Implemented 2026-11-26** (`internal/portmap`, `internal/netroute`).
Tests: unit tests with a fake PCP/NAT-PMP gateway and a fake UPnP gateway,
the `FuzzPortmapParsers` fuzzer, and the NAT-lab gate `hard+pmp:hard` and
`hard:hard+pmp`. The lab uses a PCP/NAT-PMP server (`tools/natlab-pmp`),
not `miniupnpd`, so UPnP is tested against the fake gateway only.

- **What:** at start, ask the home router to forward our UDP port. Try PCP
  (RFC 6887, `MAP`), then NAT-PMP (RFC 6886), then UPnP-IGD (SSDP discovery,
  the device description over HTTP, SOAP `AddPortMapping` on
  `WANIPConnection` or `WANPPPConnection`). Request the external port equal
  to our port, a lifetime of 1 hour, and renew at half-life. Delete the
  mapping when the session ends.
- **Candidate:** the mapped external address as kind `4`, but only if it is
  public. A mapping on a home router that sits behind a carrier-grade NAT
  gives a private or 100.64/10 external address, which is useless to the
  peer, so it is not advertised.
- **Why it helps:** a forwarded port accepts unsolicited packets and hands
  them to this device. That makes "hard NAT" pairs connect, and the peer's
  early probes reach the device instead of being absorbed by the router
  (the role-order problem), on networks without a carrier NAT.
- **Safety:** discovery answers come from the LAN and are parsed with strict
  size limits (fuzzed). Only our own port is ever mapped, only for the
  session's lifetime. `--no-port-mapping` turns it off. Standard library
  only (`net`, `net/http`, `encoding/xml`): no new dependency.
- **Gateway address:** from the default route; the route readers of
  `internal/tunnel` move to a shared package.
- **Tests:** unit and fuzz tests for the three protocols' parsers. NAT lab:
  `miniupnpd` in the router namespace (a new `easy+upnp` and `hard+upnp`
  NAT type). Expected: `hard+upnp:hard` connects, where `hard:hard` does
  not.

### B. Daemon and client (`postqpn daemon`)

**Implemented 2026-11-26** (`internal/control`, `internal/daemon`,
`postqpn daemon`, `--foreground`). Every property below has its test:
`internal/control` (full duplex, not running fails fast, second daemon
refused, two clients, the Windows SDDL, missing group), `internal/daemon`
(`TestDaemonEndToEnd`: no files in the daemon's folder, status from a
second client during pairing and after detach, down → session gone and
interface closed; `TestDaemonRefusesUnknownFields`; `TestNoDaemon`;
`TestCancelBeforeReady`), and the CLI (`TestNoDaemonOneLine`,
`TestCLIThroughDaemon`: two CLIs through one daemon, status shows both,
`down` stops both and closes both interfaces).

- **What:** a background service holds sessions and tunnels. The CLI is
  its unprivileged client, over a local control socket. `--foreground`
  keeps today's behaviour: the session runs inside the CLI's own process.
  Tests use it, and so does the phase2 build, where it is the default.
- **Socket:** Linux `/run/postqpn/control.sock`, mode 0660, owner root,
  group `postqpn`, in a 0750 directory (brief, Phase 5a). macOS
  `/var/run/postqpn/control.sock`, group `admin`. Windows: named pipe
  `\\.\pipe\postqpn` (D1), whose DACL is written once: SYSTEM and
  Administrators full control, the local group `PostQPN Users` read and
  write, nobody else. It is created with `PIPE_REJECT_REMOTE_CLIENTS`.
- **API:** newline-delimited JSON. Requests are `invite`, `join`, `reply`
  (the pasted reply code), `status` and `down`; each `invite`/`join` gets
  its own stream of events back. Events carry the same plain-English lines
  the CLI prints today, so the output does not change. After the tunnel is
  up, the CLI detaches: the session keeps running in the daemon, and
  `status`/`down` reach it.

**Properties that must hold** (owner, 2026-11-26; each has a test, and none
may be weakened without the owner's approval):

1. **The daemon never touches files.** The API carries no file paths. The
   CLI reads invite links and codes (and downloads invite files) and writes
   invite files and `--report` files. The daemon gets and returns bytes
   only. Requests are decoded strictly: unknown fields are rejected, so no
   path can be smuggled in. *Test:* an invite through the daemon leaves
   the daemon's working directory empty and puts the file in the CLI's; a
   request with an extra field is refused.
2. **Keys stay in the daemon's memory.** Session keys (`psk_n`, the
   control keys, WireGuard's keys) never leave the daemon. The pairing
   secret crosses the socket once, as it already crosses the user's
   screen. `postqpn down` through the daemon erases the keys and takes the
   tunnel down. *Test:* `down` via the CLI → the daemon's session keys are
   erased and its interface is closed.
3. **Local socket only.** No network listener and no debug port. The
   socket's permissions (Linux, macOS) or the pipe's DACL (Windows) are the
   only authentication: membership in `postqpn` / `PostQPN Users` decides
   who may create and stop tunnels.
4. **Daemon not running:** `invite`, `join`, `status` and `down` print one
   plain-English line, `PostQPN daemon isn't running — start it with
   "postqpn daemon" (as administrator), or use --foreground.`, exit with
   code 12, and never hang (the connection attempt fails at once). **No
   auto-start in Phase 4:** starting the daemon automatically belongs to
   Phase 5 packaging (systemd unit, Windows service).
5. **Two clients, one daemon:** `status` from one CLI works while another
   CLI holds a session in the daemon. *Test:* exactly that.
6. **Missing group:** the daemon refuses to start and prints the setup
   commands. Windows: `net localgroup "PostQPN Users" /add` and
   `net localgroup "PostQPN Users" <user> /add`, as administrator. Linux:
   `groupadd postqpn` and `usermod -aG postqpn <user>`. The group is
   created once, at install or setup time, by an administrator; from then
   on, membership is the access control.

## 3. Proposed protocol rows (owner approval needed)

### P1. IPv6 inside the tunnel (configure the ULA)

PROTOCOL.md 9.8 derives a ULA `/64` per pairing but says "Phase 3
configures IPv4 only". Proposal: the inviter takes `<ULA>::1/64` and the
joiner `<ULA>::2/64`. WireGuard's allowed IPs gain the peer's `/128`. Each
side checks locally for a collision (an interface address or route
overlapping the `/64`). A side that finds one configures no IPv6 for this
session and says so; the other side's IPv6 packets are then dropped, which
is harmless. There is no wire change and no negotiation. "IPv6-first"
otherwise already holds: global IPv6 candidates come before IPv4 ones, and
an IPv6 path outranks IPv4 (5.4).

### P2. Mailbox (`extras/mailbox.php`), with automatic probe-order retry

**Decision (owner, 2026-11-27): the retry is parked; the mailbox ships
with the inviter-first attempt only.** In the NAT lab the inviter-first,
causal order connected the T1 order 20 of 20 times; the opposite-order
retry connected the mirror case only 7 of 20 times, even with the causal
order. So mailbox mode removes the manual workaround for the T1 order, and
for the mirror order it relies on the role-swap hint, as static-file and
text pairing do; the relay (P3) is the general fix. The retry's design
stays in PROTOCOL.md 8.5 for whoever picks it up (code in git at 69d0131).
**The mailbox is not blocked by the retry: an attempt-1-only mailbox is a
shippable state.** Where the text below describes the retry (steps 3 and
4, the pause), it is history; the lab table and section 7 are updated.

**Server.** One PHP file (about 150 lines) on the inviter's own shared
hosting, storing files in a directory next to it.

- **Rooms:** 128-bit random IDs, chosen by the server. A room lives at most
  15 minutes, and expired rooms are deleted on every request.
- **Slots:** each room has four write-once slots, at most 2 KB each:
  `invite`, `reply`, `go1` and `go2`.
- **Who may write:** creating a room needs the **owner key**. `mailbox.php`
  stores only its SHA-256; the inviter's PostQPN holds the key itself
  (`--mailbox-key-file`). So only the owner can create rooms, and the
  mailbox is not free storage for strangers. The `invite`, `go1` and `go2`
  slots are written with the owner key. The `reply` slot is written with a
  reply token (see the next point).
- **Reply token:** `t_reply = Expand(prk_p, "postqpn v1 mailbox reply", 32)`,
  where `prk_p` is the pairing PRK (PROTOCOL.md 4.1). The inviter registers its SHA-256
  when it creates the room. The joiner can compute the token because it has
  the secret; the server never sees the secret.
- **Reads:** anyone with the room ID. Every slot holds ciphertext or an
  empty marker, and the room ID is only in the link.

**Link.** `https://host/pq/mailbox.php?r=<room>#k=<secret>`. The joiner
downloads `invite` (an ordinary 558-byte invite frame, unchanged, with flag
`MAILBOX` set) and uploads its 270-byte reply frame to `reply` with
`t_reply`. There is no copy-paste in either direction.

**Invite fields (flag `MAILBOX`).** After the candidates come the mailbox
URL length (`u8`) and the mailbox URL (at most 160 bytes, `https` only), so
that a joiner given only a text code still finds the mailbox. This fits in
the existing 512-byte plaintext.

**Synchronised start, and the probe-order retry.** This replaces the human
paste as the signal.

1. The inviter polls `reply` every 2 s. When the reply arrives, it starts
   probing and writes `go1`.
2. The joiner sends **nothing** to the inviter before it sees `go1`. It
   polls `go1` every 1 s, then starts probing. The inviter's packets are
   therefore always first, by 1 to 2 s.
3. If attempt 1 finds no path within 30 s, both sides go quiet for 60 s.
   That is long enough for the stale state of the T1 problem to expire on
   routers that keep unanswered UDP state for up to about 60 s (Linux keeps
   it for 30 s). Then the order flips: the **joiner** probes first and
   writes `go2`, and the inviter starts when it sees `go2`.
4. Because one of the two orders works whenever at most one of the two
   networks mishandles early packets, this covers the T1 case without any
   TTL guessing. It works only in mailbox mode, since static mode has no
   signal channel; there the role-swap hint stays. Exit 5 comes only after
   both orders have failed.

**Lab test, before any mailbox code ships (owner, 2026-11-26).** The T1-like
topology from the TTL study (a home router that accepts early packets from
the other device into conntrack, behind a full-cone carrier NAT; realistic
hop counts; CI's `cgnat-eif:cgnat` with `NATLAB_NO_WAN_FIREWALL=a`) runs
with the real binaries. It must show **both outcomes**.

Which attempt connects depends on which side the failing network is on.
Attempt 1 is inviter-first, so it already fixes the T1 order (the failing
network on the inviter's side). The retry, attempt 2 (joiner first), is
what saves the mirror case, where the failing network is on the joiner's
side. Static-file and text modes probe joiner-first by nature: they work
in the mirror case and fail in the T1 order. So the test runs both
assignments (corrected on 2026-11-27; the first version of this table
credited the T1 order to attempt 2):

| Topology | Mode | Required result |
|---|---|---|
| T1 order: failing network on the **inviter's** side | Mailbox, no role swap, no TTL change | Connects in attempt 1 (inviter first) |
| | Static file (invite downloaded from a plain web folder) | Exit 5, and the output contains the role-swap hint |
| | Text codes (`--text`) | Exit 5, and the output contains the role-swap hint |
| Mirror: failing network on the **joiner's** side | Mailbox | ~~Connects in attempt 2 (the retry)~~ **Since 2026-11-27 (retry parked): exit 5 with the role-swap hint** |
| | Static file, text codes | Connect (joiner first is their own order) |

The exit-5 rows are asserted, not just observed: a later change that
silently gives a mode a retry, or drops the hint, fails the test, and the
coverage statement below must then be revised on purpose. The test's own
comment states the same coverage, so the claim lives in the code that
checks it. CI runs it in `natlab-order.yml`, a required gate on every
push, which also repeats the T1-order mailbox cell 20 times.

**Order of work.** The probe-order logic comes first: attempt 1
inviter-first, 60 s quiet, attempt 2 joiner-first, all within one session
on the same ports. It is driven in the lab by a test-only signal channel,
files in a folder both lab namespaces share, standing in for the
mailbox's `go1`/`go2` slots. The table's runs with that harness come
before any of the mailbox itself is written (`mailbox.php`, its HTTP
client, the MAILBOX fields). The same table then runs again with the real
mailbox, served by `php -S`.

**The file signal is a scaffold (owner, 2026-11-27).** `--test-order-signal`
and `session.FileSignal` exist only to test the order logic before the
mailbox exists. P2 is **not done** until the real mailbox drives the order
logic (its `go1`/`go2` slots as the `OrderSignal`), `natlab-order.yml` runs
the mailbox cells through `php -S` and the real mailbox client, and no
shipped path depends on the file signal. Whether the flag is then removed
or kept as a clearly test-only lab tool is decided and written down when
P2 closes; it must never be what makes mailbox mode work.

**The pause must not look like a hang (owner, 2026-11-27; brief section
8). Moot while the retry is parked; it applies again if a retry returns.**
In mailbox mode both devices are silent for 60 s between the
attempts. Both terminals then show a plain-English line, for example
`First attempt didn't connect. Trying again in 60 s, with the other device
sending first…`, and `postqpn status` shows a distinct waiting-to-retry
state with the time left (not "connected", not "looking for a path").
This is a requirement of the retry itself, so it is part of P2's
acceptance (section 7), not of the mailbox code. (Wording note: "roles
swapped" would collide with the role-swap hint of static mode, where the
person must swap `invite` and `join`. Here the roles stay; only who sends
first changes.)

### P3. Relay (`postqpn relay`, docs/RELAY.md)

**Use.** On a VPS: `postqpn relay --listen :3478`. On first start it creates
a relay key `K_r` (32 B) and prints it. The relay owner gives `K_r` to their
own devices (`postqpn invite --relay host:port --relay-key-file …`). The
relay forwards only ciphertext: WireGuard and PostQPN control packets,
which are already end-to-end encrypted.

**Tickets, so that it is not an open relay.**

- The inviter mints `ticket = expiry u64 ‖ HMAC-SHA256(K_r, "postqpn v1 relay" ‖ session_id ‖ expiry)[0..16]`
  for this invite's `session_id`, valid for the invite lifetime plus 24
  hours.
- The invite carries a kind `5` candidate (the relay's address) and, under
  a new flag bit 2 `RELAY` after the candidates, the 24-byte ticket. The
  joiner learns both from the invite.

**Messages, peer to relay.** Type byte `0x5F`, which sits inside the
control range, so the mux delivers it, and it never reaches a session.

- `BIND`: `0x5F ‖ 0x01 ‖ session_id 16 ‖ ticket 24 ‖ role 1`. The relay
  records the sender's address for that role and answers `BOUND` (`0x5F ‖ 0x02`).
- `DATA`: `0x5F ‖ 0x03 ‖ session_id 16 ‖ role 1 ‖ inner datagram`.
- `BIND` is repeated every 25 s as a keepalive and on roaming.

**Relay to peer.** The relay strips the header and sends the inner datagram
to the other role's address. The peer sees an ordinary WireGuard or control
datagram whose source is the relay. The relay path has priority 4, and
probes are also sent through the relay, so a relay path forms only when no
direct path answers first. The relay is never needed for the keys.

**Limits.** Per-session rate and byte caps (relay flags), idle expiry after
5 minutes, and at most 64 sessions by default.

**Threat model additions.** The relay sees both peers' public addresses,
timing and volume, never content. A ticket is a bearer token: someone
on-path who copies a `BIND` could rebind a role and black-hole the session
(denial of service only). The paths stay end-to-end authenticated, and the
peers notice and rebind.

**Why not TURN (RFC 8656):** a full TURN server or client library is a large
dependency and attack surface for one fixed pair of peers. The three
messages above suffice.

**Built 2026-11-27** (PROTOCOL.md 8.6, row P3; docs/RELAY.md). Two
deviations from the text above, both in row P3: (1) "0x5F sits inside the
control range, so the mux delivers it" was not true for BOUND, which is 2
bytes while control packets need 28; the mux now delivers `0x5F`
datagrams from 2 bytes (PROTOCOL.md 6). (2) Peers repeat BIND every 1 s
until BOUND arrives, then every 25 s, so that a lost first BIND does not
leave the relay unusable for 25 s; they stop once a direct path is locked.
Open: the owner's VPS test (PROGRESS.md, V1).

### P4. Exit node

- **Opt-in on both ends.** The exit side runs with `--offer-exit`, after a
  legal warning: "Traffic exits with this device's IP address; you are
  responsible for it." The other side runs with `--exit-via-peer`.
- **Wire.** OVERLAY (9.8) gains flag `0x08` (exit offered) and flag `0x10`
  (exit wanted). The exit is active only when the wanting side received the
  offer.
- **Client side.** Routes `0.0.0.0/1` and `128.0.0.0/1` via the tunnel, with
  a host route for the peer's endpoint (and the relay) via the original
  gateway. WireGuard allows `0.0.0.0/0` from the peer. DNS follows the
  routes.
- **Exit side.** IP forwarding plus masquerading of the overlay `/24` onto
  its default interface.
- **Platforms.** First Linux as the exit (nftables or iptables); any OS as
  the client. Windows and macOS as exits come later (Windows ICS/WinNAT
  and macOS `pf` are fiddly). The exit side refuses `--offer-exit` with a
  plain message where it is not supported.
- **Built (2026-11-28).** Exit: Linux, iptables (53eb337). Clients: the
  Android app (53eb337), then Windows, Linux and macOS with
  `--exit-via-peer` (`internal/tunnel/allroutes*.go`), as designed above,
  with three additions. (1) IPv6 is routed into the tunnel as `::/1` and
  `8000::/1` and dropped there (the tunnel carries IPv4 until P1), so it
  cannot leak around it. (2) DNS: 1.1.1.1 and 9.9.9.9 through the tunnel
  on the tunnel interface (systemd-resolved on Linux, the adapter's DNS
  servers and metric 1 on Windows); macOS keeps its DNS servers and says
  so. (3) The pin is a copy of the peer's current path, so a LAN peer
  stays on the LAN; it follows the peer when it roams. The halves and DNS
  belong to the tunnel interface and go with it, so a crash cannot leave
  the device without Internet. Tests: TESTING.md section 6. **Windows DNS
  (brief decision #1):** the owner's Windows 10 PC through the VPS showed
  no DNS leak with the adapter's settings alone (only Quad9;
  owner-results/P4.md). The owner then asked for the stronger rule anyway
  (2026-11-28): an NRPT rule for "." (Name Resolution Policy Table, via
  PowerShell's DnsClient cmdlets) sends every lookup to the tunnel's DNS
  servers only, so Windows cannot ask other adapters' servers in
  parallel. Windows stores the rule, so it does not go with the interface:
  Close removes it, a new session first removes any rule a crash left
  (all marked with the comment `PostQPN`), and a stale rule only points at
  public resolvers that still work outside the tunnel. WFP filters were not
  needed.

### P5. Remembered devices (opt-in), proposed 2026-11-28

**Owner (2026-11-28):** keep today's one-time pairing as the default (it
stores nothing, so it is the more secure choice) and add an option, so that
a device can store the pairing **only if the server enabled it**. The
design below is a proposal. It needs the owner's approval before any code,
and then a PROTOCOL.md row P5.

**What it solves.** Today each connection needs a new invite, made in an
SSH session on the VPS, and the VPS side dies when that session closes (PC
switched off, PuTTY closed). With P5 the VPS waits permanently; a
remembered phone or PC reconnects with one tap or one command, with no
codes. It can also reconnect by itself after a network change.

- **Opt-in on both ends** (like the exit node). The server allows it with
  `--allow-remember` (flag name to confirm; the owner's placeholder was
  `--x`); the invite carries a new flag (`0x08`, REMEMBER offered). The
  client asks for it with `--remember` (the Android app: a "Remember this
  server" switch, off by default); the reply carries the same bit (wanted).
  Storage happens only when both bits are set. Without them, nothing
  changes: one-time pairing, nothing stored.
- **What is stored, and when.** Only after the first post-quantum epoch
  is installed, so the stored key never depends on the classical part
  alone: `K_dev = HKDF-Expand(psk_n, "postqpn v1 remember" ‖ th)`, a device
  id, the server's address and port, its WireGuard public key, and the
  overlay range. The server stores the device id, `K_dev`, a label and the
  date. No pairing secret, no reply code, no session keys.
- **Reconnecting.** The server runs as a service (`postqpn serve`, a
  systemd unit; the daemon of item B) on a fixed UDP port. The client sends
  `RESUME` (device id, a fresh nonce and a timestamp, sealed with a key
  from `K_dev`). The server answers `RESUMED` with its own nonce. Both
  derive the new session's `psk_0` from `K_dev` and both nonces, and the
  normal pump starts at once, so the session gets fresh post-quantum keys
  within its first round. An unknown or invalid `RESUME` gets no answer
  (as with relay tickets).
- **Ratchet and clone detection.** After each reconnect both replace
  `K_dev` with `HKDF(K_dev ‖ psk_1, "postqpn v1 remember next")`. A stolen
  copy of a device's stored key works only until the real device
  reconnects. After that, the copy's `RESUME` fails, and the server
  refuses it and says so in its log.
- **Revoking.** On the server: `postqpn devices` (list), `postqpn forget
  ID`. On a client: `postqpn forget` (the app: "Forget this server").
- **Where it is stored.** Linux: `/var/lib/postqpn/` (0600, root).
  Windows: DPAPI-protected file. macOS: a 0600 root file (or the
  keychain). Android: a key in the Android Keystore wraps it.
- **The risk, stated plainly.** A remembered device holds a long-term
  secret. Anyone who copies it can connect as that device until the next
  real reconnect. Revocation and the ratchet limit this; the default
  (nothing stored) avoids it.
- **Wire changes (row P5):** the invite/reply REMEMBER bit; `RESUME` and
  `RESUMED` control messages (new types in the 0x5x range); the ratchet.
  The 0x5F relay messages and everything else stay as they are.
- **Tests:** both flags required (unit); reconnect after a server
  restart; revoke; clone detection (old key refused after the ratchet);
  wrong key gets silence; a server with several remembered devices (lab,
  together with L1); the Android switch.
- **Built (2026-11-28; owner: "--remember, your proposal").** One flag,
  `--remember`, on both sides (instead of `--allow-remember` on the
  server): the server's `--remember` allows it, the device's asks for it,
  and only both together store anything. The opt-in bit is OVERLAY flag
  `0x20`, not an invite flag, so invites and replies are unchanged; a side
  sets it only with `--remember`. RESUME and RESUMED are `0x5E` messages
  (op 1 and 2), not encrypted control messages: no session keys exist yet
  when they are sent. The server is `postqpn serve` (UDP 51900, a systemd
  service installed by the scripts, U1), with `postqpn connect`,
  `postqpn devices` and `postqpn forget`; records are JSON files (0600,
  root) in `/var/lib/postqpn` (Linux), `/Library/Application
  Support/PostQPN` (macOS), the user's application data (Windows) and the
  app's private folder (Android; Keystore wrapping not yet). Code:
  `internal/remember`, `internal/session/remember.go`. A pairing through
  the relay is not remembered (the device could not reach the server
  directly). For several devices at once, the server gives each session
  its own range (10.77.N.0/24), the Linux interfaces are `pqn%d`, and
  IPv4 forwarding is restored only by the last exit session (L1).
  PROTOCOL.md 8.7 and row P5. Tests: PROTOCOL.md row P5.

## 3b. Usability items (owner, 2026-11-28)

No protocol change, except where P5 is used.

### U1. Scripts that do everything for home users

Home users should not type anything except, without P5, pasting two
codes. One script to set up and one to connect, per system:

| System | Set up (once) | Connect |
|---|---|---|
| Windows | `deploy.bat` → `deploy.ps1` | `run.bat` → `run.ps1` |
| Linux, macOS | `deploy.sh` | `run.sh` |
| The VPS | installed and configured remotely by `deploy`, over SSH | — |

The `.bat` files start the `.ps1` files with `-ExecutionPolicy Bypass`,
because Windows opens a double-clicked `.ps1` in Notepad and blocks
unsigned scripts. The scripts ship inside the `postqpn-desktop` download.
`run` can drive the VPS side over SSH: it starts the invite there, joins
locally, and passes both codes through SSH. The PC then needs no
copy-paste at all, and the safety number is still shown. With P5, `run`
reconnects with the remembered pairing.

**Conditions the scripts must check (all of them, with a plain message
and the fix, or the fix done for the user):**

1. Administrator rights: Windows asks for elevation itself (UAC); Linux
   and macOS use `sudo` and explain the password prompt.
2. PowerShell version and execution policy (Windows); a console that shows
   ✔ ✖ (UTF-8).
3. The files: `postqpn(.exe)` present, the right architecture (amd64 or
   arm64), `wintun.dll` next to it on Windows, checksums against
   `SHA256SUMS`; Windows "blocked file" mark (Unblock-File); macOS
   quarantine (`xattr`); the execute bit on Linux and macOS.
4. Paths with spaces and non-ASCII user names (a Spanish Windows).
5. OpenSSH client present (Windows 10 1809 and later have it; otherwise
   install the optional feature, or explain how).
6. SSH key: create one if none exists; install it on the VPS once (no
   `ssh-copy-id` on Windows); the server's host key on first contact, shown
   and confirmed.
7. The VPS: reachable (port 22), login works, root or `sudo`, Linux,
   architecture (`uname -m`), systemd present, `/dev/net/tun` present
   (some container VPSs lack it), `iptables` present (install it with
   `apt`/`dnf`), the NAT module allowed (OpenVZ-style VPSs may forbid it).
8. PostQPN on the VPS: not installed (install), older version (update
   through `postqpn.new` and `mv`, as Linux cannot overwrite a running
   program), service installed and running (start, restart, enable at
   boot).
9. VPS firewall: `ufw` or `nftables` active (open the UDP port), and a
   provider firewall the script cannot see (explain it when no path is
   found).
10. The UDP port already in use on the VPS (another program, an old
    session).
11. Already running: a local PostQPN session or a stale `PostQPN` adapter
    (stop it with `postqpn down`, or ask), an invite still waiting on the
    VPS, a left-over Windows NRPT rule.
12. Another VPN active on the device (a second default route or VPN
    adapter): warn, because two VPNs fight over the routes.
13. Internet reachable; STUN answers; the clock is right (an invite "from
    the future" means a wrong clock: check time sync).
14. Antivirus or Windows Defender blocking the program: say so and how to
    allow it.
15. Idempotent: running `deploy` twice is safe. `deploy -Uninstall`
    removes the service, the program, the firewall rule and any NRPT rule.
16. On any failure: the exit code explained in plain words, and a
    redacted `--report` file to send.

**Tests:** shellcheck and PSScriptAnalyzer in CI; the condition checks as
unit tests (Pester for PowerShell, bats or plain shell tests); in the NAT
lab, `deploy.sh` and `run.sh` against an SSH server in the lab's "VPS"
namespace, ending with the what-is-my-IP check. The Windows scripts end to
end: by the owner (no Windows runner can reach a lab VPS).

### U2. The Android app: usage and speed

Kept basic, top to bottom under the existing status card and buttons:

1. **Speed bar:** upload and download speed, updated every second.
2. **Usage bar:** data used today and this month (in GB), reset on the
   first day of each month.
3. **Graph** under the bars: the speed over the last minutes, and the daily
   usage of the current month.
4. **Details box** that opens and closes: connection details (path direct
   or relay, the server's address, post-quantum epoch, last WireGuard
   handshake, overlay addresses) and the log.

Technically: the Go core reports WireGuard's received and sent byte
counters (`mobile.Stats`); the screen polls them every second, computes
the rates, and keeps the daily and monthly totals on the phone
(SharedPreferences, by date). The graph is a small custom view, with no
chart library. Usage counts only what went through the tunnel.

### L1. Several devices on one VPS (lab)

The owner's question: can several devices use the VPS at the same time?
Expected yes: each session picks its own overlay range, and the exit's
rules are per range. Untested so far. The NAT lab gets a cell with **three
clients behind three NATs**, connected to one exit at the same time. Each
must see the exit's address; stopping one must leave the others working;
the exit's rules must go away per session; two clients behind the **same**
NAT must also work. The lab today has two sides (`a`, `b`), so its setup
grows a third and fourth. Later, the same cell with remembered devices (P5).

### H1. Sharing the phone's VPN through its hotspot (proposal)

On Android, a VPN app only carries the phone's own traffic. Traffic from
devices on the phone's hotspot bypasses every VPN app; only a rooted phone
can change that (the owner did it with Proton VPN on a rooted phone).
Options without root, for the owner to choose:

- (a) **Each device runs PostQPN itself** (works today; the Windows test
  passed over the hotspot path).
- (b) **A proxy in the app:** the app offers a SOCKS5/HTTP proxy on the
  hotspot interface, and the laptop sets the phone as its proxy. This
  needs one change in the app: protect only the tunnel's own socket
  (`VpnService.protect`) instead of excluding the whole app from the VPN.
  Apps that ignore proxy settings would bypass it.
- (c) **A gateway mode on a Linux or Windows client** that shares its
  exit with the local network.

The lab can test (b) and (c) with a proxy or LAN client namespace.
Android's hotspot itself cannot be tested in CI (the emulator has no
hotspot); that part is the owner's phone test.

**Owner's choice (2026-11-28): (a), and leave the rest untouched** ("it
works, don't break it"). The Android guide says that the hotspot does not
share the VPN.

### Status of section 3b (2026-11-28)

- **U1 built:** `scripts/home/` (`deploy.bat`/`deploy.ps1`,
  `run.bat`/`run.ps1`, `deploy.sh`, `run.sh`, `vps-setup.sh`), shipped
  in the `postqpn-desktop` download. `deploy` sets the VPS up over SSH and
  installs `postqpn serve --offer-exit` as a service; `run` pairs once
  over SSH (the codes travel through the SSH connection, no copy-paste;
  the safety numbers of both sides are compared) and then connects with
  `postqpn connect`. The 16 conditions are checked as listed above, except
  that clock skew is checked against the VPS's clock and antivirus
  blocking is reported, not detected. CI job `scripts`: shellcheck, the
  PowerShell parser plus an ASCII check (Windows PowerShell 5.1 misreads
  UTF-8 without a BOM), and `vps-setup.sh` run for real on a runner
  (install, update, uninstall). The Windows scripts end to end: the
  owner's test.
- **U2 built:** the app's service samples the tunnel's byte counters every
  second (also with the screen off): speed bar, data used today and this
  month (reset monthly), a graph of both, and the details box with the
  session's status. With it: the "Remember this server" switch, "Connect
  to SERVER" and "Forget".
- **L1 built:** the NAT lab's `multi` cell (three devices at once, two
  behind one NAT, one leaving) and `remember` cell, in CI.
- **H1:** (a), see above.

## 4. Owner decisions (2026-11-26)

- **D1. Windows pipe access: Administrators plus a local group
  `PostQPN Users`**, matching the Linux `postqpn` group (brief, Phase 5a).
  An administrator creates the group once, at install or setup time; after
  that, membership is the access control. Administrators-only would make the
  split pointless, since its purpose is an unprivileged CLI talking to a
  privileged daemon. Decided before the daemon work starts, so the pipe ACL
  is written once.
- **D2. P1–P4 approved as written**, with these notes:
  - **P1:** state in PROTOCOL.md whether configuring the ULA changes the wire
    format or only the local interface configuration. (Analysis: no byte on
    the wire changes. The prefix is derived from `th_1`, which both sides
    have, and both sides must only agree on the host addresses, inviter
    `::1` and joiner `::2`, as with IPv4 `.1`/`.2`.)
  - **P2:** before it ships, a NAT-lab test of the T1-like topology must show
    the opposite-order retry connecting (the TTL study's reproduction).
    Documented explicitly: **static-file and text modes keep the role-swap
    hint and get no automatic retry; mailbox mode is the only path that
    removes the manual workaround.** Added by the owner on 2026-11-26: the
    same lab test must also show static-file and text modes still ending
    in exit 5 with the role-swap hint, so the coverage statement is
    tested, not just written (P2, "Lab test").
  - **P3:** the relay must stay unable to decrypt. The ticket must be bound
    to the pairing, and anyone who merely knows the relay's address must be
    refused. Tests for no ticket, a wrong ticket and an expired ticket.
  - **P4:** Linux first. Both sides opt in, with the legal warning at the
    moment of consent and in docs/RELAY.md.
- **D3. Relay key: printed once**, and the user copies it to the devices
  that mint tickets. A passphrase-derived key would make a weak passphrase
  the weak link in what keeps the relay from being an open relay. An
  optional passphrase-wrapped export can come with Phase 6's
  passphrase-encrypted peer profiles; not now.
- **D4. Exit node on Linux only** in Phase 4; macOS and Windows exits later.

**Order of work (owner):** port mapping → daemon split (with D1) → **P2 →
P3 → P1 → P4**.

**Coverage after P2 ships (honest statement, revised 2026-11-27 with the
retry parked):** mailbox mode fixes the T1 order automatically (the
inviter goes first). Static-file pairings (any web space without PHP) and
text-code pairings still rely on the role-swap hint for the T1 order; in
the mirror order (the joiner's network takes early packets) every mode,
mailbox included, relies on it. Users on PHP-less hosting will still see
"try again with the roles swapped" on networks like the owner's. The relay
(P3) is the general fix.

### The questions as they were asked

- **D1. Windows pipe access:** Administrators plus a local group
  `PostQPN Users` (created by the installer in Phase 5), or Administrators
  only until then?
- **D2. Approve rows P1–P4** as written, or with changes.
- **D3. Relay key handling:** the relay prints `K_r` once and the owner
  copies it to their devices, or the key derives from a passphrase?
- **D4. Exit node on Linux only** in Phase 4 (others later)?

## 5. NAT lab and CI additions

- **Port mapping:** `miniupnpd` in the router namespace; `hard+upnp:hard`
  must connect.
- **Relay:** a relay namespace on the lab's Internet; `hard:hard` through
  the relay must connect, and so must the T1 topology.
- **Mailbox:** `php -S` serves `extras/mailbox.php` in CI. Mailbox mode on
  the T1 topology must connect (the inviter goes first), with no role swap
  and no TTL; static-file and text modes on the same topology must still
  end in exit 5 with the role-swap hint (P2, "Lab test").
- **Exit node:** a lab host behind the client reaches an "Internet" address
  through the exit peer.

## 6. Not in Phase 4

TCP/443 fallback for networks without UDP (THREAT_MODEL "later"), port
prediction ("birthday") punching, packages, the Store build, and the
website (Phase 5).

## 7. Proposed Phase 4 acceptance

- Port mapping on a UPnP router; the lab's `hard+upnp:hard` connects.
- The daemon on Linux, Windows and macOS (CI), with `status` and `down`
  through it.
- Mailbox mode end to end on the owner's Namecheap hosting, with no
  copy-paste. **The owner's T1 networks connect in the order that failed
  (this PC invites), with no role swap.**
- P2's lab test (`natlab-order.yml`, all six cells) green **with the real
  mailbox** driving the order logic, not the test-only file signal (the
  scaffold, P2 above).
- ~~The pause between the two attempts is visible~~ (moot since the retry
  was parked on 2026-11-27; it returns with any retry: a plain-English
  line on both devices and a waiting-to-retry state in `postqpn status`).
- The relay on a VPS (owner's choice of provider; any small Linux VM):
  `hard:hard` connects in the lab, and two real hard-NAT networks connect.
- Exit node: a Linux exit, with the client's public IP equal to the exit's.
- IPv6 inside the tunnel: `ping` to the peer's ULA.
- vet, staticcheck, govulncheck clean; fuzzers ≥ 5 minutes on every new
  parser (PCP, NAT-PMP, UPnP XML, mailbox responses, relay messages).
- From Phase 3: T3 passed (2026-11-27); T4 (Mac) is skipped until Phase 6.
