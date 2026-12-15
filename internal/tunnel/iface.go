// SPDX-License-Identifier: MIT

package tunnel

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"strings"

	"golang.zx2c4.com/wireguard/tun"
)

// MTU of the tunnel interface: 1500 minus 80 bytes of WireGuard overhead
// over IPv6 (docs/ARCHITECTURE.md section 4.4).
const MTU = 1420

// The default overlay range (candidate 0 of PROTOCOL.md section 9.8) and its
// two hosts; tests use them directly.
var (
	OverlayNet     = netip.MustParsePrefix("10.77.0.0/24")
	OverlayInviter = netip.MustParseAddr("10.77.0.1")
	OverlayJoiner  = netip.MustParseAddr("10.77.0.2")
)

// Errors with a plain-English meaning in internal/ui.
var (
	ErrPrivileges  = errors.New("tunnel: creating a network interface needs administrator rights")
	ErrUnsupported = errors.New("tunnel: this operating system is not supported yet")
	ErrDriver      = errors.New("tunnel: the TUN driver is missing")
)

// Interface is the operating system's tunnel interface.
type Interface struct {
	Dev  tun.Device
	Name string
}

// CreateInterface opens the TUN interface. PostQPN calls it before pairing,
// so missing privileges are reported at once, not after the invite exchange.
func CreateInterface() (*Interface, error) {
	dev, err := createTUN()
	if err != nil {
		return nil, err
	}
	name, err := dev.Name()
	if err != nil {
		dev.Close()
		return nil, fmt.Errorf("tunnel: reading the interface name: %w", err)
	}
	return &Interface{Dev: dev, Name: name}, nil
}

// Configure gives the interface its address own inside the agreed overlay
// range p (docs/PROTOCOL.md section 9.8) and brings it up. Choosing p, and
// checking it against this device's addresses and routes, is the session's
// job (internal/overlay).
func (i *Interface) Configure(p netip.Prefix, own, peer netip.Addr) error {
	return configure(i.Name, netip.PrefixFrom(own, p.Bits()), peer)
}

// LocalAddrs lists the addresses on this device's interfaces.
func LocalAddrs() []netip.Addr {
	var out []netip.Addr
	ifs, err := net.Interfaces()
	if err != nil {
		return nil
	}
	for _, ifc := range ifs {
		addrs, _ := ifc.Addrs()
		for _, a := range addrs {
			if q, err := netip.ParsePrefix(a.String()); err == nil {
				out = append(out, q.Addr().Unmap())
			}
		}
	}
	return out
}

// run executes a system networking command without a shell. Its output is
// only used in error messages; it never contains keys. LC_ALL=C keeps the
// messages that the exit client reads (allroutes.go) untranslated.
func run(name string, args ...string) error {
	cmd := noConsole(exec.Command(name, args...)) // no console window on Windows
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if len(msg) > 300 {
			msg = msg[:300]
		}
		return fmt.Errorf("tunnel: %s %s: %v: %s", name, strings.Join(args, " "), err, msg)
	}
	return nil
}
