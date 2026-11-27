# PostQPN threat model

**Status: draft, updated for Phase 3 (2026-11-24).** PostQPN is
**experimental and unaudited, and no external review is planned. Do not
rely on it for life-critical security.**

## 1. What PostQPN protects

| Asset | Why it matters |
|---|---|
| Content of tunnel traffic | The point of the product |
| Session keys (WireGuard and control channel) | Give access to the traffic |
| Pairing secret `S` (the `#k=` part of the link) | The trust anchor of a pairing |
| Chain keys `psk_n` | Protect every WireGuard session against future quantum computers |
| Which of your devices talk to each other | Metadata; protected only partially (section 4) |

## 2. Trust assumptions

1. **The link or text invite reaches the right person.** The messenger used to
   send it sees the whole link including `#k=`. Use an end-to-end encrypted
   messenger (Signal, WhatsApp). The safety number lets the users detect a
   leaked or intercepted invite afterwards.
2. **Both devices are not compromised.** Malware on a peer is out of scope.
3. **The Go standard library and `golang.org/x/crypto` primitives are
   correct**, including their constant-time behaviour.
4. **ML-KEM-768 or X25519 holds today**, and **ML-KEM-768 holds against future
   quantum computers** (for confidentiality of recorded traffic).

## 3. Adversaries

