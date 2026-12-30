# PostQPN protocol, version 1 (draft)

**Status: v1 draft, frozen on 2026-11-23** (owner's decision, after row 14
of section 15). No external review is planned (owner, 2026-11-26). Design
approved by the owner. **Not audited.** Concrete test vectors are in
section 14 and `testdata/vectors/`.

**Change rule while frozen:** no protocol change without the owner's approval
and a row in section 15 saying what changed and why. Phase 4's additions
are proposed and approved in docs/PHASE4.md before they enter this document.
Phase 4 so far: section 8.3's port-mapping candidate (no wire change);
section 8.5, the probe order of row P2 (in progress, not shipped);
section 8.6, the relay of row P3; the exit node's OVERLAY flags (9.8, row
P4); and section 8.7, remembered devices (row P5).
Section 15 lists every change from the brief; there are no unlisted ones.

Where the brief's sections went: brief §4.3 key schedule → section 4 here;
§4.4 control channel → 7; §4.5 pump and key switch → **9**; §4.6 safety
number → **10**; §5 rendezvous → 5; §6 NAT traversal → 8.

This document specifies everything PostQPN puts on the wire or in a file:
the key schedule, the invite and reply bundles, socket demultiplexing, the
control channel, path discovery, the post-quantum PSK pump and the safety
number. WireGuard's own protocol is used unchanged and is not specified here.

Contents: 1 Conventions · 2 Overview · 3 Primitives · 4 Key schedule ·
5 Bundles · 6 Socket demultiplexing · 7 Control channel · 8 Path discovery ·
9 PSK pump · 10 Safety number · 11 Teardown and erasure · 12 Versioning ·
13 Constants · 14 Test vectors · 15 Changes from the brief · 16 Questions for
the reviewer · 17 References

---

## 1. Conventions

| Notation | Meaning |
|---|---|
| `a ‖ b` | byte concatenation |
| `u8`, `u16le`, `u32le`, `u64le`, `i64le` | unsigned/signed integers, **little-endian** (as in WireGuard) |
| `H(x)` | SHA-256 |
| `HMAC(k, x)` | HMAC-SHA256 |
| `Extract(salt, ikm)` | HKDF-Extract with SHA-256 (RFC 5869). In Go: `hkdf.Extract(sha256.New, ikm, salt)`. Mind the argument order |
| `Expand(prk, info, L)` | HKDF-Expand with SHA-256. `info` is a byte string; Go takes it as `string` |
| `"postqpn v1 …"` | ASCII label, no terminator. Every label starts with `postqpn v1 `, which binds the protocol version into every key |
| `random(n)` | `n` bytes from `crypto/rand` |

Rules that apply everywhere:

- **All PostQPN integers are little-endian.** IP addresses are byte strings in
  network order. STUN (section 8.1) is big-endian because RFC 8489 says so.
- Every length is fixed or bounded. Parsers check lengths **before** reading,
  reject trailing bytes, and must not panic on any input (fuzzed in Phase 1).
- Secrets, MACs and tags are compared in constant time (`crypto/subtle`,
  `hmac.Equal`).
- "Reject" means: drop the input, change no state, answer nothing. For bundles
  the user sees a plain-English error; for UDP datagrams nothing is printed by
  default (a debug counter only).

## 2. Overview

```
  pairing (minutes)        path discovery (seconds)      pump epochs (every ~2 min)
  ───────────────────      ────────────────────────      ──────────────────────────
  invite  A ──file──► B    PROBE / PROBE_REPLY both      PUMP_PK → PUMP_CT →
  reply   A ◄─chat─── B    ways on every candidate       PUMP_ACK → PUMP_DONE
  ⇒ psk_0, ctrl keys       ⇒ one locked UDP path         ⇒ psk_1, psk_2, …
                                                         ⇒ WireGuard PSK (Phase 3)
```

1. **Pairing.** The inviter A creates a 32-byte pairing secret `S`, encrypts an
   invite (its WireGuard public key and candidate addresses) and publishes it
   as a file or a text code. The secret travels only in the link's `#k=`
   fragment or in the text code. The joiner B decrypts the invite and answers
   with an encrypted reply code. Both derive `psk_0` from `S` and the pairing
   transcript.
2. **Path discovery.** Both send authenticated probes to each other's
   candidates from the one UDP port they will use for everything, and lock the
   best working path.
3. **Pump.** Every epoch the two peers run an X-Wing (ML-KEM-768 + X25519) key
   exchange inside the authenticated control channel and chain the result into
   the next PSK. From Phase 3 a key derived from that PSK is WireGuard's
   pre-shared key. **WireGuard is only started once `psk_1` exists** (section
   9.7).

## 3. Primitives

| Use | Primitive | Go API |
|---|---|---|
| Post-quantum hybrid KEM | X-Wing = MLKEM768-X25519, HPKE KEM id `0x647a` | `crypto/hpke`: `MLKEM768X25519()`, `NewSender`, `NewRecipient`, `ExportOnly()`, `Export` |
| KDF | HKDF-SHA256 | `crypto/hkdf`, `crypto/sha256` |
| Bundle AEAD | XChaCha20-Poly1305 (24-byte nonce) | `golang.org/x/crypto/chacha20poly1305.NewX` |
| Control AEAD | ChaCha20-Poly1305 (12-byte nonce) | `chacha20poly1305.New` |
| MAC | HMAC-SHA256 | `crypto/hmac` |
| WireGuard static keys | X25519 | `crypto/ecdh.X25519()` |
| Randomness | CSPRNG | `crypto/rand` |

The HPKE suite for the pump is fixed: KEM `0x647a`, KDF HKDF-SHA256 (`0x0001`),
AEAD ExportOnly (`0xffff`), base mode. Sizes (verified, docs/DEPENDENCIES.md):
encapsulation key `ek` 1216 B, encapsulation `enc` 1120 B, exported secret 32 B.

## 4. Key schedule

### 4.1 Pairing keys

```
S        = random(32)                                     # pairing secret
prk_p    = Extract(salt = "postqpn v1 pairing", ikm = S)
k_a2b    = Expand(prk_p, "postqpn v1 bundle a2b", 32)     # invite key (inviter → joiner)
k_b2a    = Expand(prk_p, "postqpn v1 bundle b2a", 32)     # reply key  (joiner → inviter)
```

### 4.2 Pairing transcript and `psk_0`

Computed by both peers once the reply has been accepted:

```
th_0     = H("postqpn v1 pairing transcript" ‖ invite_pt ‖ reply_pt)
psk_0    = Expand(prk_p, "postqpn v1 psk 0" ‖ th_0, 32)
```

`invite_pt` (512 B) and `reply_pt` (224 B) are the **decrypted, padded
plaintexts** of section 5. Binding them means both WireGuard public keys, both
candidate lists and the session ID are covered: the two peers derive the same
`psk_0` only if they saw exactly the same pairing.

### 4.3 Per-epoch keys

