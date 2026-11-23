// SPDX-License-Identifier: AGPL-3.0-only

// Command natlab-stun is a minimal RFC 8489 Binding responder used only by
// the NAT lab (scripts/natlab.sh), which has no Internet access. It answers
// every Binding Request with a success response carrying XOR-MAPPED-ADDRESS
// (the request's source as seen here). Test tooling: never shipped.
package main

import (
	"encoding/binary"
	"flag"
	"log"
	"net"
	"net/netip"
)

const cookie = 0x2112A442

func main() {
	listen := flag.String("listen", ":3478", "UDP address to listen on")
	flag.Parse()
	conn, err := net.ListenUDP("udp", net.UDPAddrFromAddrPort(netip.MustParseAddrPort(*listen)))
	if err != nil {
		log.Fatal(err)
	}
	buf := make([]byte, 1500)
	for {
		n, from, err := conn.ReadFromUDPAddrPort(buf)
		if err != nil {
			log.Fatal(err)
		}
		req := buf[:n]
		if n < 20 || binary.BigEndian.Uint16(req[0:2]) != 0x0001 || binary.BigEndian.Uint32(req[4:8]) != cookie {
			continue
		}
		from = netip.AddrPortFrom(from.Addr().Unmap(), from.Port())
		if _, err := conn.WriteToUDPAddrPort(response(req[8:20], from), from); err != nil {
			log.Print(err)
		}
	}
}

func response(txid []byte, from netip.AddrPort) []byte {
	var mask [16]byte
	binary.BigEndian.PutUint32(mask[0:4], cookie)
	copy(mask[4:], txid)
	a := from.Addr()
	family, raw := byte(0x01), a.AsSlice()
	if a.Is6() {
		family = 0x02
	}
	for i := range raw {
		raw[i] ^= mask[i]
	}
	val := []byte{0, family}
	val = binary.BigEndian.AppendUint16(val, from.Port()^uint16(cookie>>16))
	val = append(val, raw...)

	msg := binary.BigEndian.AppendUint16(nil, 0x0101)
	msg = binary.BigEndian.AppendUint16(msg, uint16(4+len(val)))
	msg = binary.BigEndian.AppendUint32(msg, cookie)
	msg = append(msg, txid...)
	msg = binary.BigEndian.AppendUint16(msg, 0x0020)
	msg = binary.BigEndian.AppendUint16(msg, uint16(len(val)))
	return append(msg, val...)
}
