// SPDX-License-Identifier: MIT

package portmap

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	// Only for a new external port after a mapping conflict; nothing secret.
	"math/rand/v2" // nosemgrep: go.lang.security.audit.crypto.math_random.math-random-used
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// UPnP-IGD (Internet Gateway Device): SSDP discovery on the LAN, the device
// description over HTTP, then SOAP calls on its WANIPConnection or
// WANPPPConnection service. Everything that arrives from the network is
// treated as hostile: replies must come from a local address, the
// description and control URLs must point back at the device that
// answered, and every body is size-limited.

const (
	ssdpAddr     = "239.255.255.250:1900"
	maxDescBytes = 64 << 10
	maxSOAPBytes = 16 << 10
	maxXMLDepth  = 8
)

var igdTypes = []string{
	"urn:schemas-upnp-org:device:InternetGatewayDevice:2",
	"urn:schemas-upnp-org:device:InternetGatewayDevice:1",
}

var wanServices = []string{
	"urn:schemas-upnp-org:service:WANIPConnection:2",
	"urn:schemas-upnp-org:service:WANIPConnection:1",
	"urn:schemas-upnp-org:service:WANPPPConnection:1",
}

// ssdpRequest is one M-SEARCH for a device type.
func ssdpRequest(st string) []byte {
	return []byte("M-SEARCH * HTTP/1.1\r\nHOST: " + ssdpAddr + "\r\nMAN: \"ssdp:discover\"\r\nMX: 1\r\nST: " + st + "\r\n\r\n")
}

// parseSSDPResponse returns the LOCATION of an SSDP reply ("HTTP/1.1 200").
func parseSSDPResponse(b []byte) (string, bool) {
	lines := strings.Split(string(b), "\r\n")
	if len(lines) == 0 || !strings.HasPrefix(lines[0], "HTTP/1.1 200") {
		return "", false
	}
	for _, l := range lines[1:] {
		k, v, ok := strings.Cut(l, ":")
		if ok && strings.EqualFold(strings.TrimSpace(k), "location") {
			return strings.TrimSpace(v), true
		}
	}
	return "", false
}

// checkURL accepts only http:// URLs whose host is exactly the IP address
// of the device that answered (no names, no redirects elsewhere).
func checkURL(raw string, from netip.Addr) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "http" || u.User != nil {
		return nil, errors.New("portmap: unusable UPnP URL")
	}
	host, err := netip.ParseAddr(u.Hostname())
	if err != nil || host.Unmap() != from.Unmap() {
		return nil, errors.New("portmap: UPnP URL points away from the device that answered")
	}
	return u, nil
}

// localDevice reports whether a discovery reply may be trusted at all.
func localDevice(a netip.Addr, allowLoopback bool) bool {
	a = a.Unmap()
	return a.Is4() && (a.IsPrivate() || a.IsLinkLocalUnicast() || (allowLoopback && a.IsLoopback()))
}

type xmlDevice struct {
	DeviceType string       `xml:"deviceType"`
	Services   []xmlService `xml:"serviceList>service"`
	Devices    []xmlDevice  `xml:"deviceList>device"`
}

type xmlService struct {
	ServiceType string `xml:"serviceType"`
	ControlURL  string `xml:"controlURL"`
}

type xmlRoot struct {
	URLBase string    `xml:"URLBase"`
	Device  xmlDevice `xml:"device"`
}

// parseDescription finds the best WAN connection service in a device
// description and returns its control URL (relative to base) and type.
func parseDescription(body []byte, base *url.URL, from netip.Addr) (*url.URL, string, error) {
	var root xmlRoot
	if err := xml.Unmarshal(body, &root); err != nil {
		return nil, "", errFormat
	}
	if root.URLBase != "" {
		b, err := checkURL(root.URLBase, from)
		if err != nil {
			return nil, "", err
		}
		base = b
	}
	for _, want := range wanServices {
		if ctl, ok := findService(root.Device, want, 0); ok {
			ref, err := url.Parse(ctl)
			if err != nil {
				return nil, "", errFormat
			}
			u, err := checkURL(base.ResolveReference(ref).String(), from)
			if err != nil {
				return nil, "", err
			}
			return u, want, nil
		}
	}
	return nil, "", errors.New("portmap: no WAN connection service")
}