`psk_n` is the **chain key** of epoch `n` (the brief's "psk"). It is never used
directly as a key; everything is derived from it:

```
kc_i2r_n = Expand(psk_n, "postqpn v1 ctrl i2r", 32)       # control packets sent by I
kc_r2i_n = Expand(psk_n, "postqpn v1 ctrl r2i", 32)       # control packets sent by R
kconf_n  = Expand(psk_n, "postqpn v1 confirm", 32)        # pump key confirmation
wgpsk_n  = Expand(psk_n, "postqpn v1 wg psk", 32)         # WireGuard preshared_key (Phase 3)
```

`psk_n` is already a uniformly random 32-byte key, so it is used directly as
the HKDF-Expand PRK (RFC 5869 section 3.3). Deriving a separate `wgpsk_n` keeps
WireGuard's BLAKE2s-based key schedule and ours from ever sharing a key.

**Roles.** `I` (pump initiator) is the peer whose WireGuard static public key
is **bytewise lower**; the other is `R`. Equal keys are rejected at pairing.
`i2r` means "sent by I".

### 4.4 Pump round `n` (turns `psk_n` into `psk_{n+1}`)

```
I:  (sk_e, ek) = X-Wing GenerateKey()                     # fresh every round
    nonce_I    = random(32)
    commit     = H("postqpn v1 commit" ‖ nonce_I)
R:  info_n     = "postqpn v1 pump" ‖ u64le(n) ‖ th_n
    enc, ctx   = hpke.NewSender(ek, HKDF-SHA256, ExportOnly, info_n)
    ss_n       = ctx.Export("postqpn v1 pump ss", 32)
I:  ctx        = hpke.NewRecipient(enc, sk_e, HKDF-SHA256, ExportOnly, info_n)
    ss_n       = ctx.Export("postqpn v1 pump ss", 32)
both:
    th_{n+1}   = H("postqpn v1 pump transcript" ‖ th_n ‖ u64le(n) ‖ commit ‖ ek ‖ enc)
    psk_{n+1}  = Expand(Extract(salt = psk_n, ikm = ss_n), "postqpn v1 psk" ‖ th_{n+1}, 32)
    conf_R     = HMAC(kconf_{n+1}, "postqpn v1 confirm R" ‖ th_{n+1})
    conf_I     = HMAC(kconf_{n+1}, "postqpn v1 confirm I" ‖ th_{n+1} ‖ nonce_I)
```

This is the brief's `psk_{n+1} = HKDF-Extract(salt = psk_n, ikm = ss_n) →
Expand(info = "postqpn v1 psk" ‖ transcript_hash)`, with the transcript made
explicit and chained. Recovering `psk_{n+1}` needs `psk_n` **and** `ss_n`,
so an attacker must hold every previous chain key or break every X-Wing round.

## 5. Bundles (rendezvous plane)

Bundles are files or text, **never UDP datagrams**. (Their first byte, `'P'` =
`0x50`, would look like a control packet; it never reaches the socket.)

### 5.1 Frame (invite and reply)

| Offset | Size | Field |
|---|---|---|
| 0 | 4 | magic `"PQN1"` (`50 51 4E 31`) |
| 4 | 1 | version = `0x01` |
| 5 | 1 | kind: `0x01` invite, `0x02` reply |
| 6 | 24 | nonce = `random(24)` |
| 30 | P | ciphertext, P = 512 (invite) or 224 (reply) |
| 30 + P | 16 | Poly1305 tag |

Total **558 B** (invite) and **270 B** (reply). Key: `k_a2b` for kind `0x01`,
`k_b2a` for kind `0x02`. AAD = bytes 0–5 (magic, version, kind), so the kind
byte is authenticated and an invite can never be accepted as a reply or the
other way round.

### 5.2 Invite plaintext (exactly 512 B)

| Offset | Size | Field |
|---|---|---|
| 0 | 1 | role = `0x01` (inviter) |
| 1 | 16 | session_id = `random(16)` |
| 17 | 8 | created_at, `i64le` Unix seconds |
| 25 | 8 | expires_at, `i64le` Unix seconds (default created_at + 600) |
| 33 | 32 | inviter's WireGuard static public key (X25519, new for each session) |
| 65 | 1 | NAT hint (5.5) |
| 66 | 1 | flags (5.6) |
| 67 | 1 | cand_count, 0–8 |
| 68 | ≤152 | candidates (5.4) |
| … | … | zero padding to 512 |

At most 220 bytes are used; the rest is padding, so the file size never
reveals how many addresses the inviter has. Phase 4 places the mailbox fields
after the candidates (flag `MAILBOX`). With flag `RELAY` the 24-byte relay
ticket (8.6) follows the candidates (and the mailbox fields, when both
flags are set); the padding after it must still be zero.

### 5.3 Reply plaintext (exactly 224 B)

| Offset | Size | Field |
|---|---|---|
| 0 | 1 | role = `0x02` (joiner) |
| 1 | 16 | session_id (must equal the invite's) |
| 17 | 8 | created_at, `i64le` |
| 25 | 32 | joiner's WireGuard static public key |
| 57 | 1 | NAT hint |
| 58 | 1 | flags |
| 59 | 1 | cand_count, 0–8 |
| 60 | ≤152 | candidates |
| … | … | zero padding to 224 |

### 5.4 Candidate encoding

| Offset | Size | Field |
|---|---|---|
| 0 | 1 | high nibble = kind, low nibble = family (`4` or `6`) |
| 1 | 2 | port, `u16le`, must be ≠ 0 |
| 3 | 4 or 16 | address, network order |

| Kind | Meaning | Path priority |
|---|---|---|
| `1` | LAN host address (RFC 1918 or 100.64/10 IPv4, ULA `fc00::/7` IPv6) | 1 (best) |
| `3` | Public host address (global IPv6 `2000::/3`, or a public IPv4 bound directly) | 2 for IPv6, 3 for IPv4 |
| `2` | Server-reflexive (from STUN) | 3 |
| `4` | Port mapping, UPnP/NAT-PMP/PCP (Phase 4) | 3 |
| `5` | Relay (Phase 4) | 4 (last) |

Never advertised: loopback, link-local, multicast, unspecified addresses.
(Test builds may allow loopback; see docs/TESTING.md from Phase 2.) A candidate
list has no duplicates.

### 5.5 NAT hint

| Value | Meaning |
|---|---|
| 0 | Unknown (`--no-stun`) |
| 1 | No NAT (a STUN-mapped address equals a local interface address) |
| 2 | Endpoint-independent mapping ("easy NAT") |
| 3 | Endpoint-dependent mapping ("hard / symmetric NAT") |
| 4 | No STUN answer at all (UDP probably blocked) |
| 5 | NAT present, behaviour unknown (only one STUN server answered) |

The hint only shapes messages and timeouts; it never disables a candidate.

### 5.6 Flags

| Bit | Name | Meaning |
|---|---|---|
| 0 | `MAILBOX` | Phase 4 mailbox fields follow the candidates. A parser that does not implement Phase 4 rejects the bundle ("made by a newer PostQPN") |
| 1 | `NO_LAN` | Sender withheld LAN candidates (`--no-lan`); informational |
| 2 | `RELAY` | Invites only (row P3): exactly one relay candidate (kind 5) and a non-zero 24-byte relay ticket after the candidates (8.6). Without the flag, no relay candidate is allowed. A reply with this bit or a relay candidate is rejected. A parser from before Phase 4 rejects the bundle as "made by a newer PostQPN" |
| 3–7 | reserved | Must be 0, otherwise reject |

### 5.7 Validation (in this order; first failure rejects)

1. Exact frame length (558 or 270); magic; version `0x01` (anything else is
   "made by a different PostQPN version", with no negotiation); expected kind.
2. AEAD open with the key for that kind.
3. Role byte matches the kind. Reserved flag bits are 0. `cand_count ≤ 8`.
4. Each candidate: known kind and family, port ≠ 0, address allowed (5.4),
   no duplicates. The remaining bytes up to the end of the plaintext are all
   zero.
5. Times, with clock-skew tolerance `SKEW = 120 s`:
   invite: `0 < expires_at − created_at ≤ 3600`, `created_at ≤ now + SKEW`,
   `now ≤ expires_at + SKEW`;
   reply: `invite.created_at − SKEW ≤ created_at ≤ invite.expires_at + SKEW`.
6. Reply only: `session_id` equals the invite's (constant time); the WireGuard
   key is not all-zero and differs from the inviter's.
7. Inviter only: **single use**. The first valid reply wins; any later reply
   is rejected ("This invite has already been used").

### 5.8 Text forms and the link

| Form | Syntax | Length |
|---|---|---|
| Pairing secret | RFC 4648 base32, no padding; printed upper-case, parsed case-insensitively | 52 chars |
| Invite link | `<http(s) URL of the .pqn file>#k=<secret>` | URL + 55 |
| Invite file name | `invite-` + 10 random lower-case base32 chars (50 bits) + `.pqn` | 21 chars |
| Text invite | `PQN1-` + base64url-nopad(558-byte frame) + `.` + secret | 802 chars |
| Reply code | `PQR1-` + base64url-nopad(270-byte frame) | **365 chars** |

- Parsers ignore whitespace and line breaks inside codes (chat apps wrap long
  text) and reject any other character outside the alphabet.
- The fetcher strips everything from `#` before the request (Go's HTTP client
  never sends fragments anyway; PostQPN does not rely on that). Limits:
  `http` or `https` only, 10 s timeout, at most 3 redirects, no cookies, body
  must be exactly 558 bytes. TLS is not part of the security argument (the file
  is already AEAD-protected), so `http` is allowed; `https` is recommended.
- The file name is independent of `S` and of `session_id`.

## 6. Socket demultiplexing

Each peer uses **one UDP port**: one socket per address family (IPv4 and IPv6),
both bound to the same port, both demultiplexed the same way. Every received
datagram `d` of length `L` is classified in this order:

| # | Class | Test | Destination |
|---|---|---|---|
| 1 | STUN | `L ≥ 20`, `d[0..1]` ∈ {`01 01`, `01 11`} (Binding success or error response), `d[4..7]` = `21 12 A4 42` | STUN client |
| 2 | WireGuard | `L ≥ 4`, `d[0]` ∈ {1, 2, 3, 4}, `d[1..3]` = `00 00 00` | wireguard-go (held briefly while the tunnel does not exist yet, section 9.7) |
| 3 | Control | `L ≥ 28`, `0x50 ≤ d[0] ≤ 0x5F`; or `L ≥ 2`, `d[0]` = `0x5F` (relay messages, 8.6: BOUND is only 2 bytes) | control channel (relay messages are handled before decryption) |
| 4 | Other | anything else | dropped silently |

The STUN test is the brief's rule (top two bits `00` plus the magic cookie)
**narrowed to the only two message types the client accepts**. Both have
`d[1] ≠ 0`, so a STUN message and a WireGuard message can never be confused.
Without the narrowing, a WireGuard packet whose 32-bit index happened to equal
the magic cookie would be routed to STUN (probability 2⁻³² per session, but it
would break that session until the next rekey). Control types `0x50–0x5F` cannot
collide with either class.

## 7. Control channel

### 7.1 Packet format

| Offset | Size | Field |
|---|---|---|
| 0 | 1 | type (7.6) |
| 1 | 1 | flags: bit 0 = `FRAG`; bits 1–7 reserved, must be 0 |
| 2 | 2 | epoch, `u16le`: the low 16 bits of the key epoch |
| 4 | 8 | counter, `u64le` |
| 12 | n | ChaCha20-Poly1305 ciphertext |
| 12 + n | 16 | tag |

- AAD = bytes 0–11 (the header). Nonce = `00 00 00 00 ‖ u64le(counter)`.
- Key = `kc_i2r_e` or `kc_r2i_e` for the sender's role and epoch `e`.
- Datagram size **≤ 1200 B**, so plaintext ≤ 1172 B. That fits the IPv6
  minimum MTU (1280 − 40 − 8 = 1232) with margin.
- Overhead: header 12 + tag 16 = 28 B.

### 7.2 Key sets and epochs

A **key set** is created once per epoch from `psk_e`. It holds the two
direction keys, a send counter and a receive replay window. It keeps its
counters for its whole life, including when it moves from *next* to *current*.

Each peer holds at most three key sets:

| Slot | Exists | Used for |
|---|---|---|
| `prev` (e − 1) | for `PREV_GRACE` = 30 s after an install | receive only (late or reordered packets) |
| `cur` (e) | always, after pairing | send and receive |
| `next` (e + 1) | during a pump round, after `ss_n` is known | I: send `PUMP_ACK`, receive `PUMP_DONE`. R: receive `PUMP_ACK` |

On receipt, the 16-bit header epoch selects the unique slot among
`e − 1, e, e + 1` whose low 16 bits match. If that slot is empty, reject. Three
consecutive epochs always have distinct low 16 bits, so the 2-byte field never
wraps ambiguously. Internally epochs are `u64`.

### 7.3 Counters and replay

- The send counter starts at 0 for each key set and increments by one per
  datagram. A key set refuses to send at counter ≥ 2⁶⁰. That limit is
  unreachable, because epochs rotate every ~2 minutes.
- Receive: after successful AEAD open, check the counter against a sliding
  window of **2048** packets (RFC 6479-style bitmap) and reject duplicates and
  counters older than the window. **The window is updated only after the tag
  verifies.**

### 7.4 Fragmentation

Messages that may exceed 1172 B (`PUMP_PK`, `PUMP_CT`) **always** use the
fragment framing and set `FRAG`; all other types never do (if `FRAG` is set on
them, reject). With `FRAG`, the plaintext starts with:

| Offset | Size | Field |
|---|---|---|
| 0 | 4 | msg_id, `u32le` (per sender and key set, increasing; a retransmission gets a new msg_id) |
| 4 | 1 | frag_idx, < frag_count |
| 5 | 1 | frag_count, 1–4 |
| 6 | ≤1166 | fragment payload |

- Every fragment is a complete, individually authenticated packet. Fragments
  are buffered **only after they authenticate**, so nobody without the keys can
  make a peer allocate memory.
- Reassembly key: (key set, type, msg_id). At most 4 messages in reassembly;
  the oldest is evicted. Timeout 5 s. Duplicate fragments are ignored. A
  fragment that disagrees with earlier fragments of the same message on
  `frag_count` or type aborts the reassembly.
- After reassembly the message must have exactly the size its type requires.
- Splitting: payloads are filled greedily (1166 B per fragment, remainder last).

### 7.5 Roaming

A peer sends control packets to its locked path (section 8.4). When it receives
an **authenticated** control packet from a different source address with a
counter higher than any seen before in that key set, it switches its remote
endpoint to that address (the same rule WireGuard uses). This follows NAT
rebinding without a new pairing.

**Exception, the desktop exit client (2026-11-29).** Its host route for the
peer (section 9.8) follows the remote endpoint, and the outer source address
of a datagram is not authenticated: an on-path attacker who rewrote it would
choose which address bypasses the tunnel. So a desktop exit client follows
the peer only to a new port of the current address, or to an address the
peer **announced**: a candidate in the authenticated pairing bundles, the
pairing's relay, or, for a remembered device (8.7), the server address it
dialled with the port from the authenticated RESUMED. Packets from any other
address are processed but not followed (counted, one warning). The pin is
set only if the locked path is at an announced address; otherwise the exit
client sets no routes and ends (exit 11). Other sessions roam as before:
without a pin, a rewritten address can only misdirect ciphertext. Test:
`TestExitRoamingSourceRewriteAttack`. No wire change.

### 7.6 Message types

| Type | Name | Direction | Key epoch | Body | Body size | Datagram |
|---|---|---|---|---|---|---|
| `0x50` | PROBE | both | cur | probe_id 8 ‖ cand_idx u8 | 9 | 37 |
| `0x51` | PROBE_REPLY | both | cur | probe_id 8 ‖ observed source: family u8 ‖ port u16le ‖ addr 16 (IPv4 in the first 4 bytes, rest zero) | 27 | 55 |
| `0x52` | PUMP_PK | I → R | cur = n | commit 32 ‖ ek 1216 | 1248 (2 fragments) | 1200 + 116 |
| `0x53` | PUMP_CT | R → I | cur = n | enc 1120 ‖ conf_R 32 | 1152 (1 fragment) | 1186 |
| `0x54` | PUMP_ACK | I → R | next = n + 1 | nonce_I 32 ‖ conf_I 32 | 64 | 92 |
| `0x55` | PUMP_DONE | R → I | cur = n + 1 | empty | 0 | 28 |
| `0x56` | PING | both | cur, only after round 0 | seq u64le ‖ echo u64le ‖ len u16le ‖ data (len ≤ 1024) | 18–1042 | 46–1070 |
| `0x57` | PONG | both | cur | identical copy of the PING body | 18–1042 | 46–1070 |
| `0x58` | CLOSE | both | cur | reason u8 (11) | 1 | 29 |
| `0x59` | OVERLAY | both | cur, only after round 0 | collision bitmap u8 ‖ flags u8 ‖ forced IPv4 network 4 ‖ forced prefix length u8 ‖ zero u8 (9.8) | 8 | 36 |
| `0x5A–0x5F` | reserved | | | | | reject |

PING's `echo` field is opaque to the receiver (the sender puts its monotonic
clock there to measure round-trip time). PING and PONG exist for the Phase 2
"encrypted echo" and for `status`.

