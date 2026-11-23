# PostQPN

> **⚠ Experimental, unaudited. Do not rely on it for life-critical security.**
>
> **Status: design phase (Phase 0).** Nothing works yet. The design documents
> in [`docs/`](docs/) are up for review; no networking or cryptographic code
> exists so far.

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

- One `postqpn` binary per device: Windows, Linux, or macOS 13 or later.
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

At this stage the binary only prints its version.

## Roadmap

| Phase | What |
|---|---|
| 0 | Design documents (now) |
| 1 | Core modules and an in-process self-test |
| 2 | Invite and join across the Internet (encrypted ping, no tunnel yet) |
| 3 | The real tunnel on Linux, Windows and macOS |
| 4 | Automatic invite exchange, relays, IPv6-first, background service |
| 5 | Linux packages, Microsoft Store, website |
| 6 | External review, simple GUI |

## Licence and trademarks

PostQPN is licensed under the [GNU Affero General Public License v3.0
only](LICENSE). Every source file carries
`SPDX-License-Identifier: AGPL-3.0-only`.

PostQPN is built on WireGuard®. "WireGuard" is a registered trademark of Jason
A. Donenfeld. PostQPN is not affiliated with or endorsed by the WireGuard
project.

Security issues: see [SECURITY.md](SECURITY.md).
