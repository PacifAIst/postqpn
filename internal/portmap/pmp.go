// SPDX-License-Identifier: MIT

package portmap

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"time"
)

// PCP (RFC 6887) and NAT-PMP (RFC 6886) share UDP port 5351 on the gateway.
// PCP is tried first; a NAT-PMP-only gateway answers a PCP request with a
// version-0 "unsupported version" reply, and NAT-PMP is used instead.

const (
	pmpPort          = 5351
	pcpVersion       = 2
	pcpOpMap         = 1
	pcpUnsuppVersion = 1
	protoUDP         = 17
	natpmpOpExternal = 0
	natpmpOpMapUDP   = 1
)

var (
	errUnsupportedVersion = errors.New("portmap: the gateway does not speak PCP")
	errFormat             = errors.New("portmap: malformed reply")
	errMismatch           = errors.New("portmap: reply for another request")
)

// pcpMapRequest builds a PCP MAP request (60 bytes) for UDP. client is the
// request's source address; RFC 6887 carries it as an IPv4-mapped IPv6
// address. A lifetime of 0 deletes the mapping.
func pcpMapRequest(client netip.Addr, nonce [12]byte, port, extPort uint16, lifetime uint32) []byte {
	b := make([]byte, 60)
	b[0] = pcpVersion
	b[1] = pcpOpMap
	binary.BigEndian.PutUint32(b[4:8], lifetime)
	c := client.As16()
	copy(b[8:24], c[:])
	copy(b[24:36], nonce[:])
	b[36] = protoUDP
	binary.BigEndian.PutUint16(b[40:42], port)
	binary.BigEndian.PutUint16(b[42:44], extPort)
	b[54], b[55] = 0xff, 0xff // suggested external address ::ffff:0.0.0.0 (none)
	return b
}

// parsePCPMap checks a PCP MAP reply against our nonce and port and returns
// the external address and lifetime the gateway granted.
func parsePCPMap(b []byte, nonce [12]byte, port uint16) (netip.AddrPort, uint32, error) {
	if len(b) >= 4 && b[0] == 0 {
		return netip.AddrPort{}, 0, errUnsupportedVersion // a NAT-PMP gateway
	}
	if len(b) < 60 || b[0] != pcpVersion || b[1] != 0x80|pcpOpMap {
		return netip.AddrPort{}, 0, errFormat
	}
	if b[3] == pcpUnsuppVersion {
		return netip.AddrPort{}, 0, errUnsupportedVersion
	}
	if !bytes.Equal(b[24:36], nonce[:]) || b[36] != protoUDP || binary.BigEndian.Uint16(b[40:42]) != port {
		return netip.AddrPort{}, 0, errMismatch
	}
	if b[3] != 0 {
		return netip.AddrPort{}, 0, fmt.Errorf("portmap: PCP refused (result %d)", b[3])
	}
	lifetime := binary.BigEndian.Uint32(b[4:8])
	ext := netip.AddrFrom16([16]byte(b[44:60])).Unmap()
	extPort := binary.BigEndian.Uint16(b[42:44])
	if !ext.Is4() || extPort == 0 || lifetime == 0 {
		return netip.AddrPort{}, 0, errFormat
	}
	return netip.AddrPortFrom(ext, extPort), lifetime, nil
}

// natpmpMapRequest builds a NAT-PMP UDP mapping request (12 bytes). A
// lifetime of 0 (with external port 0) deletes the mapping.
func natpmpMapRequest(port, extPort uint16, lifetime uint32) []byte {
	b := make([]byte, 12)
	b[1] = natpmpOpMapUDP
	binary.BigEndian.PutUint16(b[4:6], port)
	binary.BigEndian.PutUint16(b[6:8], extPort)
	binary.BigEndian.PutUint32(b[8:12], lifetime)
	return b
}

// parseNATPMPExternal checks a NAT-PMP external-address reply.
func parseNATPMPExternal(b []byte) (netip.Addr, error) {
	if len(b) < 12 || b[0] != 0 || b[1] != 0x80|natpmpOpExternal {
		return netip.Addr{}, errFormat
	}
	if r := binary.BigEndian.Uint16(b[2:4]); r != 0 {
		return netip.Addr{}, fmt.Errorf("portmap: NAT-PMP refused (result %d)", r)
	}
	return netip.AddrFrom4([4]byte(b[8:12])), nil
}

