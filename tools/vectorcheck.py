# SPDX-License-Identifier: AGPL-3.0-only
"""Independent check of PostQPN's test vectors, written from docs/PROTOCOL.md.

Uses only the Python standard library (hashlib, hmac, base64, struct), so it
shares no code with the Go implementation. It recomputes every value that is
built from SHA-256, HMAC-SHA256 and HKDF-SHA256: pairing keys, transcripts,
chain keys, epoch keys, commitments, key confirmations and the safety number.
It also checks text encodings and control-packet headers. The X-Wing shared
secret (ss_n) and the AEAD outputs are taken from the vectors: the standard
library has no ML-KEM or ChaCha20-Poly1305.

Usage: python tools/vectorcheck.py [testdata/vectors]
"""

import base64
import hashlib
import hmac
import json
import os
import struct
import sys

FAILED = []


def check(name, got, want):
    if got != want:
        FAILED.append(name)
        print(f"MISMATCH {name}\n  got  {got!r}\n  want {want!r}")


def H(*parts):
    h = hashlib.sha256()
    for p in parts:
        h.update(p)
    return h.digest()


def mac(key, *parts):
    m = hmac.new(key, digestmod=hashlib.sha256)
    for p in parts:
        m.update(p)
    return m.digest()


def extract(salt, ikm):  # RFC 5869 HKDF-Extract
    return hmac.new(salt, ikm, hashlib.sha256).digest()


def expand(prk, info, length):  # RFC 5869 HKDF-Expand
    out, t, i = b"", b"", 1
    while len(out) < length:
        t = hmac.new(prk, t + info + bytes([i]), hashlib.sha256).digest()
        out += t
        i += 1
    return out[:length]


def u64(v):
    return struct.pack("<Q", v)


L = lambda s: ("postqpn v1 " + s).encode()
x = bytes.fromhex


def check_pqkex(v):
    p = v["pairing"]
    S = x(p["secret"])
    prk = extract(L("pairing"), S)
    check("prk_p", prk.hex(), p["prk_p"])
    check("k_a2b", expand(prk, L("bundle a2b"), 32).hex(), p["k_a2b"])
    check("k_b2a", expand(prk, L("bundle b2a"), 32).hex(), p["k_b2a"])
    inv_pt, rep_pt = x(p["invite_pt"]), x(p["reply_pt"])
    check("invite_pt size", len(inv_pt), 512)
    check("reply_pt size", len(rep_pt), 224)
    th0 = H(L("pairing transcript"), inv_pt, rep_pt)
    check("th_0", th0.hex(), p["th_0"])
    psk0 = expand(prk, L("psk 0") + th0, 32)
    check("psk_0", psk0.hex(), p["psk_0"])

    for e in v["epoch_keys"]:
        psk = x(e["psk"])
        check(f"epoch {e['epoch']} kc_i2r", expand(psk, L("ctrl i2r"), 32).hex(), e["kc_i2r"])
        check(f"epoch {e['epoch']} kc_r2i", expand(psk, L("ctrl r2i"), 32).hex(), e["kc_r2i"])
        check(f"epoch {e['epoch']} kconf", expand(psk, L("confirm"), 32).hex(), e["kconf"])
        check(f"epoch {e['epoch']} wgpsk", expand(psk, L("wg psk"), 32).hex(), e["wgpsk"])

    psk, th = psk0, th0
    for r in v["rounds"]:
        n = r["n"]
        check(f"round {n} chains psk", r["psk_n"], psk.hex())
        check(f"round {n} chains th", r["th_n"], th.hex())
        nonce, ek, enc, ss = x(r["nonce_i"]), x(r["ek"]), x(r["enc"]), x(r["ss_n"])
        check(f"round {n} ek size", len(ek), 1216)
        check(f"round {n} enc size", len(enc), 1120)
        commit = H(L("commit"), nonce)
        check(f"round {n} commit", commit.hex(), r["commit"])
        check(f"round {n} hpke info", (L("pump") + u64(n) + th).hex(), r["hpke_info"])
        th_next = H(L("pump transcript"), th, u64(n), commit, ek, enc)
        check(f"round {n} th_next", th_next.hex(), r["th_next"])
        psk_next = expand(extract(psk, ss), L("psk") + th_next, 32)
        check(f"round {n} psk_next", psk_next.hex(), r["psk_next"])
        kconf = expand(psk_next, L("confirm"), 32)
        conf_r = mac(kconf, L("confirm R"), th_next)
        conf_i = mac(kconf, L("confirm I"), th_next, nonce)
        check(f"round {n} conf_r", conf_r.hex(), r["conf_r"])
        check(f"round {n} conf_i", conf_i.hex(), r["conf_i"])
        check(f"round {n} PUMP_PK body", (commit + ek).hex(), r["pump_pk_body"])
        check(f"round {n} PUMP_CT body", (enc + conf_r).hex(), r["pump_ct_body"])
        check(f"round {n} PUMP_ACK body", (nonce + conf_i).hex(), r["pump_ack_body"])
        if n == 0:
            out = expand(extract(L("sas"), th_next + nonce), L("sas"), 8)
            val = struct.unpack("<Q", out)[0] % 1_000_000
            check("safety number value", val, r["safety_number_value"])
            check("safety number text", f"{val // 1000:03d} {val % 1000:03d}", r["safety_number"])
        psk, th = psk_next, th_next