func findService(d xmlDevice, typ string, depth int) (string, bool) {
	if depth > maxXMLDepth {
		return "", false
	}
	for _, s := range d.Services {
		if strings.TrimSpace(s.ServiceType) == typ && s.ControlURL != "" {
			return strings.TrimSpace(s.ControlURL), true
		}
	}
	for _, sub := range d.Devices {
		if c, ok := findService(sub, typ, depth+1); ok {
			return c, true
		}
	}
	return "", false
}

// soapError is a UPnPError from a SOAP fault.
type soapError struct{ code int }

func (e soapError) Error() string { return fmt.Sprintf("portmap: UPnP error %d", e.code) }

// parseSOAPResponse collects the leaf elements of a SOAP reply (local
// names). A fault becomes a soapError with its errorCode.
func parseSOAPResponse(body []byte) (map[string]string, error) {
	d := xml.NewDecoder(bytes.NewReader(body))
	out := map[string]string{}
	var name string
	var text strings.Builder
	depth := 0
	for {
		tok, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, errFormat
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
			if depth > 2*maxXMLDepth || len(out) > 64 {
				return nil, errFormat
			}
			name = t.Name.Local
			text.Reset()
		case xml.CharData:
			if text.Len() < 256 {
				text.Write(t)
			}
		case xml.EndElement:
			depth--
			if t.Name.Local == name {
				out[name] = strings.TrimSpace(text.String())
			}
			name = ""
		}
	}
	if c, ok := out["errorCode"]; ok {
		code, err := strconv.Atoi(c)
		if err != nil {
			return nil, errFormat
		}
		return nil, soapError{code}
	}
	return out, nil
}

// soapCall performs one UPnP action and returns the reply's leaf values.
func soapCall(ctx context.Context, hc *http.Client, ctl *url.URL, service, action string, args [][2]string) (map[string]string, error) {
	var body strings.Builder
	body.WriteString(`<?xml version="1.0"?><s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/" s:encodingStyle="http://schemas.xmlsoap.org/soap/encoding/"><s:Body><u:`)
	body.WriteString(action + ` xmlns:u="` + service + `">`)
	for _, a := range args {
		body.WriteString("<" + a[0] + ">")
		_ = xml.EscapeText(&body, []byte(a[1]))
		body.WriteString("</" + a[0] + ">")
	}
	body.WriteString(`</u:` + action + `></s:Body></s:Envelope>`)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, ctl.String(), strings.NewReader(body.String()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", `text/xml; charset="utf-8"`)
	req.Header.Set("SOAPAction", `"`+service+"#"+action+`"`)
	resp, err := hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxSOAPBytes))
	if err != nil {
		return nil, err
	}
	vals, perr := parseSOAPResponse(b)
	if perr != nil {
		return nil, perr
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("portmap: UPnP HTTP %d", resp.StatusCode)
	}
	return vals, nil
}

// ssdpHit is one discovered gateway.
type ssdpHit struct {
	from     netip.Addr
	location *url.URL
}

// ssdpSearch multicasts M-SEARCH and collects replies until ctx ends or
// wait passes.
func ssdpSearch(ctx context.Context, target string, wait time.Duration, allowLoopback bool) ([]ssdpHit, error) {
	dst, err := net.ResolveUDPAddr("udp4", target)
	if err != nil {
		return nil, err
	}
	conn, err := net.ListenUDP("udp4", nil)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	for _, st := range igdTypes {
		if _, err := conn.WriteToUDP(ssdpRequest(st), dst); err != nil {
			return nil, err
		}
	}
	deadline := time.Now().Add(wait)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	_ = conn.SetReadDeadline(deadline)
	var hits []ssdpHit
	seen := map[string]bool{}
	buf := make([]byte, 2048)
	for {
		n, from, err := conn.ReadFromUDPAddrPort(buf)
		if err != nil {
			return hits, nil // deadline: done
		}
		if !localDevice(from.Addr(), allowLoopback) {
			continue
		}
		loc, ok := parseSSDPResponse(buf[:n])
		if !ok || seen[loc] {
			continue
		}
		u, err := checkURL(loc, from.Addr())
		if err != nil {
			continue
		}
		seen[loc] = true
		hits = append(hits, ssdpHit{from: from.Addr().Unmap(), location: u})
		if len(hits) >= 4 {
			return hits, nil
		}
	}
}

