// SPDX-License-Identifier: MIT

package ui

import (
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
)

// Code is a documented exit code (docs/ARCHITECTURE.md section 7).
type Code int

// Exit codes.
const (
	CodeOK          Code = 0
	CodeInternal    Code = 1
	CodeUsage       Code = 2
	CodeBadCode     Code = 3
	CodeExpired     Code = 4
	CodeNoPath      Code = 5
	CodePQFailed    Code = 6
	CodePeerClosed  Code = 7
	CodeLost        Code = 8
	CodeAdmin       Code = 9
	CodeUnreachable Code = 10
	CodeTunnel      Code = 11
	CodeDaemon      Code = 12 // the daemon is not running, refuses this user, or cannot start
	CodeInterrupted Code = 130
)

// Problem is everything a user needs when something fails: what happened,
// what they can do, and the exit code. It never contains key material.
type Problem struct {
	What string
	Do   string
	Code Code
}

func (p *Problem) Error() string { return p.What }

// Printer writes one plain-English line per step. It is safe for concurrent
// use. It has no method that accepts key material.
type Printer struct {
	mu     sync.Mutex
	w      io.Writer
	ascii  bool
	prefix string
}

// NewPrinter writes to w. Set POSTQPN_ASCII=1 for consoles without UTF-8.
func NewPrinter(w io.Writer) *Printer {
	return &Printer{w: w, ascii: ASCIIConsole()}
}

// ASCIIConsole reports whether this process prints ASCII symbols only
// (POSTQPN_ASCII=1). The CLI passes it to the daemon, which has no console.
func ASCIIConsole() bool { return os.Getenv("POSTQPN_ASCII") == "1" }

// NewPrinterMode writes to w with the given symbol set (the daemon prints
// for a CLI whose console it cannot see).
func NewPrinterMode(w io.Writer, ascii bool) *Printer { return &Printer{w: w, ascii: ascii} }

// ASCII reports whether the printer writes ASCII symbols only (then it
// cannot draw a QR code either).
func (p *Printer) ASCII() bool { return p.ascii }

// WithPrefix returns a printer that starts every line with prefix (used by
// selftest to tell the two in-process peers apart).
func (p *Printer) WithPrefix(prefix string) *Printer {
	return &Printer{w: p.w, ascii: p.ascii, prefix: prefix}
}

func (p *Printer) sym(utf, ascii string) string {
	if p.ascii {
		return ascii
	}
	return utf
}

func (p *Printer) line(mark, s string) {
	if p == nil || p.w == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	for i, l := range strings.Split(s, "\n") {
		m := mark
		if i > 0 {
			m = strings.Repeat(" ", len([]rune(mark)))
		}
		fmt.Fprintf(p.w, "%s%s%s\n", p.prefix, m, l)
	}
}

// OK reports a step that succeeded.
func (p *Printer) OK(format string, a ...any) {
	p.line(p.sym("✔ ", "[ok] "), fmt.Sprintf(format, a...))
}

// Wait reports something PostQPN is waiting for.
func (p *Printer) Wait(format string, a ...any) {
	p.line(p.sym("… ", "...  "), fmt.Sprintf(format, a...))
}

// Info prints an indented detail line.
func (p *Printer) Info(format string, a ...any) { p.line("  ", fmt.Sprintf(format, a...)) }

// Warn reports something the user should know but that is not fatal.
func (p *Printer) Warn(format string, a ...any) {
	p.line(p.sym("! ", "[!]  "), fmt.Sprintf(format, a...))
}

// Problem prints a failure with its "what you can do" line.
func (p *Printer) Problem(pr *Problem) {
	p.line(p.sym("✖ ", "[!!] "), pr.What)
	if pr.Do != "" {
		p.line("  ", "What you can do: "+pr.Do)
	}
	p.line("  ", fmt.Sprintf("(exit code %d)", pr.Code))
}

