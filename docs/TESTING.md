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
| Race detector | `go test -race ./...` | Needs cgo; runs in CI on Linux |
| Static checks | `go vet ./...`, `staticcheck ./...`, `govulncheck ./...`, `gofmt -l .` | All in CI |
| Secret scan | `gitleaks dir . --config .gitleaks.toml` | One narrow allowlist entry: the fake test pairing secret |

### Fuzzing

Each parser that reads untrusted input has a fuzz target. Before each phase
ends, every target runs for **at least 5 minutes**:

```
go test ./internal/bundle -run '^$' -fuzz '^FuzzBundleParser$'  -fuzztime 5m
go test ./internal/stun   -run '^$' -fuzz '^FuzzSTUNParser$'    -fuzztime 5m
go test ./internal/ctrl   -run '^$' -fuzz '^FuzzControlParser$' -fuzztime 5m
go test ./internal/mux    -run '^$' -fuzz '^FuzzClassify$'      -fuzztime 5m
```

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

### Getting the binary

Built on the development PC into `dist/` (not committed). The binaries built for the Phase 2 test have no tunnel and need no admin rights; Phase 3 builds create a tunnel and need admin rights unless you add `--no-tunnel` (section 6):

| File | For |
|---|---|
| `postqpn-windows-amd64.exe` | Windows 10/11 |
| `postqpn-linux-amd64`, `postqpn-linux-arm64` | Linux PCs, Raspberry Pi (64-bit OS) |
| `postqpn-darwin-arm64`, `postqpn-darwin-amd64` | macOS 13 or later (Apple Silicon / Intel) |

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

**Requirements:** Linux or WSL2, root, `iproute2`, and **`iptables`** for the
NAT scenarios (`sudo apt install iptables`). Go is optional: without it, build
the two Linux binaries elsewhere and pass them in.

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
endpoint-dependent, "symmetric"). Linux filters inbound packets by address and
port, like most home routers.

**Expected by theory:** none:none, easy:easy and none:hard connect
(none:hard thanks to the triggered check of PROTOCOL.md section 8.4: the
public side probes back to the port the symmetric NAT really used). easy:hard,
hard:easy and hard:hard do not connect without a relay (Phase 4): the
easy side's NAT filters by address *and* port, so it drops the hard side's
packets from a port it has never sent to, and two hard NATs cannot predict
each other's ports.

**Results:**

| NAT A (inviter) | NAT B (joiner) | Result | A's STUN verdict | B's STUN verdict | Run |
|---|---|---|---|---|---|
| none | none | connected (UDP, IPv4) PQ ✔, same safety number | no NAT | no NAT | 2026-11-23, WSL2 |
| easy | easy | *pending: iptables not installed yet* | | | |
| easy | hard | *pending* | | | |
| hard | easy | *pending* | | | |
| hard | hard | *pending* | | | |
| none | hard | *pending* | | | |

## 5. Reading failures

Each failure has its own message and exit code. In particular, **a missing
path and a failed post-quantum exchange are different problems** and never
share a message:

| You see | Exit | Meaning | Next step |
|---|---|---|---|
| `No direct path to the other device was found.` or `Both networks block direct connections (hard NAT on both sides).` | 5 | Probes never got through: NAT or firewall | Run `postqpn stun` on both sides; try another network, IPv6, or (Phase 4) a relay |
| `Your devices found each other, but the post-quantum key exchange did not complete. …` | 6 | The path works (small probes passed), but the ~1.2 KB key-exchange packets were dropped. Shown after 30 s in the **waiting-for-post-quantum** state | Retry; try another network; tell us which network did this |
| `Your device can reach the other one, but the other side never started the post-quantum key exchange …` | 5 | A one-way path: packets get from you to the peer, but the peer found no way back, so it never started the exchange. Not a packet-size problem | `postqpn stun` on both sides; another network or IPv6 |
| `Your peer stopped the session because the post-quantum key exchange failed on its side.` | 7 | The other device hit one of the errors above | Read the other screen |
| `The post-quantum key exchange failed its integrity check …` | 6 | A verification check failed: a bug or interference. No fallback to weaker encryption | Report it |
| `Session ended because the post-quantum key couldn't be refreshed for 30 minutes — this is a safety feature. …` | 6 | The key stopped refreshing (network trouble for 30 min) | `postqpn invite` again |
| `The invite could not be downloaded from … (HTTP 404 …)` | 10 | Wrong link, file not uploaded, or already deleted | Open the link without `#k=` in a browser |
| `The invite could not be decrypted …` | 3 | The `#k=` part is missing, truncated or wrong | Copy the whole link |
| `This invite has expired …` / `… already been used.` | 4 | Older than 10 minutes, or someone already joined | New invite |
| `Your public network address changed while waiting …` | 4 | The inviter's NAT mapping changed during the wait | New invite |
| `The connection to your peer was lost …` | 8 | Nothing heard for 60 s | Check both connections |
| `Your peer ended the session.` | 7 | The other side pressed Ctrl+C | — |