def b64u(b):
    return base64.urlsafe_b64encode(b).rstrip(b"=").decode()


def check_bundle(v):
    S = x(v["secret"])
    sec = base64.b32encode(S).rstrip(b"=").decode()
    check("secret text", sec, v["secret_text"])
    check("secret text length", len(sec), 52)
    prk = extract(L("pairing"), S)
    check("bundle k_a2b", expand(prk, L("bundle a2b"), 32).hex(), v["k_a2b"])
    check("bundle k_b2a", expand(prk, L("bundle b2a"), 32).hex(), v["k_b2a"])
    for kind, d, size, ptsize, code in (("invite", v["invite"], 558, 512, 1), ("reply", v["reply"], 270, 224, 2)):
        frame = x(d["frame"])
        check(f"{kind} frame size", len(frame), size)
        check(f"{kind} header", frame[:6], b"PQN1" + bytes([1, code]))
        check(f"{kind} nonce", frame[6:30].hex(), d["nonce"])
        pt = x(d["plaintext"])
        check(f"{kind} plaintext size", len(pt), ptsize)
        check(f"{kind} session id", pt[1:17].hex(), d["session_id"])
        check(f"{kind} created", struct.unpack("<q", pt[17:25])[0], d["created"])
    check("invite text", "PQN1-" + b64u(x(v["invite"]["frame"])) + "." + sec, v["invite"]["text"])
    check("invite text length", len(v["invite"]["text"]), 802)
    check("reply text", "PQR1-" + b64u(x(v["reply"]["frame"])), v["reply"]["text"])
    check("reply text length", len(v["reply"]["text"]), 365)
    ln = v["link"]
    name = "invite-" + base64.b32encode(x(ln["file_name_random"])).decode().lower()[:10] + ".pqn"
    check("file name", name, ln["file_name"])
    check("link", ln["folder"] + name + "#k=" + sec, ln["link"])
    check("fetch url", ln["folder"] + name, ln["fetch_url"])


def check_ctrl(v):
    for k in v["keys"]:
        psk = x(k["psk"])
        check(f"ctrl epoch {k['epoch']} i2r", expand(psk, L("ctrl i2r"), 32).hex(), k["kc_i2r"])
        check(f"ctrl epoch {k['epoch']} r2i", expand(psk, L("ctrl r2i"), 32).hex(), k["kc_r2i"])
    for p in v["packets"]:
        frag = p["type"] in (0x52, 0x53)
        body = x(p["body"])
        chunks = [body[i:i + 1166] for i in range(0, max(len(body), 1), 1166)] if frag else [body]
        check(f"{p['name']} datagram count", len(p["datagrams"]), len(chunks))
        for i, (dg, chunk) in enumerate(zip(p["datagrams"], chunks)):
            d = x(dg)
            typ, flags, e16, ctr = struct.unpack("<BBHQ", d[:12])
            check(f"{p['name']}[{i}] type", typ, p["type"])
            check(f"{p['name']}[{i}] flags", flags, 1 if frag else 0)
            check(f"{p['name']}[{i}] epoch16", e16, p["epoch"] & 0xFFFF)
            check(f"{p['name']}[{i}] counter", ctr, p["counter"] + i)
            extra = 6 if frag else 0
            check(f"{p['name']}[{i}] length", len(d), 12 + extra + len(chunk) + 16)
            check(f"{p['name']}[{i}] max 1200", len(d) <= 1200, True)


def main():
    d = sys.argv[1] if len(sys.argv) > 1 else os.path.join(os.path.dirname(__file__), "..", "testdata", "vectors")
    load = lambda n: json.load(open(os.path.join(d, n), encoding="utf-8"))
    check_pqkex(load("pqkex.json"))
    check_bundle(load("bundle.json"))
    check_ctrl(load("ctrl.json"))
    if FAILED:
        print(f"{len(FAILED)} check(s) failed")
        sys.exit(1)
    print("vectorcheck: all key-schedule, transcript, safety-number, encoding and header checks match")


if __name__ == "__main__":
    main()
