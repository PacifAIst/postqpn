# Request for an external protocol review: PostQPN v1

*For the owner: a ready-to-send text, plus where to send it. Section 2 is the
message; adapt the greeting and sign it yourself.*

## 1. Where to send it

The owner sends this; nothing has been sent yet. The organisations below are
suggestions. Their current contact routes are on their own websites, and no
address here was checked.

| Who | Why them | How to reach |
|---|---|---|
| The Rosenpass project | PostQPN's PSK pump follows Rosenpass's pattern (retransmission, cached confirmations, key timeout). They know exactly where such designs break | Contact page on rosenpass.eu, or their GitHub organisation |
| Authors of the formal analyses of post-quantum WireGuard (Hülsing et al., IEEE S&P 2021; the USENIX Security 2025 analysis) | Academic review of the handshake/PSK interaction | Contact details on the papers |
| NLnet Foundation, NGI Zero programmes | Funds open-source internet-security projects and has arranged security audits for projects it funds; a grant application could cover the review | Calls and application form on nlnet.nl |
| Commercial auditors with cryptographic-protocol practices (for example Radically Open Security, NCC Group, Trail of Bits, Cure53) | Paid, scheduled, with a report | Their websites |

Timing: the review should finish **before Phase 3's STOP**, ideally once the
data plane exists (so that PSK installation into WireGuard can be reviewed
too).

## 2. The message

> **Subject: Review request: small post-quantum PSK pump for WireGuard (PostQPN, AGPL)**
>
> Hello,
>
> I am building PostQPN, an open-source (AGPL-3.0) tool that connects a
> person's own devices through WireGuard with a post-quantum pre-shared key,
> without any coordination server: two devices pair through a small encrypted
> invite file left on any web space, find each other with STUN and hole
> punching, and then run an X-Wing (ML-KEM-768 + X25519) exchange every two
> minutes whose output becomes WireGuard's PSK, in the style of Rosenpass.
>
> The project is experimental and unaudited, and I would like an external
> review of the protocol before the WireGuard data plane is finished. The
> design is small and fully specified:
>
> - Specification: https://github.com/PacifAIst/postqpn/blob/main/docs/PROTOCOL.md
>   (about 900 lines; section 16 lists the questions I am least sure about)
> - Threat model: docs/THREAT_MODEL.md
> - Test vectors: testdata/vectors/, plus an independent Python check
>   (tools/vectorcheck.py) that recomputes the key schedule from the spec.
>
> Points I would most like checked:
>
> 1. The key schedule: X-Wing used through HPKE's exporter (base mode,
>    export-only AEAD, `info` bound to the transcript) and chained into the
>    next PSK together with the previous chain key.
> 2. The four-message pump (PK → CT → ACK → DONE) and the moment each side
>    installs the new WireGuard PSK, including the lost-message cases.
> 3. The 6-digit safety number with commit-and-reveal, meant to stop a
>    man-in-the-middle who holds the invite secret from grinding a match.
> 4. Starting the WireGuard tunnel only after the first post-quantum round,
>    so that tunnel data never depends on the pairing secret alone.
>
> Primitives come only from Go's standard library (crypto/hpke X-Wing, HKDF,
> SHA-256) and golang.org/x/crypto (ChaCha20-Poly1305); nothing is
> hand-rolled.
>
> Would you be willing to review it, or able to suggest someone? I can
> adapt to your schedule and format, and I am happy to discuss compensation
> or to apply for funding that covers it.
>
> Thank you,
> [name]