## 8. Path discovery

### 8.1 STUN usage profile (RFC 8489)

- Request: Binding Request, type `0x0001`, length 0, magic cookie, transaction
  ID = `random(12)`, **no attributes** (in particular no `SOFTWARE`, which
  would tell STUN operators which program is calling).
- Sent through the mux socket (section 6) so the mapping is the tunnel's own.
- Retransmission: at t = 0, 0.5, 1.5 and 3.5 s; give up at 7.5 s. That is
  RFC 8489's RTO of 500 ms doubling, but with 4 transmissions instead of the
  default 7, to keep the CLI responsive.
- A response is accepted only if: its type is `0x0101` (success; `0x0111`
  means failure), the cookie matches, the transaction ID matches an outstanding
  request (otherwise it is ignored), and the header length equals `L − 20` and
  is a multiple of 4. Attributes are TLVs (big-endian type and length, value
  padded to 4 bytes). The client uses `XOR-MAPPED-ADDRESS` (`0x0020`; port XOR
  `0x2112`; IPv4 XOR the cookie; IPv6 XOR cookie ‖ transaction ID), falling
  back to `MAPPED-ADDRESS` (`0x0001`). Per RFC 8489 section 6.3.3, a success
  response with an unknown **comprehension-required** attribute (type
  < `0x8000`) counts as a failed transaction.
- Defaults: `stun.l.google.com:19302`, `stun.cloudflare.com:3478`. Override
  with `--stun host:port` (repeatable); `--no-stun` disables STUN.

### 8.2 NAT classification

Query two different servers from the same socket:

| Observation | Hint |
|---|---|
| A mapped address equals a local interface address | 1, no NAT |
| Both servers report the same IP:port | 2, easy NAT |
| The servers report different ports (or IPs) | 3, hard NAT |
| Only one server answers | 5, NAT, behaviour unknown |
| None answers | 4, no UDP |

### 8.3 Candidate gathering

At most 8 candidates, in this order, without duplicates: LAN addresses (≤ 3,
skipped with `--no-lan`), global IPv6 (≤ 2), a public IPv4 bound directly, a
port mapping on the router (≤ 1, kind 4, only when its external address is
public; from Phase 4, docs/PHASE4.md item A), and server-reflexive addresses
(≤ 2). All use the mux port except server-reflexive and port-mapping
candidates, which carry the external port. The port mapping is asked for
with PCP (RFC 6887), then NAT-PMP (RFC 6886), and in parallel UPnP-IGD. It
is renewed at half its lifetime and removed when the session ends
(`--no-port-mapping` turns it off).

### 8.4 Probing and selection

- Probing starts on each side **as soon as it knows the peer's candidates**:
  the joiner right after decoding the invite, the inviter right after
  accepting the reply. Probes use the `cur` epoch-0 keys (from `psk_0`).
- **Burst:** one PROBE to every peer candidate every 150 ms for 15 s.
- **Slow:** afterwards, one PROBE per candidate every 2 s until the deadline:
  the invite's `expires_at` for the joiner, 60 s after accepting the reply for
  the inviter. The joiner's slow phase matters. A human may take minutes to
  paste the reply code, and the joiner's outgoing probes keep its NAT mapping
  towards the inviter open, so the inviter's later burst gets through.
- Receiving a valid PROBE puts the receiver back into burst mode.
- Every authenticated PROBE is answered with exactly one PROBE_REPLY, sent to
  the **source address of the probe** (not to a candidate), carrying that
  observed address. That is how holes get punched, and it gives peer-reflexive
  addresses for free.
- **Triggered check** (RFC 8445 section 7.3.1.4, "Triggered Checks"; the
  observed address in PROBE_REPLY plays the role of section 7.2.5.3.1,
  "Discovering Peer-Reflexive Candidates"): while still looking for a
  path, a peer that receives an authenticated PROBE from an address that is
  not yet a probe target adds it as one (at most 8 such addresses) and probes
  it at once. Without this, a peer whose own probes go to useless advertised
  addresses (for example the STUN-reported port of a symmetric NAT, which uses
  a different port for us) would never get a PROBE_REPLY, never lock a path,
  and, as pump initiator, never start round 0.
- A path **works** when a peer receives a PROBE_REPLY for a probe it sent. The
  remote endpoint is the source address of that reply. Its priority is that of
  the candidate kind (section 5.4); an address that is not in the candidate list
  counts as direct IPv4/IPv6.
- After the first working path, wait `PATH_SETTLE` = 300 ms for a
  higher-priority one, then **lock** the best. Each side locks independently;
  roaming (7.5) reconciles any difference. Then stop probing.
- **Mapping keepalive:** while waiting for the reply, the inviter repeats a STUN
  request every 20 s. If its server-reflexive address changes, the invite is
  stale: static mode tells the user to run `invite` again; mailbox mode
  (Phase 4) republishes. After locking, a control or WireGuard packet at least
  every 25 s keeps the mapping alive (WireGuard `persistent_keepalive = 25`
  from Phase 3).
- No working path by the deadline → the plain-English NAT failure message
  (docs/ARCHITECTURE.md).

### 8.5 Probe order with a signal channel (row P2; mailbox mode only)

**Status: in progress, not shipped.** It runs today only behind a
test-only signal (`--test-order-signal`), until the mailbox
(docs/PHASE4.md P2) provides the signal channel. Static-file and text
pairing have no signal channel and keep section 8.4 unchanged.

When the two devices share a signal channel (the mailbox's `go1` slot),
the order of the first probes is no longer left to when a person pastes a
code. **The inviter goes first:**

1. The inviter starts probing (8.4) and posts `go1`. **Causal order: it
   sends its first PROBE, then posts its signal.**
2. The joiner sends no PROBE of its own until it sees `go1` or receives an
   authenticated PROBE from the inviter; then it probes.
3. No working path `ORDER_ATTEMPT` after a side started probing → exit 5,
   with the role-swap suggestion when nothing came back, as in static and
   text pairing.

Every authenticated PROBE is answered at all times, as in 8.4. No message
and no byte on the wire changes; only when each side sends its own probes.

**Parked: the opposite-order retry** (owner, 2026-11-27; kept for whoever
picks it up, code in git history at 69d0131). After a failed first
attempt, both devices pause for `ORDER_QUIET` without probes of their own;
during the pause an incoming PROBE is answered but starts nothing; then
the joiner sends its first PROBE, posts `go2`, and the inviter starts when
it sees `go2`. In the NAT lab it connected the mirror case (the joiner's
network takes early packets) in only 7 of 20 runs, so it is not part of
the protocol. Until a retry is proven, the mirror order relies on the
role-swap suggestion in every pairing mode, and the Phase 4 relay is the
general fix.

### 8.6 Relay (row P3)

A relay (`postqpn relay`, on a server both devices can reach) forwards
datagrams for two peers that find no direct path. It forwards only
WireGuard and control packets, which are already end-to-end encrypted and
authenticated, and it holds no key that could open them. It is not an open
relay: nothing is forwarded without a ticket made with the relay key.

**Relay key and ticket.** The relay creates `K_r` (32 random bytes) on its
first start and prints it once; the relay owner copies it to the devices
that offer this relay. The inviter mints, for its invite's `session_id`:

```
ticket = expiry (u64le, Unix seconds) ‖ HMAC-SHA256(K_r, "postqpn v1 relay" ‖ session_id ‖ expiry)[0..16]
```

with `expiry` = the invite's `expires_at` + `RELAY_TICKET_GRACE`. The
invite carries the relay as a kind 5 candidate and the ticket (flag
`RELAY`, 5.6), so the joiner learns both from the invite. The relay checks
a ticket in constant time; a ticket is a bearer token for one pairing.

**Messages** (type byte `0x5F`, never encrypted, classified as in section 6):

| Message | Direction | Bytes |
|---|---|---|
| `BIND` | peer → relay | `0x5F ‖ 0x01 ‖ session_id 16 ‖ ticket 24 ‖ role 1` (43 B; role 1 inviter, 2 joiner) |
| `BOUND` | relay → peer | `0x5F ‖ 0x02` |
| `DATA` | peer → relay | `0x5F ‖ 0x03 ‖ session_id 16 ‖ role 1 ‖ inner datagram` |

Parsers are strict: exact lengths, a known operation, role 1 or 2, and
`DATA` with a non-empty inner datagram.

**The relay.** A `BIND` whose ticket verifies for that `session_id` and has
not expired records the sender's address for that role and is answered
with `BOUND`; a later valid `BIND` moves the role (roaming). **Anything
else gets no answer at all**: no ticket, a wrong ticket, an expired ticket,
or a session over the limit. A `DATA` is forwarded only if its sender is the
address that bound its own role, the other role is bound, the ticket has
not expired and the caps allow it; the relay then strips the header and
sends the inner datagram, unchanged and unread, to the other role's
address. Limits: at most `RELAY_MAX_SESSIONS` sessions, a session idle
for `RELAY_IDLE` is dropped, and optional per-session byte and rate caps.

**The peers.** A session whose pairing has a relay:

- sends `BIND` when it starts, again every `RELAY_BIND_RETRY` until `BOUND`
  arrives, then every `RELAY_BIND_INTERVAL` (keepalive and roaming); once a
  direct path is locked, it stops, so the relay hears nothing more;
- wraps every datagram it sends to the relay's address (control and
  WireGuard alike) in `DATA` with its `session_id` and role; datagrams the
  relay forwards arrive as ordinary datagrams whose source is the relay;