// Problems a user can hit. Each has one fixed wording.
var (
	BadCode = &Problem{
		What: "This invite or reply code could not be read.",
		Do:   "Check that you copied all of it (it is long; chat apps sometimes cut it), or ask for a new one.",
		Code: CodeBadCode,
	}
	WrongSecret = &Problem{
		What: "The invite could not be decrypted: the secret part (#k=…) does not match, or the file was changed.",
		Do:   "Use the complete link, including everything after #k=, or ask for a new invite.",
		Code: CodeBadCode,
	}
	WrongReplyCode = &Problem{
		What: "That reply code could not be decrypted: it does not belong to this invite, or it was changed.",
		Do:   "Ask your friend to send the reply code again, complete.",
		Code: CodeBadCode,
	}
	OtherVersion = &Problem{
		What: "This was made by a different version of PostQPN.",
		Do:   "Make sure both devices run the same PostQPN version.",
		Code: CodeBadCode,
	}
	NeedsNewerVersion = &Problem{
		What: "This invite uses a feature that this version of PostQPN does not have yet.",
		Do:   "Update PostQPN on this device.",
		Code: CodeBadCode,
	}
	WrongKind = &Problem{
		What: "This is a reply code, not an invite (or the other way round).",
		Do:   "The inviter runs `postqpn invite` and pastes the PQR1-… reply code; the joiner runs `postqpn join` with the link or the PQN1-… invite.",
		Code: CodeBadCode,
	}
	InviteExpired = &Problem{
		What: "This invite has expired (invites are valid for 10 minutes by default).",
		Do:   "Ask for a new invite: run `postqpn invite` again.",
		Code: CodeExpired,
	}
	ClockWrong = &Problem{
		What: "This invite seems to come from the future, so the clock on one of the devices is probably wrong.",
		Do:   "Check the date, time and time zone settings on both devices, then try a new invite.",
		Code: CodeExpired,
	}
	AlreadyUsed = &Problem{
		What: "This invite has already been used.",
		Do:   "Run `postqpn invite` again for a new one.",
		Code: CodeExpired,
	}
	ReplyForOtherInvite = &Problem{
		What: "This reply code belongs to a different invite.",
		Do:   "Ask your friend to join the invite you just created and send their new reply code.",
		Code: CodeBadCode,
	}
	MappingChanged = &Problem{
		What: "Your public network address changed while waiting for the reply, so the invite no longer points to this device.",
		Do:   "Run `postqpn invite` again and share the new link.",
		Code: CodeExpired,
	}
	PQRound0Failed = &Problem{
		What: "Your devices found each other, but the post-quantum key exchange did not complete. " +
			"Its messages are larger (about 1.2 KB) than the earlier probes, and something on the network seems to drop large UDP packets.",
		Do:   "Try again. If it keeps failing, try a different network (some mobile and hotel networks drop large UDP packets) and tell us which one.",
		Code: CodePQFailed,
	}
	PQStale = &Problem{
		What: "Session ended because the post-quantum key couldn't be refreshed for 30 minutes — this is a safety feature.",
		Do:   "Run postqpn invite again to reconnect.",
		Code: CodePQFailed,
	}
	PQVerifyFailed = &Problem{
		What: "The post-quantum key exchange failed its integrity check, so the session was stopped. There is no fallback to weaker encryption.",
		Do:   "Start a new invite. If it happens again, please report it: it means a bug, or someone interfering with the connection.",
		Code: CodePQFailed,
	}
	PeerClosed = &Problem{
		What: "Your peer ended the session.",
		Code: CodePeerClosed,
	}
	OneWayPath = &Problem{
		What: "Your device can reach the other one, but the other side never started the post-quantum key exchange: it probably found no path back to you.",
		Do:   "Run `postqpn stun` on both devices. One side is probably behind a strict NAT or firewall that lets packets out but not in; try another network, or IPv6.",
		Code: CodeNoPath,
	}
	PeerClosedPQ = &Problem{
		What: "Your peer stopped the session because the post-quantum key exchange failed on its side.",
		Do:   "Read the message on the other device: it says what failed.",
		Code: CodePeerClosed,
	}
	PeerClosedTunnel = &Problem{
		What: "Your peer stopped the session because its tunnel could not start.",
		Do:   "Read the message on the other device: it says what failed.",
		Code: CodePeerClosed,
	}
	PeerClosedStale = &Problem{
		What: "Your peer ended the session because the post-quantum key couldn't be refreshed for 30 minutes — this is a safety feature.",
		Do:   "Run postqpn invite again to reconnect.",
		Code: CodePeerClosed,
	}
	ConnectionLost = &Problem{
		What: "The connection to your peer was lost (nothing heard from it for 30 minutes).",
		Do:   "Check both devices' internet connection, then connect again (a remembered device: postqpn connect; otherwise a new invite).",
		Code: CodeLost,
	}
	ConnectionLostAwake = &Problem{
		What: "The connection to the other device was lost: nothing heard from it for a minute while this device was running. Its session has probably ended (for example, the window where it ran was closed).",
		Do:   "Connect again: a remembered server answers through postqpn serve (postqpn connect, or the app's Connect button; the app reconnects by itself); otherwise make a new invite.",
		Code: CodeLost,
	}
	NoSTUNAnswer = &Problem{
		What: "No STUN server answered. This network may block UDP, or this device is offline.",
		Do:   "Check your internet connection. On a strict network (office, hotel), try another one. You can name a different server with --stun host:port.",
		Code: CodeUnreachable,
	}
	DaemonNotRunning = &Problem{
		What: `PostQPN daemon isn't running — start it with "postqpn daemon" (as administrator), or use --foreground.`,
		Code: CodeDaemon,
	}
	DaemonDenied = &Problem{
		What: "This account may not use the PostQPN daemon.",
		Do:   `Ask an administrator to add your account to the "PostQPN Users" group (Windows) or the postqpn group (Linux), then sign out and in again.`,
		Code: CodeDaemon,
	}
	DaemonAlreadyRunning = &Problem{
		What: "A PostQPN daemon is already running on this device.",
		Do:   `Use it ("postqpn status" shows its sessions), or stop it first.`,
		Code: CodeDaemon,
	}
	DaemonNeedsAdmin = &Problem{
		What: "The PostQPN daemon needs administrator rights (it creates the tunnel interfaces).",
		Do:   `On Linux or macOS start it with sudo; on Windows open the terminal with "Run as administrator".`,
		Code: CodeAdmin,
	}
	NeedAdmin = &Problem{
		What: "Creating the tunnel needs administrator rights.",
		Do:   "On Linux or macOS run it with sudo; on Windows open the terminal with \"Run as administrator\". To test the connection without a tunnel, add --no-tunnel.",
		Code: CodeAdmin,
	}
	TunnelDriverMissing = &Problem{
		What: "The tunnel driver is missing: on Windows, wintun.dll must sit next to postqpn.exe; on Linux, /dev/net/tun must exist.",
		Do:   "Windows: put wintun.dll (from https://www.wintun.net/, folder bin\\amd64 or bin\\arm64) in the same folder as postqpn.exe. Linux: load the tun module (sudo modprobe tun).",
		Code: CodeTunnel,
	}
	OverlayInUse = &Problem{
		What: "No free private address range for the tunnel: 10.77.0.0/24 and all 7 alternatives are already used on one of the two devices (another VPN or network uses them).",
		Do:   "Disconnect the VPN or network that uses them, or pick a range that is free on both devices with --overlay, for example --overlay 10.123.0.0/24 on both.",
		Code: CodeTunnel,
	}
	OverlayForcedMismatch = &Problem{
		What: "The two devices were given different --overlay ranges.",
		Do:   "Use the same --overlay value on both devices, or leave it out on both and let PostQPN choose.",
		Code: CodeTunnel,
	}
	OverlayForcedInUse = &Problem{
		What: "The --overlay range chosen on the other device is already used on this device.",
		Do:   "Choose another --overlay range on the other device, or leave it out on both and let PostQPN choose.",
		Code: CodeTunnel,
	}
	PeerNoTunnel = &Problem{
		What: "The other device runs without a tunnel (--no-tunnel, or a phase 2 build), so there is no tunnel to connect to.",
		Do:   "Run both devices with a tunnel (phase 3 build, as administrator), or both with --no-tunnel.",
		Code: CodeTunnel,
	}
	OverlayTimeout = &Problem{
		What: "The two devices could not agree on the tunnel's address range within 10 seconds, although the post-quantum key exchange worked.",
		Do:   "Try again. If it keeps failing, the connection is probably losing most packets; check both networks.",
		Code: CodeTunnel,
	}
	TunnelFailed = &Problem{
		What: "The WireGuard tunnel could not be started, although the post-quantum key exchange worked.",
		Do:   "Try again. If it keeps failing, report it with your operating system and version.",
		Code: CodeTunnel,
	}
	ExitFailed = &Problem{
		What: "This device could not become the exit node: forwarding the other device's traffic needs iptables and administrator rights.",
		Do:   "Run postqpn as root on Linux with iptables installed, or start without --offer-exit.",
		Code: CodeTunnel,
	}
	ExitRoutesFailed = &Problem{
		What: "The tunnel is up, but this device's traffic could not be sent through it: changing the routes failed.",
		Do:   "Run postqpn as administrator (root on Linux and macOS), or start without --exit-via-peer. If it keeps failing, report it with your operating system and version.",
		Code: CodeTunnel,
	}
	ExitUnannounced = &Problem{
		What: "The tunnel is up, but this device's traffic was not sent through it: the other device answered from an address it never announced, so the route that keeps the tunnel's own packets out of the tunnel could not be set safely.",
		Do:   "Connect again. If it keeps happening, something on the network rewrites addresses: try another network.",
		Code: CodeTunnel,
	}
	ExitUnsupported = &Problem{
		What: "--offer-exit works on Linux only in this version (docs/RELAY.md).",
		Do:   "Run the exit on a Linux machine, for example your VPS.",
		Code: CodeUsage,
	}
	TunnelUnsupported = &Problem{
		What: "This operating system is not supported for the tunnel yet (Linux, Windows and macOS are).",
		Do:   "Use --no-tunnel to test the connection without a tunnel.",
		Code: CodeTunnel,
	}
	Interrupted = &Problem{
		What: "Stopped. Keys were erased from memory.",
		Code: CodeInterrupted,
	}
)

