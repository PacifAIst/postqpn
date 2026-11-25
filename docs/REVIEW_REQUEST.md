# Request for an external protocol review: PostQPN v1

*For the owner: a send-ready e-mail (section 2) and where to send it
(section 1). Step-by-step instructions: [OWNER_TASKS.md, T5](OWNER_TASKS.md#t5--send-the-protocol-review-request).
Nothing has been sent; Claude does not contact anyone.*

The protocol is **frozen for this review at commit `7c7f3b9`**
(2026-11-25): the attached `docs/PROTOCOL.md` and `docs/THREAT_MODEL.md` are
that version. It differs from the first freeze (commit `62f688b`,
2026-11-23) in one place: **row 15**, the joiner's pre-contact TTL
(PROTOCOL.md section 8.4). A real-network test forced it, the owner
approved it after a lab study, and PROTOCOL.md section 15 carries the note
to the reviewer. Any later protocol change needs the owner's approval and a
note to the reviewer saying what changed.

**Send only after the owner's re-test of row 15 has passed** (Claude will
say so).

## 1. Where to send it

Contact routes were checked on the organisations' own pages on 2026-11-24.
Send separate e-mails, not one with everyone in copy.

| Order | Who | Why them | Public contact route |
|---|---|---|---|
| 1 | **Rosenpass team** (protocol design: Karolin Varner; cryptographic analysis: Benjamin Lipp) | PostQPN's PSK pump follows Rosenpass's pattern (retransmission, cached confirmations, key timeout); they know where such designs break. A volunteer group with "limited administrative resources", so a paid or funded review may be the realistic offer | `info@rosenpass.eu` (general enquiries); Matrix room `#rosenpass:matrix.org` for an informal first question. Source: https://rosenpass.eu/contributors/ (section "Contact") |
| 2 | **Hashimoto, Katsumata, Niot, Wiggers** (AIST and PQShield), "Revisiting PQ WireGuard: A Comprehensive Security Analysis With a New Design Using Reinforced KEMs", IACR ePrint 2025/1758 | Recent, thorough analysis of post-quantum WireGuard, including Rosenpass-style PSK injection | The authors' contact addresses are listed on https://eprint.iacr.org/2025/1758 |
| 3 | **Pascal Lafourcade** (Université Clermont Auvergne, LIMOS) and co-authors, "A Tale of Two Worlds, a Formal Story of WireGuard Hybridization", USENIX Security 2025 | Formal (ProVerif/Tamarin) analysis of PQ-WireGuard and hybrid WireGuard | University page https://perso.limos.fr/~palafour/ (gives the address pattern and postal address) |
| Funding | **NLnet Foundation** (NGI Zero) | Funds open-source Internet projects; funded projects can request a **security audit by Radically Open Security** as a free support service | Proposal form https://nlnet.nl/propose/ ; **next deadline 3 January 2027** (shown on nlnet.nl on 2026-11-24). Audits: https://nlnet.nl/OIS/services/ |
| Paid | **Radically Open Security** | Not-for-profit security company; NLnet's audit partner | `info@radicallyopensecurity.com` |
| Paid | **Cure53** | Says it assesses "cryptographic algorithms and their implementations" and encryption protocols | `hello@cure53.de` (business enquiries) |
| Paid | **Trail of Bits** | Cryptography and protocol audits | Contact form at https://www.trailofbits.com/contact/ |

Suggested plan: send to 1 now; if there is no answer in 10 days, to 2,
then 3. In parallel, consider an NLnet proposal before 3 January 2027, which
can pay for an audit by Radically Open Security.

## 2. The e-mail

**Subject:** Request for a two-week review of a small post-quantum WireGuard PSK protocol (PostQPN, MIT)

**Attachments:** `docs/PROTOCOL.md`, `docs/THREAT_MODEL.md`

**Body:**

> Hello,
>
> I develop PostQPN, an open-source (MIT) tool that connects a
> person's own devices through WireGuard without any coordination server.
> Two devices pair through a small encrypted invite file placed on any web
> space, find a direct path with STUN and hole punching, and then run an
> X-Wing (ML-KEM-768 + X25519) exchange every two minutes whose output
> becomes WireGuard's pre-shared key, in the style of Rosenpass.
>
> The project is experimental and unaudited, and I would like an
> independent review of the protocol. The specification is frozen for
> review at commit 7c7f3b9; I attach it (PROTOCOL.md) together with the
> threat model (THREAT_MODEL.md). One change was made after an earlier
> freeze (section 15, row 15, which includes a note for you). Test vectors
> and an independent Python check of the key schedule are in the
> repository:
> https://github.com/PacifAIst/postqpn
>
> The points I am least sure about:
>
> 1. PSK install timing (section 9.7): the responder installs the new key
>    on a verified ACK, the initiator on DONE or any later packet, never on
>    a timer. Is that invariant right, and can wireguard-go's handshake
>    timing break it?
> 2. The six-digit safety number with commit-and-reveal (section 10): does
>    it stop a man-in-the-middle who holds the invite secret from grinding a
>    match?
> 3. ICE-style triggered checks (section 8.4): is probing back to the
>    source of any authenticated probe safe against an on-path attacker?
> 4. Overlay address selection (section 9.8): can either peer steer the
>    other into a harmful address range?
> 5. A short IP TTL (7) on the joining device's probes before first
>    contact (section 8.4, row 15), added after a real-network failure:
>    is a fixed value acceptable?
>
> Would you be willing to review it during two weeks, for example
> 7–20 December 2026, or at another time that suits you? I am happy to
> discuss compensation, or to apply for funding that covers it. If you
> cannot, a pointer to someone who could would help a lot.
>
> Thank you,

(Sign with your name below "Thank you,".)

## 3. When an answer arrives

Record it in [owner-results/T5.md](owner-results/T5.md). If the reviewer
asks for a protocol change, Claude prepares it as a proposed row 16 in
PROTOCOL.md section 15 for your approval; nothing changes before that.
