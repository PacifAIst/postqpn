// SPDX-License-Identifier: MIT

// Command postqpn-tray is PostQPN for Windows as a small window with an
// icon next to the clock, for people who prefer clicking to typing. It has
// the Android app's features: paste an invite and connect, reconnect to the
// remembered server with one tap (and by itself when a connection drops),
// "Use as VPN" and "Remember this server" (both on by default), speed and
// data used, the safety number and the details, and a donate button. It
// runs the same Go code as the command line, which stays as it is: run.bat
// and postqpn.exe keep working, and both share the remembered servers.
//
// It needs administrator rights (Wintun creates the tunnel interface), so
// its manifest asks Windows to elevate it (winres/winres.json, embedded at
// build time with go-winres). On other systems it only points to postqpn.
package main

// version is set at build time (-ldflags "-X main.version=…").
var version = "dev"
