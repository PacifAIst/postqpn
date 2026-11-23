// SPDX-License-Identifier: AGPL-3.0-only

package tunnel

import (
	"bufio"
	"net/netip"
	"slices"
	"strings"
	"testing"
)

func TestParseProcRoute(t *testing.T) {
	text := `Iface	Destination	Gateway 	Flags	RefCnt	Use	Metric	Mask		MTU	Window	IRTT
eth0	00000000	0101A8C0	0003	0	0	100	00000000	0	0	0
eth0	0001A8C0	00000000	0001	0	0	100	00FFFFFF	0	0	0
wg0	00004D0A	00000000	0001	0	0	0	00FFFFFF	0	0	0
docker0	000011AC	00000000	0001	0	0	0	0000FFFF	0	0	0
`
	got := parseProcRoute(bufio.NewScanner(strings.NewReader(text)))
	want := []netip.Prefix{
		netip.MustParsePrefix("0.0.0.0/0"), netip.MustParsePrefix("192.168.1.0/24"),
		netip.MustParsePrefix("10.77.0.0/24"), netip.MustParsePrefix("172.17.0.0/16"),
	}
	if !slices.Equal(got, want) {
		t.Fatalf("got %v", got)
	}
}

func TestParseRoutePrint(t *testing.T) {
	text := `===========================================================================
Interface List
 12...00 15 5d 01 02 03 ......Hyper-V Virtual Ethernet Adapter
===========================================================================

IPv4 Route Table
===========================================================================
Active Routes:
Network Destination        Netmask          Gateway       Interface  Metric
          0.0.0.0          0.0.0.0      192.168.1.1    192.168.1.20     25
        10.77.0.0    255.255.255.0         On-link        10.77.0.9    261
        127.0.0.0        255.0.0.0         On-link         127.0.0.1    331
      192.168.1.0    255.255.255.0         On-link      192.168.1.20    281
  255.255.255.255  255.255.255.255         On-link         127.0.0.1    331
===========================================================================
Persistent Routes:
  None
`
	got := parseRoutePrint(text)
	want := []netip.Prefix{
		netip.MustParsePrefix("0.0.0.0/0"), netip.MustParsePrefix("10.77.0.0/24"),
		netip.MustParsePrefix("127.0.0.0/8"), netip.MustParsePrefix("192.168.1.0/24"),
		netip.MustParsePrefix("255.255.255.255/32"),
	}
	if !slices.Equal(got, want) {
		t.Fatalf("got %v", got)
	}
}

// TestLocalRoutesWork reads this machine's real route table: it must parse
// and contain at least one route (a loopback or default route).
func TestLocalRoutesWork(t *testing.T) {
	r, err := LocalRoutes()
	if err == ErrUnsupported {
		t.Skip("route table not supported on this OS")
	}
	if err != nil || len(r) == 0 {
		t.Fatalf("%d routes, err %v", len(r), err)
	}
	t.Logf("%d IPv4 routes, for example %v", len(r), r[0])
}
