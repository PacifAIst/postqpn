# Request for a legal review: Wintun linking exception and CLA

*For the owner: a send-ready e-mail (section 2) and what kind of lawyer to
send it to (section 1). Step-by-step instructions:
[OWNER_TASKS.md, T6](OWNER_TASKS.md#t6--send-the-legal-review-request-wintun-exception-and-cla).
Nothing has been sent; Claude does not contact anyone.*

## 1. Whom to send it to

A lawyer who regularly advises on **open-source licences (GPL/AGPL)** and
software distribution contracts, in the country where you live (the CLA and
the Store agreement are contracts you sign). Ask for a fixed-fee quote
first: the questions are narrow.

What the lawyer needs to know is in the e-mail and its two attachments. The
facts behind it, for your reference:

- PostQPN is AGPL-3.0-only; so far you are the only copyright holder (no
  outside contributions have been accepted).
- The Windows tunnel needs `wintun.dll` (WireGuard LLC), distributed under
  its "Prebuilt Binaries License", which allows redistribution alongside
  software that uses it only through its published API (`wintun.h`). It is
  not part of Windows, so the AGPL's "System Libraries" exception does not
  apply; the FSF's guidance is an explicit section 7 permission, which is
  what the end of `LICENSE` drafts (marked DRAFT, not in force).
- The Microsoft Store build (later phase) uses Windows' own interfaces, not
  Wintun.
- No CLA text exists yet. CONTRIBUTING.md asks for no pull requests until it
  does.

## 2. The e-mail

**Subject:** Fixed-fee review request: AGPL section 7 linking exception and a contributor licence agreement (open-source VPN tool)

**Attachments:** `LICENSE` (the exception is at the end, after the line of
`=` signs), `docs/legal/README-licence-paragraph.txt`

**Body:**

> Hello,
>
> I develop PostQPN, an open-source tool that connects a person's own
> devices through an encrypted WireGuard tunnel. It is licensed under the
> GNU AGPL version 3 only, and I am currently its only copyright holder. I
> am looking for a fixed-fee review of two licensing questions before I
> distribute Windows builds and accept outside contributions.
>
> 1. Windows builds must ship wintun.dll, a driver library from WireGuard
>    LLC under its own "Prebuilt Binaries License", which is not
>    AGPL-compatible and is not a system library. At the end of the
>    attached LICENSE I drafted an additional permission under AGPL
>    section 7 that allows conveying PostQPN combined with that one
>    unmodified library, used only through its published header, and
>    nothing else. Is this wording sufficient for an AGPL-3.0-only program
>    distributed together with wintun.dll, and what would you change?
>
> 2. I want contributions under a contributor licence agreement (CLA), so
>    that the licence notices, including this exception, can be kept
>    consistent, and so that the program can be distributed through app
>    stores. No CLA text exists yet. Which CLA would you recommend? Must it
>    be signed before any contribution is merged, or is a later signature
>    enough for contributions already merged?
>
> 3. Does such a CLA, or the AGPL licence itself, conflict with the
>    Microsoft Store's developer agreement and policies, given that the
>    Store build would not include wintun.dll?
>
> The attached README paragraph is the public summary of the exception.
> The full project is public at https://github.com/PacifAIst/postqpn.
>
> Could you tell me whether you can take this on, your fee, and when you
> could answer?
>
> Thank you,

(Sign with your name below "Thank you,".)

## 3. When the answer arrives

Record it in [owner-results/T6.md](owner-results/T6.md). Claude then
applies the lawyer's wording to `LICENSE` and the README, removes the DRAFT
notice only if the lawyer says the text is ready, and, once a CLA is chosen,
replaces the notice at the top of CONTRIBUTING.md.
