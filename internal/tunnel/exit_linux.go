// SPDX-License-Identifier: MIT

//go:build linux

package tunnel

import (
	"bytes"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
)

const ipForward = "/proc/sys/net/ipv4/ip_forward"

// exitMark tags PostQPN's masquerading rules, so that several exit sessions
// on one machine (several devices on one VPS) can tell whether another one
// still runs.
const exitMark = "postqpn-exit"

// forwardOrig keeps the forwarding setting from before the first exit
// session, for the last one to restore (/run is emptied at boot).
var forwardOrig = "/run/postqpn/ip_forward.orig"

var exitMu sync.Mutex // the forwarding setting is shared by this process's sessions

// StartExit makes this machine the exit node for the overlay range p, whose
// traffic arrives on interface iface (docs/PHASE4.md P4): IPv4 forwarding
// on, and iptables rules that let the tunnel's traffic out under this
// machine's own address, let the answers back in, and clamp TCP's segment
// size to the path (the phone's tunnel MTU is 1280). The rules are inserted
// first, so a default FORWARD policy of DROP does not block them. stop
// removes this session's rules; the last exit session on the machine also
// restores the forwarding setting from before the first one.
func StartExit(p netip.Prefix, iface string) (func(), error) {
	exitMu.Lock()
	defer exitMu.Unlock()
	old, err := os.ReadFile(ipForward)
	if err != nil {
		return nil, err
	}
	old = bytes.TrimSpace(old)
	if exitSessions() == 0 { // the first exit session: remember the setting
		_ = os.MkdirAll(filepath.Dir(forwardOrig), 0o755)
		_ = os.WriteFile(forwardOrig, old, 0o644)
	}
	if err := os.WriteFile(ipForward, []byte("1"), 0o644); err != nil {
		return nil, err
	}
	src := p.Masked().String()
	rules := [][]string{ // table, chain, match and target
		{"nat", "POSTROUTING", "-s", src, "!", "-o", iface, "-m", "comment", "--comment", exitMark, "-j", "MASQUERADE"},
		{"filter", "FORWARD", "-i", iface, "-s", src, "-j", "ACCEPT"},
		{"filter", "FORWARD", "-o", iface, "-d", src, "-m", "conntrack", "--ctstate", "RELATED,ESTABLISHED", "-j", "ACCEPT"},
		{"mangle", "FORWARD", "-i", iface, "-p", "tcp", "--tcp-flags", "SYN,RST", "SYN", "-j", "TCPMSS", "--clamp-mss-to-pmtu"},
		{"mangle", "FORWARD", "-o", iface, "-p", "tcp", "--tcp-flags", "SYN,RST", "SYN", "-j", "TCPMSS", "--clamp-mss-to-pmtu"},
	}
	var added [][]string
	stop := func() {
		exitMu.Lock()
		defer exitMu.Unlock()
		for i := len(added) - 1; i >= 0; i-- {
			r := added[i]
			_ = run("iptables", append([]string{"-t", r[0], "-D", r[1]}, r[2:]...)...)
		}
		added = nil
		if exitSessions() > 0 {
			return // another exit session still needs forwarding
		}
		orig, err := os.ReadFile(forwardOrig)
		if err != nil {
			orig = old // no record (a crash, or an older build): this session's view
		}
		_ = os.WriteFile(ipForward, bytes.TrimSpace(orig), 0o644)
		_ = os.Remove(forwardOrig)
	}
	for _, r := range rules {
		if err := run("iptables", append([]string{"-t", r[0], "-I", r[1]}, r[2:]...)...); err != nil {
			stop()
			return nil, err
		}
		added = append(added, r)
	}
	return stop, nil
}

// exitSessions counts the PostQPN masquerading rules on this machine (one
// per running exit session, in any process).
func exitSessions() int {
	out, err := exec.Command("iptables", "-t", "nat", "-S", "POSTROUTING").Output()
	if err != nil {
		return 0
	}
	return strings.Count(string(out), exitMark)
}
