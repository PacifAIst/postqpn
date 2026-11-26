// SPDX-License-Identifier: MIT

package netroute

import (
	"bufio"
	"encoding/binary"
	"encoding/hex"
	"math/bits"
	"net/netip"
	"strconv"
	"strings"
)

// The route-table text parsers build on every OS so their tests run in CI
// everywhere; the per-OS files only fetch the text.

const rtfGateway = 0x2 // RTF_GATEWAY in /proc/net/route's Flags column

// parseProcRoute parses /proc/net/route: Iface, Destination, Gateway,
// Flags, RefCnt, Use, Metric, Mask, ... Each 32-bit value is printed in
// host (little-endian) byte order.
func parseProcRoute(sc *bufio.Scanner) []Route {
	var out []Route
	first := true
	for sc.Scan() {
		if first { // header line
			first = false
			continue
		}
		f := strings.Fields(sc.Text())
		if len(f) < 8 {
			continue
		}
		dst, err1 := hex.DecodeString(f[1])
		gw, err2 := hex.DecodeString(f[2])
		mask, err3 := hex.DecodeString(f[7])
		flags, err4 := strconv.ParseUint(f[3], 16, 32)
		if err1 != nil || err2 != nil || err3 != nil || err4 != nil || len(dst) != 4 || len(gw) != 4 || len(mask) != 4 {
			continue
		}
		ones := bits.OnesCount32(binary.LittleEndian.Uint32(mask))
		a := netip.AddrFrom4([4]byte{dst[3], dst[2], dst[1], dst[0]})
		p, err := a.Prefix(ones)
		if err != nil {
			continue
		}
		r := Route{Dst: p}
		if flags&rtfGateway != 0 {
			r.Gateway = netip.AddrFrom4([4]byte{gw[3], gw[2], gw[1], gw[0]})
		}
		r.Metric, _ = strconv.Atoi(f[6])
		out = append(out, r)
	}
	return out
}

// parseRoutePrint parses `route print -4`. Only rows that start with two
// dotted-quad fields (destination, netmask) are used, so the localized
// headers do not matter. Active routes have five columns: destination,
// netmask, gateway ("On-link" or a localized word when directly
// connected), interface, metric.
func parseRoutePrint(text string) []Route {
	var routes []Route
	for _, line := range strings.Split(text, "\n") {
		f := strings.Fields(line)
		if len(f) < 3 {
			continue
		}
		dst, err1 := netip.ParseAddr(f[0])
		mask, err2 := netip.ParseAddr(f[1])
		if err1 != nil || err2 != nil || !dst.Is4() || !mask.Is4() {
			continue
		}
		ones, ok := maskBits(mask.As4())
		if !ok {
			continue
		}
		p, err := dst.Prefix(ones)
		if err != nil {
			continue
		}
		r := Route{Dst: p}
		if len(f) >= 5 {
			if gw, err := netip.ParseAddr(f[2]); err == nil && gw.Is4() {
				r.Gateway = gw
			}
			r.Metric, _ = strconv.Atoi(f[4])
		}
		routes = append(routes, r)
	}
	return routes
}

// maskBits converts a contiguous netmask to a prefix length.
func maskBits(m [4]byte) (int, bool) {
	v := uint32(m[0])<<24 | uint32(m[1])<<16 | uint32(m[2])<<8 | uint32(m[3])
	n := 0
	for v&0x80000000 != 0 {
		n++
		v <<= 1
	}
	return n, v == 0
}
