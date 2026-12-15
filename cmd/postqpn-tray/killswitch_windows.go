// SPDX-License-Identifier: MIT

//go:build windows

package main

import (
	"net"
	"sync"

	firewall "github.com/PacifAIst/postqpn/internal/wfp"
	"golang.org/x/sys/windows"
)

// tunnelName is the Wintun interface the tunnel creates (internal/tunnel).
const tunnelName = "PostQPN"

// killSwitch keeps the internet closed to other programs while the VPN
// (Use as VPN) is down between a drop and the reconnect: the Windows
// Filtering Platform permits only this program (its own connection to the
// server), the tunnel interface, loopback, DHCP and IPv6 neighbour
// discovery, and blocks everything else. The filters live in a dynamic WFP
// session (internal/wfp, from WireGuard for Windows), so Windows removes
// them if PostQPN exits or crashes: it can never lock the PC out after the
// app is gone.
type killSwitch struct {
	mu   sync.Mutex
	on   bool
	luid uint64
}

// engage turns the filters on, permitting the tunnel interface if it exists
// (a new tunnel after a reconnect gets a new LUID, so the filters are
// rebuilt).
func (k *killSwitch) engage() error {
	luid := tunnelLUID()
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.on && k.luid == luid {
		return nil
	}
	if k.on {
		firewall.DisableFirewall()
		k.on = false
	}
	if err := firewall.EnableFirewall(luid, false, nil); err != nil {
		return err
	}
	k.on, k.luid = true, luid
	return nil
}

// release turns the filters off.
func (k *killSwitch) release() {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.on {
		firewall.DisableFirewall()
		k.on, k.luid = false, 0
	}
}

func (k *killSwitch) engaged() bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.on
}

// exitLine is what a session prints once all traffic goes through the
// server (internal/session/exit.go).
const exitLine = "All internet traffic of this device goes through the other device"

// applyKillSwitch engages the filters while the switch is on and a session
// sends all traffic through the server, or reconnects after one did; it
// releases them otherwise (Disconnect, the end, the switch off). UI thread.
func (a *app) applyKillSwitch() {
	if !a.killToggle.on || !a.exitActive || !a.eng.Running() {
		a.ks.release()
		return
	}
	if err := a.ks.engage(); err != nil {
		a.detail.SetText("The kill switch could not start: " + err.Error())
	}
}

// tunnelLUID is the tunnel interface's LUID, or 0 if it does not exist.
func tunnelLUID() uint64 {
	ifc, err := net.InterfaceByName(tunnelName)
	if err != nil {
		return 0
	}
	row := windows.MibIfRow2{InterfaceIndex: uint32(ifc.Index)}
	if windows.GetIfEntry2Ex(windows.MibIfEntryNormal, &row) != nil {
		return 0
	}
	return row.InterfaceLuid
}
