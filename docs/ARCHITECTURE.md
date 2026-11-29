# PostQPN architecture

**Status: DRAFT (Phase 0).** Describes the design to be built in Phases 1–4.
Byte-level details live in [PROTOCOL.md](PROTOCOL.md); threats in
[THREAT_MODEL.md](THREAT_MODEL.md); versions in [DEPENDENCIES.md](DEPENDENCIES.md).

## 1. Two founding decisions

**D1: build on WireGuard, add a post-quantum key pump.** PostQPN embeds
`wireguard-go` as its data plane: ChaCha20-Poly1305 packets, the
`Noise_IKpsk2` handshake, 120-second rekeying and the replay window are all
WireGuard's, unchanged. PostQPN adds only what WireGuard lacks:

1. pairing without any server (an encrypted invite dropped on any web space,
   or a text code);
2. NAT traversal on the same UDP port WireGuard uses;
3. a **PSK pump**: an X-Wing (ML-KEM-768 + X25519) exchange every ~2 minutes
   whose result becomes WireGuard's pre-shared key, as in Rosenpass.

A fully custom tunnel was rejected for the MVP: thousands of lines of
unaudited security-critical code for no user-visible benefit (brief
Appendix A).

**D2: Go.** The standard library already has X-Wing (`crypto/hpke`), ML-KEM,
X25519 and HKDF, `wireguard-go` is the reference userspace implementation, and
cross-compiled static binaries are trivial. The cost is a larger binary
(target ≤ 8 MB, measured in Phase 3).

## 2. Planes and nodes

```
 Rendezvous plane   minutes, ≤ 1 KB, encrypted     invite file / text code / (Phase 4) mailbox.php
 Control plane      PostQPN control packets        probes, PSK pump, ping, close   ┐ one UDP port,
 Data plane         WireGuard packets (Phase 3)    your actual traffic             ┘ demultiplexed
```

| Node | Role | Carries tunnel traffic? |
|---|---|---|
| Shared hosting, GitHub Pages/Gist, S3, USB stick, clipboard | **Meeting point only**: holds a 558-byte encrypted invite for a few minutes | **Never** |
| Home PC, laptop, Raspberry Pi | **Peer**: runs `postqpn`, ends the tunnel | Its own traffic |
| VPS (optional, Phase 4) | Always-on peer, **relay** (sees only ciphertext) or **exit node** (owner decision) | Yes |

## 3. Packages

| Package | Responsibility | Depends on | Phase |
|---|---|---|---|
| `cmd/postqpn` | Parse the command line (stdlib `flag`), call `session`, map problems to exit codes | everything below | 1 |
| `internal/ui` | Every user-visible string; `Problem{What, Do, Code}`; status formatting | — | 1 |
| `internal/stun` | Build/parse STUN messages; NAT classification | — | 1 |
| `internal/bundle` | Invite/reply frames, padding, text and link forms, validation | x/crypto | 1 |
| `internal/pqkex` | Key schedule, pump state machines, safety number. Pure: no I/O, no clock | stdlib crypto | 1 |
| `internal/ctrl` | Control packet seal/open, key sets, replay window, fragmentation | x/crypto | 1 |
| `internal/session` | One session's event loop: wires everything together | all internal | 1 (in-process), 2 (network) |
| `internal/mux` | UDP sockets and demultiplexing; later `conn.Bind` | `stun` (for the classifier constants) | 2 |
| `internal/punch` | Candidate gathering, probe scheduling, path choice | `stun` | 2 |
| `internal/rendezvous` | Move bundles: file, HTTP GET, text; mailbox in Phase 4 | — | 2 |
| `internal/tunnel` | wireguard-go device, TUN, PSK installation, interface addresses, local addresses and route tables (for overlay collisions), the passive side's start-up gate | wireguard-go, x/net/route (macOS) | 3 |
| `internal/netroute` | IPv4 route table and default gateway (Linux `/proc/net/route`, macOS routing socket, Windows `route print -4`) | stdlib, x/net/route (macOS) | 4 |
| `internal/portmap` | Port mapping on the router: PCP, NAT-PMP, UPnP-IGD; renewal and removal (docs/PHASE4.md item A) | stdlib | 4 |
| `internal/overlay` | Overlay range candidates, collision check, OVERLAY message, the deterministic choice (PROTOCOL.md 9.8). Pure: no I/O | stdlib | 3 |
| `internal/localstatus` | Local status socket for `postqpn status` and `postqpn down` (section 7.2) | — | 2 (down: 3) |
| `internal/control` | The daemon's local socket: Unix socket (root and group, 0660) or Windows named pipe (DACL: SYSTEM, Administrators, `PostQPN Users`; no remote clients); no network listener (docs/PHASE4.md item B) | stdlib, x/sys/windows | 4 |
| `internal/daemon` | `postqpn daemon` and its client: newline-delimited JSON, strict decoding, no paths in the API; holds sessions after the CLI detaches | — | 4 |
| `internal/relay` | The relay (PROTOCOL 8.6): tickets (HMAC-SHA256 under `K_r`), the `0x5F` messages, and the server that forwards ciphertext between the two bound roles of a pairing; it holds no session key | stdlib | 4 |