| Adversary | Capability | Defence | Residual risk |
|---|---|---|---|
| Passive recorder with a future quantum computer ("harvest now, decrypt later") | Stores all ciphertext, breaks X25519 later | Every WireGuard session is mixed with a PSK from the X-Wing chain; tunnel data starts only with `psk_1`, which needs ML-KEM-768 broken **and** `S` (PROTOCOL 9.7) | Breaks only if ML-KEM-768 is broken **and** `S` leaks |
| Same, who also breaks the **messenger** used to send the link later | Learns `S` → `psk_0` | `psk_0` protects only control traffic (probes, the first pump round), whose secrets need ML-KEM to recover; no tunnel data is ever under `psk_0` alone | Learns candidate IP addresses and timing of the pairing |
| Web host, or anyone who can change the invite file | Read, replace, delete, replay it | XChaCha20-Poly1305 under a key the host never sees; expiry; session ID; single use | Denial of service only |
| Classical active on-path attacker | Modify, drop, inject, replay packets | WireGuard authentication with keys from the authenticated bundles; PSK; authenticated, replay-protected control channel | Denial of service only |
| Active attacker with a quantum computer **during** a session | As above, plus breaks X25519 in real time | Authentication rests on the symmetric pairing secret and the PSK chain, not only on X25519 | Needs `S` (or a chain key) |
| Someone who obtains the full link before the friend uses it | Can join first, within the expiry (10 min default) | Short expiry; **single use** (the real friend's join then fails visibly); safety number on both screens | Users must notice a failed join or a safety-number mismatch |
| **Man-in-the-middle holding `S` who tries to make safety numbers match** | Runs two sessions (with A and with B) and grinds encapsulations | **Commit–reveal** of the initiator's nonce, and only one PK/CT accepted per round (PROTOCOL 10) | 1 in 10⁶ per attempt; each attempt needs a new invite |
| Someone pasting a forged reply code | Sends the inviter a crafted `PQR1-…` | Reply is AEAD-encrypted under `k_b2a` derived from `S`; strict parser | Needs `S` |
| Attacker replaying an old invite or reply | Serves a stale file | Expiry with ±2 min skew tolerance; session ID binding; inviter accepts one reply only | Denial of service only |
| Downgrade attacker | Tries to force an older or classical mode | No negotiation, no classical fallback; version bound into every key label (PROTOCOL 12) | — |
| Internet scanners | Probe the UDP port | No reply to anything unauthenticated; WireGuard cookie/mac1 | Port appears closed |
| Packet flooder (no keys) | Sends junk or replayed packets | Cheap classification; one AEAD check per control packet; **fragments buffered only after authentication**; bounded queues drop on overload; no amplification (nothing is answered unauthenticated, STUN answers are accepted only for our own transaction IDs) | Can saturate the link, like for any UDP service |
| Malicious STUN server | Lies about the address, logs the IP | Two servers compared; every probe authenticated; `--stun`/`--no-stun` | Connection failure, never a hijack; sees your IP |
| The relay, or whoever runs or breaks into it (Phase 4, PROTOCOL 8.6) | Sees, delays, drops and replays the datagrams it forwards | It holds only `K_r`, no session key: everything it forwards is WireGuard or control traffic, end-to-end encrypted and authenticated by the peers | Learns both public IP addresses, timing and volume; can deny service. It is your own relay (`postqpn relay` on your server) |
| Someone who knows the relay's address | Tries to use it as a free relay, or to reach the peers through it | Nothing is forwarded without a ticket made with `K_r` and bound to one pairing's `session_id`; a request without a valid ticket (none, wrong, expired) gets **no answer**; `DATA` is accepted only from the address that bound its role; session and byte limits | Can send traffic to the relay's port, like to any UDP service |
| On-path attacker between a peer and the relay | Copies a `BIND` (the ticket is a bearer token) | Rebinding a role with a copied ticket only redirects ciphertext the attacker cannot read; the peers rebind every 25 s, and the paths stay end-to-end authenticated | Denial of service for that pairing while the ticket is valid (invite lifetime + 24 h) |
| Someone who obtains `K_r` (a device's key file, the relay's) | Mints tickets | Tickets only unlock forwarding through that relay; they do not help against any pairing's keys | Free use of the relay; the owner creates a new key (and new key files) |
| The paired peer itself | Sends traffic into your overlay network; sees your public and LAN IPs | Only one peer per pairing; `--no-lan` hides LAN addresses; Phase 3 docs recommend a host firewall on the overlay interface | Trust the person you pair with |
| Supply chain | Malicious dependency or toolchain | Minimal dependencies, exact pins and `go.sum`, `govulncheck`, toolchain pinned by version and checksum, reproducible builds (Phase 6) | A compromised upstream release before discovery |
| Local users on the same machine (Phase 3) | Talk to the local status socket that `postqpn status` and `postqpn down` use | A Unix-domain socket in a per-user directory with mode 0700 (on Windows under `%LocalAppData%`); it answers only `status` (no secrets: the snapshot is the same text the user sees) and `down` | Anyone running as the same user (or root) can read the status or stop the session. Under `sudo` the session belongs to root |
| Local users on the same machine (from Phase 4) | Talk to the daemon's control socket | Socket owned by the `postqpn` group (Linux) / ACL'd named pipe (Windows) | Members of that group control the tunnel |
| The paired peer, choosing the tunnel's address range | Sets its own collision bits and may force a range with `--overlay` (PROTOCOL 9.8) | The candidates are derived from the transcript; a range forced by the peer must lie inside RFC 1918 private space (else its message is rejected) and is checked against this device's addresses and routes; the session ends (exit 11) if it collides | The peer can choose *which* free private range is used, never a public one and never one in use here. Residual: a private address that this device reaches only through a catch-all route (a full-tunnel VPN's 0.0.0.0/1 and 128.0.0.0/1) does not count as in use, so a forced range can shadow it while the session runs |
| Someone who reads a `--report` file | Reads a transcript the user chose to share | Invite and reply codes, the `#k=` secret, the web host's name and public IP addresses are removed before writing | The file still shows NAT types, private and overlay addresses, safety numbers and timing |
| Malware on a peer device | Full access | **Out of scope** | — |
| Traffic analysis | Sees IPs, timing, volume | **Out of scope**: PostQPN is not an anonymity network | See section 4 |

## 4. What others can see (metadata)

| Who | Can see | Cannot see |
|---|---|---|
| Web host (e.g. Namecheap) | IPs and times of the invite upload and download; the file's fixed size (558 B) | Contents, the pairing secret, your addresses inside it |
| STUN servers (Google, Cloudflare by default) | Your public IP and when you connected | Your peer, your traffic |
| The messenger used to send the link | **The full link including the secret.** This is the trust anchor | — |
| ISPs and networks on the path | Both public IPs, UDP volume and timing, WireGuard-shaped packets | Content |
| Your peer | Your public IP and, unless `--no-lan`, your LAN IPs | Your other traffic (unless they are your exit node) |
| Your relay (if offered and used, Phase 4) | Both devices' public IPs, when they bind, timing and volume of what it forwards; nothing more once a direct path is found | Content: it forwards only end-to-end encrypted packets |
| An exit node (if used, Phase 4) | The destinations you visit | Content of HTTPS traffic |

## 5. Implementation risks we accept and state

- **Memory erasure in Go is best effort.** The garbage collector may copy
  secrets before they are cleared; the X-Wing private key inside `crypto/hpke`
  is opaque and cannot be wiped by us. Swap and hibernation files can capture
  memory. Mitigation: short-lived keys, `clear()` where possible, optional
  `runtime/secret` (experimental, Linux amd64/arm64) from Phase 3, and a README
  recommendation to use full-disk encryption.
- **Clock skew.** Expiry checks allow ±120 s. A device with a badly wrong clock
  fails with a message that says so; expiry limits exposure but single use is
  what makes an invite non-reusable.
- **Key-switch window.** For about half a round-trip per epoch the peers hold
  different WireGuard PSKs. A handshake falling into it is retried by
  WireGuard after 5 s while the current session keeps working (PROTOCOL 9.5).
- **Stalled pump.** If no round completes for 30 minutes the session is torn
  down (fail closed). Before that, the current chain key stays post-quantum
  safe; only forward secrecy weakens.
- **Unaudited glue code.** The key schedule and message formats are
  PostQPN's own. They have had no external review, and none is planned
  (owner decision, 2026-11-26; brief decision #9 closed as won't do).

## 6. Explicit non-goals

- Anonymity, hiding who talks to whom, or resisting traffic analysis.
- Protection against a compromised peer device.
- Working on networks that block UDP entirely (a TCP/443 relay is a later
  idea).
- A commercial "hide my IP" service. Internet traffic only leaves through a
  peer **you** control, and only if exit mode exists and is enabled.
