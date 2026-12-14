// SPDX-License-Identifier: MIT

//go:build !windows

package main

import (
	"fmt"
	"os"
)

// The tray app is for Windows; elsewhere the command line is the program.
func main() {
	fmt.Fprintf(os.Stderr, "postqpn-tray %s is the Windows tray app. On this system use postqpn (docs/guides/install.md).\n", version)
	os.Exit(2)
}