**File count.** The brief's layout implies 10 Go files at Phase 0
(`cmd/postqpn/main.go` plus nine `internal/*` packages). The 11th was
`internal/session/doc.go`, the package added below. `internal/localstatus`
arrives in Phase 2.

```mermaid
graph TD
    cmd[cmd/postqpn] --> session
    cmd --> ui
    session --> mux
    session --> punch
    session --> pqkex
    session --> ctrl
    session --> bundle
    session --> rendezvous
    session --> tunnel
    session --> overlay
    session --> ui
    mux --> stun
    punch --> stun
```

Rules: `pqkex`, `ctrl`, `bundle`, `overlay` and the STUN codec do no I/O and read no
clock (time is passed in), so they are fully unit-testable and fuzzable. The
STUN *client* (`stun.Client`) runs retransmission timers but owns no socket:
it sends through a function it is given and receives through `Handle`. Only `mux`,
`rendezvous` and `tunnel` touch the network or the OS. Nothing below `session`
prints anything.

The brief's layout had no `session` package. It is added so that `main` stays
thin and the Phase 4 daemon has one object to host.

## 4. Socket and concurrency model

### 4.1 One port, demultiplexed

STUN must run on the same port as WireGuard, otherwise the public port STUN
discovers is useless. The mux opens **one UDP socket per address family** (IPv4
and IPv6, same port number) and classifies every datagram (PROTOCOL.md
section 6): STUN → STUN client, WireGuard → wireguard-go, control → session,
anything else → dropped without a reply. Unauthenticated packets never get an
answer, so the port looks closed to scanners.

- **Phases 1–2:** the mux runs one reader goroutine per socket. Control
  datagrams go to the session through a bounded channel. If it is full they are
  dropped, because UDP is lossy anyway and memory must not grow under flooding.
- **Phase 3:** the mux also serves wireguard-go through `conn.Bind`
  (section 4.3). The mux keeps its own reader goroutines and hands WireGuard
  datagrams to wireguard-go through a bounded queue.
  *Design change from Phase 0*, which planned to let wireguard-go's
  `ReceiveFunc`s be the socket readers. wireguard-go closes and reopens its
  bind on its own (every device down/up), and while it is closed the control
  channel and STUN must keep working, or the PSK pump would stall. The cost is
  one copy and one queue hop per WireGuard packet. The Phase 3 throughput
  test (100 MB transfer) measures it.

### 4.3 `conn.Bind` for wireguard-go (Phase 3; the brief's section 3.3)

Exact interface at the pinned commit `v0.0.0-20261024220952-b3bc704ef0ee`
(`conn/conn.go`), and what PostQPN's implementation (`mux.Bind`, plus
`mux.Endpoint`) does for each method:

```go
type ReceiveFunc func(packets [][]byte, sizes []int, eps []Endpoint) (n int, err error)

type Bind interface {
    Open(port uint16) (fns []ReceiveFunc, actualPort uint16, err error)
    Close() error
    SetMark(mark uint32) error
    Send(bufs [][]byte, ep Endpoint) error
    ParseEndpoint(s string) (Endpoint, error)
    BatchSize() int
}

type Endpoint interface {
    ClearSrc()
    SrcToString() string
    DstToString() string
    DstToBytes() []byte
    DstIP() netip.Addr
    SrcIP() netip.Addr
}
```

