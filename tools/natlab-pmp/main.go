// SPDX-License-Identifier: MIT

// Command natlab-pmp is a minimal PCP (RFC 6887) and NAT-PMP (RFC 6886)
// server for the NAT lab (scripts/natlab.sh): a home router that forwards a
// port on request. Each UDP mapping becomes an iptables DNAT rule on the
// router's WAN interface, removed again when the client deletes it
// (lifetime 0). Lifetimes are not enforced: the lab lives for one scenario.
// Test tooling: never shipped.
package main

import (
	"encoding/binary"
	"flag"
	"log"
	"net"
	"net/netip"
	"os/exec"
	"strconv"
	"sync"
)

var (
	external netip.Addr
	wan      string
	mu       sync.Mutex
	active   = map[uint16]string{} // external port → "client:port"
)

func main() {
	listen := flag.String("listen", "10.1.0.1:5351", "UDP address to listen on (the router's LAN side)")
	ext := flag.String("external", "198.18.1.2", "the router's WAN address")
	flag.StringVar(&wan, "wan", "wan", "the router's WAN interface")
	flag.Parse()
	external = netip.MustParseAddr(*ext)
	conn, err := net.ListenUDP("udp4", net.UDPAddrFromAddrPort(netip.MustParseAddrPort(*listen)))
	if err != nil {
		log.Fatal(err)
	}
	buf := make([]byte, 1100)
	for {
		n, from, err := conn.ReadFromUDPAddrPort(buf)
		if err != nil {
			log.Fatal(err)
		}
		if out := handle(buf[:n], from.Addr().Unmap()); out != nil {
			_, _ = conn.WriteToUDPAddrPort(out, from)
		}
	}
}

func handle(b []byte, client netip.Addr) []byte {
	switch {
	case len(b) == 60 && b[0] == 2 && b[1] == 1 && b[36] == 17: // PCP MAP, UDP
		lifetime := binary.BigEndian.Uint32(b[4:8])
		port := binary.BigEndian.Uint16(b[40:42])
		ext := binary.BigEndian.Uint16(b[42:44])
		if ext == 0 {
			ext = port
		}
		mapPort(client, port, ext, lifetime == 0)
		out := make([]byte, 60)
		out[0], out[1] = 2, 0x81
		binary.BigEndian.PutUint32(out[4:8], lifetime)
		copy(out[24:44], b[24:44]) // nonce, protocol, internal port
		binary.BigEndian.PutUint16(out[42:44], ext)
		e := external.As16()
		copy(out[44:60], e[:])
		return out
	case len(b) == 2 && b[0] == 0 && b[1] == 0: // NAT-PMP external address
		out := make([]byte, 12)
		out[1] = 0x80
		e := external.As4()
		copy(out[8:12], e[:])
		return out
	case len(b) == 12 && b[0] == 0 && b[1] == 1: // NAT-PMP UDP mapping
		port := binary.BigEndian.Uint16(b[4:6])
		ext := binary.BigEndian.Uint16(b[6:8])
		lifetime := binary.BigEndian.Uint32(b[8:12])
		if ext == 0 {
			ext = port
		}
		mapPort(client, port, ext, lifetime == 0)
		out := make([]byte, 16)
		out[1] = 0x81
		binary.BigEndian.PutUint16(out[8:10], port)
		binary.BigEndian.PutUint16(out[10:12], ext)
		binary.BigEndian.PutUint32(out[12:16], lifetime)
		return out
	}
	return nil
}

// mapPort adds or removes the DNAT rule for one mapping.
func mapPort(client netip.Addr, port, ext uint16, remove bool) {
	mu.Lock()
	defer mu.Unlock()
	to := netip.AddrPortFrom(client, port).String()
	rule := []string{"-t", "nat", "PREROUTING", "-i", wan, "-p", "udp", "--dport", strconv.Itoa(int(ext)), "-j", "DNAT", "--to-destination", to}
	run := func(op string) {
		args := append([]string{rule[0], rule[1], op}, rule[2:]...)
		if out, err := exec.Command("iptables", args...).CombinedOutput(); err != nil {
			log.Printf("iptables %v: %v %s", args, err, out)
		}
	}
	switch {
	case remove && active[ext] == to:
		run("-D")
		delete(active, ext)
	case !remove && active[ext] == "":
		run("-I")
		active[ext] = to
	}
}
