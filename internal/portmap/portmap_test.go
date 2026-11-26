// SPDX-License-Identifier: MIT

package portmap

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

var extIP = netip.MustParseAddr("203.0.113.7")

// fakePMP is a gateway on 127.0.0.1 that speaks PCP, or only NAT-PMP.
type fakePMP struct {
	conn    *net.UDPConn
	pcp     bool
	maps    atomic.Int32 // mapping requests with a lifetime
	deletes atomic.Int32 // mapping requests with lifetime 0
}

func newFakePMP(t *testing.T, pcp bool) *fakePMP {
	t.Helper()
	c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	f := &fakePMP{conn: c, pcp: pcp}
	t.Cleanup(func() { c.Close() })
	go f.serve()
	return f
}

func (f *fakePMP) addr() netip.AddrPort { return f.conn.LocalAddr().(*net.UDPAddr).AddrPort() }

func (f *fakePMP) serve() {
	buf := make([]byte, 1100)
	for {
		n, from, err := f.conn.ReadFromUDPAddrPort(buf)
		if err != nil {
			return
		}
		b := buf[:n]
		var out []byte
		switch {
		case b[0] == pcpVersion && !f.pcp:
			out = []byte{0, 0x80 | b[1], 0, pcpUnsuppVersion, 0, 0, 0, 0} // NAT-PMP's answer to PCP
		case b[0] == pcpVersion && len(b) == 60:
			lifetime := binary.BigEndian.Uint32(b[4:8])
			if lifetime == 0 {
				f.deletes.Add(1)
			} else {
				f.maps.Add(1)
			}
			out = make([]byte, 60)
			out[0], out[1] = pcpVersion, 0x80|pcpOpMap
			binary.BigEndian.PutUint32(out[4:8], lifetime)
			copy(out[24:44], b[24:44]) // nonce, protocol, internal port
			binary.BigEndian.PutUint16(out[42:44], 41000)
			e := extIP.As16()
			copy(out[44:60], e[:])
		case b[0] == 0 && b[1] == natpmpOpExternal:
			out = make([]byte, 12)
			out[1] = 0x80
			e := extIP.As4()
			copy(out[8:12], e[:])
		case b[0] == 0 && b[1] == natpmpOpMapUDP && len(b) == 12:
			lifetime := binary.BigEndian.Uint32(b[8:12])
			if lifetime == 0 {
				f.deletes.Add(1)
			} else {
				f.maps.Add(1)
			}
			out = make([]byte, 16)
			out[1] = 0x80 | natpmpOpMapUDP
			copy(out[8:10], b[4:6])
			binary.BigEndian.PutUint16(out[10:12], 42000)
			binary.BigEndian.PutUint32(out[12:16], lifetime)
		}
		if out != nil {
			_, _ = f.conn.WriteToUDPAddrPort(out, from)
		}
	}
}

func TestPCPMapRenewDelete(t *testing.T) {
	f := newFakePMP(t, true)
	m, err := Map(context.Background(), Options{Port: 40000, Lifetime: 2 * time.Second, Gateway: f.addr(), noUPnP: true})
	if err != nil {
		t.Fatal(err)
	}
	if m.Method != "PCP" || m.External != netip.AddrPortFrom(extIP, 41000) || !m.Public() {
		t.Fatalf("%+v", m)
	}
	time.Sleep(1500 * time.Millisecond) // past half the 2 s lifetime: one renewal
	m.Close()
	if f.maps.Load() < 2 || f.deletes.Load() != 1 {
		t.Fatalf("maps %d (want >= 2), deletes %d (want 1)", f.maps.Load(), f.deletes.Load())
	}
}

func TestNATPMPFallback(t *testing.T) {
	f := newFakePMP(t, false)
	m, err := Map(context.Background(), Options{Port: 40000, Gateway: f.addr(), noUPnP: true})
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	if m.Method != "NAT-PMP" || m.External != netip.AddrPortFrom(extIP, 42000) {
		t.Fatalf("%+v", m)
	}
}

func TestNothingAnswers(t *testing.T) {
	c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)}) // silent gateway
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	start := time.Now()
	_, err = Map(context.Background(), Options{Port: 40000, Timeout: 600 * time.Millisecond,
		Gateway: c.LocalAddr().(*net.UDPAddr).AddrPort(), noUPnP: true})
	if err != ErrNone || time.Since(start) > 2*time.Second {
		t.Fatalf("err %v after %v", err, time.Since(start))
	}
}

func TestNotPublicBehindCGNAT(t *testing.T) {
	m := &Mapping{External: netip.MustParseAddrPort("100.72.1.2:5000")}
	if m.Public() {
		t.Fatal("a 100.64/10 address counted as public")
	}
}

// fakeIGD is a UPnP gateway on 127.0.0.1: an SSDP responder and an HTTP
// server with a device description and a SOAP control endpoint.
type fakeIGD struct {
	ssdp      *net.UDPConn
	http      *httptest.Server
	location  string // overrides the LOCATION header when set
	permanent bool   // reject non-zero leases with 725
	mu        sync.Mutex
	calls     []string
}

