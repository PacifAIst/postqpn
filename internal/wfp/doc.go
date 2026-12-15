// SPDX-License-Identifier: MIT

// Package wfp is the Windows tray app's kill switch: Windows Filtering
// Platform rules that block all traffic except this program, a tunnel
// interface, loopback, DHCP and IPv6 neighbour discovery. The rules live in
// a dynamic WFP session, so Windows removes them when the program ends or
// crashes.
//
// It is WireGuard for Windows' tunnel/firewall package (v1.1.1, MIT,
// Copyright WireGuard LLC; LICENSE in this folder), copied rather than
// imported because of one change: WireGuard permits its own traffic by the
// executable's path AND its Windows service's SID, which only a service
// has, so in a desktop program EnableFirewall fails ("The specified group
// does not exist"). Here permitSelf matches the executable's path alone,
// and the then unused service-SID helper and the commented-out Hyper-V rule
// are gone. Everything else is unchanged apart from the package name, the
// build tags (the files are Windows-only) and the header lines.
package wfp
