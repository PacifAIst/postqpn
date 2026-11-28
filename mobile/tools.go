// SPDX-License-Identifier: MIT

//go:build tools

// Keeps golang.org/x/mobile in go.mod: gomobile bind needs its bind
// package, which only the generated code imports (android/build.sh).
package mobile

import _ "golang.org/x/mobile/bind"