func newFakeIGD(t *testing.T) *fakeIGD {
	t.Helper()
	g := &fakeIGD{}
	g.http = httptest.NewServer(http.HandlerFunc(g.serveHTTP))
	t.Cleanup(g.http.Close)
	c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	g.ssdp = c
	t.Cleanup(func() { c.Close() })
	go func() {
		buf := make([]byte, 2048)
		for {
			n, from, err := c.ReadFromUDPAddrPort(buf)
			if err != nil {
				return
			}
			if !strings.Contains(string(buf[:n]), "InternetGatewayDevice") {
				continue
			}
			loc := g.http.URL + "/desc.xml"
			g.mu.Lock()
			if g.location != "" {
				loc = g.location
			}
			g.mu.Unlock()
			_, _ = c.WriteToUDPAddrPort([]byte("HTTP/1.1 200 OK\r\nCACHE-CONTROL: max-age=120\r\nLOCATION: "+loc+"\r\nST: x\r\n\r\n"), from)
		}
	}()
	return g
}

const desc = `<?xml version="1.0"?>
<root xmlns="urn:schemas-upnp-org:device-1-0">
 <device><deviceType>urn:schemas-upnp-org:device:InternetGatewayDevice:1</deviceType>
  <deviceList><device><deviceType>urn:schemas-upnp-org:device:WANDevice:1</deviceType>
   <deviceList><device><deviceType>urn:schemas-upnp-org:device:WANConnectionDevice:1</deviceType>
    <serviceList><service>
     <serviceType>urn:schemas-upnp-org:service:WANIPConnection:1</serviceType>
     <controlURL>/ctl/IPConn</controlURL>
    </service></serviceList>
   </device></deviceList>
  </device></deviceList>
 </device>
</root>`

func (g *fakeIGD) serveHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/desc.xml" {
		fmt.Fprint(w, desc)
		return
	}
	action := r.Header.Get("SOAPAction")
	body, _ := io.ReadAll(r.Body)
	g.mu.Lock()
	g.calls = append(g.calls, action)
	g.mu.Unlock()
	fault := func(code int) {
		w.WriteHeader(500)
		fmt.Fprintf(w, `<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body><s:Fault><detail><UPnPError xmlns="urn:schemas-upnp-org:control-1-0"><errorCode>%d</errorCode></UPnPError></detail></s:Fault></s:Body></s:Envelope>`, code)
	}
	switch {
	case strings.HasSuffix(action, `#GetExternalIPAddress"`):
		fmt.Fprint(w, `<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body><u:GetExternalIPAddressResponse xmlns:u="urn:schemas-upnp-org:service:WANIPConnection:1"><NewExternalIPAddress>203.0.113.7</NewExternalIPAddress></u:GetExternalIPAddressResponse></s:Body></s:Envelope>`)
	case strings.HasSuffix(action, `#AddPortMapping"`):
		g.mu.Lock()
		permanent := g.permanent
		g.mu.Unlock()
		if permanent && !strings.Contains(string(body), "<NewLeaseDuration>0</NewLeaseDuration>") {
			fault(725)
			return
		}
		fmt.Fprint(w, `<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body><u:AddPortMappingResponse xmlns:u="urn:schemas-upnp-org:service:WANIPConnection:1"/></s:Body></s:Envelope>`)
	case strings.HasSuffix(action, `#DeletePortMapping"`):
		fmt.Fprint(w, `<s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body/></s:Envelope>`)
	default:
		fault(401)
	}
}

func (g *fakeIGD) opts() Options {
	return Options{Port: 40000, Timeout: 2 * time.Second, SSDPAddr: g.ssdp.LocalAddr().String(), noPMP: true, allowLoopback: true}
}

func (g *fakeIGD) callList() string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return strings.Join(g.calls, " ")
}

func TestUPnPMapAndDelete(t *testing.T) {
	g := newFakeIGD(t)
	m, err := Map(context.Background(), g.opts())
	if err != nil {
		t.Fatal(err)
	}
	if m.Method != "UPnP" || m.External != netip.AddrPortFrom(extIP, 40000) || m.lifetime != time.Hour {
		t.Fatalf("%+v", m)
	}
	m.Close()
	if c := g.callList(); !strings.Contains(c, "#AddPortMapping") || !strings.Contains(c, "#DeletePortMapping") {
		t.Fatalf("calls: %s", c)
	}
}

func TestUPnPPermanentLeaseFallback(t *testing.T) {
	g := newFakeIGD(t)
	g.mu.Lock()
	g.permanent = true
	g.mu.Unlock()
	m, err := Map(context.Background(), g.opts())
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	if m.lifetime != 0 || m.renew != nil {
		t.Fatalf("permanent lease expected: %+v", m)
	}
}

// TestUPnPRejectsForeignLocation: a LAN device whose LOCATION points
// elsewhere is ignored (no request leaves for that address).
func TestUPnPRejectsForeignLocation(t *testing.T) {
	g := newFakeIGD(t)
	g.mu.Lock()
	g.location = "http://198.51.100.9:80/desc.xml"
	g.mu.Unlock()
	if _, err := Map(context.Background(), g.opts()); err != ErrNone {
		t.Fatalf("got %v", err)
	}
	if c := g.callList(); c != "" {
		t.Fatalf("calls: %s", c)
	}
}

func TestParseSOAPFault(t *testing.T) {
	_, err := parseSOAPResponse([]byte(`<a><b><errorCode>718</errorCode></b></a>`))
	if se, ok := err.(soapError); !ok || se.code != 718 {
		t.Fatalf("got %v", err)
	}
}
