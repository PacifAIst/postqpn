# SPDX-License-Identifier: MIT
"""NAT-lab diagnostic: one STUN Binding request from a port that is in use.

    natlab_stunprobe.py SRC_IP SRC_PORT DST_IP DST_PORT IFACE

Sends a hand-built IPv4/UDP STUN Binding request from SRC_IP:SRC_PORT with a
raw socket (the port belongs to a running postqpn session, so a normal socket
could not bind it), reads the answer off IFACE with a packet socket, and
prints the public address the STUN server saw ("ip:port"), or "no answer".
The routers translate the request like any other packet of that flow, so the
answer shows the mapping the session's own packets get at that moment
(docs/PROGRESS.md, P2 diagnostic run). Linux only, root, standard library
only. Test tooling for scripts/natlab.sh; never part of postqpn.
"""

import os
import select
import socket
import struct
import sys
import time

COOKIE = 0x2112A442


def build(src_ip, src_port, dst_ip, dst_port, txid):
    stun = struct.pack("!HHI", 0x0001, 0, COOKIE) + txid
    udp = struct.pack("!HHHH", src_port, dst_port, 8 + len(stun), 0) + stun
    ip = struct.pack(
        "!BBHHHBBH4s4s",
        0x45, 0, 20 + len(udp), int.from_bytes(os.urandom(2), "big"), 0x4000,
        64, socket.IPPROTO_UDP, 0, socket.inet_aton(src_ip), socket.inet_aton(dst_ip),
    )  # the kernel fills in the IP checksum for IP_HDRINCL; UDP checksum 0 is allowed
    return ip + udp


def parse(pkt, src_ip, src_port, dst_ip, dst_port, txid):
    if len(pkt) < 20 or pkt[0] >> 4 != 4 or pkt[9] != socket.IPPROTO_UDP:
        return None
    ihl = (pkt[0] & 0x0F) * 4
    if pkt[12:16] != socket.inet_aton(dst_ip) or pkt[16:20] != socket.inet_aton(src_ip):
        return None
    sport, dport = struct.unpack("!HH", pkt[ihl:ihl + 4])
    if sport != dst_port or dport != src_port:
        return None
    msg = pkt[ihl + 8:]
    if len(msg) < 20:
        return None
    mtype, mlen, cookie = struct.unpack("!HHI", msg[:8])
    if mtype != 0x0101 or cookie != COOKIE or msg[8:20] != txid:
        return None
    attrs = msg[20:20 + mlen]
    while len(attrs) >= 4:
        atype, alen = struct.unpack("!HH", attrs[:4])
        val = attrs[4:4 + alen]
        if atype == 0x0020 and alen >= 8 and val[1] == 1:  # XOR-MAPPED-ADDRESS, IPv4
            port = struct.unpack("!H", val[2:4])[0] ^ (COOKIE >> 16)
            addr = struct.unpack("!I", val[4:8])[0] ^ COOKIE
            return "%s:%d" % (socket.inet_ntoa(struct.pack("!I", addr)), port)
        attrs = attrs[4 + ((alen + 3) & ~3):]
    return None


def main():
    if len(sys.argv) != 6:
        print(__doc__.strip().splitlines()[2].strip(), file=sys.stderr)
        return 2
    src_ip, src_port, dst_ip, dst_port, iface = sys.argv[1], int(sys.argv[2]), sys.argv[3], int(sys.argv[4]), sys.argv[5]
    txid = os.urandom(12)
    rx = socket.socket(socket.AF_PACKET, socket.SOCK_DGRAM, socket.htons(0x0800))
    rx.bind((iface, 0x0800))
    tx = socket.socket(socket.AF_INET, socket.SOCK_RAW, socket.IPPROTO_RAW)
    pkt = build(src_ip, src_port, dst_ip, dst_port, txid)
    for attempt in range(3):
        tx.sendto(pkt, (dst_ip, 0))
        deadline = time.monotonic() + 1.0
        while time.monotonic() < deadline:
            ready, _, _ = select.select([rx], [], [], max(0.0, deadline - time.monotonic()))
            if not ready:
                break
            got = parse(rx.recv(2048), src_ip, src_port, dst_ip, dst_port, txid)
            if got:
                print(got)
                return 0
    print("no answer")
    return 1


if __name__ == "__main__":
    sys.exit(main())
