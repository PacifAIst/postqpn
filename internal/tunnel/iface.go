// SPDX-License-Identifier: AGPL-3.0-only

package tunnel

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os/exec"
	"strings"

	"golang.zx2c4.com/wireguard/tun"
)

// MTU of the tunnel interface: 1500 minus 80 bytes of WireGuard overhead
// over IPv6 (docs/ARCHITECTURE.md section 4.4).
const MTU = 1420

// Overlay addresses until PROTOCOL.md section 9.8 (row 14) is approved:
// the brief's fixed /24, inviter .1, joiner .2.
var (
	OverlayNet     = netip.MustParsePrefix("10.77.0.0/24")
	OverlayInviter = netip.MustParseAddr("10.77.0.1")
	OverlayJoiner  = netip.MustParseAddr("10.77.0.2")
)

// Errors with a plain-English meaning in internal/ui.
var (
	ErrPrivileges  = errors.New("tunnel: creating a network interface needs administrator rights")
	ErrUnsupported = errors.New("tunnel: this operating system is not supported yet")
	ErrCollision   = errors.New("tunnel: the overlay network is already used on this device")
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

// Configure gives the interface its overlay address and brings it up.
func (i *Interface) Configure(own netip.Addr, peer netip.Addr) error {
	if err := checkCollision(OverlayNet); err != nil {
		return err
	}
	return configure(i.Name, netip.PrefixFrom(own, OverlayNet.Bits()), peer)
}

// checkCollision reports whether an address on one of this device's other
// interfaces lies inside the overlay network (PROTOCOL.md 9.8, local rule).
func checkCollision(p netip.Prefix) error {
	ifs, err := net.Interfaces()
	if err != nil {
		return nil // cannot tell; configuring will fail loudly if it collides
	}
	for _, ifc := range ifs {
		addrs, _ := ifc.Addrs()
		for _, a := range addrs {
			if q, err := netip.ParsePrefix(a.String()); err == nil && p.Contains(q.Addr().Unmap()) {
				return fmt.Errorf("%w (%s has %s)", ErrCollision, ifc.Name, q.Addr())
			}
		}
	}
	return nil
}

// run executes a system networking command without a shell. Its output is
// only used in error messages; it never contains keys.
func run(name string, args ...string) error {
	out, err := exec.Command(name, args...).CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if len(msg) > 300 {
			msg = msg[:300]
		}
		return fmt.Errorf("tunnel: %s %s: %v: %s", name, strings.Join(args, " "), err, msg)
	}
	return nil
}
