# Testing PostQPN

How to test PostQPN at every level, from unit tests to two real computers on
different networks. Section 3 is the owner's acceptance test for Phase 2.

Contents: 1 Automated tests · 2 Local tests (one computer) · 3 Two networks,
using basic web hosting · 4 NAT lab · 5 Reading failures · 6 Phase 3: the real tunnel

---

## 1. Automated tests

| What | Command | Notes |
|---|---|---|
| All unit and integration tests | `go test ./...` | About 20 s. Includes two real invite/join runs over loopback (text mode, and file mode through a local web server) |
| Test vectors | part of `go test ./...` | `testdata/vectors/*.json`, see PROTOCOL.md section 14 |
| Independent vector check | `python tools/vectorcheck.py` | Python standard library only; recomputes every SHA-256/HMAC/HKDF value from the spec |
| Regenerate vectors | `go test ./internal/pqkex -run TestGenerateVectors -update` | Must reproduce the files byte for byte; any diff means the wire format changed |
| Live pairing on this machine | `POSTQPN_LIVE=1 go test ./cmd/postqpn -run Live -v` | Real STUN servers and real interface addresses (needs the Internet) |
| Race detector | `go test -race ./...` | Needs cgo; runs in CI on Linux amd64, Linux arm64 and macOS arm64 |
| Static checks | `go vet ./...` (CI: for all six targets), `staticcheck ./...`, `govulncheck ./...`, `gofmt -l .` | All in CI |
| Six targets | CI jobs `test` and `tunnel-os` | ubuntu-latest, ubuntu-24.04-arm, windows-latest, windows-11-arm, macos-latest, macos-15-intel |
| NAT lab and packet capture | CI job `natlab` | Section 4 and section 6 |
| Owner's test binaries | `bash scripts/dist.sh` | `dist/phase2` (no tunnel) and `dist/phase3`, each with README.txt and SHA256SUMS; never committed |
| Secret scan | `gitleaks dir . --config .gitleaks.toml` | One narrow allowlist entry: the fake test pairing secret |
| Costs: pump and X-Wing | `go test ./internal/pqkex -run '^$' -bench . -benchtime 2s` | One full pump round (both peers, real control channels) and the three X-Wing operations; results in section 6, "Costs" |
| Costs: data path | `POSTQPN_BENCH=1 go test ./internal/tunnel -run TestThroughputMuxVsStdBind -v` | wireguard-go on the socket mux against wireguard-go on its default bind, loopback, in-memory TUNs; skipped unless `POSTQPN_BENCH` is set |

### Fuzzing

Each parser that reads untrusted input has a fuzz target. Before each phase
ends, every target runs for **at least 5 minutes**:

```
go test ./internal/bundle -run '^$' -fuzz '^FuzzBundleParser$'  -fuzztime 5m
go test ./internal/stun   -run '^$' -fuzz '^FuzzSTUNParser$'    -fuzztime 5m
go test ./internal/ctrl   -run '^$' -fuzz '^FuzzControlParser$' -fuzztime 5m
go test ./internal/mux    -run '^$' -fuzz '^FuzzClassify$'      -fuzztime 5m
go test ./internal/mux    -run '^$' -fuzz '^FuzzBindHandover$'  -fuzztime 5m
go test ./internal/punch  -run '^$' -fuzz '^FuzzProber$'        -fuzztime 5m
go test ./internal/overlay -run '^$' -fuzz '^FuzzOverlay$'      -fuzztime 5m
go test ./internal/portmap -run '^$' -fuzz '^FuzzPortmapParsers$' -fuzztime 5m
go test ./internal/relay   -run '^$' -fuzz '^FuzzRelay$'         -fuzztime 5m
go test ./internal/remember -run '^$' -fuzz '^FuzzResume$'       -fuzztime 5m
```

CI runs every target for 30 seconds on each push.

`FuzzControlParser` also feeds correctly *authenticated* packets with random
contents, so it reaches the fragment reassembly that only key holders can
reach. A crash would be saved under `testdata/fuzz/` and then fail
`go test` until fixed.

Results so far (16-core Windows PC, go1.27.4):