// parseNATPMPMap checks a NAT-PMP mapping reply for our port.
func parseNATPMPMap(b []byte, port uint16) (uint16, uint32, error) {
	if len(b) < 16 || b[0] != 0 || b[1] != 0x80|natpmpOpMapUDP {
		return 0, 0, errFormat
	}
	if binary.BigEndian.Uint16(b[8:10]) != port {
		return 0, 0, errMismatch
	}
	if r := binary.BigEndian.Uint16(b[2:4]); r != 0 {
		return 0, 0, fmt.Errorf("portmap: NAT-PMP refused (result %d)", r)
	}
	return binary.BigEndian.Uint16(b[10:12]), binary.BigEndian.Uint32(b[12:16]), nil
}

// exchange sends req to the gateway until accept takes a reply, resending
// after 250 ms, 500 ms, 1 s… (RFC 6886 section 3.1), until ctx ends.
// Replies that accept refuses with errMismatch or errFormat are skipped.
func exchange(ctx context.Context, conn *net.UDPConn, req []byte, accept func([]byte) error) error {
	buf := make([]byte, 1100)
	wait := 250 * time.Millisecond
	for {
		if _, err := conn.Write(req); err != nil {
			return err
		}
		deadline := time.Now().Add(wait)
		if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
			deadline = d
		}
		for {
			if err := conn.SetReadDeadline(deadline); err != nil {
				return err
			}
			n, err := conn.Read(buf)
			if err != nil {
				var ne net.Error
				if errors.As(err, &ne) && ne.Timeout() {
					break // resend
				}
				return err // for example ICMP port unreachable: nothing listens
			}
			err = accept(buf[:n])
			if err == nil || !(errors.Is(err, errMismatch) || errors.Is(err, errFormat)) {
				return err
			}
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		wait *= 2
	}
}

// mapPMP asks the gateway for a mapping with PCP, then NAT-PMP.
func mapPMP(ctx context.Context, gw netip.AddrPort, port uint16, lifetime uint32) (*Mapping, error) {
	conn, err := net.DialUDP("udp4", nil, net.UDPAddrFromAddrPort(gw))
	if err != nil {
		return nil, err
	}
	local := conn.LocalAddr().(*net.UDPAddr).AddrPort().Addr().Unmap()

	var nonce [12]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		conn.Close()
		return nil, err
	}
	var ext netip.AddrPort
	var granted uint32
	err = exchange(ctx, conn, pcpMapRequest(local, nonce, port, port, lifetime), func(b []byte) error {
		var e error
		ext, granted, e = parsePCPMap(b, nonce, port)
		return e
	})
	if err == nil {
		m := &Mapping{External: ext, Method: "PCP", lifetime: time.Duration(granted) * time.Second}
		m.renew = func(ctx context.Context) (time.Duration, error) {
			var g uint32
			err := exchange(ctx, conn, pcpMapRequest(local, nonce, port, ext.Port(), lifetime), func(b []byte) error {
				var e error
				_, g, e = parsePCPMap(b, nonce, port)
				return e
			})
			return time.Duration(g) * time.Second, err
		}
		m.del = func(ctx context.Context) {
			_ = exchange(ctx, conn, pcpMapRequest(local, nonce, port, ext.Port(), 0), func(b []byte) error {
				if len(b) >= 4 && b[1] == 0x80|pcpOpMap {
					return nil
				}
				return errFormat
			})
			conn.Close()
		}
		return m, nil
	}
	if !errors.Is(err, errUnsupportedVersion) {
		conn.Close()
		return nil, err
	}

	// NAT-PMP: the external address, then the mapping.
	var extAddr netip.Addr
	if err := exchange(ctx, conn, []byte{0, natpmpOpExternal}, func(b []byte) error {
		var e error
		extAddr, e = parseNATPMPExternal(b)
		return e
	}); err != nil {
		conn.Close()
		return nil, err
	}
	var extPort uint16
	if err := exchange(ctx, conn, natpmpMapRequest(port, port, lifetime), func(b []byte) error {
		var e error
		extPort, granted, e = parseNATPMPMap(b, port)
		return e
	}); err != nil {
		conn.Close()
		return nil, err
	}
	if extPort == 0 || granted == 0 {
		conn.Close()
		return nil, errFormat
	}
	m := &Mapping{External: netip.AddrPortFrom(extAddr, extPort), Method: "NAT-PMP", lifetime: time.Duration(granted) * time.Second}
	m.renew = func(ctx context.Context) (time.Duration, error) {
		var g uint32
		err := exchange(ctx, conn, natpmpMapRequest(port, extPort, lifetime), func(b []byte) error {
			var e error
			_, g, e = parseNATPMPMap(b, port)
			return e
		})
		return time.Duration(g) * time.Second, err
	}
	m.del = func(ctx context.Context) {
		_ = exchange(ctx, conn, natpmpMapRequest(port, 0, 0), func(b []byte) error {
			_, _, e := parseNATPMPMap(b, port)
			return e
		})
		conn.Close()
	}
	return m, nil
}