Every failure also prints its exit code, for example `(exit code 6)`.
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

Same steps as section 3, but run as administrator:

- Linux/macOS: `sudo ./postqpn invite --url https://YOURDOMAIN/pq/` and
  `sudo ./postqpn join "…"`.
- Windows: open the terminal with **Run as administrator**, and put
  `wintun.dll` next to `postqpn.exe`. Get it from https://www.wintun.net/
  (`wintun-0.14.1.zip`, SHA-256
  `07c256185d6ee3652e09fa55c0b673e2624b565e02c4b9091c79ca7d2f24ef51`),
  folder `bin/amd64` (or `bin/arm64`).

After `✔ Post-quantum key established` both windows print
`✔ Tunnel up on …: this device is 10.77.0.1, your peer is 10.77.0.2` (or the
other way round). Then:

- from A: `ping 10.77.0.2`; from B: `ping 10.77.0.1`;
- any program works across the tunnel, for example a file share or
  `python3 -m http.server --bind 10.77.0.2` on B and a browser on A;
- `postqpn status` shows the tunnel line, the last WireGuard handshake, and
  the post-quantum epoch going up about every 2 minutes. Each new epoch's key
  becomes WireGuard's pre-shared key at that moment (PROTOCOL.md 9.7).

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
| Real interface | `POSTQPN_TUN_TEST=1` + admin: `go test -c ./internal/tunnel`, then run the binary with `-test.run TestRealInterface` | The OS's own `ping` crosses this system's real tunnel interface (`pqn0` / Wintun / `utun`) and our address configuration. CI runs it on Linux, Windows and macOS |
| Linux namespaces | `sudo scripts/natlab.sh tunnel` (`TUNNEL_SECONDS=2100` for the 35-minute run) | Two real kernel interfaces, ping both ways, a 100 MB transfer with SHA-256 check, optional continuous ping across ~15 key refreshes |

### Results

| What | Where | Result |
|---|---|---|
| Ping through real `pqn0` interfaces, both ways | WSL2 namespaces, 2026-11-23 | 5/5 each way, 0 % loss, ~0.4 ms |
| 100 MB transfer through the tunnel | WSL2 namespaces | HTTP 200, 104 857 600 bytes in 0.63 s (~1.3 Gbit/s), SHA-256 matches |
| OS `ping` through the real interface (`TestRealInterface`) | Linux (WSL2) | 4/4 |
| Same, in CI (run 45180411781) | Linux `pqn0`, Windows Wintun `PostQPN`, macOS `utun4` | 4/4 on each. WireGuard handshake 10 / 11 / 12 ms after both devices were up; the OS's first ping reached the peer after 31 / 22 / 12 ms |
| 37.6 minutes with continuous ping (`TUNNEL_SECONDS=2100`) | WSL2 namespaces, 2026-11-23 | **19 post-quantum epochs** (18 PSK switches, one about every 2 min); continuous ping through the tunnel **1012/1012, 0 % loss**; no warnings; clean end (exit 0). The 100 MB transfer at the start: 0.59 s, SHA-256 match |
| Two physical computers, Windows and macOS | Owner | pending |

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

Regression tests: `TestStartupGap`, `TestStartupInterfaceFlap` (2 s limit)
and the two timings in `TestRealInterface`.
