# SPDX-License-Identifier: AGPL-3.0-only
"""Check a packet capture taken on the NAT lab's "Internet" link during a
tunnel session (scripts/natlab.sh tunnel, NATLAB_PCAP=...).

Brief Phase 3 acceptance: "packet capture shows only WireGuard and PostQPN
control packets". Every captured packet must be one of:

  - UDP carrying STUN (port 3478, magic cookie), WireGuard (type 1-4 with
    three zero bytes) or PostQPN control (first byte 0x50-0x5F);
  - link-layer housekeeping that no application sends: ARP, IPv6 neighbour
    discovery / router solicitation / MLD, and ICMP "port unreachable"
    (a host answering a datagram that arrived after its socket closed).

Anything else fails, in particular any TCP or plaintext tunnel traffic. The
check also requires at least MIN_WG_BYTES of WireGuard traffic (90% of the
100 MiB transfer; tcpdump may drop a few packets under load), proving the
capture covered the transfer. Standard library only.

Usage: python tools/pcapcheck.py capture.pcap [min_wg_bytes]
"""

import struct
import sys

MIN_WG_BYTES = 90 * 1024 * 1024


def packets(path):
    with open(path, "rb") as f:
        hdr = f.read(24)
        magic = struct.unpack("<I", hdr[:4])[0]
        endian = "<" if magic in (0xA1B2C3D4, 0xA1B23C4D) else ">"
        linktype = struct.unpack(endian + "I", hdr[20:24])[0]
        if linktype != 1:
            raise SystemExit(f"pcapcheck: expected Ethernet captures (linktype 1), got {linktype}")
        while True:
            rec = f.read(16)
            if len(rec) < 16:
                return
            _, _, incl, orig = struct.unpack(endian + "IIII", rec)
            yield f.read(incl), orig


def classify(frame):
    """Returns (class, wire_bytes_of_ip_packet)."""
    if len(frame) < 14:
        return "UNKNOWN short frame", 0
    etype = struct.unpack(">H", frame[12:14])[0]
    ip = frame[14:]
    if etype == 0x0806:
        return "arp", 0
    if etype == 0x86DD:
        if len(ip) >= 41 and ip[6] == 58 and ip[40] in (133, 134, 135, 136, 143):
            return "ipv6 neighbour discovery / MLD", 0
        if len(ip) >= 7 and ip[6] == 0 and len(ip) >= 49 and ip[40] == 58 and ip[48] == 143:
            return "ipv6 neighbour discovery / MLD", 0  # hop-by-hop then MLDv2 report
        return "UNKNOWN IPv6", 0
    if etype != 0x0800 or len(ip) < 20:
        return f"UNKNOWN ethertype {etype:#06x}", 0
    ihl = (ip[0] & 0x0F) * 4
    total = struct.unpack(">H", ip[2:4])[0]
    proto = ip[9]
    if proto == 1 and len(ip) >= ihl + 2 and ip[ihl] == 3 and ip[ihl + 1] == 3:
        return "icmp port unreachable", 0
    if proto != 17:
        return f"UNKNOWN IPv4 protocol {proto}", total
    udp = ip[ihl:]
    if len(udp) < 8:
        return "UNKNOWN short UDP", total
    sport, dport = struct.unpack(">HH", udp[:4])
    pl = udp[8:]
    if (sport == 3478 or dport == 3478) and len(pl) >= 8 and pl[4:8] == b"\x21\x12\xa4\x42":
        return "stun", total
    if len(pl) >= 4 and 1 <= pl[0] <= 4 and pl[1:4] == b"\x00\x00\x00":
        return "wireguard", total
    if len(pl) >= 1 and 0x50 <= pl[0] <= 0x5F:
        return "postqpn control", total
    return f"UNKNOWN UDP payload starting {pl[:4].hex()}", total


def main():
    path = sys.argv[1]
    min_wg = int(sys.argv[2]) if len(sys.argv) > 2 else MIN_WG_BYTES
    counts, sizes = {}, {}
    for frame, _ in packets(path):
        c, n = classify(frame)
        counts[c] = counts.get(c, 0) + 1
        sizes[c] = sizes.get(c, 0) + n
    print("| Packet class | Packets | IP bytes |")
    print("|---|---|---|")
    for c in sorted(counts):
        print(f"| {c} | {counts[c]} | {sizes[c]} |")
    bad = [c for c in counts if c.startswith("UNKNOWN")]
    ok = True
    if bad:
        print(f"\nFAIL: packets that are neither WireGuard, PostQPN control nor STUN: {', '.join(bad)}")
        ok = False
    if sizes.get("wireguard", 0) < min_wg:
        print(f"\nFAIL: only {sizes.get('wireguard', 0)} bytes of WireGuard traffic; the transfer was not captured")
        ok = False
    if counts.get("postqpn control", 0) == 0:
        print("\nFAIL: no PostQPN control packets captured")
        ok = False
    if ok:
        print("\nPASS: only WireGuard, PostQPN control and STUN packets on the wire (plus link housekeeping)")
    sys.exit(0 if ok else 1)


if __name__ == "__main__":
    main()