- probes the relay candidate like any other (8.4). A path through the
  relay has priority 4, the lowest, so a direct path that answers within
  `PATH_SETTLE` wins. The inviter adds its relay to its own probe targets
  (its peer's reply carries no relay).

Everything through the relay is the same end-to-end protocol as on a direct
path: post-quantum pump, WireGuard and control packets are authenticated
by the peers, and the relay can drop or delay them but not read or change
them undetected.

### 8.7 Remembered devices (row P5)

Opt-in on both sides; without it nothing below happens and nothing is
stored. Both devices of a pairing run with `--remember` and set OVERLAY flag
`0x20` (section 9.8). When both flags are set and the path is direct (not
through a relay), each side stores a record once epoch 1 is installed,
deriving from that epoch's WireGuard PSK `wgpsk_1` and the pairing's
`th_0`:

    prk_r  = Extract(salt = "postqpn v1 remember", ikm = wgpsk_1)
    id     = Expand(prk_r, "postqpn v1 remember id"  ‖ th_0, 16)
    K_dev  = Expand(prk_r, "postqpn v1 remember key" ‖ th_0, 32)

The inviter (the server) stores `id`, `K_dev` and the dates. The joiner
(the client) stores `id`, `K_dev`, the server's address with port
`RESUME_PORT`, and whether it wanted the exit. Records are files readable
only by the administrator (root), one per peer.

**Reconnect.** The server runs `postqpn serve`, listening on
`RESUME_PORT`. The client opens a socket (no STUN discovery and no port
mapping: the server answers the address the RESUME arrives from, and the
client offers no candidates), makes a fresh WireGuard key pair and sends,
with `k_r = Expand(Extract("postqpn v1 resume", K_dev),
"postqpn v1 resume aead", 32)` and XChaCha20-Poly1305 with the header as
associated data:

| Message | Layout | Size |
|---|---|---|
| RESUME (client → server, every 1 s for up to 10 s) | `0x5E` ‖ `0x01` ‖ tag 16 ‖ nonce_c 24 ‖ AEAD(time u64 ‖ wg_c 32 ‖ flags 1 = 0) | 99 B |
| RESUMED (server → client) | `0x5E` ‖ `0x02` ‖ nonce_c 24 ‖ nonce_s 24 ‖ AEAD(wg_s 32 ‖ port u16 ‖ flags 1 = 0) | 101 B |

**The tag (2026-11-29; it was the record's `id`).** `tag =
Expand(Extract("postqpn v1 resume", K), "postqpn v1 resume tag", 16)`, where
`K` is the key the RESUME is made with: it changes with every key update,
so an observer of the server's port cannot link a device's reconnections by
a fixed identifier. The record's `id` names the record files and appears in
`postqpn devices` and `forget`; it is never sent. The server finds the
device and the key by the tag among the keys of all its device records
(re-read only when the records' folder changes).

The server accepts a RESUME only if its tag belongs to a current key of a
stored device (the confirmed key or a successor, below), that key opens it,
and `time` is within `SKEW`; anything else gets no answer. It **reports**
only an authentic, fresh RESUME made with a key that has already been
replaced (it keeps the last 8 replaced keys per device for this): that
needs a copy of an old record. A damaged message, a forged body under a
copied tag, or the replay of an old message is not reported. A repeated
RESUME (same `nonce_c`) within 5 minutes gets the same RESUMED.
`port` is the port of the socket the server opened for this session. Both
sides then derive:

    psk_0 = Expand(Extract(salt = "postqpn v1 resume psk", ikm = K_dev),
                   "postqpn v1 resume psk" ‖ nonce_c ‖ nonce_s ‖ wg_c ‖ wg_s, 32)
    th_0  = SHA-256("postqpn v1 resume th" ‖ RESUME ‖ RESUMED)

and run a normal session from section 7 on (the server in the inviter's
role, the client as joiner, the server's session socket as the client's
only candidate, the client's observed address as the server's): probing,
round 0 of the pump at once, the overlay, WireGuard, the exit node if the
server offers it (`postqpn serve --offer-exit`) and the client wanted it.
There is no new safety number: the stored key authenticates both sides.

**Key update (revised 2026-11-29).** When a reconnected session installs
epoch 1, each side computes `K_next = Expand(Extract(salt = K, ikm =
wgpsk_1), "postqpn v1 remember next", 32)` from the key `K` this reconnect
used. Neither side can know that the other has done the same: the two
install half a round trip apart (9.7), and the session may end in between.
So neither drops a key the other may still use:

- **Client.** It keeps its confirmed key and stores `K_next` beside it,
  unconfirmed. The next reconnect sends RESUMEs under `K_next` only for 3 s,
  then alternates with the confirmed key. An answer under `K_next` confirms
  it; an answer under the confirmed key means the server never derived
  `K_next`, which is dropped.
- **Server.** It keeps its confirmed key and every successor that a session
  derived from it (at most 4): a device and a copy of its record may both
  reconnect with the confirmed key and each derive a different successor.
  The first successor that a RESUME uses becomes the confirmed key, and the
  old confirmed key and every other successor are **retired** (the last 8
  are kept, only to recognise and report them, above).

Before this revision the client replaced its key at once and the server
kept a single pending key, so a session lost in that half round trip (when
the client is the pump responder) locked the device out, and a copy of the
record that reconnected first overwrote the device's pending key. Records
written before the revision load with their pending key as a successor.

A copy of an old client record therefore works only until the real device
has reconnected with a newer key; from then on its RESUME is refused and
the server reports it. A copy of the *current* record is indistinguishable
from the device until one of them moves on; whichever then uses a retired
key is refused and reported, so the owner learns that the record was copied.
`postqpn forget` deletes a record on either side. Tests:
`TestRememberLostWindowNoLockout` (session level: the client as R, everything
it sends after its epoch-1 install lost), `TestDeviceThiefCannotLockOutDevice`,
`TestServerRecordFallback`, `TestDeviceMigratesPendingRecord`.

## 9. Post-quantum PSK pump

### 9.1 Shape

Concrete values for rounds 0 and 1 are in sections 14.2 and 14.3.

Four messages. Only I ever retransmits; R answers duplicates from a cache. This
is the packet-loss pattern of the Rosenpass whitepaper ("Dealing with Packet
Loss": the initiator retransmits until it gets a response; the responder never
retransmits and replays a cached confirmation when a duplicate arrives). The
brief proposed three messages; section 15 explains the change.

```mermaid
sequenceDiagram
    participant I as I (lower WG key)
    participant R as R
    Note over I,R: both in epoch n (keys from psk_n)
    I->>R: PUMP_PK  {commit, ek}                 [epoch n, 2 fragments]
    Note right of R: encapsulate → ss_n, psk_{n+1}<br/>keep as pending, cache CT
    R->>I: PUMP_CT  {enc, conf_R}                [epoch n]
    Note left of I: decapsulate, verify conf_R<br/>create next keys (n+1)
    I->>R: PUMP_ACK {nonce_I, conf_I}            [epoch n+1]
    Note right of R: verify reveal + conf_I<br/>INSTALL psk_{n+1}, cache DONE
    R->>I: PUMP_DONE {}                          [epoch n+1]
    Note left of I: INSTALL psk_{n+1}
```

### 9.2 I (initiator) per round

| State | Event | Action |
|---|---|---|
| IDLE(n) | round timer fires (round 0: immediately after the path locks) | generate `sk_e, ek, nonce_I, commit`; send PUMP_PK; → WAIT_CT |
| WAIT_CT | no CT after 1, 2, 4, 8, 8, … s | resend the same PUMP_PK body (new msg_id, new counters) |
| WAIT_CT | first valid PUMP_CT | decapsulate, derive `psk_{n+1}`; verify `conf_R` (failure → fail closed, 9.6); erase `sk_e`; create `next`; send PUMP_ACK under `next`; if n = 0 compute the safety number; → WAIT_DONE |
| WAIT_CT / WAIT_DONE | a *different* PUMP_CT for round n | reject (only the first is ever used, see section 10) |
| WAIT_DONE | the same PUMP_CT again (R answered a retransmitted PK) | ignore; the ACK timer handles retransmission |
| WAIT_DONE | no DONE after 1, 2, 4, 8, 8, … s | resend the same PUMP_ACK body |
| WAIT_DONE | PUMP_DONE, **or any authenticated packet from R under `next`** | **install** `psk_{n+1}`: `prev ← cur`, `cur ← next`; erase `psk_n`, `ss_n`, `nonce_I`; → IDLE(n + 1); schedule the next round at 120 s ± 10 s |

### 9.3 R (responder) per round

| State | Event | Action |
|---|---|---|
| IDLE(n) | first valid PUMP_PK for round n (under `cur` = n) | parse `ek`; encapsulate; derive `psk_{n+1}`, `conf_R`; create `next` (pending, receive-only); cache PUMP_CT; send it; → PENDING(n) |
| PENDING(n) | the same PUMP_PK again (same `commit ‖ ek`) | resend the cached PUMP_CT (never encapsulate twice) |
| PENDING(n) | a *different* PUMP_PK for round n | reject |
| PENDING(n) | PUMP_ACK under `next` | check `H("postqpn v1 commit" ‖ nonce_I) = commit` and `conf_I` (failure → fail closed); **install** `psk_{n+1}` (`prev ← cur`, `cur ← next`); erase `psk_n`, `ss_n`; send PUMP_DONE and cache it; if n = 0 compute the safety number; → IDLE(n + 1) |
| IDLE(n + 1) | the same PUMP_ACK again | resend the cached PUMP_DONE (the cache is dropped at the next PUMP_PK) |
| IDLE(n + 1) | a late PUMP_PK for round n (arrives under `prev`) | ignore |

R never sends anything under `next` before it installs. That is why I may
treat any packet from R under `next` as a PUMP_DONE.

### 9.4 Lost and reordered packets

| What is lost | What happens |
|---|---|
| PUMP_PK (either fragment) | I retransmits the PK; R has no state yet |
| PUMP_CT | I retransmits the PK; R sees a duplicate and resends the cached CT. Same `enc`, so both sides still agree |
| PUMP_ACK | I retransmits the ACK; R installs on the first one that arrives |
| PUMP_DONE | I retransmits the ACK; R (already installed) resends the cached DONE |
| Everything, for minutes | Both stay in their round state; the old WireGuard session ages out; at `PSK_MAX_AGE` both fail closed (9.6) |
| Reordering | Every datagram is authenticated and replay-checked; duplicates at message level are handled by the rules above; `prev` absorbs late packets for 30 s |

### 9.5 Key-switch window

R installs first (on the ACK); I installs about half a round-trip later (on
DONE). Inside that window the peers hold different WireGuard PSKs. If a
WireGuard handshake happens to complete inside it, the initiator of that
handshake cannot open the response and retries after WireGuard's
`REKEY_TIMEOUT` (5 s). Meanwhile **the current WireGuard session keys keep
carrying data** (valid up to `REJECT_AFTER_TIME` = 180 s after their
handshake). In the worst case the user sees one 5-second rekey delay, and no
traffic is dropped. The same window exists in Rosenpass and is stated here
rather than hidden.

### 9.6 Failure and fail-closed rules

- `conf_R`, `conf_I` or the commitment fails to verify → this cannot happen
  without a bug or an attacker who holds the current chain key: send CLOSE
  (reason 2) and tear down. There is no retry with weaker settings.
- **Round 0 has its own deadline, `ROUND0_TIMEOUT` = 30 s** after the path
  locks. Until round 0 completes, both peers are in the visible state
  *"waiting for post-quantum key exchange…"* (never "connected"). If the
  deadline passes, both fail closed with a message that names the
  post-quantum exchange specifically, and says the path itself worked but the
  ~1.2 KB key-exchange packets did not get through. That is the typical
  symptom of a network dropping large UDP packets. Exit code 6. This keeps
  the failure distinguishable from any later WireGuard problem (Phase 3,
  exit code 11).
  **Exception:** if the deadline passes on the *responder* and it never
  received a single authenticated pump packet (not even PUMP_PK's small
  116-byte second fragment, which passes networks that drop large packets),
  the initiator never started. That is a one-way path, not a size problem:
  the responder says so and exits with code 5.
- `cur` older than `PSK_WARN_AGE` (10 min) → `status` and the console warn
  "post-quantum key refresh is stalled".
- `cur` older than `PSK_MAX_AGE` (30 min) → send CLOSE (reason 1), erase, exit
  with code 6 and the message: *"Session ended because the post-quantum key
  couldn't be refreshed for 30 minutes — this is a safety feature. Run
  postqpn invite again to reconnect."* Rosenpass overwrites WireGuard's PSK
  with a random value when no new key arrives in time; tearing down is the
  equivalent here.
- There is no classical-only mode and no path that skips the pump (brief
  rule 5).

### 9.7 WireGuard integration and PSK install timing (Phase 3)

**What "install epoch k" means.** One step of the session event loop, in
this order, with nothing sent in between:

1. Control channel: `prev ← cur`, `cur ← next` (the key set of epoch `k`).
2. WireGuard:
   - for `k = 1` (end of round 0): **create and start** the WireGuard device
     with the peer's public key, `preshared_key = wgpsk_1`, the locked
     endpoint and `persistent_keepalive_interval = 25`. No WireGuard device
     exists before this moment.
   - for `k ≥ 2`: `Device.IpcSet("public_key=<peer hex>\nupdate_only=true\npreshared_key=<hex(wgpsk_k)>\n")`.
3. Erase `psk_{k-1}` and `wgpsk_{k-1}` from PostQPN's memory.

`IpcSet` returns before the next step of the loop. So when a side sends
anything under epoch `k`, its WireGuard already holds `wgpsk_k`.

**When each side installs epoch n + 1.**

| Side | Installs epoch n + 1 exactly when | Never on |
|---|---|---|
| R | it has verified PUMP_ACK(n): commitment and `conf_I`. It installs **before** sending PUMP_DONE | PUMP_PK, its own PUMP_CT, any timer |
| I | it receives PUMP_DONE(n), or any other authenticated packet from R under epoch n + 1 | PUMP_CT (I already knows `psk_{n+1}` then, but only sends PUMP_ACK), its own PUMP_ACK, any timer |

**Why R installs first.** A side may install only when it holds proof that
the other side will reach the same key, so that a lost message can never
strand it alone. R gets that proof from PUMP_ACK: `conf_I` shows I derived
`psk_{n+1}`, and I keeps retransmitting PUMP_ACK until it hears from R. I gets
its proof from PUMP_DONE, which R sends only after installing.

**Timeouts never install anything.** A round that does not complete leaves
both sides on epoch n. If only PUMP_DONE is lost, R stays on n + 1 and I on n
until I's retransmitted PUMP_ACK is answered with the cached PUMP_DONE. Two
timers end the session instead of installing: `ROUND0_TIMEOUT` (30 s, round 0
only) and `PSK_MAX_AGE` (30 min).

**Timeline of a normal round.**

| Step | I: control epoch / WireGuard PSK | R: control epoch / WireGuard PSK |
|---|---|---|
| Start of round n | n / `wgpsk_n` | n / `wgpsk_n` |
| R receives PUMP_PK, sends PUMP_CT | n / `wgpsk_n` | n (next = n + 1 pending) / `wgpsk_n` |
| I receives PUMP_CT, sends PUMP_ACK under n + 1 | n (next = n + 1) / `wgpsk_n` | n / `wgpsk_n` |
| R verifies PUMP_ACK: **installs**, sends PUMP_DONE | n / `wgpsk_n` | **n + 1 / `wgpsk_{n+1}`** (window opens) |
| I receives PUMP_DONE: **installs** | **n + 1 / `wgpsk_{n+1}`** | n + 1 / `wgpsk_{n+1}` (window closed) |

For round 0, "`wgpsk_0`" means "no tunnel yet". Each side's tunnel starts at
its own install of epoch 1 (R first, I about half a round-trip later). The
state-transition vectors in `testdata/vectors/pump-install.json`
(section 14.7) pin these rules, including every lost-message case.

**Who starts the first WireGuard handshake.** Exactly one side: **R**. R's
WireGuard starts with persistent keepalive on, so it sends a handshake
initiation at once. I's WireGuard starts *without* keepalive and only
answers. It turns keepalive on (25 s) once its first handshake has
completed. Each tunnel starts at the later of "epoch 1 installed" and
"overlay agreed" (9.8), so either one may start first; both orders are
handled:

- **R's tunnel first.** R's initiation can reach I before I's tunnel exists.
  I's socket mux therefore **holds early WireGuard datagrams** (below).
- **I's tunnel first.** I must not initiate on its own. wireguard-go starts
  a handshake as soon as it has a packet to send and no session key, so an
  application on I that sends to the peer early (for example a `ping`
  started before the tunnel came up) would make I's initiation cross R's.
  I's tunnel therefore **holds its outgoing packets** (the operating system
  queues them) until I's WireGuard has sent its first handshake response;
  from then on wireguard-go does not initiate for 5 s, and R's confirmation
  arrives within a round trip. If no response is ever sent, the hold ends
  after 10 s. Test: `internal/tunnel` `TestPassiveSideDataBeforeHandshake`
  (first packet 1–3 ms after R starts; 5.2 s without the hold). Found by CI
  under the race detector. An implementation rule, not a wire change.

The early-datagram hold: the mux keeps at most 16 WireGuard datagrams, each
at most 3 s old (unauthenticated until WireGuard checks them as usual), and
hands them to WireGuard once the tunnel is **fully** up. I answers
immediately. "Fully" is
the point: wireguard-go opens its socket before it starts its peers, and it
drops a handshake initiation for a peer that is not running yet
(`device/noise-protocol.go`, `ConsumeMessageInitiation`), so released too
early the held initiation is lost again. The hand-over is atomic: deciding
"hold or deliver" for an arriving datagram and switching to "deliver" (with
the release of the held ones) happen under one lock, so no datagram can be
held after the release and stay stranded (a race found by CI on macOS; an
implementation rule, not a wire change).

Why this matters (found in Phase 3 testing): if both sides send an
initiation at the same moment, each answers the other's. In wireguard-go
that discards its own handshake state, so both replies are rejected, and
nothing flows until WireGuard's 5-second retry. Real interfaces made this
happen at startup on macOS and Windows (first packets 4–5 s late in CI). Two
more measures prevent it:

- PostQPN alone decides when its WireGuard device is up; the interface's own
  up/down events are not passed to wireguard-go, which would otherwise take
  the device down and up and send a second initiation;
- the regression tests `internal/tunnel` `TestStartupGap` and
  `TestStartupInterfaceFlap` require the first packet within 2 s.

**WireGuard inside the window (verified in the pinned wireguard-go).** The
UAPI `preshared_key` line replaces only the handshake's PSK, under the
handshake lock; existing session keypairs are untouched
(`device/uapi.go`). The PSK is read when a handshake response is *created*
(responder) and *consumed* (initiator) (`device/noise-protocol.go`). A
handshake that completes inside the window therefore fails at its initiator,
which retries after `REKEY_TIMEOUT` (5 s), while the current keypair keeps
carrying data (up to `REJECT_AFTER_TIME`, 180 s after its handshake).

**Why WireGuard waits for `psk_1`.** `S` travelled through the user's
messenger. If that messenger's encryption is broken years later, `S` (and so
`psk_0`) leaks, but tunnel data is never protected by `psk_0` alone: `psk_1`
needs a broken ML-KEM-768 as well. This is stricter than the brief ("install
`psk_0` before the first handshake") and costs about one round-trip.

The pump interval matches WireGuard's 120 s rekey, but the two are not
synchronised: each WireGuard handshake uses whatever PSK is installed at that
moment.

### 9.8 Overlay addresses (approved by the owner, 2026-11-23: row 14)

The brief asks for inviter `10.77.0.1/24`, joiner `10.77.0.2/24`, and "pick
another /24 automatically" on a collision. Both sides must pick the *same*
range, but each can only see its own collisions. So the two devices exchange
one small message after round 0, before the tunnel starts, and apply the
same deterministic rule. Given the same local addresses and routes, the
result is always the same.

- **Candidates.** `h = Expand(Extract(salt = "postqpn v1 overlay", ikm = th_1), "postqpn v1 overlay", 32)`
  (with Go's `hkdf.Extract(hash, secret, salt)` argument order: `th_1` is the
  input keying material). Candidate 0 is `10.77.0.0/24`. For `i` = 1…4:
  `10.(64 + h[2i] mod 64).h[2i+1].0/24` (inside 10.64.0.0/10). For `i` = 5…7:
  `172.(16 + h[2i] mod 16).h[2i+1].0/24` (inside 172.16.0.0/12, so a device
  whose whole 10/8 is taken by a corporate VPN still has free candidates).
  The inviter takes host `.1`, the joiner `.2`.
- **IPv6.** The ULA prefix `fd ‖ h[16..20] ‖ 0000::/64` (RFC 4193, 40-bit
  global ID from `h`) is derived and covered by the test vectors, but
  **Phase 3 configures IPv4 only**; the ULA is reserved for a later phase and
  is not checked for collisions.
- **Local collision** (computed once, when the exchange starts). A candidate
  collides on this device when (a) an address on one of its interfaces lies
  inside the candidate, or (b) an IPv4 route **with a prefix length of /8 or
  longer** overlaps it. Shorter routes are catch-alls (default routes;
  full-tunnel VPNs install 0.0.0.0/1 and 128.0.0.0/1), and a more specific
  /24 still routes correctly beside them. Route sources: Linux
  `/proc/net/route`; macOS the routing socket (`NET_RT_DUMP`); Windows
  `route print -4`. If the route table cannot be read, only (a) is used.
- **`--overlay <cidr>`** forces a range: an IPv4 network address with a
  prefix from /8 to /30 that lies **inside RFC 1918 private space**
  (10.0.0.0/8, 172.16.0.0/12 or 192.168.0.0/16), for example
  `10.123.0.0/24`. Inviter `.1`, joiner `.2`. A forced range is used even if
  it collides on the device that forced it (the user asked for it
  explicitly). The private-space rule applies to the peer's forced range
  too, and is the reason it exists: a public range sits behind the default
  route, which the collision check ignores, so without the rule a peer could
  force `1.1.1.0/30` (making itself `1.1.1.1`, a public DNS resolver, for
  this device) or black-hole a public /8.
- **Message `0x59 OVERLAY`** (cur epoch, only after round 0), body 8 bytes:

  | Offset | Size | Field |
  |---|---|---|
  | 0 | 1 | collision bitmap: bit `i` set means candidate `i` collides on the sender |
  | 1 | 1 | flags: `0x01` forced (`--overlay` given), `0x02` have-yours (the sender has received the receiver's OVERLAY), `0x04` no-tunnel (the sender runs with `--no-tunnel`), `0x08` exit offered (`--offer-exit`, row P4), `0x10` exit wanted (row P4), `0x20` remember (`--remember`, row P5: the pairing is stored when both set it, section 8.7); other bits must be 0. A side sets `0x20` only with `--remember`, so sessions without it are unchanged. **Exit node:** a side that sent `0x10` and received `0x08` is the exit client: its WireGuard accepts `0.0.0.0/0` from the peer and its system routes all IPv4 into the tunnel (DNS too where the system lets it be set per interface; IPv6 is kept off the underlying network); a side that sent `0x08` and received `0x10` is the exit server: IPv4 forwarding and masquerading of the overlay range out of its own address, undone when the session ends. Otherwise no exit |
  | 2 | 4 | forced IPv4 network address (zero unless flag `0x01`) |
  | 6 | 1 | forced prefix length, 8–30 (zero unless flag `0x01`) |
  | 7 | 1 | zero |

  The parser rejects unknown flags, a non-zero last byte, forced fields
  without the flag, and a forced range that fails the `--overlay` rules. A
  rejected OVERLAY is dropped like any invalid packet.
- **Exchange.** Each side sends OVERLAY as soon as round 0 completes, and
  then every 1 s until the peer's OVERLAY with the have-yours flag arrives.
  A side answers a received OVERLAY when the peer does not have its OVERLAY
  yet (no have-yours flag) or when it has not yet told the peer that it has
  the peer's. Without loss the exchange ends after three messages.
- **Choice** (both sides compute it from the two bodies; the rule is
  symmetric):
  1. If either side has the no-tunnel flag, there is no tunnel. A side that
     wanted a tunnel ends the session with "the other device runs without a
     tunnel" (exit 11) and sends CLOSE reason 4 (the other side then ends
     with exit 7). Two no-tunnel sides continue
     without a tunnel (Phase 2 behaviour).
  2. Both forced and different → "the two devices were given different
     --overlay ranges" (exit 11).
  3. One or both forced (equal) → that range. The device that did *not* force
     it checks it against its own collisions and ends with exit 11 if it is in
     use there.
  4. Otherwise the lowest candidate whose bit is clear in **both** bitmaps.
     None → "No free private address range for the tunnel" (exit 11), with a
     suggestion to use `--overlay` on both devices.
- **Timeout.** A side that wants a tunnel and has no agreement 10 s after
  starting the exchange ends with exit 11.
- **Feedback.** Each side prints the agreed range and, if it is not
  candidate 0, why: `✔ Using overlay 10.83.6.1/24 (10.77.0.0/24 was in use
  on this machine).` (or `…on the other device`, `chosen with --overlay on
  this machine`, `…on the other device`). `postqpn status` shows the same
  in its `Overlay:` line.
- **Order.** The WireGuard device is created at the later of "epoch 1
  installed" and "overlay agreed". The PSK timing above is unchanged.

## 10. Safety number

After round 0, both screens show a 6-digit number for the users to compare by
phone:

```
sn  = u64le( Expand( Extract(salt = "postqpn v1 sas", ikm = th_1 ‖ nonce_I), "postqpn v1 sas", 8 ) ) mod 1 000 000
```

Shown as two groups of three digits with leading zeros, e.g. `042 917`. `th_1`
chains `th_0`, so the number covers both WireGuard keys, both candidate lists,
`ek`, `enc` and the commitment. I can compute it after PUMP_CT, R after
PUMP_ACK. Both display it when the round completes.

**Why commit and reveal (added to the brief's design).** A safety number
computed only from the transcript can be ground by a man-in-the-middle who
holds the invite link: as R it can try ~10⁶ encapsulations (a few seconds of
CPU) until its two sessions show the same number. Here, I commits to `nonce_I`
before seeing `enc` and reveals it only afterwards, so:

- an attacker playing **R** chooses `enc` without knowing `nonce_I`;
- an attacker playing **I** is bound to `nonce_I` and `ek` before the honest
  R's random `enc` exists;
- each side accepts **only one** PK (R) or CT (I) per round (9.2, 9.3), so the
  attacker cannot ask for several encapsulations and pick one.

A MITM's two sessions therefore match with probability 10⁻⁶ per pairing
attempt, and each new attempt needs a new, human-visible invite.

## 11. Teardown and erasure

- `postqpn down`, Ctrl+C, or a fail-closed rule: send CLOSE three times, 100 ms
  apart (no acknowledgement), then erase. Reasons: 0 user request, 1 PSK too
  old, 2 protocol failure, 3 shutting down, 4 tunnel failed (the device
  could not start its tunnel or agree on an overlay range, section 9.8; part
  of row 14).
- A receiver of an authenticated CLOSE tears down and tells the user why:
  reason 1 "…because the post-quantum key couldn't be refreshed for 30
  minutes", reason 2 "…because the post-quantum key exchange failed on its
  side", reason 4 "Your peer stopped the session because its tunnel could
  not start." (exit 7), otherwise "Your peer ended the session." Only
  someone with the keys can send CLOSE.
- `postqpn down` reaches the running session through the local status socket
  (a Unix-domain socket in a per-user directory with mode 0700; on Windows
  that directory is under `%LocalAppData%`). It is local only and never on
  the wire. The session sends CLOSE reason 0, erases its keys and closes the
  tunnel.
- Erasure is best effort, as Go allows. Byte slices holding `S`, chain keys,
  `ss_n` and nonces are overwritten with `clear()` as soon as they are no
  longer needed. The X-Wing private key inside `crypto/hpke` is opaque and can
  only be dropped for the garbage collector. The GC may already have copied
  any value. `runtime/secret` (experimental, Linux amd64/arm64 only) may be
  offered in Phase 3 behind a build flag. docs/THREAT_MODEL.md states the
  residual risk.

## 12. Versioning

- Bundles carry an explicit version byte. Anything other than `0x01` is
  rejected with a message to update PostQPN.
- Control packets carry no version field. The version is bound into every key
  label (`"postqpn v1 …"`), so a peer speaking another version simply fails
  authentication. A future version uses new labels and, if needed, a new type
  range.
- There is no negotiation, no fallback and no downgrade path.

## 13. Constants

| Name | Value |
|---|---|
| Pairing secret | 32 B |
| Invite lifetime (default / maximum) | 600 s / 3600 s |
| Clock-skew tolerance `SKEW` | 120 s |
| Maximum control datagram | 1200 B |
| Replay window | 2048 packets |
| Fragments per message / messages in reassembly / reassembly timeout | 4 / 4 / 5 s |
| Probe burst | every 150 ms for 15 s |
| Probe slow phase | every 2 s |
| Inviter probe deadline after reply | 60 s |
| `ORDER_ATTEMPT` (mailbox mode, section 8.5) | 30 s (`ORDER_QUIET` 60 s belongs to the parked retry) |
| `PATH_SETTLE` | 300 ms |
| `RELAY_BIND_RETRY` / `RELAY_BIND_INTERVAL` (8.6) | 1 s until `BOUND` / 25 s |
| `RELAY_TICKET_GRACE` (ticket validity after the invite expires) | 24 h |
| `RELAY_IDLE` / `RELAY_MAX_SESSIONS` (relay defaults) | 5 min / 64 |
| `RESUME_PORT` (8.7, `postqpn serve`) | UDP 51900 |
| RESUME retransmission / give up (8.7) | every 1 s / after 10 s |
| STUN retransmissions | 0, 0.5, 1.5, 3.5 s; give up at 7.5 s |
| STUN mapping refresh while waiting | 20 s |
| Keepalive after lock | 25 s |
| Pump interval | 120 s ± 10 s uniform jitter |
| Pump retransmission | 1, 2, 4, 8 s, then every 8 s |
| `PREV_GRACE` | 30 s |
| `ROUND0_TIMEOUT` (after the path locks) | 30 s |
| `PSK_WARN_AGE` / `PSK_MAX_AGE` | 600 s / 1800 s |
| Peer silence, inviter: warning / session end (session level, not on the wire; 60 s end until 2026-11-29) | 60 s / 1800 s, wall clock |
| Peer silence, joiner: session end after this long without anything heard **while the joiner ran** (ticks closer than 2 s, Android app 12 s; its own sleep, and time without any network where the platform reports it, do not count) | 60 s; Android app 45 s, or 12 s after a check (network changed, screen on, app opened) |
| Ping interval: first 30 answers (Android app: 5) and during a check / idle (since 2026-12-30) / inviter, while the peer is silent | 1 s / 25 s / 25 s |
| CLOSE repetitions | 3, 100 ms apart |
| OVERLAY resend / agreement timeout | every 1 s / 10 s after round 0 |
| Overlay candidates | 8 IPv4 /24s (section 9.8) |
| Early WireGuard datagrams held before the device exists | at most 16, each at most 3 s |
| Send counter limit | 2⁶⁰ |

## 14. Test vectors

Committed in `testdata/vectors/` and checked by every `go test ./...`:

| File | Contents | Checked by |
|---|---|---|
| `pqkex.json` | Pairing keys, `th_0`, `psk_0`, epoch keys, pump rounds 0 and 1 with every intermediate value, safety number | `internal/pqkex`: `TestVectors`, `TestVectorPumpResponderMatchesSpec` (drives a real responder `Pump` with the vector's PUMP_PK); `tools/vectorcheck.py` |
| `bundle.json` | Invite and reply frames, text forms, file name, link, and 18 negative vectors (one per validation rule) | `internal/bundle`: `TestVectors`; `tools/vectorcheck.py` (encodings) |
| `ctrl.json` | 7 control packets, including a two-fragment PUMP_PK and an epoch-1 packet; 2 replay-window sequences whose expectations were computed by hand from section 7.3 | `internal/ctrl`: `TestVectors`, `TestReplayVectors`; `tools/vectorcheck.py` (headers, lengths) |
| `stun-rfc5769.json` | The RFC 5769 sample responses (third-party vectors, extracted byte for byte from the RFC text) | `internal/stun`: `TestRFC5769` |
| `pump-install.json` | PSK install timing (section 9.7): 9 scenarios of state transitions, including every lost-message case, written **by hand from the specification** | `internal/pqkex`: `TestInstallTimingVectors` (drives a real initiator and responder through each script) |
| `overlay.json` | Overlay candidates and ULA from `th_1`, and 9 selection cases with OVERLAY bodies (section 9.8) | `internal/overlay`: `TestVectors`; `tools/vectorcheck.py` (recomputes everything) |

**How they were made.** Fixed, obviously fake inputs (the pairing secret is
the bytes `00 01 … 1f`); X-Wing key pairs from `KEM.DeriveKeyPair`; the one
encapsulation per round under `testing/cryptotest.SetGlobalRandom`.
Regenerating with `go test ./internal/pqkex -run TestGenerateVectors -update`
reproduces every file byte for byte (checked).

**Independent check.** `tools/vectorcheck.py` uses only Python's standard
library and recomputes every SHA-256, HMAC and HKDF value directly from the
formulas in this document. It shares no code with the Go implementation. It
takes `ss_n` and the AEAD outputs from the files, because Python's standard
library has neither ML-KEM nor ChaCha20-Poly1305. Those come from Go's
`crypto/hpke` (tested upstream against the draft's X-Wing vectors) and
`golang.org/x/crypto`.

Key values below are rendered from the files by `tools/vectors_md.py`, not
copied by hand.

### 14.1 Key schedule and pairing (`pqkex.json`)

| Value | Hex |
|---|---|
| `secret` | `000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f` |
| `prk_p` | `4788f5fd44699460b1c6f6f09be342e854065723859e8b38c31f418a77e7a87b` |
| `k_a2b` | `f31d2b9519b13dd4accd1cd9b18b236b12cd55d8902a2602724fdc8ca456c741` |
| `k_b2a` | `261cdfb7d1f5af19afd35b74d3c4b2e24e09dad8094a2adca159b9fbf790fe46` |
| `invite_pt` | 512 bytes, SHA-256 `de13d213e2ce6b21c449aff617098d4be324b790d9849d96dfac6c1b6df81eea` |
| `reply_pt` | 224 bytes, SHA-256 `028a05da99cef71f70a45f7ab76d11037eafdc9950644e4131cf75b91b29d6fc` |
| `th_0` | `c26d0e50e827e9fe8a247e5ec0551f01f39ee988a4f4db8fdbf3c5a7e35ab755` |
| `psk_0` | `00c1af178e9ac194b7aef6afe97cb9d821372094068cbb12b114d7f312ead706` |
| `kc_i2r (epoch 0)` | `a6d33b036e3892bab9962e94c77075f365fb6583acd09e9478ee6a48ba8750b0` |
| `kc_r2i (epoch 0)` | `628915967a76ced86ccef58f622a8f287e99f25bb2110a0f2a5d0258bd85af5f` |
| `kconf (epoch 0)` | `5d7526657f427727dcddaaa0e154f3ebe17b55165517bb2df99df9b622a26167` |
| `wgpsk (epoch 0)` | `ac4527c3f4e097971be77ca5a8ce39e9aeeaf00f96f2ac2a7c4d3ba39c1d3ebc` |

### 14.2 Pump round 0 (`pqkex.json`, rounds[0])

| Value | Hex |
|---|---|
| `xwing_ikm` | `2d1f321073514e831b4f86416215f41113caa76aae19ed116fb29829f9b94b4a` |
| `ek` | 1216 bytes, SHA-256 `574c89c6488792dcf545358ece87b530a374f0290c91a6fabd8baf17eb54bcc7` |
| `nonce_i` | `8f4239cb7876168ceeccfd3f92b7a7e10c2f994dc1433ba437acee1bd3ba6b0d` |
| `commit` | `0229f72b5d7a25e54fd7d0dfd6a7ea3cd26942044667f4c36cbf66b56ab8a82f` |
| `hpke_info` | 55 bytes, SHA-256 `11c8a3546ab353563fdc9e310d6dd300bc04990f28fec20163c8f426667e434c` |
| `enc` | 1120 bytes, SHA-256 `b5a60384335fa1b98f73e2fc5db85db1358b5725c889a49ba7fb08834c6cf03a` |
| `ss_n` | `55beeb12a150c9834888e7023b6fdfad6cd804c228e760f618ee41f5546e3af8` |
| `th_next` | `426ee188bf230a59d31ab6a4adb12ed26d35c42f1788b577fc17dd328522c43a` |
| `psk_next` | `f9e2634257ba95e298941af7793f8cfd3238af347c10eac3b1f51cb96a194f87` |
| `conf_r` | `e96deb14502deb4240d76a780c178b39dfc0aa062bb7ced8fdddba1ccc13fd3b` |
| `conf_i` | `97f6e4318507c61bd71a35274d8386f6ba8e8ef8371ac1f8b4c6365ec90f1b6f` |
| `safety number` | `740 819  (value 740819)` |

### 14.3 Pump round 1 (`pqkex.json`, rounds[1])

| Value | Hex |
|---|---|
| `xwing_ikm` | `a34ed6302d9885328c91dec21f1a53c3f6c72fd698828b1e0c1df47264590e96` |
| `ek` | 1216 bytes, SHA-256 `c1b4eacc679e8cfb49fcbc17d3f05fffcadfd2268a7b4eee5a8d190c5f693a2c` |
| `nonce_i` | `ccfe3363a64e93ddbfcd295ed3dad3774ec9b286d3a8d06b17af7e0270170f13` |
| `commit` | `ca050a6e736b63fb6bc156b10ba7a0444d7bacbb40b2d9122cbd3e3cfe3dafcc` |
| `hpke_info` | 55 bytes, SHA-256 `1bbeca96cfcdfcc01a813e9514ad6a98b2a0840ac224acd907a2730685499c5e` |
| `enc` | 1120 bytes, SHA-256 `a04da07354cc9e1849605b41e3f8e26112c9d1e208dcdbd4abebfd53dc60dbab` |
| `ss_n` | `f351f06c6782182641a9ccb801ac77821e55dcc3c1b622afe824568725c5aee9` |
| `th_next` | `c7a8e5792e3fd5c6245688cdeecf9537abd2d84a1f4bce1bac9a669fe8ee20e7` |
| `psk_next` | `cdcd9f649afd81b5e91218d7a3e2aab45e405ebb63c3c3adea9d77397a22094a` |
| `conf_r` | `57fb0e477ba93f37d148b424b03322eadce017958a2facde691c8e02f6557a3c` |
| `conf_i` | `b52353efda03dc6711354da6aff3d28e4daaf4bd72c2d27add7be15686ac4a5c` |

### 14.4 Bundles (`bundle.json`)

| Value | Content |
|---|---|
| `secret (text)` | `AAAQEAYEAUDAOCAJBIFQYDIOB4IBCEQTCQKRMFYYDENBWHA5DYPQ` |
| `invite frame` | 558 bytes, SHA-256 `d67e390cebcc5f4a03c6a6dd703771c548a9d18d6065559aab92aed8a06ebfaa` |
| `reply frame` | 270 bytes, SHA-256 `0fd081929c7a98a290001c319fd6288db78cc6acc97d07ef2cdeac95551373e6` |
| `invite text (first 40 chars)` | `PQN1-UFFOMQEBwMHCw8TFxsfIycrLzM3Oz9DR0tP…` |
| `reply code (first 40 chars)` | `PQR1-UFFOMQEC4OHi4-Tl5ufo6err7O3u7_Dx8vP…` |
| `file name` | `invite-eercgjbfey.pqn` |
| `link` | `https://example.com/pq/invite-eercgjbfey.pqn#k=AAAQEAYEAUDAOCAJBIFQYDIOB4IBCEQTCQKRMFYYDENBWHA5DYPQ` |

Negative vectors: 18 frames, each breaking one rule of section 5.7 (tampered ciphertext → `ErrDecrypt`; unknown version → `ErrVersion`; bad magic → `ErrFormat`; truncated frame → `ErrFormat`; reply offered as invite → `ErrKind`; non-zero padding → `ErrInvalid`; nine candidates → `ErrInvalid`; unknown NAT hint → `ErrInvalid`; mailbox flag (Phase 4) → `ErrUnsupported`; reserved flag bit → `ErrInvalid`; wrong role byte → `ErrInvalid`; loopback candidate → `ErrInvalid`; invite expired → `ErrExpired`; invite from the future → `ErrNotYetValid`; reply for another invite → `ErrSession`; reply reuses the inviter's key → `ErrInvalid`; invite offered as reply → `ErrKind`; reply under the invite key → `ErrDecrypt`).

### 14.5 Control packets (`ctrl.json`)

| Packet | Sender, epoch, counter | Datagram(s) |
|---|---|---|
| probe | initiator, 0, 0 | `500000000000000000000000dd5e4f4abf6dfde35d07a13e09f8debbe1d41d2da035e49d1b` |
| probe reply | responder, 0, 0 | `51000000000000000000000091fc5d5639fe53831695b758c7da430fbae6bad45d416ec166428fcf24c18ff6565450699ff21d174bc769` |
| ping | initiator, 0, 7 | `560000000700000000000000b296b6bee77115f86381cfb78fc47a9de17935faf518775497e6f39d2894170bf86901742bcf02` |
| pong | responder, 0, 3 | `57000000030000000000000053974942ef93bcf148c5ae5001a7d6c821eb27f474fe41edfda200766e5b610c92d3d761355a0e` |
| pump pk, two fragments | initiator, 0, 5 | 1200 B, SHA-256 `a9498ca6d4931f96…`; 116 B, SHA-256 `f47952a70ddd3a55…` |
| pump done under epoch 1 | responder, 1, 0 | `55000100000000000000000084aecc903707409270455c3d8d35874e` |
| close | responder, 1, 1 | `580001000100000000000000387d9ed5a09cd2704568a8fe5ed3c3e548` |

Replay window, "window edges and limit" (✓ accepted, ✗ rejected): 0✓, 0✗, 1✓, 2047✓, 2048✓, 0✗, 1✗, 2✓, 3000✓, 952✗, 953✓, 2999✓, 3000✗, 1152921504606846975✓, 1152921504606846976✗

Replay window, "reordering inside the window" (✓ accepted, ✗ rejected): 100✓, 50✓, 99✓, 101✓, 50✗, 2147✓, 99✗, 100✗

### 14.6 STUN (`stun-rfc5769.json`)

RFC 5769 sections 2.2 and 2.3, extracted byte for byte (RFC text SHA-256 `d1c053153cae0e977044439b1fe1cfb5a5255fbe33050f58f9d80772542982ab`):
- RFC 5769 2.2 IPv4: mapped address `192.0.2.1:32853`
- RFC 5769 2.3 IPv6: mapped address `[2001:db8:1234:5678:11:2233:4455:6677]:32853`

### 14.7 PSK install timing (`pump-install.json`)

State transitions, not bytes. Each step gives both sides' pump state and the
epoch they have installed (control keys and WireGuard PSK) after the event.
Example, the normal round 0:

| Event | Initiator | Responder | Sent |
|---|---|---|---|
| I starts the round | wait-ct / 0 | idle / 0 | PK |
| PK delivered | wait-ct / 0 | pending / 0 | CT |
| CT delivered | wait-done / 0 | pending / 0 | ACK |
| ACK delivered | wait-done / 0 | **idle / 1** | DONE |
| DONE delivered | **idle / 1** | idle / 1 | — |

The other eight scenarios cover a lost PK, CT, ACK or DONE, DONE replaced by
any later packet from R, total loss (no install ever happens on a timer),
late duplicates, and two consecutive rounds.

### 14.8 Overlay selection (`overlay.json`)

Input `th_1` is `pqkex.json` rounds[0].th_next:
`426ee188bf230a59d31ab6a4adb12ed26d35c42f1788b577fc17dd328522c43a`.

| Output | Value |
|---|---|
| Candidates 0–7 | `10.77.0.0/24`, `10.83.6.0/24`, `10.111.47.0/24`, `10.68.89.0/24`, `10.122.68.0/24`, `172.18.41.0/24`, `172.31.84.0/24`, `172.21.35.0/24` |
| ULA (derived, not configured in Phase 3) | `fd54:5d1b:65d6::/64` |

Nine cases give two OVERLAY bodies (hex) and the range both peers must
choose, or the error:

| Case | A's body | B's body | Result |
|---|---|---|---|
| nothing in use | `0000000000000000` | `0002000000000000` | `10.77.0.0/24` |
| 10.77.0.0/24 in A's route table | `0100000000000000` | `0000000000000000` | `10.83.6.0/24` |
| candidates 0–2 used on A, 3 on B | `0700000000000000` | `0800000000000000` | `10.122.68.0/24` |
| all 10.x candidates used (VPN on 10/8) | `1f00000000000000` | `0000000000000000` | `172.18.41.0/24` |
| `--overlay 10.99.0.0/24` on A | `01010a6300001800` | `0200000000000000` | `10.99.0.0/24` |
| the same `--overlay` on both | `00010a6300001800` | `00010a6300001800` | `10.99.0.0/24` |
| different `--overlay` ranges | `00010a6300001800` | `00010a6200001800` | error: different ranges |
| every candidate in use | `f000000000000000` | `0f00000000000000` | error: no free range |
| B runs without a tunnel | `0000000000000000` | `0004000000000000` | error: no tunnel on the other device |

`tools/vectorcheck.py` recomputes the candidates, the ULA and every case
with the Python standard library only.

## 15. Changes from the brief (all approved by the owner, 2026-11-23)

Conditions attached to the approval of #3: the waiting state must be visible
in the CLI and in `status`, and a failed round 0 must produce its own
plain-English error (section 9.6; docs/ARCHITECTURE.md section 7).

| # | Brief | This draft | Why |
|---|---|---|---|
| 1 | 3-message pump `PK → CT+confirm → ACK` | **4 messages** `PK → CT → ACK → DONE`; only I retransmits | Same pattern as Rosenpass. With three messages, R must also retransmit, and if the ACK is lost R can install via an "implicit ack" yet never receive the safety-number reveal. Four messages give one retransmitter, a deterministic safety number on both sides, and simpler state machines. Cost: one 28-byte packet per 2 minutes |
| 2 | Safety number "derived from the transcript hash" | Transcript **plus commit–reveal** of `nonce_I`, and only one PK/CT accepted per round | Stops a MITM from grinding a matching 6-digit number (section 10) |
| 3 | "Install `psk_0` before the first handshake" | WireGuard starts only after **`psk_1`** exists; `psk_0` keys only the control channel | Tunnel data never depends on the messenger staying unbroken (9.7) |
| 4 | `psk_0 = HKDF(S, "psk 0")` | `psk_0` also binds the pairing transcript `th_0` | Both peers must have seen exactly the same keys and candidates |
| 5 | `psk_n` installed in WireGuard and used for control keys | `psk_n` is a chain key; WireGuard gets `wgpsk_n`, control gets `kc_*` | Key separation between WireGuard's and our key schedules |
| 6 | STUN test: top bits `00` + cookie | Narrowed to Binding success and error types | STUN and WireGuard can never collide (section 6) |
| 7 | Reply code ~300 characters | 365 characters | 8 IPv6 candidates plus the fixed fields need a 224-byte plaintext |
| 8 | 6-character file name | 10 characters (50 bits) | Harder to enumerate on the host |
| 9 | — | Fail closed after 30 min without a completed pump round | Mirrors Rosenpass's key timeout. **The number is the owner's call** |
| 10 | — | Integers little-endian throughout | Same as WireGuard; one rule |
| 11 | Brief's layout | New package `internal/session` (event loop for one session) | Keeps `main` thin; hosts the Phase 4 daemon |

**Added during Phase 2 (approved by the owner, 2026-11-23):**

| # | Brief | This draft | Why |
|---|---|---|---|
| 12 | "First candidate pair with an authenticated probe/response in both directions wins" | Plus an ICE-style **triggered check** (section 8.4; RFC 8445 section 7.3.1.4, "Triggered Checks". RFC 7675 is ICE *consent freshness* and is not used) | Found while predicting the NAT lab results: with one public and one symmetric-NAT peer, the public side never got a PROBE_REPLY, and if it was the pump initiator round 0 never started. The other side then wrongly reported a post-quantum failure. Reproduced in a test (fails without the change, passes with it) |
| 13 | — | Round-0 diagnosis: a responder that never saw any pump packet reports a **one-way path** (exit 5), not a large-packet problem (exit 6); CLOSE reasons are shown to the peer | Keeps the "waiting for post-quantum" failure path accurate, which the owner made a condition of approving #3 |

**Added during Phase 3 (approved by the owner, 2026-11-23, with conditions):**

| # | Brief | This draft | Why |
|---|---|---|---|
| 14 | "inviter 10.77.0.1/24, joiner 10.77.0.2/24 … pick another /24 automatically" | Section 9.8: 8 candidate /24s derived from `th_1` (10.77.0.0/24, four in 10.64/10, three in 172.16/12); an 8-byte `0x59 OVERLAY` message after round 0 (collision bitmap, flags, optional forced range); a deterministic, symmetric choice; `--overlay <cidr>` to force a range (RFC 1918 private space only, on both sides; added before the review version, see the note below); CLOSE reason 4 so the peer stops at once when a tunnel cannot start | Each side sees only its own collisions, so picking "another /24" needs a tiny exchange. Owner's conditions, all met: deterministic for the same local routes; checks interface addresses *and* the route table; logged (`✔ Using overlay …`); shown in `status`; `--overlay` documented in docs/TESTING.md; a clear error when no range is free; a test with a fake route table containing 10.77.0.0/24 in which both peers pick the same next range (`TestOverlayFakeRouteTableTwoPeersAgree`) |

**Note on row 14 (2026-11-24, before the review version was sent):** while
row 14 was being finished, Claude found that a forced range could be
*public*, letting a paired peer route public addresses into the tunnel
(section 9.8). Forced ranges, the user's own and the peer's, are now
limited to RFC 1918 private space; the peer's OVERLAY with a public forced
range is rejected as malformed (`TestPeerCannotForcePublicRange`). This
narrows row 14 and adds no row. It is reported to the owner, who can revert
it.

**The protocol is frozen after row 14** (owner, 2026-11-23). A further row
needs a test that forces it, the owner's approval, and a note to the
reviewer.

**Phase 4 rows.** They keep their docs/PHASE4.md names (P1 to P4, approved
by the owner on 2026-11-26) and enter this table as they are built. The
number 15 is not reused: it was the pre-contact TTL row, reverted on
2026-11-26.

| # | Before | Change | Why |
|---|---|---|---|
| P2 (part 1, probe order) | Section 8.4 only: the joiner probes from the start, so the order depends on when a person pastes the reply | Section 8.5, mailbox mode only: **the inviter goes first; causal order: it sends its first PROBE, then posts `go1`**; the joiner waits for `go1` or the inviter's PROBE. One attempt of `ORDER_ATTEMPT`; exit 5 with the role-swap suggestion when nothing came back, as in static and text pairing. The opposite-order retry is **parked** (2026-11-27; design kept in 8.5). No wire-format change | T1: some networks mishandle the joiner's early probes, so the order decides (docs/TESTING.md section 5). NAT lab: the T1 order connected 20 of 20 runs with the inviter-first, causal order (on 69d0131, whose first attempt is the one kept; the `natlab-order` gate repeats it on every push). The retry connected the mirror case in only 7 of 20 runs even with the causal order, so the owner parked it; the relay (P3) is the general fix. **In progress, not shipped:** behind a test-only signal until the mailbox exists |
| P3 (relay) | Kind 5 (relay) candidates reserved and skipped; no relay | Section 8.6: `postqpn relay`; ticket = expiry ‖ HMAC-SHA256(K_r, "postqpn v1 relay" ‖ session_id ‖ expiry)[0..16]; invite flag `RELAY` (5.6) with one relay candidate and the ticket after the candidates; messages `0x5F` BIND / BOUND / DATA; the relay answers only a valid BIND and forwards DATA unchanged between the two bound roles; peers wrap what they send to the relay in DATA and probe the relay candidate at priority 4. Section 6: `0x5F` datagrams from 2 bytes are classified as control (2026-11-27: the approved design assumed the 28-byte control minimum let BOUND through; it does not). Peers repeat BIND every 1 s until BOUND (a refinement of the design's 25 s, so that a lost first BIND costs one second) | Pairs that find no direct path (two hard NATs; the T1 and mirror orders) still connect. Approved as P3 (owner, 2026-11-26, PHASE4.md D2: the relay cannot decrypt, tickets bound to the pairing, refusal of no, wrong and expired tickets tested; D3: the key is printed once). Tests: `internal/relay` (no / wrong / expired ticket refused with no answer, FuzzRelay), `TestRelayPathConnects`, `TestRelayWrongTicketNoPath`, NAT lab `hard:hard` and the T1 topology through the relay (CI gate) |
| P4 (exit node) | No exit: each device's tunnel carries only the overlay range | Section 9.8: OVERLAY flags `0x08` (exit offered) and `0x10` (exit wanted); the exit is on only when one side offers and the other wants. Exit server (Linux, `--offer-exit` with the legal warning): forwarding, masquerading and TCP MSS clamping for the overlay range, undone at the end. Exit client (the Android app; Windows, Linux and macOS with `--exit-via-peer`): all IPv4 into the tunnel, DNS too where the system lets it be set per interface, IPv6 kept off the underlying network, the tunnel's own packets outside the tunnel; WireGuard accepts `0.0.0.0/0` from the exit. No change to any other message | Owner: the phone should act like a proper VPN through the VPS (2026-11-28). Approved as P4 (owner, 2026-11-26, D2: both sides opt in, the legal warning at consent and in docs/RELAY.md; D4: Linux exit first). Tests: `TestExitNode`, `TestExitWantedNotOffered`, overlay flag round trip. Desktop exit clients built 2026-11-28 (no wire change; `TestExitClientDesktop`, `TestRealExitClient` on six systems, the NAT lab's exit cell) |
| P5 (remembered devices) | Every connection needs a new pairing; nothing is stored | Section 8.7: OVERLAY flag `0x20` (both sides opt in with `--remember`); records `id` and `K_dev` derived from epoch 1; `postqpn serve` on `RESUME_PORT`; RESUME / RESUMED (`0x5E`) sealed with a key from `K_dev`; the resumed session's `psk_0` from `K_dev`, both nonces and both fresh WireGuard keys; key update after each reconnect with a pending key on the server; silence for anything not from a stored device. Without `--remember` nothing changes | Owner (2026-11-28): keep the one-time pairing as the default, more secure; storing only if the server enabled it and the device opted in; flag name `--remember`. Tests: `TestResumeRoundTrip`, `TestResumeRejects`, `TestDeviceRatchet`, `TestStore`, `TestRememberNeedsBoth`, `TestRememberReconnect` (two reconnects, the key changes each time, an old copy refused), `TestCLIRemember`, the NAT lab's remember cell |

## 16. Open questions (no external review planned; kept for any future reader)

1. Is the HPKE exporter (base mode, ExportOnly AEAD, `info` binding `th_n`)
   an acceptable way to take the pump secret from X-Wing, versus the raw KEM
   shared secret?
2. Is using `psk_n` directly as an HKDF-Expand PRK (no extra Extract)
   acceptable?
3. Is the commit–reveal argument in section 10 complete for a MITM that holds
   `S`?
4. Key-switch window (9.5): is the 5-second WireGuard retry acceptable, or should
   I hold back WireGuard handshakes until DONE?
5. Should `PSK_MAX_AGE` be shorter (forward secrecy) or longer (flaky networks)?
6. Clock skew of ±120 s: too strict for phones, too loose for anything?
7. PSK install timing (section 9.7): R installs on a verified PUMP_ACK, I on
   PUMP_DONE or any later packet from R. Is "install only with proof that
   the peer will reach the same key" the right invariant, and does anything
   in wireguard-go's handshake timing break it?
8. Overlay addresses (section 9.8): is deriving the candidate subnets from
   `th_1` sound, given that `th_1` is not secret? Is there any way for one
   peer to steer the other into a colliding range (it can only set its own
   bitmap bits and a forced range, which the other side checks)?
9. Triggered checks (section 8.4, row 12): with probes authenticated under
   `psk_0`-derived keys, is adding the source of any authenticated PROBE as
   a probe target (at most 8) safe against an on-path attacker who rewrites
   source addresses?

## 17. References

- WireGuard: J. A. Donenfeld, "WireGuard: Next Generation Kernel Network Tunnel"
  (whitepaper); wireguard-go `conn`, `device` (UAPI `preshared_key`).
- Rosenpass whitepaper (`papers/whitepaper.md` in github.com/rosenpass/rosenpass):
  "Dealing with Packet Loss", "Protocol Roles", the WireGuard PSK extension,
  and the OSK timeout.
- A. Hülsing et al., "Post-Quantum WireGuard" (IEEE S&P 2021); the USENIX
  Security 2025 formal analysis of PQ-WireGuard.
- draft-ietf-hpke-pq (MLKEM768-X25519 / X-Wing, KEM id `0x647a`); RFC 9180
  (HPKE); FIPS 203 (ML-KEM).
- RFC 5869 (HKDF), RFC 8439 (ChaCha20-Poly1305), draft-irtf-cfrg-xchacha
  (XChaCha20).
- RFC 8489 (STUN), RFC 5769 (STUN test vectors), RFC 4787 (NAT behaviour),
  RFC 6887 (PCP), RFC 6479 (anti-replay window), RFC 4648 (base32/base64url).
- RFC 8445 (ICE): section 7.3.1.4 "Triggered Checks" and section 7.2.5.3.1
  "Discovering Peer-Reflexive Candidates" (section 8.4 here). RFC 7675 (ICE
  consent freshness) is related but not used.
- RFC 1918 (private IPv4 ranges) and RFC 4193 (IPv6 unique local addresses)
  for the overlay candidates (section 9.8).
- Tailscale, "How NAT traversal works".
