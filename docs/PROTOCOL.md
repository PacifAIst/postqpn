# PostQPN protocol, version 1 (draft)

**Status: DRAFT for review (Phase 0). Not implemented yet. Not audited.**
Nothing in this document may be implemented before the owner approves it
(brief rule 2). Test vector *values* are generated in Phase 1 (section 14).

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
after the candidates (flag `MAILBOX`).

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
| 2–7 | reserved | Must be 0, otherwise reject |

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
| 2 | WireGuard | `L ≥ 4`, `d[0]` ∈ {1, 2, 3, 4}, `d[1..3]` = `00 00 00` | wireguard-go (dropped before Phase 3) |
| 3 | Control | `L ≥ 28`, `0x50 ≤ d[0] ≤ 0x5F` | control channel |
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
| `0x59–0x5F` | reserved | | | | | reject |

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
skipped with `--no-lan`), global IPv6 (≤ 2), a public IPv4 bound directly, and
server-reflexive addresses (≤ 2). All use the mux port except server-reflexive
candidates, which carry the mapped port.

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

## 9. Post-quantum PSK pump

### 9.1 Shape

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
| IDLE(n + 1) | the same PUMP_ACK again | resend the cached PUMP_DONE (cache dropped at the next PUMP_PK or after 60 s) |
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
- `cur` older than `PSK_WARN_AGE` (10 min) → `status` and the console warn
  "post-quantum key refresh is stalled".
- `cur` older than `PSK_MAX_AGE` (30 min) → send CLOSE (reason 1), erase, exit
  with the post-quantum failure code. Rosenpass overwrites WireGuard's PSK with
  a random value when no new key arrives in time; tearing down is the
  equivalent here, and it gives a clear message.
- There is no classical-only mode and no path that skips the pump (brief
  rule 5).

### 9.7 WireGuard integration (Phase 3)

- Install = `Device.IpcSet("public_key=<peer>\npreshared_key=<hex(wgpsk_{n+1})>\n")`.
  wireguard-go applies the PSK at the **next** handshake; current session keys
  are untouched (verified, docs/DEPENDENCIES.md).
- **WireGuard is configured and started only after round 0 has completed**
  (both sides hold `psk_1`). Before that, only control traffic flows, keyed by
  `psk_0`. Reason: `S` travelled through the user's messenger. If that
  messenger's encryption is broken years later, `S` (and so `psk_0`) leaks, but
  tunnel data is never protected by `psk_0` alone. `psk_1` needs a broken
  ML-KEM-768 as well. This is stricter than the brief ("install `psk_0` before
  the first handshake") and costs about one round-trip.
- The pump interval matches WireGuard's 120 s rekey, but the two are not
  synchronised: each WireGuard handshake uses whatever PSK is installed at that
  moment.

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
  old, 2 protocol failure, 3 shutting down.
- A receiver of an authenticated CLOSE tears down and tells the user "Your peer
  ended the session." Only someone with the keys can send CLOSE.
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
| `PATH_SETTLE` | 300 ms |
| STUN retransmissions | 0, 0.5, 1.5, 3.5 s; give up at 7.5 s |
| STUN mapping refresh while waiting | 20 s |
| Keepalive after lock | 25 s |
| Pump interval | 120 s ± 10 s uniform jitter |
| Pump retransmission | 1, 2, 4, 8 s, then every 8 s |
| `PREV_GRACE` | 30 s |
| `PSK_WARN_AGE` / `PSK_MAX_AGE` | 600 s / 1800 s |
| PUMP_DONE cache lifetime | 60 s |
| CLOSE repetitions | 3, 100 ms apart |
| Send counter limit | 2⁶⁰ |

## 14. Test vectors (generated in Phase 1)

Phase 1 generates each vector deterministically (`testing/cryptotest.SetGlobalRandom`
for randomness, `KEM.DeriveKeyPair` for X-Wing keys), stores it as JSON in
`testdata/vectors/`, checks it in a table test, and copies it into an appendix
here. Planned vectors:

1. **Pairing keys:** `S` → `prk_p`, `k_a2b`, `k_b2a`; fixed `invite_pt` and
   `reply_pt` → `th_0`, `psk_0`.
2. **Epoch keys:** `psk_n` → `kc_i2r`, `kc_r2i`, `kconf`, `wgpsk`.
3. **Invite:** `S`, nonce, plaintext → 558-byte frame, file name rules,
   text invite, link.
4. **Reply:** same for the 270-byte frame and the `PQR1-` code.
5. **Control packet:** key, type, epoch, counter, body → datagram; a
   fragmented PUMP_PK.
6. **Pump round 0:** fixed X-Wing seed, `nonce_I`, randomness → `ek`, `enc`,
   `ss_0`, `th_1`, `psk_1`, `conf_R`, `conf_I`, safety number.
7. **Replay window:** counter sequences → accept/reject.
8. **Mux:** datagram prefixes → class.
9. **STUN:** the RFC 5769 sample responses (IPv4 and IPv6 `XOR-MAPPED-ADDRESS`)
   → parsed address. These are published third-party vectors.
10. **Negative vectors:** each validation rule of 5.7 and 7.x, one input that
    breaks it.

Go's `crypto/hpke` is already tested upstream against the draft's X-Wing
vectors. Our vectors test **our use** of it (labels, `info`, exporter context).

## 15. Changes from the brief (for owner approval)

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

## 16. Questions for the reviewer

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
- Tailscale, "How NAT traversal works".
