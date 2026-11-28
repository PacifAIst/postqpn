// SPDX-License-Identifier: MIT

//go:build !linux && !windows && !darwin

package tunnel

import "net/netip"

// No exit client here: there is no tunnel on this system either.

func pathTo(netip.Addr) (hop, error)                     { return hop{}, ErrUnsupported }
func addHost(netip.Addr, hop) (bool, error)              { return false, ErrUnsupported }
func delHost(netip.Addr, hop)                            {}
func addOnLink(netip.Prefix, string) error               { return ErrUnsupported }
func tunnelDev(iface string) string                      { return iface }
func setDNS(string, []netip.Addr) ([]netip.Addr, string) { return nil, "" }
func unsetDNS(string)                                    {}
