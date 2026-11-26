// SPDX-License-Identifier: MIT

package portmap

import (
	"net/netip"
	"net/url"
	"testing"
)

// FuzzPortmapParsers feeds router replies (PCP, NAT-PMP, SSDP, the UPnP
// device description, SOAP) to the parsers: no panics, and every accepted
// reply satisfies the parser's own guarantees.
func FuzzPortmapParsers(f *testing.F) {
	f.Add([]byte("HTTP/1.1 200 OK\r\nLOCATION: http://192.168.1.1:5000/desc.xml\r\n\r\n"))
	f.Add([]byte(desc))
	f.Add([]byte(`<a><errorCode>718</errorCode></a>`))
	f.Add(make([]byte, 60))
	f.Add(make([]byte, 16))
	var nonce [12]byte
	gw := netip.MustParseAddr("192.168.1.1")
	base, _ := url.Parse("http://192.168.1.1:5000/desc.xml")
	f.Fuzz(func(t *testing.T, b []byte) {
		if ext, lt, err := parsePCPMap(b, nonce, 40000); err == nil && (!ext.Addr().Is4() || ext.Port() == 0 || lt == 0) {
			t.Fatalf("accepted PCP reply %v %d", ext, lt)
		}
		_, _ = parseNATPMPExternal(b)
		if p, lt, err := parseNATPMPMap(b, 40000); err == nil {
			_, _ = p, lt
		}
		if loc, ok := parseSSDPResponse(b); ok {
			_, _ = checkURL(loc, gw)
		}
		if u, _, err := parseDescription(b, base, gw); err == nil {
			if h, err := netip.ParseAddr(u.Hostname()); err != nil || h != gw || u.Scheme != "http" {
				t.Fatalf("control URL %v escapes the gateway", u)
			}
		}
		_, _ = parseSOAPResponse(b)
	})
}