// NoPath explains a failed path search using both sides' NAT hints.
func NoPath(bothHard bool) *Problem {
	if bothHard {
		return &Problem{
			What: "Both networks block direct connections (hard NAT on both sides).",
			Do:   "Try from a different network, turn on IPv6 on your router, or use a VPS relay (coming in a later version).",
			Code: CodeNoPath,
		}
	}
	return &Problem{
		What: "No direct path to the other device was found.",
		Do:   "Run `postqpn stun` on both devices to see their network types. Try again, or try from a different network. A firewall may be blocking UDP.",
		Code: CodeNoPath,
	}
}

// NoPathSwapRoles is NoPath when nothing at all came back from the other
// device. Some double-NAT networks fail in one role order only: the
// joiner's probes arrive long before the inviter sends anything, and the
// inviter's network mishandles them (docs/TESTING.md section 5, "Known
// limitation: role order").
func NoPathSwapRoles(inviter bool) *Problem {
	swap := "run `postqpn join` on this device and `postqpn invite` on the other one"
	if !inviter {
		swap = "run `postqpn invite` on this device and `postqpn join` on the other one"
	}
	return &Problem{
		What: "No direct path to the other device was found.",
		Do:   "Nothing from the other device arrived here. Try again with the roles swapped: " + swap + ". Some networks only work in one direction. If that fails too, try another network or IPv6.",
		Code: CodeNoPath,
	}
}

// DownloadFailed explains a failed invite download.
func DownloadFailed(host, detail string) *Problem {
	return &Problem{
		What: fmt.Sprintf("The invite could not be downloaded from %s (%s).", host, detail),
		Do:   "Check the link. Open it in a browser WITHOUT the #k=… part: a small file should download. If you see a web page or an error, the file is not where the link says.",
		Code: CodeUnreachable,
	}
}

// DaemonGroupMissing explains how to create the daemon's access group.
func DaemonGroupMissing(group, how string) *Problem {
	return &Problem{
		What: fmt.Sprintf("The %q group does not exist yet, so nobody could use the daemon.", group),
		Do:   how,
		Code: CodeDaemon,
	}
}

// Usage reports a command-line mistake.
func Usage(msg string) *Problem {
	return &Problem{What: msg, Do: "Run `postqpn help` to see the commands.", Code: CodeUsage}
}

// Internal reports a bug.
func Internal(where string) *Problem {
	return &Problem{
		What: "Something went wrong inside PostQPN (" + where + "). This is a bug.",
		Do:   "Please report it at https://github.com/PacifAIst/postqpn/issues with the command you ran.",
		Code: CodeInternal,
	}
}