// mapUPnP discovers an IGD and adds a UDP mapping for port.
func mapUPnP(ctx context.Context, o Options, local netip.Addr) (*Mapping, error) {
	hits, err := ssdpSearch(ctx, o.SSDPAddr, o.Timeout*2/3, o.allowLoopback)
	if err != nil {
		return nil, err
	}
	hc := &http.Client{
		Timeout:       2 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	var last error = errors.New("portmap: no UPnP gateway answered")
	for _, h := range hits {
		m, err := tryIGD(ctx, hc, h, o, local)
		if err == nil {
			return m, nil
		}
		last = err
	}
	return nil, last
}

func tryIGD(ctx context.Context, hc *http.Client, h ssdpHit, o Options, local netip.Addr) (*Mapping, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, h.location.String(), nil)
	if err != nil {
		return nil, err
	}
	resp, err := hc.Do(req)
	if err != nil {
		return nil, err
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxDescBytes))
	resp.Body.Close()
	if err != nil || resp.StatusCode != http.StatusOK {
		return nil, errors.New("portmap: UPnP description unavailable")
	}
	ctl, service, err := parseDescription(body, h.location, h.from)
	if err != nil {
		return nil, err
	}
	vals, err := soapCall(ctx, hc, ctl, service, "GetExternalIPAddress", nil)
	if err != nil {
		return nil, err
	}
	ext, err := netip.ParseAddr(vals["NewExternalIPAddress"])
	if err != nil || !ext.Is4() {
		return nil, errors.New("portmap: UPnP gateway has no IPv4 external address")
	}

	lease := uint32(o.Lifetime / time.Second)
	extPort := o.Port
	add := func(ctx context.Context, port uint16, lease uint32) error {
		_, err := soapCall(ctx, hc, ctl, service, "AddPortMapping", [][2]string{
			{"NewRemoteHost", ""},
			{"NewExternalPort", strconv.Itoa(int(port))},
			{"NewProtocol", "UDP"},
			{"NewInternalPort", strconv.Itoa(int(o.Port))},
			{"NewInternalClient", local.String()},
			{"NewEnabled", "1"},
			{"NewPortMappingDescription", "PostQPN"},
			{"NewLeaseDuration", strconv.Itoa(int(lease))},
		})
		return err
	}
	for attempt := 0; ; attempt++ {
		err = add(ctx, extPort, lease)
		var se soapError
		switch {
		case err == nil:
		case errors.As(err, &se) && se.code == 725 && lease != 0:
			lease = 0 // OnlyPermanentLeasesSupported: permanent, deleted on Close
			continue
		case errors.As(err, &se) && (se.code == 718 || se.code == 724) && attempt < 3:
			extPort = uint16(20000 + rand.IntN(40000)) // ConflictInMappingEntry
			continue
		default:
			return nil, err
		}
		break
	}
	m := &Mapping{External: netip.AddrPortFrom(ext, extPort), Method: "UPnP", lifetime: time.Duration(lease) * time.Second}
	if lease != 0 {
		m.renew = func(ctx context.Context) (time.Duration, error) {
			return time.Duration(lease) * time.Second, add(ctx, extPort, lease)
		}
	}
	m.del = func(ctx context.Context) {
		_, _ = soapCall(ctx, hc, ctl, service, "DeletePortMapping", [][2]string{
			{"NewRemoteHost", ""},
			{"NewExternalPort", strconv.Itoa(int(extPort))},
			{"NewProtocol", "UDP"},
		})
	}
	return m, nil
}