| Target | Duration | Executions | Result |
|---|---|---|---|
| FuzzBundleParser | 6 min | 22.0 million | no crash |
| FuzzSTUNParser | 6 min | 23.1 million | no crash |
| FuzzControlParser | 6 min | 13.0 million | no crash |
| FuzzClassify (mux) | 5 min 10 s | 56.8 million | no crash |
| FuzzControlParser (with OVERLAY 0x59) | 5 min 32 s | 10.3 million | no crash |
| FuzzBindHandover (early-datagram buffer and bind, after the hand-over fix) | 5 min 31 s | 3.37 million | no crash |
| FuzzProber (triggered checks, probe replies) | 5 min 30 s | 13.9 million | no crash |
| FuzzOverlay (OVERLAY parser and choice; symmetric; never a used or non-private range) | 5 min 30 s | 28.1 million (re-run after the private-range rule) | no crash |
| FuzzPortmapParsers (PCP, NAT-PMP, SSDP, UPnP description, SOAP; control URL never leaves the answering device) | 5 min | 20.6 million | no crash |
| FuzzRelay (relay messages and the relay's decision: a stranger's datagram is never forwarded, 2026-11-27) | 5 min | 89.1 million | no crash |
| FuzzResume (2026-11-29: RESUME and RESUMED on the server's persistent reconnect port: any datagram, authenticated messages with fuzzed plaintexts behind the AEAD, the tag lookup among device records) | 5 min 30 s | 24.0 million | no crash |
| FuzzBundleParser with `FindCode` (2026-11-27; its result is part of the input, and a valid code or link parses the same after it) | 5 min 1 s | 46.1 million | no crash |

## 2. Local tests (one computer, no hosting)

**Selftest.** Two peers inside one process, over loopback UDP: pairing, path,
three post-quantum key exchanges, encrypted echo. No admin rights, no
Internet.

```
postqpn selftest
```

The last line should read `✔ Selftest passed: 3 post-quantum epochs, …`.
(Selftest refreshes the key every 250 ms instead of every 2 minutes, so it
finishes in about a second.)

**Two terminals.** The real flow without a web host:

1. Terminal 1: `postqpn invite --text`. Copy the `PQN1-…` code it prints.
2. Terminal 2: `postqpn join "PQN1-…"`. Copy the `PQR1-…` reply code.
3. Paste the reply code into terminal 1 and press Enter.
4. Both terminals: `✔ Direct path found (LAN)`, then the post-quantum lines,
   the same safety number, and encrypted pings. Ctrl+C ends it.
5. While it runs, a third terminal: `postqpn status`.

## 3. Two networks, using basic web hosting (owner acceptance test, Phase 2)

**You need:** two computers on **different networks** (for example home Wi-Fi
and a laptop tethered to a phone hotspot); the `postqpn` binary on both (see
"Getting the binary" below); a Namecheap (or any cPanel) shared hosting
account with a domain. No admin rights are needed in Phase 2.

**The owner's step-by-step version of this test, with exact commands and
expected output, is [OWNER_TASKS.md, T1](OWNER_TASKS.md#t1--namecheap-test-pairing-across-two-networks-phase2-build).**

### Getting the binary

`bash scripts/dist.sh` builds them on the development PC into `dist/` (not
committed). For this test use `dist/phase2/`: a test build that behaves as
if `--no-tunnel` were always given, so it never needs admin rights
(`postqpn version` says "test build without the tunnel"). `dist/phase3/`
holds the full build (section 6).

| File in `dist/phase2/` | For |
|---|---|
| `postqpn-phase2-windows-amd64.exe`, `postqpn-phase2-windows-arm64.exe` | Windows 10/11 (Intel/AMD, ARM) |
| `postqpn-phase2-linux-amd64`, `postqpn-phase2-linux-arm64` | Linux PCs, Raspberry Pi (64-bit OS) |
| `postqpn-phase2-darwin-arm64`, `postqpn-phase2-darwin-amd64` | macOS 13 or later (Apple Silicon / Intel) |

Or build it yourself on each machine: install Go, then
`go build ./cmd/postqpn` in the source folder. On Linux and macOS, make the
file executable (`chmod +x postqpn-…`). macOS may refuse an unsigned file
copied from elsewhere: right-click → Open, or build it on the Mac.

### One-time hosting preparation (about 3 minutes)

1. Log in to cPanel → **File Manager** → open `public_html` → create a folder
   named `pq`.
2. Inside `pq`, create a file named `.htaccess` with:
   ```apache
   Options -Indexes
   <FilesMatch "\.pqn$">
     ForceType application/octet-stream
     Header set Cache-Control "no-store, max-age=0"
     Header set X-Robots-Tag "noindex, nofollow"
   </FilesMatch>
   ```
   This stops the folder being listed, stops caching (a cached old invite
   would break the test) and keeps search engines away.
3. If your domain is behind Cloudflare or another CDN, add a cache-bypass rule
   for `/pq/*`, or use a subdomain that is not proxied.

### The test

1. **Computer A** (inviter) runs:
   ```
   postqpn invite --url https://YOURDOMAIN/pq/
   ```
   It checks your network (`✔ Your network allows direct connections (easy
   NAT).` or another verdict), writes `invite-xxxxxxxxxx.pqn` in the current
   folder, prints the full link
   `https://YOURDOMAIN/pq/invite-xxxxxxxxxx.pqn#k=…`, and waits with
   `… Waiting for your friend's reply code… Paste it here and press Enter:`.
   **Leave it running.**
2. **A** uploads `invite-xxxxxxxxxx.pqn` into `public_html/pq/` with File
   Manager → **Upload**.
3. **Check:** open the link **without** the `#k=…` part in a browser. A small
   file (558 bytes) should download. A web page or a 404 means the path is
   wrong.
4. **A** sends the **full** link (including `#k=…`) to B through an
   end-to-end encrypted messenger (Signal, WhatsApp). Do not post it anywhere
   public.
5. **Computer B** (joiner) runs, with the link in quotes:
   ```
   postqpn join "https://YOURDOMAIN/pq/invite-xxxxxxxxxx.pqn#k=…"
   ```
   It downloads and decrypts the invite (`✔ Invite downloaded (558 bytes).`,
   `✔ Invite decrypted.`), checks B's network, prints a **reply code**
   (`PQR1-…`, 365 characters) and starts looking for a path
   (`… Looking for a direct path…`).
6. **B** sends the reply code back to A through the messenger; **A** pastes it
   into its window and presses Enter. Chat apps may wrap the code over several
   lines; pasting it wrapped is fine.
7. Within about 15 seconds both windows should show, in this order:
   ```
   ✔ Reply code accepted. The invite can no longer be used.      (A only)
   … Looking for a direct path…
   ✔ Direct path found (UDP, IPv4)                (or IPv6, or LAN)
   … Path found. Waiting for post-quantum key exchange…
   ✔ Post-quantum key established (ML-KEM-768 + X25519).
   ✔ Safety number: 123 456. Compare it with your peer by phone: …
     Encrypted ping 1: 23.4ms round trip (post-quantum epoch 1)
   ```
   - The **safety number must be the same on both screens.** Compare it by
     phone. Different numbers mean someone else used or intercepted the invite:
     stop with Ctrl+C.
   - The line `Path found. Waiting for post-quantum key exchange…` is a
     separate, visible state. The connection is **not** counted as connected
     until the post-quantum line appears.
   - Every 2 minutes the key is refreshed: the `epoch` number in the ping
     lines goes up.
8. Optional: on either computer, in a second terminal, run `postqpn status`.
   It shows the state (`waiting-pq` or `connected`), path, post-quantum epoch
   and key age, safety number and round-trip time.
9. Stop with Ctrl+C on either side (the other side shows `Your peer ended the
   session.`). **Delete** `invite-xxxxxxxxxx.pqn` from the host. It expires
   after 10 minutes anyway and can be used only once.

**Report back:** the two network types (`postqpn stun` on each computer), the
path line, whether the safety numbers matched, and the exit code if it failed
(`echo $?` on Linux/macOS, `echo %ERRORLEVEL%` in Windows cmd,
`$LASTEXITCODE` in PowerShell).

### Without web hosting

Same test with `postqpn invite --text` on A: it prints a `PQN1-…` code
instead of writing a file. Send the code instead of a link, and B runs
`postqpn join "PQN1-…"`.

## 4. NAT lab (`scripts/natlab.sh`)

Simulates NAT routers with Linux network namespaces and pairs two peers
through every combination. It has no Internet access: it runs its own two
STUN servers (`tools/natlab-stun`, test tooling only).

**Pairing modes covered** (since 2026-11-27): text codes (the default),
static-file pairing through a plain web folder (`NATLAB_INVITE=file`), and
the probe order the mailbox will use (`NATLAB_ORDER_SIGNAL=1`, with a
test-only stand-in for the mailbox until it exists). The claim "only
mailbox mode gets the automatic retry" is therefore checked in the lab for
both modes without a mailbox ("Probe order: the P2 lab test", below).

**CI runs it on every push** (job `natlab` on a GitHub Ubuntu runner, with
`sudo`): the full matrix, checked against the theory below by
`tools/natlabcheck.py`, then the tunnel session of section 6 with a packet
capture. The tables go to the job summary and to the `natlab-results`
artifact (90 days). No owner action is needed (OWNER_TASKS.md T2).

**To run it yourself:** Linux or WSL2, root, `iproute2`, and **`iptables`**
for the NAT scenarios (`sudo apt install iptables`); `tcpdump` only for
`NATLAB_PCAP`. Go is optional: without it, build the two Linux binaries
elsewhere and pass them in.

```
# In WSL, from the project folder (with Go installed in WSL):
sudo scripts/natlab.sh

# Or with binaries cross-compiled on Windows:
#   set GOOS=linux, GOARCH=amd64, CGO_ENABLED=0, then
#   go build -o natbin/postqpn ./cmd/postqpn
#   go build -o natbin/natlab-stun ./tools/natlab-stun
sudo POSTQPN_BIN=$PWD/natbin/postqpn NATLAB_STUN_BIN=$PWD/natbin/natlab-stun scripts/natlab.sh

# One scenario only:
sudo scripts/natlab.sh easy:hard
```

NAT types: `none` (public address), `easy` (iptables `MASQUERADE`:
endpoint-independent mapping), `hard` (`MASQUERADE --random-fully`:
endpoint-dependent, "symmetric"), and the double NATs `cgnat` and
`cgnat-eif` (see "The T1 model" below). Linux filters inbound packets by
address and port, like most home routers.

**Every NAT router also has a WAN firewall**, like a home router (OpenWrt's
default rejects unsolicited input on the WAN side): new packets addressed to
the router itself are dropped. This matters, and CI found it. Without the
firewall, the joiner's first probe reaches the inviter's router before the
inviter has sent anything; Linux accepts it into the router's own stack and
confirms a connection-tracking entry for it. When the inviter then sends to
the joiner, MASQUERADE cannot reuse that port pair and picks another port, so
the "easy" NAT behaves like a symmetric one towards exactly that peer, and
easy:easy fails (CI runs 45195777999 and 45196847549). Dropping unsolicited
input in the filter table means the entry is never confirmed.
`NATLAB_NO_WAN_FIREWALL=1` reproduces the old behaviour; CI runs easy:easy
that way as an informational, non-failing step.

**Expected by theory:** none:none, easy:easy and none:hard connect
(none:hard thanks to the triggered check of PROTOCOL.md section 8.4, RFC 8445
section 7.3.1.4: the
public side probes back to the port the symmetric NAT really used). easy:hard,
hard:easy and hard:hard do not connect without a relay (Phase 4): the
easy side's NAT filters by address *and* port, so it drops the hard side's
packets from a port it has never sent to, and two hard NATs cannot predict
each other's ports.

**Results** (CI run 45199874617, commit ff108de, GitHub `ubuntu-latest`;
every later run reproduces them):

| NAT A (inviter) | NAT B (joiner) | Result | A's STUN verdict | B's STUN verdict | Against theory |
|---|---|---|---|---|---|
| none | none | connected (UDP, IPv4), post-quantum key, same safety number | no NAT | no NAT | PASS |
| easy | easy | connected (UDP, IPv4), post-quantum key, same safety number | easy NAT | easy NAT | PASS |
| easy | hard | no connection (exit 5): No direct path to the other device was found. | easy NAT | hard or symmetric NAT | PASS |
| hard | easy | no connection (exit 5): No direct path to the other device was found. | hard or symmetric NAT | easy NAT | PASS |
| hard | hard | no connection (exit 5): Both networks block direct connections (hard NAT on both sides). | hard or symmetric NAT | hard or symmetric NAT | PASS |
| none | hard | connected (UDP, IPv4), post-quantum key (triggered check) | no NAT | hard or symmetric NAT | PASS |
| easy | easy, **routers without a WAN firewall** (informational) | no connection (exit 5) | easy NAT | easy NAT | explained above |

No cell needs WSL: all of them run on the CI runner. The earlier WSL run
(2026-11-23) covered none:none only, because WSL had no iptables.

### Port mapping (`+pmp`, added 2026-11-26)

Any NAT type except `none` and `cgnat` takes the suffix `+pmp`, for
example `hard+pmp`. The lab router then runs `tools/natlab-pmp`, a minimal
PCP and NAT-PMP server that turns every mapping into an iptables DNAT rule
on its WAN side (and removes it on delete), so the host advertises a
port-mapping candidate (PROTOCOL.md 8.3, kind 4). CI runs `hard+pmp:hard`
and `hard:hard+pmp` as a gate (`tools/natlabcheck.py … pmp`): both must
connect, where `hard:hard` cannot. UPnP-IGD is covered by unit tests
against a fake gateway (SSDP, description, SOAP, the 725 permanent-lease
fallback, a LOCATION that points elsewhere) and by the
`FuzzPortmapParsers` fuzzer, not by the lab.

### The T1 model: double NAT and a late paste (added 2026-11-25)

The owner's first T1 run failed with exit 5 between two networks that STUN
called "easy". Both networks were double NATs. The home line sits behind
the ISP's carrier-grade NAT (the traceroute shows private 10.x hops after
the router, and STUN showed the port changing, 52571 → 46109), and the
phone hotspot sits behind the mobile carrier's NAT (64644 → 2644). The
matrix above never covered that. Its NATs keep the host's port, and the
lab pasted the reply at once, while in a real test the joiner probes alone
for minutes until the person pastes it. Two NAT types and a delay model
T1:

- `cgnat`: an `easy` home router (with its WAN firewall) behind a carrier
  NAT. The carrier NAT maps the router's port to a **different** public
  port, the same one for every destination (a static `SNAT`, so STUN says
  "easy"), and filters by address and port.
- `cgnat-eif`: the same, but the carrier NAT forwards anything sent to the
  mapped port (endpoint-independent filtering, "full cone"), so the
  joiner's early probes reach the home router.
- `NATLAB_PASTE_DELAY=60`: the reply is pasted 60 s after the joiner
  starts probing.

CI runs these cells on every push (step "T1 model"; `tools/natlabcheck.py
… t1` requires all of them to connect). First result, CI run 45575592080
(commit 0aecfe4):

| NAT A (inviter) | NAT B (joiner) | Home routers' WAN firewall | Result |
|---|---|---|---|
| cgnat | cgnat | yes | connected (UDP, IPv4), post-quantum key |
| cgnat-eif | cgnat | yes | connected |
| cgnat | cgnat-eif | yes | connected |
| cgnat-eif | cgnat-eif | yes | connected |
| easy | easy | yes | connected |
| cgnat-eif | cgnat | **no** (informational) | **no connection (exit 5)**, the T1 symptom |
| cgnat | cgnat-eif | **no** (informational; the same networks with the roles swapped, as in T1.5; run 45578284381) | **connected** |
| cgnat | cgnat | **no** (informational) | connected |

What this shows:

1. **No implementation bug for translated ports or a late paste.** One
   socket carries STUN and the probes, the invite and reply carry the
   STUN-mapped port, and the joiner keeps probing until the inviter
   answers: every cell with normal routers connects.
2. **The T1 symptom reproduces in exactly one setup.** The inviter's
   carrier NAT lets the joiner's early probes through, and the inviter's
   home router then accepts them into its own network stack instead of
   dropping them. The router records a connection for (joiner → router
   port) before the inviter has sent anything. When the inviter then sends
   to the joiner, its router must use another port for that pair, so the
   inviter's packets leave from a port the joiner's NAT has never seen.
   The joiner's probes, meanwhile, keep landing in the router's own entry.
   Nothing gets through in either direction, and the inviter's output reads:

   ```
   ✔ Your network allows direct connections (easy NAT).
     Public address seen by the STUN servers: 198.18.1.2:50001
   …
     What the search for a direct path did (compare with the other device's output):
       Sent 210 probes to the other device's addresses:
         10.2.0.2:40002 (its local network address): 105
         198.18.2.2:50002 (its public address, as its STUN servers saw it): 105
       Received from the other device: 0 probes and 0 replies; 0 unreadable packets.
       Your public address did not change during the attempt: 198.18.1.2:50001
   ✖ No direct path to the other device was found.
   ```

   With a carrier NAT that filters (`cgnat`), the early probes stop there
   and the same routers connect.
3. **It depends on who probes first.** The roles in T1 are fixed: the
   joiner always sends first, minutes early. Swapping the roles moves the
   early probes to the other network. OWNER_TASKS.md T1.5 does exactly
   that, and CI runs the swapped cell too (`cgnat:cgnat-eif` without
   firewall).

Whether the owner's home network behaves like this is not proven: the
lab reproduces the symptom, but not that particular router. The re-run of
T1 with the diagnostics, and T1.5, will show it. (They did: T1 failed again
with this PC as inviter and connected with the roles swapped; see section
5, "Known limitation: role order".)

### Relay (P3, added 2026-11-27)

`NATLAB_RELAY=1` runs `postqpn relay` in the lab's Internet core
(198.18.100.20:3478) and gives the inviter `--relay` and the relay's key
file; the joiner learns the relay from the invite. A row says
`connected (relay)` when the path goes through it. CI (job `natlab`)
requires two cells to connect through the relay: `hard:hard`, where no
direct path is possible, and the T1 failure topology in plain text mode.
Unit tests: `internal/relay` (tickets; no, wrong and expired tickets get no
answer; forwarding byte for byte; limits; roaming; a UDP round trip),
`TestRelayPathConnects` and `TestRelayWrongTicketNoPath` (two in-process
sessions with dead direct candidates and a real relay on loopback),
`TestRelayKeyPrintedOnce`, `TestInviteRelayFlags`, `TestRelayOptions`.

### Probe order: the P2 lab test (added 2026-11-27)

The mailbox (docs/PHASE4.md, P2) decides who probes first: the inviter,
causally (it sends its first probe, then posts `go1`; PROTOCOL.md 8.5).
The session logic exists before the mailbox does, driven by a test-only
signal: `--test-order-signal DIR` (a file `go1` in a folder both lab
namespaces see). Two lab knobs:

- `NATLAB_ORDER_SIGNAL=1`: both devices get that signal.
- `NATLAB_INVITE=file`: static-file pairing through a plain web folder
  (python3's `http.server` on 198.18.100.3) instead of a text code. A
  failed row says `[role-swap hint]` when the exit-5 message suggested
  swapping the roles.

`NATLAB_DIAG=DIR` (one-off, `.github/workflows/natlab-diag.yml`, used once
for the parked retry) adds connection-table snapshots of both home routers
and both carrier NATs, fresh STUN queries from B's own port
(`tools/natlab_stunprobe.py`, a raw-socket STUN client, because the port
belongs to the running session), and packet captures.

`.github/workflows/natlab-order.yml`, a required gate on every push, runs
the six cells of the PHASE4.md table (the T1-like topology and its mirror,
each in mailbox, text and static-file mode) and checks each cell's required
result, then repeats the T1-order mailbox cell 20 times. Unit tests:
`TestProbeOrderInviterFirst` (including the causal order),
`TestProbeOrderMirrorGivesSwapHint`, `TestProbeOrderOneAttempt`.

**Results (2026-11-27).** The inviter-first, causal order connected the
T1 order in 20 of 20 runs. The opposite-order retry (a 60 s quiet pause,
then the joiner first) connected the mirror order in only 7 of 20 runs,
even with the causal order, and was parked (owner). The one diagnostic run
showed why attempt 1 fails in the mirror order: the joiner's home router
takes the inviter's early packets into its own stack and then moves the
joiner's own flow to another port (the T1 mechanism, mirrored), and that
state expires within the pause. Why attempt 2 still failed in 13 of 20
runs is open.

### TTL study for the role-order fix (2026-11-25)

**Question (owner):** the candidate fix sends the joiner's probes with a
small IP TTL until it has heard from the inviter. The probes still open
the joiner's own NATs but expire before reaching the inviter's network.
Which TTL works, on which topologies? Lab results come first, then the
owner decides, and only then does the protocol change.

**Outcome: implemented, then reverted (owner, 2026-11-26).** TTL 7 went
into commit 7c7f3b9 (protocol row 15), but it failed on the owner's real
networks (see "Real-network sweep" below). The owner reverted it. The
Phase 4 relay is the real fix for double NAT, the role-swap hint covers
the gap meanwhile, and the protocol stays frozen at 62f688b.
This study and an adaptive-TTL design are parked as a deferred option
(PROGRESS.md, "T1 first run"). The product has no TTL logic now;
`NATLAB_PRE_TTL` still models it in the lab. CI shows the T1 topology as
an informational step ("role-order limitation").

**Method.** No product code changed. `natlab.sh` gained routers around the
carrier NATs (`NATLAB_ACCESS_HOPS_A/B`: between a home router and its
carrier NAT; `NATLAB_ISP_HOPS_A/B`: between a carrier NAT and the core) and
`NATLAB_PRE_TTL=T`. On the joiner's machine, an iptables rule gives its
packets to the inviter's public address TTL T until conntrack has seen a
reply on that flow, then the normal TTL. That is the candidate fix's
behaviour. `scripts/natlab-ttl.sh` runs one topology without the fix and
with TTL 2 to 14; the manual workflow `natlab-ttl.yml` runs eight
topologies in parallel. The reply code is pasted 20 s after the joiner
starts probing. Results: workflow run 45595903625 (commit 124c74f; smoke
run 45595157953 at TTL 6 agreed).

**Topologies.** The inviter (A) is the T1 case in every topology except
the last. Its home router accepts unsolicited packets into its own stack,
behind a carrier NAT that forwards them (`cgnat-eif`). In
`carrier-accepts`, the carrier NAT itself takes them. The joiner (B) sits
behind a home or phone router and a filtering carrier NAT (`cgnat`).
`healthy-inviter` is the regression check: a network that connects today
without any fix.

| Topology | Extra routers: B access, B ISP, A ISP, A access | No fix | 2 | 3 | 4 | 5 | 6 | 7 | 8 | 9 | 10 | 11 | 12 | 13 | 14 |
|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|---|
| t1-like | 2, 2, 2, 1 | ✖ | ✖ | ✖ | ✖ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✖ | ✖ | ✖ |
| shallow-joiner | 0, 2, 2, 1 | ✖ | ✖ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✖ | ✖ | ✖ | ✖ | ✖ |
| deep-joiner | 4, 2, 2, 1 | ✖ | ✖ | ✖ | ✖ | ✖ | ✖ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✖ |
| short-path | 2, 0, 0, 1 | ✖ | ✖ | ✖ | ✖ | ✔ | ✔ | ✔ | ✖ | ✖ | ✖ | ✖ | ✖ | ✖ | ✖ |
| long-path | 2, 4, 4, 1 | ✖ | ✖ | ✖ | ✖ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ |
| deep-inviter | 2, 2, 2, 3 | ✖ | ✖ | ✖ | ✖ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✖ |
| carrier-accepts | 2, 2, 2, 1 | ✖ | ✖ | ✖ | ✖ | ✔ | ✔ | ✔ | ✔ | ✔ | ✖ | ✖ | ✖ | ✖ | ✖ |
| healthy-inviter | 4, 2, 2, 1 | **✔** | ✖ | ✖ | ✖ | ✖ | ✖ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ | ✔ |

(✔ = connected with a post-quantum key and matching safety numbers; ✖ =
exit 5. Every ✔ and ✖ was spot-checked in the kept outputs.)

**The rule, and it fits all 112 cells.** Count routers from the joiner,
starting at 1 for its own home or phone router. A TTL works exactly when

    (hop number of the joiner's outermost NAT) + 1  ≤  TTL  ≤  (hop number of the device that mishandles) − 1

- **Lower bound:** the joiner's outermost NAT must still forward the probe;
  only then does that NAT let the inviter's probes in later.
- **Upper bound:** the probe must expire before it reaches the device that
  would turn it into a stale entry. That is the inviter's home router in
  the T1 case, or its carrier NAT in `carrier-accepts`. (The first guess,
  "before the inviter's carrier NAT", was wrong: `deep-inviter` moved the
  bound by exactly its two extra routers.)
- **Healthy inviter:** there is no upper bound, but the lower bound still
  applies. **A TTL below it breaks a pairing that works today without the
  fix** (`healthy-inviter`, TTL 2 to 6).

**Coverage of each TTL across the eight topologies:**

| TTL | Topologies that connect | Fail |
|---|---|---|
| no fix | 1 of 8 | all seven "difficult inviter" topologies |
| 5 or 6 | 6 of 8 | deep-joiner, healthy-inviter (the joiner's outermost NAT is hop 6) |
| **7** | **8 of 8** | — |
| 8 or 9 | 7 of 8 | short-path (the inviter's router is hop 8) |
| 10 or 11 | 5 of 8 | carrier-accepts, shallow-joiner, short-path |
| 12 or 13 | 4 of 8 | the above and t1-like |
| 14 | 2 of 8 | all but long-path and healthy-inviter |

**What the lab cannot say.** Real hop numbers decide which TTL works, and
they vary. The joiner's outermost NAT is usually close: hop 1 for a home
router without carrier NAT, and roughly hops 2 to 5 behind a carrier NAT
(mobile networks hide their radio network in a tunnel, so few routers show
up). The inviter's home router sits at the far end of the whole path:
typically 8 to 15 hops within a country, more across continents. TTL 7
fits that picture but has two edges. A joiner whose outermost NAT is 7 or
more hops away would lose pairings that work today. A mishandling inviter
router 7 or fewer hops from the joiner (a very short path) would still
fail.

**The owner's T1 networks (`tracert 8.8.8.8`, 2026-11-25).** Hop numbers
only; the addresses are not recorded.

| Computer | Hop 1 | Private carrier hops | First public hop | Outermost NAT at hop |
|---|---|---|---|---|
| A, home Wi-Fi (inviter in the failing order) | home router (no answer) | 2, 3; 4 no answer | 5 | 4 at the latest |
| B, phone hotspot (joiner in the failing order) | the phone | 3, 4, 5, 6; 2 no answer | 7 | 6 at the latest |

Routers can use private addresses on the far side of a NAT too, so "at
the latest" is the safe reading.

- **Failing order (B joins).** Lower bound: TTL ≥ 7 if B's carrier NAT
  is at hop 6, so TTL 7 is just enough and 5 or 6 may not open it. B's
  mobile network looks like the lab's `deep-joiner`. Upper bound: A's
  home router is at the far end, about 6 to 7 hops to leave B's carrier
  plus at least 4 back into A's network, so around hop 10 or later. TTL 7
  keeps a margin of about 2 hops.
- **Working order (A joins).** A's NAT is at hop 4 at the latest, so TTL 7
  clears it; B's side has no upper bound. TTL 7 keeps this order working.

TTL 7 is the one value that covers both orders on these networks, as it
covered all eight lab topologies. **That prediction was wrong; see the
next paragraph.**

**Real-network sweep (2026-11-26, build 649bc5b, `--test-pre-contact-ttl`).**
The owner's PC invites and the hotspot laptop joins, which is the order
that failed:

| Joiner's TTL | Result |
|---|---|
| normal (no fix) | exit 5 (twice, 2026-11-25) |
| 7 (protocol value, build 7c7f3b9) | exit 5: the inviter received nothing |
| 6 | **connected**, identical safety numbers, post-quantum key |
| 5 | **connected**, identical safety numbers, post-quantum key |

Why 7 fails here: `tracert` towards the other side's public address
showed that the home ISP and the mobile carrier are one operator, with the
two networks joined by a single private link. From the hotspot laptop,
the router serving the home line (and, from the evidence, doing its
carrier NAT) is hop 6, and the home router is hop 7. That path is shorter
than every lab topology. The rule above still holds exactly: the joiner's
NAT is at hop 4 or earlier, and the device that mishandles is at hop 7,
so the window is 5 to 6.

**Consequence: no fixed TTL is right everywhere.** 7 fails this real pair
of networks, while 6 or less fails the lab's joiners whose NAT is at hop 6
(`deep-joiner`, `healthy-inviter`). A general fix has to measure the path
rather than guess it. The owner parked this as a deferred option for
Phase 4 or later (PROGRESS.md), and reverted the TTL change.

## 5. Reading failures

Each failure has its own message and exit code. In particular, **a missing
path and a failed post-quantum exchange are different problems** and never
share a message:

| You see | Exit | Meaning | Next step |
|---|---|---|---|
| `No direct path to the other device was found.` or `Both networks block direct connections (hard NAT on both sides).` | 5 | Probes never got through: NAT or firewall | Read the `What the search for a direct path did` lines on both devices (below). If nothing arrived on either side, swap the roles (see "Known limitation: role order"). Otherwise try another network, IPv6, or (Phase 4) a relay |
| `Your devices found each other, but the post-quantum key exchange did not complete. …` | 6 | The path works (small probes passed), but the ~1.2 KB key-exchange packets were dropped. Shown after 30 s in the **waiting-for-post-quantum** state | Retry; try another network; tell us which network did this |
| `Your device can reach the other one, but the other side never started the post-quantum key exchange …` | 5 | A one-way path: packets get from you to the peer, but the peer found no way back, so it never started the exchange. Not a packet-size problem | `postqpn stun` on both sides; another network or IPv6 |
| `Your peer stopped the session because the post-quantum key exchange failed on its side.` | 7 | The other device hit one of the errors above | Read the other screen |
| `The post-quantum key exchange failed its integrity check …` | 6 | A verification check failed: a bug or interference. No fallback to weaker encryption | Report it |
| `Session ended because the post-quantum key couldn't be refreshed for 30 minutes — this is a safety feature. …` | 6 | The key stopped refreshing (network trouble for 30 min) | `postqpn invite` again |
| `The invite could not be downloaded from … (HTTP 404 …)` | 10 | Wrong link, file not uploaded, or already deleted | Open the link without `#k=` in a browser |
| `The invite could not be decrypted …` | 3 | The `#k=` part is missing, truncated or wrong | Copy the whole link |
| `This invite has expired …` / `… already been used.` | 4 | Older than 10 minutes, or someone already joined | New invite |
| `Your public network address changed while waiting …` | 4 | The inviter's NAT mapping changed during the wait | New invite |
| `The connection to your peer was lost …` | 8 | The inviter heard nothing for 30 minutes (after 60 s of silence it only warns and continues when the peer is back; a sleeping phone is not a lost one) | Check both connections |
| `The connection to the other device was lost: nothing heard from it for a minute while this device was running …` | 8 | The joiner heard nothing for a minute while it ran: the inviter's session ended (window closed, machine off, network gone) | Connect again; the app reconnects by itself to a remembered server |
| `Your peer ended the session.` | 7 | The other side pressed Ctrl+C or ran `postqpn down` | — |
| `Stopped by postqpn down. The tunnel is closed and the keys were erased from memory.` | 0 | You ran `postqpn down` on this device | — |
| `Creating the tunnel needs administrator rights.` | 9 | Phase 3 build without admin rights | `sudo` / "Run as administrator", or `--no-tunnel` |
| `The tunnel driver is missing: …` | 11 | Windows: no `wintun.dll` next to the `.exe`; Linux: no `/dev/net/tun` | Put `wintun.dll` next to `postqpn.exe` (dist/phase3 does) |
| `No free private address range for the tunnel: 10.77.0.0/24 and all 7 alternatives are already used …` | 11 | Another VPN or network uses every candidate (PROTOCOL.md 9.8) | Disconnect it, or `--overlay` with the same free private range on both devices |
| `The two devices were given different --overlay ranges.` | 11 | Both used `--overlay`, with different values | Same value on both, or none |
| `The --overlay range chosen on the other device is already used on this device.` | 11 | The peer's forced range collides here | Another range on the other device |
| `The other device runs without a tunnel (--no-tunnel, or a phase 2 build) …` | 11 | One side has no tunnel | Both with a tunnel, or both `--no-tunnel` |
| `The two devices could not agree on the tunnel's address range within 10 seconds …` | 11 | The OVERLAY exchange failed although the key exchange worked | Retry; check for heavy packet loss |
| `The WireGuard tunnel could not be started, although the post-quantum key exchange worked.` | 11 | Interface or WireGuard start failed | Report it with OS and version |
| `Your peer stopped the session because its tunnel could not start.` | 7 | The other device hit one of the exit-11 errors (CLOSE reason 4) | Read the other screen |

Every failure also prints its exit code, for example `(exit code 6)`.

### A failed path search (exit 5): which side dropped the packets

From the build after commit 62f688b on, `invite` and `join` print the public
address the STUN servers saw (`Public address seen by the STUN servers:
…`), and a failed search explains itself. It does so on exit 5, on Ctrl+C,
and on `postqpn down` while searching (`postqpn status` shows the same
counts in a `Probes:` line during the search). For example:

```
  What the search for a direct path did (compare with the other device's output):
    Sent 128 probes to the other device's addresses:
      192.168.43.12:64644 (its local network address): 64
      198.51.100.7:2644 (its public address, as its STUN servers saw it): 64
    Received from the other device: 0 probes and 0 replies; 0 unreadable packets.
    Your public address did not change during the attempt: 203.0.113.5:46109
✖ No direct path to the other device was found.
```

Read the two devices' outputs together (in `--report` files, public IPs are
replaced by `[public IPv4]`, but the ports stay):

| A received | B received | Meaning |
|---|---|---|
| nothing | nothing | Both directions were dropped. First check that each side probed the other side's `Public address seen by the STUN servers` (same port). If it did, a NAT or firewall dropped packets that the address and port should have let through. Typical causes are a router that mishandles the other side's early probes, which arrive before this side has sent anything (see section 4, "without a WAN firewall"), or a security suite on one computer. Run the test again with the roles swapped (OWNER_TASKS.md T1.5) |
| probes | nothing | B's probes reach A, but nothing from A reaches B, not even A's replies. A's packets leave from a public port other than the one B sends to, or B's firewall or security software drops them |
| nothing | probes | The same, the other way round |
| unreadable packets | | Packets arrived but failed authentication: the reply code belongs to another attempt, or something rewrote the packets. Report it |
| `Your public address changed during the attempt` | | The NAT gave this device a new public port while the other device was probing the old one. Mobile networks do this; try again, or swap networks |

When nothing at all arrived (no probes, no replies, no unreadable packets)
and the two NATs are not both hard, the `What you can do` line says so and
suggests swapping the roles, worded for this device. An inviter is told:
`Nothing from the other device arrived here. Try again with the roles
swapped: run postqpn join on this device and postqpn invite on the other
one.`

### Known limitation: role order on some double-NAT networks

**Found in T1 (2026-11-25), accepted by the owner.** A fix based on the
joiner's IP TTL was tried and reverted, because no fixed TTL fits every
network (section 4, "TTL study"). The relay planned for Phase 4 is the
fix. Until then, swap the roles (PROGRESS.md, "T1 first run").

Pairing is asymmetric in time. The joiner starts probing as soon as it has
joined, but the inviter only sends after a person pastes the reply code,
usually minutes later. Until then, the joiner's probes reach the inviter's
network unannounced. Most networks drop them harmlessly. Some do not: in
the owner's test, a home router behind the ISP's carrier-grade NAT. There,
the early probes leave state behind that makes the inviter's own packets to
the joiner leave from a different public port. Nothing gets through in
either direction, and both sides end with exit 5, although STUN calls both
networks "easy".

| What happened (T1, same two networks) | Result |
|---|---|
| Home PC invites, hotspot joins (twice) | exit 5, nothing received either way |
| Hotspot invites, home PC joins (T1.5) | connected, post-quantum key, identical safety numbers, 4 key rotations |

The NAT lab reproduces it (section 4, "The T1 model"). The inviter's
carrier NAT lets the early probes through, and its home router accepts them
into its own stack instead of dropping them. The same lab networks connect
with the roles swapped.

**Workaround:** swap the roles, so the device on the "difficult" network
joins instead of inviting. A failed search with nothing received now
suggests exactly that. The rendezvous (invite upload, download, decryption
and reply) is not affected: it worked in every T1 run.

While a session waits for its first post-quantum exchange, `postqpn status`
shows the time left and both possible outcomes:

```
State:          Path found. Waiting for post-quantum key exchange… (waiting-pq)
Post-quantum:   waiting for the first key exchange (the session is not protected yet)
If it fails:    the session ends in 24s with exit code 6 if the key-exchange packets are lost,
                or exit code 5 if the other side never starts the exchange (one-way path)
```

In Phase 3, problems with the WireGuard tunnel itself (interface, driver,
handshake) use exit code **11**, so they stay distinguishable from a failed
post-quantum exchange (6).

## 6. Phase 3: the real tunnel

From Phase 3 on, `postqpn invite` and `postqpn join` create a network
interface, which needs **administrator rights**. Without them they stop at
once with exit code 9. Add `--no-tunnel` to get the Phase 2 behaviour
(connect and exchange encrypted pings, no interface, no admin rights). The
Namecheap test of section 3 works either way.

### On two computers

The owner's step-by-step version (two Windows PCs: A invites, B joins, with
exact commands and expected output; the Mac test T4 is skipped until
Phase 6) is
[OWNER_TASKS.md, T3](OWNER_TASKS.md#t3--two-windows-pcs-tunnel-with-wintun-phase3-build).
In short, same steps as section 3 with the binaries from `dist/phase3/`, run
as administrator:

- Linux/macOS: `sudo ./postqpn-phase3-… invite --text` and
  `sudo ./postqpn-phase3-… join "PQN1-…"`.
- Windows: open the terminal with **Run as administrator** and use the
  `dist\phase3\windows-amd64\` (or `windows-arm64\`) folder, where
  `wintun.dll` already sits next to the `.exe`. Its source: Wintun 0.14.1
  from https://www.wintun.net/ (`wintun-0.14.1.zip`, SHA-256
  `07c256185d6ee3652e09fa55c0b673e2624b565e02c4b9091c79ca7d2f24ef51`),
  checked by `scripts/dist.sh`.

After `✔ Post-quantum key established` both windows print
`✔ Using overlay 10.77.0.1/24.` (the joiner: `10.77.0.2/24`) and
`✔ Tunnel up on …: this device is 10.77.0.1, your peer is 10.77.0.2` (or the
other way round). Then:

- from A: `ping 10.77.0.2`; from B: `ping 10.77.0.1`;
- any program works across the tunnel, for example a file share or
  `python3 -m http.server --bind 10.77.0.2` on B and a browser on A;
- `postqpn status` shows the tunnel line, the overlay range, the last
  WireGuard handshake, and the post-quantum epoch going up about every 2
  minutes. Each new epoch's key becomes WireGuard's pre-shared key at that
  moment (PROTOCOL.md 9.7). `postqpn status --report FILE` writes the same,
  redacted;
- `postqpn down` stops the session from another terminal: CLOSE to the
  peer, keys erased, interface removed.

**Address range.** By default the tunnel uses 10.77.0.0/24 (inviter `.1`,
joiner `.2`). If that range is already used on either device (an interface
address inside it, or a route of /8 or longer overlapping it), both devices
pick the same alternative and say why:
`✔ Using overlay 10.83.6.1/24 (10.77.0.0/24 was in use on this machine).`
To choose a range yourself, give the same `--overlay` on both devices, for
example `--overlay 10.123.0.0/24`. It must be a private IPv4 range (inside
10.0.0.0/8, 172.16.0.0/12 or 192.168.0.0/16) from /8 to /30, written as its
network address. PROTOCOL.md section 9.8 has the rules.

Failures specific to the tunnel have their own exit codes: 9 (no
administrator rights) and 11 (driver missing, address range already in use,
or WireGuard could not start). They never share a code with the
post-quantum failures (6).

### Automated and lab tests

| Test | How | What it shows |
|---|---|---|
| WireGuard on the socket mux | `go test ./internal/tunnel` (no admin) | Two real wireguard-go devices on in-memory interfaces: traffic flows; control datagrams still arrive while WireGuard's bind is closed; one side alone on a new PSK blocks the tunnel, both on it restores it |
| PSK follows every epoch | `go test ./internal/session -run TestWireGuardPSKFollowsEveryEpoch` | After every install, both WireGuard devices hold exactly that epoch's `wgpsk`, never the previous one |
| Selftest | `postqpn selftest` (no admin) | The whole stack, now including 3 packets each way through WireGuard |
| Real interface | `POSTQPN_TUN_TEST=1` + admin: `go test -c ./internal/tunnel`, then run the binary with `-test.run TestRealInterface` | The OS's own `ping` crosses this system's real tunnel interface (`pqn0` / Wintun / `utun`) and our address configuration. CI runs it on all six targets |
| Overlay selection | `go test ./internal/overlay ./internal/session -run Overlay` | A fake route table with 10.77.0.0/24 on A: both peers pick the same next range and say why; forced ranges; a peer without a tunnel; a peer forcing a public range is rejected |
| Passive side sends first | `go test ./internal/tunnel -run TestPassiveSideDataBeforeHandshake` | An application on I sends before R's tunnel exists: the packet arrives 1–3 ms after R starts (5.2 s if I were allowed to initiate) |
| Hand-over race | `go test ./internal/mux -run TestEarlyHandoverRace` | No WireGuard datagram is stranded in the early buffer while the device starts |
| `postqpn down` | `go test ./internal/session -run TestDownErasesKeys`; `go test ./cmd/postqpn -run TestDownCommand` | Both sessions end, keys cleared, `status --report` written first |
| Real exit client (P4) | Same binary, `-test.run TestRealExitClient` | With the desktop exit client's routes on (`tunnel.RouteAll`), the OS's own `ping` to an Internet address (198.51.100.7) goes into the real tunnel interface and is answered by the in-process peer; the pinned peer address keeps its old path; on Windows the NRPT rule for "." exists while connected and is gone after; after the session no pin and no `/1` route is left. CI runs it on all six targets (separate step) |
| Exit client wiring | `go test ./internal/session -run TestExitClient`; `go test ./internal/tunnel -run 'TestParse\|TestResolvConf\|TestHalves'` | RouteAll is called once the tunnel is up, with the peer's address, only on the exit client, and closed at the end; the pin follows roaming; the parsers of `ip route get`, macOS `route get` and `resolv.conf` |
| Remembered devices (P5) | `go test ./internal/remember ./internal/session -run 'Remember\|Connect'`; `go test ./cmd/postqpn -run TestCLIRemember` | Messages, keys and records; one side alone stores nothing; with both, two reconnects without codes, the stored key changes each time, an old copy is refused and reported; the CLI end to end (invite, join, serve, connect, devices, forget) |
| Remembered devices in the lab (P5) | `sudo scripts/natlab.sh remember` (CI job `natlab`) | B pairs once with A, both with `--remember`; A runs `postqpn serve --offer-exit`; B reconnects twice with `postqpn connect`, seeing A's address each time; a copy of B's first record gets no answer and A reports it; nothing left on A |
| Several devices on one VPS (L1) | `sudo scripts/natlab.sh multi` (CI job `natlab`) | Three devices (two behind one NAT) use A as their exit at once, each with its own tunnel range; each sees A's address; when one leaves, the others keep working and forwarding stays on; at the end no interface, rule or forwarding is left on A |
| Home scripts (U1) | CI job `scripts` | shellcheck; the PowerShell scripts parse and are ASCII; `vps-setup.sh` installs, updates (idempotent) and uninstalls the service on a real Linux VM |
| Exit node end to end (P4) | `sudo scripts/natlab.sh exit` (CI job `natlab`) | A on a public address offers the exit, B behind a NAT joins with `--exit-via-peer`: a "what is my IP" server in the lab's Internet sees B's NAT address before, **A's address while connected**, B's again after; B's DNS goes to its resolv.conf server through the tunnel; at the end B's routes, A's iptables rules and A's forwarding setting are back as before |
| Linux namespaces | `sudo scripts/natlab.sh tunnel` (`TUNNEL_SECONDS=2100` for the 35-minute run; `NATLAB_PCAP=file.pcap` to capture the "Internet" link) | Two real kernel interfaces, ping both ways, a 100 MB transfer with SHA-256 check, optional continuous ping across ~15 key refreshes; ends with `RESULT: PASS` or `RESULT: FAIL` |
| Packet capture | `python tools/pcapcheck.py file.pcap` (CI job `natlab`) | Every captured packet is WireGuard, PostQPN control or STUN, apart from link housekeeping (ARP, IPv6 neighbour discovery, ICMP port unreachable); at least 90 MiB of WireGuard traffic proves the transfer was captured |

### Results

| What | Where | Result |
|---|---|---|
| Ping through real `pqn0` interfaces, both ways | WSL2 namespaces, 2026-11-23 | 5/5 each way, 0 % loss, ~0.4 ms |
| 100 MB transfer through the tunnel | WSL2 namespaces | HTTP 200, 104 857 600 bytes in 0.63 s (~1.3 Gbit/s), SHA-256 matches |
| OS `ping` through the real interface (`TestRealInterface`) | Linux (WSL2) | 4/4 |
| Same, in CI (run 45180411781) | Linux `pqn0`, Windows Wintun `PostQPN`, macOS `utun4` | 4/4 on each. WireGuard handshake 10 / 11 / 12 ms after both devices were up; the OS's first ping reached the peer after 31 / 22 / 12 ms |
| 37.6 minutes with continuous ping (`TUNNEL_SECONDS=2100`) | WSL2 namespaces, 2026-11-23 | **19 post-quantum epochs** (18 PSK switches, one about every 2 min); continuous ping through the tunnel **1012/1012, 0 % loss**; no warnings; clean end (exit 0). The 100 MB transfer at the start: 0.59 s, SHA-256 match |
| Real interface in CI on all six targets | ubuntu-latest, ubuntu-24.04-arm, windows-latest, windows-11-arm, macos-latest, macos-15-intel | 4/4 on each (every run since 45199874617) |
| Tunnel through the NAT lab with packet capture (CI run 45199874617) | GitHub `ubuntu-latest`, namespaces | Ping 5/5 both ways; 100 MB in 1.5 s (~540 Mbit/s), SHA-256 match; capture: **90 418 WireGuard, 282 PostQPN control, 4 STUN packets**, plus 10 ARP, 15 IPv6 ND/MLD and 2 ICMP port-unreachable; nothing else. 0 packets dropped by the kernel |
| Two physical Windows PCs (T3); a physical Mac (T4) | Owner (OWNER_TASKS.md T3, T4) | **T3 passed** 2026-11-27: direct LAN path, identical safety numbers, ping 4/4 both ways through Wintun, post-quantum epoch 4, `down` removed both adapters (owner-results/T3.md). T4 skipped until Phase 6 |

**Startup delays found and fixed in Phase 3.** The first CI runs of the
real-interface test showed the first packets 4–5 s late on all three
operating systems. There were three separate causes:

1. Both sides sent a WireGuard handshake initiation at the same moment; each
   answered the other's and discarded its own state, so nothing flowed until
   WireGuard's 5 s retry. Now only R starts the handshake, and wireguard-go no
   longer sees the interface's own up/down events (PROTOCOL.md 9.7).
2. R's handshake reached I before I's tunnel existed and was dropped. I's
   socket now holds early WireGuard datagrams, and releases them only once
   wireguard-go's peer is running (it drops initiations for peers that are
   not).
3. Windows ran duplicate-address detection on the new adapter and dropped
   the first packets. It is now turned off for the PostQPN adapter.

Two more, found later by CI (2026-11-23/24):

4. A race in the hand-over from "hold early datagrams" to "deliver": a
   datagram that arrived while the device was being activated could be held
   after the buffer was released, and stayed there. R's first initiation was
   lost and the handshake needed WireGuard's 5 s retry (macOS, twice). The
   decision and the release now happen under one lock
   (`TestEarlyHandoverRace`).
5. With the overlay exchange, I's tunnel often starts *before* R's. An
   application on I that sent early made I's WireGuard start its own
   handshake, which crossed R's; under the race detector the 5 s retries
   kept crossing. I's tunnel now holds its outgoing packets until it has
   answered R's first initiation (`TestPassiveSideDataBeforeHandshake`).

Regression tests: `TestStartupGap`, `TestStartupInterfaceFlap` (2 s limit),
the two timings in `TestRealInterface`, and the two tests above.

### Costs (re-measured 2026-11-29 on f3ea9a3, the code with the fixes of that day)

Intel Core i7-10870H (16 threads), go1.27.4. Windows 10 natively; Linux as
the same test binaries cross-compiled (`GOOS=linux`) and run under WSL2
(kernel 6.6). The fixes of 2026-11-29 changed no message size (the RESUME
tag replaced the 16-byte id), so the byte counts are unchanged; the times
differ from the first run (2026-11-28, d53d85d) by run-to-run noise only.

| Measure | Windows | Linux (WSL2) |
|---|---|---|
| `BenchmarkPumpRound`: one full round, both peers, sealing, fragments, replay checks | 0.46 ms | 0.49 ms |
| X-Wing key generation / encapsulation / decapsulation | 110 / 156 / 123 µs | 112 / 155 / 137 µs |
| Datagram bytes per round (UDP payload, 5 datagrams) | 2622 B | 2622 B |
| Throughput on the mux (3 × 4 s, 1400-byte packets; median) | 626 Mbit/s (532–632) | 2734 Mbit/s (2506–2888) |
| Throughput on wireguard-go's default bind (same) | 705 Mbit/s (681–715) | 1867 Mbit/s (1831–2004) |

First run (d53d85d), for comparison: 0.49 / 0.51 ms; 107 / 145 / 115 and
114 / 159 / 124 µs; 646 vs 739 Mbit/s; 2895 vs 1944 Mbit/s.

With IPv4 and UDP headers a round is 2762 bytes, so at one round per 120 s
the pump costs about 23 B/s, 2.0 MB per day. The throughput test isolates
the socket path (loopback, in-memory TUNs on both ends, the same
wireguard-go, keys and packets); it is not a network measurement. On Linux
the mux was faster than the default bind in this setup, presumably because
the default bind's batched I/O does not pay off with a TUN that delivers one
packet at a time. Over real kernel interfaces, see "Results" above (100 MB at
~1.3 Gbit/s in WSL2 namespaces, ~540 Mbit/s on the CI runner).
