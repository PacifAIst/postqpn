# PostQPN

> **⚠ Experimental, unaudited. Do not rely on it for life-critical security.**
>
> **Status: Phase 3 of 6, awaiting the owner's acceptance tests.** Two
> devices pair through an invite file on any web space (or a text code), find
> a direct path through their routers, agree on a post-quantum key, and then
> run a **WireGuard tunnel** whose pre-shared key is replaced by a fresh
> post-quantum one about every two minutes. Tested on Linux with real
> interfaces, in CI on six platforms (including a simulated-NAT lab and a
> packet capture), and awaiting tests on physical Windows and Mac machines.
> The protocol is frozen for an external review. See
> [docs/TESTING.md](docs/TESTING.md).

**PostQPN connects your own devices through a private, post-quantum-encrypted
tunnel: free, with no accounts, no subscriptions and no router settings.**
Any web space you already have, even a €2/month shared hosting plan, works as
the *meeting point* where two devices swap a tiny encrypted invite file. After
that the devices talk directly to each other. A VPS is optional: it can be an
always-on peer, a relay for difficult networks, or an internet exit.

- Code: <https://github.com/PacifAIst/postqpn>
- Website (coming later): <https://postqpn.com>
- Licence: [AGPL-3.0-only](LICENSE)

## How it will work

1. **Invite.** On device A, run `postqpn invite`. It writes a small encrypted
   file (558 bytes). Upload it to your web space and send the link to your
   other device or a friend through an end-to-end encrypted messenger.
2. **Join.** On device B, run `postqpn join "<link>"`. It prints a short reply
   code; send it back the same way and paste it on device A.
3. **Connected.** The devices find a direct path through your routers, agree
   on a post-quantum key, and both screens show the same 6-digit **safety
   number**. Compare it by phone to be sure nobody intercepted the link.

No web host, STUN server or anyone else ever sees your traffic or your keys.

### What each kind of machine does

| Machine | Role | Carries your traffic? |
|---|---|---|
| Shared hosting, GitHub Pages/Gist, S3, a USB stick, the clipboard | **Meeting point only**: holds the encrypted invite for a few minutes | **Never** |
| Home PC, laptop, Raspberry Pi | **Peer**: runs `postqpn` | Yes, its own |
| VPS (optional, later) | Always-on peer, relay (sees only ciphertext), or exit node | Yes |

## Security in one paragraph

ChaCha20-Poly1305 with 256-bit keys stays strong against quantum computers
(Grover's algorithm at most halves the effective key length, leaving about
128 bits). The quantum risk is in **key establishment**: X25519 alone would
fall to Shor's algorithm, so recorded traffic could be decrypted later.
PostQPN closes that gap by mixing an ML-KEM-768 secret and a 256-bit pairing
secret into every WireGuard session key, refreshing it about every two
minutes.

Details: [architecture](docs/ARCHITECTURE.md) · [protocol](docs/PROTOCOL.md) ·
[threat model](docs/THREAT_MODEL.md) · [dependencies](docs/DEPENDENCIES.md).

## What PostQPN is not

- **Not an anonymity tool** (it is not Tor). Your peer, your ISP and the STUN
  servers see IP addresses.
- **Not a commercial "hide my IP" VPN.** Internet traffic only leaves through a
  device **you** control, and only if you turn that on.
- **Not audited.** It will say so until an external review has happened.

## Who sees what

| Who | Can see | Cannot see |
|---|---|---|
| Your web host | When the invite file was uploaded and downloaded, and from which IPs | What is inside it, the secret |
| STUN servers (Google, Cloudflare; replaceable) | Your public IP and when you connected | Your peer, your traffic |
| The messenger you send the link with | **The whole link, including the secret.** Use an end-to-end encrypted one | — |
| Your ISP and networks in between | Both public IPs, how much and when | Content |
| Your peer | Your public IP and (unless `--no-lan`) your local IPs | Your other traffic |

## Requirements (planned)

- One `postqpn` binary per device: Windows, Linux, or **macOS 13 Ventura or
  later** (Go 1.27, which PostQPN is built with, no longer supports older
  macOS). On macOS, installation will be through a Homebrew tap.
- Creating the tunnel's network interface needs **administrator rights** on
  every operating system (`sudo` on Linux and macOS, "Run as administrator" on
  Windows). Linux packages will remove the need for `sudo`. A Microsoft Store
  version without admin rights will work as a local proxy only.
- Two devices on networks that allow UDP. Some combinations of strict networks
  (for example two mobile carriers) will need a relay on a VPS.

## Build from source

Needs Go (any recent version; the toolchain pinned in `go.mod`, go1.27.4, is
downloaded automatically).

```
CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" ./cmd/postqpn
./postqpn version
```

Then try it:

```
./postqpn selftest                               # two peers inside one process
./postqpn stun                                   # your network type
sudo ./postqpn invite --url https://YOURDOMAIN/pq/    # computer A: writes the invite file, prints the link
sudo ./postqpn join "https://YOURDOMAIN/pq/invite-….pqn#k=…"   # computer B
ping 10.77.0.2                                   # on A, once both say "Tunnel up"
sudo ./postqpn status                            # in another terminal, on either computer
sudo ./postqpn down                              # stop: tunnel closed, keys erased
```

Without web space: `postqpn invite --text` on A and `postqpn join "PQN1-…"`
on B. Without administrator rights: add `--no-tunnel` (encrypted pings only).
On Windows, `wintun.dll` must sit next to `postqpn.exe`. The tunnel uses
10.77.0.0/24 unless that range is already in use on either device; then both
pick the same free alternative and say so (`--overlay` chooses one
yourself). The full walkthrough, including what each message means, is in
[docs/TESTING.md](docs/TESTING.md).

## Roadmap

| Phase | What |
|---|---|
| 0 | Design documents ✔ |
| 1 | Core modules and an in-process self-test ✔ |
| 2 | Invite and join across the Internet (encrypted ping, no tunnel yet) ✔ |
| 3 | The real tunnel on Linux, Windows and macOS (done; awaiting the owner's acceptance tests) |
| 4 | Automatic invite exchange, relays, IPv6-first, background service |
| 5 | Linux packages, Microsoft Store, website |
| 6 | External review, simple GUI |

## Licence and trademarks

PostQPN is licensed under the [GNU Affero General Public License v3.0
only](LICENSE). Every source file carries
`SPDX-License-Identifier: AGPL-3.0-only`.

**Wintun linking exception (draft, pending legal review).** The full Windows
tunnel needs `wintun.dll`, a driver library from WireGuard LLC. Wintun's own
licence allows shipping the unmodified DLL with programs that use it through
its published API, as PostQPN does, and asks nothing of PostQPN's licence.
The exception exists because of the AGPL's own rules: they would require
the DLL's source under AGPL-compatible terms for anyone who passes on the
Windows package, and Wintun's terms (source under GPL-2.0, binaries not
modifiable) cannot meet that. The end of [LICENSE](LICENSE) therefore adds a
narrow AGPL section 7 permission: you may convey PostQPN combined with that
one, unmodified library. It covers no other library, and all PostQPN code
stays AGPL-3.0-only. The Linux, macOS and Microsoft Store builds do not use
Wintun.

Contributions require a Contributor License Agreement; see
[CONTRIBUTING.md](CONTRIBUTING.md).

PostQPN is built on WireGuard®. "WireGuard" is a registered trademark of Jason
A. Donenfeld. PostQPN is not affiliated with or endorsed by the WireGuard
project.

Security issues: see [SECURITY.md](SECURITY.md).
