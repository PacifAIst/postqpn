// SPDX-License-Identifier: AGPL-3.0-only

package tunnel

import (
	"bufio"
	"encoding/binary"
	"encoding/hex"
	"math/bits"
	"net/netip"
	"strings"
)

// The route-table text parsers build on every OS so their tests run in CI
// everywhere; the per-OS files only fetch the text.

func parseProcRoute(sc *bufio.Scanner) []netip.Prefix {
	var out []netip.Prefix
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
		mask, err2 := hex.DecodeString(f[7])
		if err1 != nil || err2 != nil || len(dst) != 4 || len(mask) != 4 {
			continue
		}
		m := binary.LittleEndian.Uint32(mask)
		ones := bits.OnesCount32(m)
		// The file prints each 32-bit value in host (little-endian) order.
		a := netip.AddrFrom4([4]byte{dst[3], dst[2], dst[1], dst[0]})
		if p, err := a.Prefix(ones); err == nil {
			out = append(out, p)
		}
	}
	return out
}

func parseRoutePrint(text string) []netip.Prefix {
	var routes []netip.Prefix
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
		if p, err := dst.Prefix(ones); err == nil {
			routes = append(routes, p)
		}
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
