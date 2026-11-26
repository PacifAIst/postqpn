// SPDX-License-Identifier: MIT

package netroute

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
	rs := parseProcRoute(bufio.NewScanner(strings.NewReader(text)))
	want := []netip.Prefix{
		netip.MustParsePrefix("0.0.0.0/0"), netip.MustParsePrefix("192.168.1.0/24"),
		netip.MustParsePrefix("10.77.0.0/24"), netip.MustParsePrefix("172.17.0.0/16"),
	}
	if got := Prefixes(rs); !slices.Equal(got, want) {
		t.Fatalf("got %v", got)
	}
	if rs[0].Gateway != netip.MustParseAddr("192.168.1.1") || rs[0].Metric != 100 || rs[1].Gateway.IsValid() {
		t.Fatalf("gateways: %+v", rs)
	}
	if gw, ok := DefaultGatewayOf(rs); !ok || gw != netip.MustParseAddr("192.168.1.1") {
		t.Fatalf("default gateway %v %v", gw, ok)
	}
}

func TestParseRoutePrint(t *testing.T) {
	// Spanish Windows: localized headers and "En vínculo" for on-link routes;
	// a second default route (VPN adapter) with a higher metric.
	text := `===========================================================================
Lista de interfaces
 12...00 15 5d 01 02 03 ......Hyper-V Virtual Ethernet Adapter
===========================================================================

IPv4 Tabla de enrutamiento
===========================================================================
Rutas activas:
Destino de red        Máscara de red   Puerta de enlace   Interfaz  Métrica
          0.0.0.0          0.0.0.0      192.168.1.1    192.168.1.20     25
          0.0.0.0          0.0.0.0         10.8.0.1        10.8.0.6     50
        10.77.0.0    255.255.255.0      En vínculo        10.77.0.9    261
        127.0.0.0        255.0.0.0      En vínculo         127.0.0.1    331
      192.168.1.0    255.255.255.0      En vínculo      192.168.1.20    281
  255.255.255.255  255.255.255.255      En vínculo         127.0.0.1    331
===========================================================================
Rutas persistentes:
  Ninguno
`
	rs := parseRoutePrint(text)
	want := []netip.Prefix{
		netip.MustParsePrefix("0.0.0.0/0"), netip.MustParsePrefix("0.0.0.0/0"),
		netip.MustParsePrefix("10.77.0.0/24"), netip.MustParsePrefix("127.0.0.0/8"),
		netip.MustParsePrefix("192.168.1.0/24"), netip.MustParsePrefix("255.255.255.255/32"),
	}
	if got := Prefixes(rs); !slices.Equal(got, want) {
		t.Fatalf("got %v", got)
	}
	if rs[2].Gateway.IsValid() {
		t.Fatalf("on-link route has a gateway: %+v", rs[2])
	}
	if gw, ok := DefaultGatewayOf(rs); !ok || gw != netip.MustParseAddr("192.168.1.1") {
		t.Fatalf("default gateway %v %v (want the lower metric)", gw, ok)
	}
}

func TestDefaultGatewayNone(t *testing.T) {
	rs := []Route{{Dst: netip.MustParsePrefix("10.0.0.0/8")}, {Dst: netip.MustParsePrefix("0.0.0.0/0")}}
	if gw, ok := DefaultGatewayOf(rs); ok {
		t.Fatalf("got %v from routes without a default gateway", gw)
	}
}

// TestTableWorks reads this machine's real route table: it must parse and
// contain at least one route.
func TestTableWorks(t *testing.T) {
	rs, err := Table()
	if err == ErrUnsupported {
		t.Skip("route table not supported on this OS")
	}
	if err != nil || len(rs) == 0 {
		t.Fatalf("%d routes, err %v", len(rs), err)
	}
	gw, ok := DefaultGatewayOf(rs)
	t.Logf("%d IPv4 routes; default gateway %v (found: %v)", len(rs), gw, ok)
}
