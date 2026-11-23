# SPDX-License-Identifier: AGPL-3.0-only
"""Render the key values of testdata/vectors/*.json as Markdown for
docs/PROTOCOL.md section 14, so the document quotes the committed vectors
instead of hand-copied hex. Standard library only.

Usage: python tools/vectors_md.py [testdata/vectors] > section.md
"""

import hashlib
import json
import os
import sys

sys.stdout.reconfigure(encoding="utf-8", newline="\n")  # same bytes on every OS
d = sys.argv[1] if len(sys.argv) > 1 else os.path.join(os.path.dirname(__file__), "..", "testdata", "vectors")
load = lambda n: json.load(open(os.path.join(d, n), encoding="utf-8"))
pq, bu, ct, st = load("pqkex.json"), load("bundle.json"), load("ctrl.json"), load("stun-rfc5769.json")


def sha(h):
    return hashlib.sha256(bytes.fromhex(h)).hexdigest()


def row(name, value):
    print(f"| `{name}` | `{value}` |")


def long(name, h):
    n = len(h) // 2
    print(f"| `{name}` | {n} bytes, SHA-256 `{sha(h)}` |")


print("### 14.1 Key schedule and pairing (`pqkex.json`)\n")
print("| Value | Hex |\n|---|---|")
p = pq["pairing"]
for k in ("secret", "prk_p", "k_a2b", "k_b2a"):
    row(k, p[k])
long("invite_pt", p["invite_pt"])
long("reply_pt", p["reply_pt"])
for k in ("th_0", "psk_0"):
    row(k, p[k])
e0 = pq["epoch_keys"][0]
for k in ("kc_i2r", "kc_r2i", "kconf", "wgpsk"):
    row(k + " (epoch 0)", e0[k])

for r in pq["rounds"]:
    n = r["n"]
    print(f"\n### 14.{2 + n} Pump round {n} (`pqkex.json`, rounds[{n}])\n")
    print("| Value | Hex |\n|---|---|")
    row("xwing_ikm", r["xwing_ikm"])
    long("ek", r["ek"])
    for k in ("nonce_i", "commit"):
        row(k, r[k])
    long("hpke_info", r["hpke_info"])
    long("enc", r["enc"])
    for k in ("ss_n", "th_next", "psk_next", "conf_r", "conf_i"):
        row(k, r[k])
    if "safety_number" in r:
        row("safety number", f'{r["safety_number"]}  (value {r["safety_number_value"]})')

print("\n### 14.4 Bundles (`bundle.json`)\n")
print("| Value | Content |\n|---|---|")
row("secret (text)", bu["secret_text"])
long("invite frame", bu["invite"]["frame"])
long("reply frame", bu["reply"]["frame"])
row("invite text (first 40 chars)", bu["invite"]["text"][:40] + "…")
row("reply code (first 40 chars)", bu["reply"]["text"][:40] + "…")
row("file name", bu["link"]["file_name"])
row("link", bu["link"]["link"])
print(f'\nNegative vectors: {len(bu["negative"])} frames, each breaking one rule of section 5.7 '
      "(" + "; ".join(f'{x["name"]} → `{x["error"]}`' for x in bu["negative"]) + ").")

print("\n### 14.5 Control packets (`ctrl.json`)\n")
print("| Packet | Sender, epoch, counter | Datagram(s) |\n|---|---|---|")
for pk in ct["packets"]:
    dg = pk["datagrams"]
    if len(dg) == 1 and len(dg[0]) <= 120:
        shown = f"`{dg[0]}`"
    else:
        shown = "; ".join(f"{len(x) // 2} B, SHA-256 `{sha(x)[:16]}…`" for x in dg)
    print(f'| {pk["name"]} | {pk["sender"]}, {pk["epoch"]}, {pk["counter"]} | {shown} |')
for rp in ct["replay"]:
    seq = ", ".join(f"{c}{'✓' if a else '✗'}" for c, a in zip(rp["counters"], rp["accepted"]))
    print(f'\nReplay window, "{rp["name"]}" (✓ accepted, ✗ rejected): {seq}')

print("\n### 14.6 STUN (`stun-rfc5769.json`)\n")
print(f'RFC 5769 sections 2.2 and 2.3, extracted byte for byte (RFC text SHA-256 `{st["rfc5769_txt_sha256"]}`):')
for r in st["responses"]:
    print(f'- {r["name"]}: mapped address `{r["mapped"]}`')