| Method | PostQPN's `mux.Bind` |
|---|---|
| `Open(port)` | Ignores `port` (the mux already owns the socket that STUN and probing used; it must be the same one). Returns **one** `ReceiveFunc` that drains the WireGuard queue, and `actualPort = mux.Port()`. Calling `Open` while open returns `conn.ErrBindAlreadyOpen` |
| `ReceiveFunc` | Blocks for the first queued datagram, then takes up to `len(packets)` more without blocking; copies each into `packets[i]`, sets `sizes[i]` and `eps[i]` (the source address). Returns `net.ErrClosed` once `Close` was called, as the interface requires |
| `Close()` | Marks the bind closed and wakes the `ReceiveFunc`. **Does not close the sockets**: the control channel and STUN keep using them. Reopening is allowed |
| `SetMark(mark)` | No-op, returns `nil` (fwmark routing is not used) |
| `Send(bufs, ep)` | `mux.WriteTo(buf, ep.Dst)` for each buffer, through the socket of the destination's family |
| `ParseEndpoint(s)` | `netip.ParseAddrPort(s)`, as `StdNetBind` does |
| `BatchSize()` | 128 (`conn.IdealBatchSize`) |
| `Endpoint.DstToBytes()` | `AddrPort.MarshalBinary()`, the same bytes as `StdNetEndpoint` (used in WireGuard's mac2 cookies) |
| `Endpoint.DstToString()`, `DstIP()` | From the `netip.AddrPort` |
| `Endpoint.ClearSrc()`, `SrcToString()`, `SrcIP()` | No source pinning: no-op, `""`, zero `netip.Addr` |

The queue is bounded (1024 datagrams). When it is full, datagrams are dropped
and counted, like any congested UDP path. Classification is unchanged: only
datagrams the mux classifies as WireGuard (PROTOCOL.md section 6) reach the
queue, and until the WireGuard device exists they are dropped, as in
Phases 1–2.

### 4.4 Tunnel (Phase 3)

- **Interface.** `tun.CreateTUN(name, 1420)` from wireguard-go: `pqn0` on
  Linux, a Wintun adapter named `PostQPN` on Windows (`wintun.dll` next to the
  executable), `utun` on macOS (the kernel picks the number). MTU 1420 =
  1500 − 80 bytes of WireGuard overhead over IPv6.
- **Device.** `device.NewDevice(tun, bind, logger)` with wireguard-go's
  logging **off**, so nothing it logs can carry key material. Configured
  through `IpcSet` exactly as in PROTOCOL.md section 9.7.
- **Addresses** (PROTOCOL.md section 9.8) are set with the operating
  system's own tools, which avoids another Go dependency: `ip address add` /
  `ip link set up` on Linux; `ifconfig utunN inet … …` and `route add` on
  macOS; `netsh interface ipv4 …` on Windows (with duplicate-address
  detection off). The commands and their plain-English failures live in
  `internal/tunnel`, one file per OS. IPv4 only in Phase 3.
- **Collision data** for the overlay choice: interface addresses
  (`net.Interfaces`) and IPv4 routes, read from `/proc/net/route`
  (Linux), the routing socket via `x/net/route` (macOS), and `route print -4`
  (Windows). The session passes them into the pure `internal/overlay`.
- **Start-up order** (PROTOCOL.md 9.7): R initiates the first handshake; the
  passive side's TUN reads are gated until it has sent its first handshake
  response; the mux holds early WireGuard datagrams until the device is up,
  with an atomic hand-over.
- **Privileges.** Creating the interface needs root / `CAP_NET_ADMIN` /
  Administrator. Without them the session ends with exit code 9 before
  anything is sent. The post-quantum session itself (Phases 1–2) never needs
  them.
- **Teardown.** `postqpn down` (through the local status socket) or Ctrl+C:
  CLOSE to the peer, `device.Close()` (removes the interface), erase keys.

### 4.2 Session event loop

All protocol state of one session (key sets, replay windows, pump round,
probe schedule, locked path) is owned by **a single goroutine** that selects
over:

- inbound control datagrams (from the mux);
- STUN results;
- timers (probe ticks, pump rounds, retransmissions, keepalives, age checks);
- user input (the pasted reply code, Ctrl+C);
- tunnel events (Phase 3).

No locks guard protocol state. Crypto work (an X-Wing encapsulation is well
under a millisecond) runs inline. Time-based work runs on a 50 ms tick.
While a path is locked, silence is judged differently on the two sides, because only the joiner may be a phone that sleeps (the app always joins or reconnects; a server invites or serves). The **inviter** keeps the session for 30 minutes without any authenticated packet (`PeerSilence`, wall clock): a silent peer gets one warning after 60 s, pings every 25 s meanwhile, and the session continues when it is back. The **joiner** counts only the time it actually ran (`AwakeSilence`, ticks closer than `TickGap` = 2 s, so its own suspension never counts) and ends after 60 s of that, because then the inviter is gone (for example its SSH window was closed; the app then reconnects by itself). History: until 2026-11-29 both sides ended after 60 s, which ended every session to a sleeping phone; the first fix made both sides tolerant, which left a phone with a dead session for 30 minutes after the server's window was closed
ends the session ("connection lost", exit code 8); pings every second keep
that from happening on a healthy path. Sockets are safe for concurrent writes, so
the loop sends directly. Reading stdin happens in its own goroutine that only
forwards lines.

## 5. Session flow (static file mode)

```mermaid
sequenceDiagram
    actor UA as User A
    participant A as postqpn invite (A)
    participant W as Web space
    participant B as postqpn join (B)
    actor UB as User B
    A->>A: open port, STUN ×2, gather candidates
    A->>A: S, session_id, WG key → invite (558 B)
    A-->>UA: invite-xxxxxxxxxx.pqn + link …#k=S
    UA->>W: upload file
    UA-->>UB: link via an end-to-end encrypted messenger
    UB->>B: postqpn join "<link>"
    B->>W: GET file (no #fragment)
    B->>B: decrypt, STUN, candidates, reply → psk_0
    B-->>UB: reply code PQR1-…
    B->>A: probes start (keep NAT mapping open)
    UB-->>UA: reply code via messenger
    UA->>A: paste reply code
    A->>A: verify reply → psk_0
    A->>B: probes ⇄ replies → path locked
    A->>B: pump round 0 (X-Wing) → psk_1
    A-->>UA: ✔ path, ✔ post-quantum key, safety number
    B-->>UB: ✔ path, ✔ post-quantum key, safety number
    Note over A,B: Phase 2: encrypted ping. Phase 3: WireGuard starts with psk_1
```

Text mode (`--text`) is the same with the invite printed as `PQN1-…` instead
of a file. Mailbox mode (Phase 4) replaces both human copy steps with
`mailbox.php`.

## 6. Command line

| Command | Phase | Notes |
|---|---|---|
| `postqpn selftest` | 1 | Two in-process peers over loopback: pairing → 3 pump epochs → encrypted echo. No admin rights |
| `postqpn stun` | 1 | Public endpoints and NAT verdict in plain English |
| `postqpn invite --url https://example.com/pq/` | 2 | Writes `invite-xxxxxxxxxx.pqn`, prints the full link, waits for the reply code. `--url` is the folder the file will be uploaded to; without it PostQPN prints the file name and the `#k=` part and explains how to build the link |
| `postqpn invite --text` | 2 | Prints a `PQN1-…` code instead of writing a file |
| `postqpn join "<link or PQN1 code>"` | 2 | Prints the reply code, then connects |
| `postqpn status` | 2 | State (section 7.1), path, PQ epoch and key age, RTT, bytes, safety number; handshake age from Phase 3. Never secrets |
| `postqpn down` | 3 | Tear down every session on this device: CLOSE to the peer, interface removed, keys erased. Reaches the sessions through the local status socket (the Phase 4 daemon will take this over) |
| `postqpn daemon` | 4 | Holds sessions and tunnels for unprivileged clients (members of `postqpn` / `PostQPN Users`); started by an administrator, never automatically in Phase 4. `invite`/`join` of a tunnel build go through it and return once the tunnel is up; `--foreground` runs the session in the CLI's own process. `status`/`down` reach the daemon's sessions and foreground ones |
| `postqpn relay` | 4 | Runs a relay on a server both devices can reach (docs/RELAY.md): creates its key on the first start and prints it once; forwards only end-to-end encrypted packets of pairings with a valid ticket. Devices offer it with `invite --relay HOST:PORT --relay-key-file FILE` |
| `postqpn invite --mailbox URL` | 4 | (P2, not built yet) |
| `postqpn version` | 0 | Works today |

Common flags: `--stun host:port` (repeatable), `--no-stun`, `--no-lan`,
`--port N` (default: random), `--expires 10m` (≤ 60m), `--no-tunnel`,
`--overlay CIDR` (a private range, the same on both devices),
`--report FILE` (a redacted copy of the output; also for `stun` and
`status`). No config file is needed for the basic flow.

Test builds: `-ldflags "-X main.testBuild=no-tunnel"` makes `--no-tunnel`
permanent and says so in `postqpn version` (the owner's `dist/phase2`
binaries, built by `scripts/dist.sh`).

## 7. Errors and exit codes

Every problem a user can hit is a `ui.Problem` with three parts: **what
happened** in plain English, **what you can do**, and an exit code. Examples:

> ✖ Both networks block direct connections (hard NAT on both sides).
> What you can do: try from a different network, turn on IPv6 on your router,
> or use a VPS relay (docs/RELAY.md).

> ✖ This invite has expired (it was valid for 10 minutes).
> What you can do: ask your friend to run `postqpn invite` again.

| Code | Meaning |
|---|---|
| 0 | Success |
| 1 | Internal error (a bug; the message asks the user to report it) |
| 2 | Usage error, or the command is not available in this version |
| 3 | Invite or reply code unreadable: mistyped, tampered with, wrong secret, or made by a different PostQPN version |
| 4 | Invite expired or already used |
| 5 | No network path to the peer (NAT or firewall) |
| 6 | Post-quantum key exchange failed or stalled (fail closed) |
| 7 | The peer ended the session |
| 8 | Connection to the peer lost |
| 9 | Administrator rights needed (Phase 3) |
| 10 | A network service could not be reached: no STUN server answered (`postqpn stun`), or the invite link could not be downloaded |
| 11 | The WireGuard tunnel failed (Phase 3: interface, driver or handshake), as distinct from 6 |
| 12 | The PostQPN daemon: not running, refuses this account, already running, or its access group is missing (Phase 4) |
| 130 | Interrupted (Ctrl+C) |

### 7.1 Session states

A session is always in exactly one of these states. The running terminal prints
a line on every change, and `postqpn status` shows the current one.

| State | Shown as | Next |
|---|---|---|
| `pairing` | "Waiting for your friend's reply code…" (inviter) | finding path |
| `finding-path` | "Looking for a direct path…" | waiting-pq, or exit 5 |
| `waiting-pq` | **"Path found. Waiting for post-quantum key exchange…"** | connected, or exit 6 |
| `connected` | "Connected. Post-quantum key established (ML-KEM-768 + X25519)." | closed |
| `closed` | "Session ended: <reason>" | — |

`waiting-pq` exists because the tunnel starts only after the first
post-quantum round (PROTOCOL.md 9.7). It is never displayed as "connected". If
round 0 does not complete within 30 s, the session ends with its own message,
different from "no path" (5) and from tunnel errors (11):

> ✖ Your devices found each other, but the post-quantum key exchange did not
> complete. Its messages are larger (about 1.2 KB) than the earlier probes, and
> something on the network seems to drop large UDP packets.
> What you can do: try again; if it keeps failing, try a different network
> (some mobile and hotel networks drop large UDP packets) and tell us which one.

One refinement keeps that message honest: if the deadline passes on the
responder and not a single key-exchange packet ever arrived (not even the
small second fragment of PUMP_PK), the initiator never started. The responder
then reports a **one-way path** ("…the other side never started the
post-quantum key exchange: it probably found no path back to you", exit 5).
The peer that gives up first sends CLOSE with a reason, so the other screen
says "…because the post-quantum key exchange failed on its side" instead of a
bare "Your peer ended the session".

### 7.2 `postqpn status` before the background service

Until the Phase 4 daemon exists, each running session serves a **read-only**
status snapshot on a local socket in a per-user directory (`%LOCALAPPDATA%\postqpn`
on Windows, `$XDG_RUNTIME_DIR/postqpn` or the user cache directory elsewhere;
directory mode 0700). `postqpn status` connects to every socket there and
prints what it gets: state, path, post-quantum epoch and key age, safety
number, round-trip time and traffic counters. Never keys. The socket accepts
no commands. Package: `internal/localstatus`.

While waiting for the first post-quantum round, status shows the time left
and both failure outcomes (exit 6: key-exchange packets lost; exit 5: the
peer never started). A session that has ended shows `Ended: … (exit code N)`
for as long as its process still runs; once the process has exited, its
terminal keeps the failure message (which also prints the exit code). The
Phase 4 background service will keep the last failure for `status`.

Progress lines are one line per step, for example `✔ Your network allows
direct connections (easy NAT).` On consoles without UTF-8, `✔`/`✖` fall back to
`[ok]`/`[!!]`.

## 8. Secrets

- Keys exist **only in memory**. Nothing secret is written to disk unless a
  later, explicit, passphrase-protected export command is used (Phase 6).
- The invite file holds only ciphertext. The pairing secret appears only in
  the printed link or text code, which the user passes on.
- Secrets never appear in logs, error strings, `status` output or panics.
  `ui` has no function that accepts key material. The safety number is the
  only value derived from secrets that is ever printed.
- Erasure is best effort (PROTOCOL.md section 11).
- **No telemetry**, no crash reporting, no update checks, no accounts, no
  PostQPN-owned servers. postqpn.com is a static information site and plays no
  part in the protocol.

## 9. Platforms and privileges

| OS | TUN (Phase 3) | Privileges | MVP | Later |
|---|---|---|---|---|
| Linux | `/dev/net/tun` | root or `CAP_NET_ADMIN` | `sudo postqpn …` | `.deb`/`.rpm` with a systemd service holding `CAP_NET_ADMIN`; users in the `postqpn` group need no sudo (Phase 5) |
| Windows | Wintun | Administrator | "Run as administrator" | Store "Lite" build: no driver, no service, SOCKS/HTTP proxy on `127.0.0.1` via gVisor netstack (Phase 5) |
| macOS (13 Ventura or later, required by Go 1.27) | `utun` | root | `sudo postqpn …` | Homebrew tap (owner decision on signing) |

Phases 1 and 2 need **no admin rights** on any OS. Overlay addressing (Phase 3,
two peers): inviter `10.77.0.1/24`, joiner `10.77.0.2/24`, moved to the same
other `/24` on both devices if it collides with an interface address or a
route on either (PROTOCOL.md 9.8). An IPv6 ULA `/64` per pairing is derived
but not configured yet.

## 10. Build

```
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X main.version=<v>" ./cmd/postqpn
```

`go.mod` pins `toolchain go1.27.4`, so every machine builds with the same
compiler. Reproducible builds are checked on a second machine in Phase 6. UPX is
never used (antivirus false positives).

## 11. Testing strategy

| Layer | How | From |
|---|---|---|
| Parsers (bundle, STUN, control, mux) | Table tests + `go test -fuzz`, at least 5 minutes each per phase | 1 |
| Key schedule, pump, safety number | Deterministic test vectors (`testing/cryptotest.SetGlobalRandom`) checked into `testdata/` | 1 |
| Pump state machines | Simulated lossy channel: drop, duplicate and reorder every message type (PROTOCOL.md 9.4) | 1 |
| Whole session | `postqpn selftest` (in-process, loopback) | 1 |
| NAT behaviour | `scripts/natlab.sh`: Linux network namespaces with easy and symmetric NAT | 2 |
| Real Internet | Owner's Namecheap walkthrough, docs/TESTING.md | 2 |
| Data plane | ping + 100 MB transfer on Linux, Windows, macOS; PSK epoch running for 30+ minutes | 3 |

Every phase ends with `gofmt`, `go vet`, `staticcheck` and `govulncheck`
clean.

## 12. Phase map

| Phase | Delivers |
|---|---|
| 0 | These documents, skeleton, licence |
| 1 (done) | `stun`, `bundle`, `pqkex`, `ctrl`, `ui`, `session`, `selftest`, `postqpn stun`, test vectors, CI. `mux` and `punch` were pulled forward from Phase 2 because selftest runs over real loopback UDP sockets |
| 2 (done) | `rendezvous`, `localstatus`; `invite`/`join` in file and text modes; `status`; encrypted ping over the Internet; triggered checks; natlab; TESTING.md |
| 3 (owner gate) | `tunnel` (wireguard-go, TUN on Linux, Windows, macOS); `mux` as `conn.Bind`; PSK installation; overlay agreement (row 14); `postqpn down`. Done, with CI on six targets, NAT lab and packet capture in CI. Waiting on the owner: physical Windows and macOS tests, the Namecheap test, the protocol review request (docs/OWNER_TASKS.md) |
| 4 | Mailbox, IPv6-first, UPnP/NAT-PMP/PCP, relay, daemon + local control socket, exit node (if approved) |
| 5 | `.deb`/`.rpm`, Microsoft Store Lite (MSIX), website |
| 6 | Reproducible builds, GUI, translations (no external review: closed as won't do, 2026-11-26) |
