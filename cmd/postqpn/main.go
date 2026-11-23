// SPDX-License-Identifier: AGPL-3.0-only

// Command postqpn connects your own devices through a private,
// post-quantum-encrypted tunnel without accounts or servers.
//
// This is the Phase 0 skeleton: no subcommand works yet. The design lives in
// docs/ARCHITECTURE.md and docs/PROTOCOL.md.
package main

import (
	"fmt"
	"os"
)

// version is overwritten at release time with -ldflags "-X main.version=...".
var version = "0.0.0-dev"

// exitUsage is the documented exit code for "this command is not available"
// (see docs/ARCHITECTURE.md, "Exit codes").
const exitUsage = 2

func main() {
	if len(os.Args) == 2 && os.Args[1] == "version" {
		fmt.Println("postqpn", version)
		return
	}
	fmt.Fprintln(os.Stderr, "postqpn "+version+": nothing works yet (Phase 0 design skeleton).")
	fmt.Fprintln(os.Stderr, "What you can do: read docs/ARCHITECTURE.md and docs/PROTOCOL.md, or wait for Phase 1.")
	os.Exit(exitUsage)
}
