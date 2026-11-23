// SPDX-License-Identifier: AGPL-3.0-only

package ui

import (
	"bytes"
	"io"
	"net/netip"
	"regexp"
	"strings"
	"sync"
)

// Redaction for --report files (docs/OWNER_TASKS.md): the file can be
// committed to a public repository. Removed: invite and reply codes, the
// #k= secret, the web host's name, and public IP addresses. Kept: private
// and overlay addresses, NAT verdicts, paths, safety numbers (not secret)
// and exit codes.
var (
	reInviteCode = regexp.MustCompile(`PQN1-[A-Za-z0-9_-]+(\.[A-Za-z2-7]+)?`)
	reReplyCode  = regexp.MustCompile(`PQR1-[A-Za-z0-9_-]+`)
	reSecret     = regexp.MustCompile(`#k=[A-Za-z2-7]+`)
	reURLHost    = regexp.MustCompile(`(https?://)([^/\s:#]+)`)
	reIPv4       = regexp.MustCompile(`\b(\d{1,3}\.){3}\d{1,3}\b`)
	reIPv6       = regexp.MustCompile(`\[?([0-9a-fA-F]{0,4}:){2,7}[0-9a-fA-F]{0,4}\]?`)
)

// Redact removes secrets and identifying addresses from one line.
func Redact(s string) string {
	s = reInviteCode.ReplaceAllString(s, "PQN1-[redacted invite code]")
	s = reReplyCode.ReplaceAllString(s, "PQR1-[redacted reply code]")
	s = reSecret.ReplaceAllString(s, "#k=[redacted]")
	s = reURLHost.ReplaceAllString(s, "${1}[your-domain]")
	s = reIPv4.ReplaceAllStringFunc(s, func(m string) string {
		a, err := netip.ParseAddr(m)
		if err != nil || !public(a) {
			return m
		}
		return "[public IPv4]"
	})
	s = reIPv6.ReplaceAllStringFunc(s, func(m string) string {
		a, err := netip.ParseAddr(strings.Trim(m, "[]"))
		if err != nil || !public(a) {
			return m
		}
		return "[public IPv6]"
	})
	return s
}

var cgnat = netip.MustParsePrefix("100.64.0.0/10")

func public(a netip.Addr) bool {
	return a.IsGlobalUnicast() && !a.IsPrivate() && !cgnat.Contains(a)
}

// RedactingWriter writes each complete line, redacted, to w.
type RedactingWriter struct {
	mu  sync.Mutex
	w   io.Writer
	buf []byte
}

// NewRedactingWriter wraps w.
func NewRedactingWriter(w io.Writer) *RedactingWriter { return &RedactingWriter{w: w} }

func (r *RedactingWriter) Write(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.buf = append(r.buf, p...)
	for {
		i := bytes.IndexByte(r.buf, '\n')
		if i < 0 {
			return len(p), nil
		}
		line := Redact(string(r.buf[:i]))
		r.buf = r.buf[i+1:]
		if _, err := io.WriteString(r.w, line+"\n"); err != nil {
			return len(p), err
		}
	}
}
