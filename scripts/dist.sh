#!/usr/bin/env bash
# SPDX-License-Identifier: MIT
#
# Builds the owner's test binaries (docs/OWNER_TASKS.md) into dist/, which is
# never committed and never published as a release:
#
#   dist/phase2/  pairing test build: no tunnel, never needs admin rights (T1)
#   dist/phase3/  full build with the tunnel (T3 Windows, T4 Mac); on Windows
#                 each architecture has its own folder with its wintun.dll
#
# Each folder has README.txt (which test, which file, which command) and
# SHA256SUMS. Needs Go and unzip; downloads Wintun 0.14.1 once into
# dist/.cache and checks its SHA-256 (docs/DEPENDENCIES.md section 5).
#
#   scripts/dist.sh
set -euo pipefail

ROOT=$(cd "$(dirname "$0")/.." && pwd)
cd "$ROOT"

WINTUN_URL=https://www.wintun.net/builds/wintun-0.14.1.zip
WINTUN_SHA256=07c256185d6ee3652e09fa55c0b673e2624b565e02c4b9091c79ca7d2f24ef51
TARGETS="linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64 windows/arm64"

commit=$(git rev-parse --short HEAD)
if [ -n "$(git status --porcelain -- '*.go' go.mod go.sum)" ]; then
  echo "dist: uncommitted Go changes; commit first so the version names the code" >&2
  exit 1
fi
today=$(date -u +%Y-%m-%d)

mkdir -p dist/.cache
zip=dist/.cache/wintun-0.14.1.zip
if [ ! -f "$zip" ]; then
  curl -sSfL -o "$zip.part" "$WINTUN_URL"
  mv "$zip.part" "$zip"
fi
got=$(sha256sum "$zip" | cut -c1-64)
if [ "$got" != "$WINTUN_SHA256" ]; then
  rm -f "$zip"
  echo "dist: wintun zip SHA-256 mismatch ($got)" >&2
  exit 1
fi

# Old flat layout from Phase 2, replaced by the two folders.
rm -rf dist/postqpn-* dist/SHA256SUMS
# Empty the folders instead of deleting them: on Windows a folder that a
# terminal has open cannot be deleted, but its contents can.
mkdir -p dist/phase2 dist/phase3
find dist/phase2 dist/phase3 -mindepth 1 -delete

build() { # build PHASE GOOS GOARCH OUT EXTRA_LDFLAGS
  CGO_ENABLED=0 GOOS=$2 GOARCH=$3 go build -trimpath \
    -ldflags "-s -w -X main.version=0.1.0-$1+$commit $5" -o "$4" ./cmd/postqpn
}

for t in $TARGETS; do
  os=${t%/*}
  arch=${t#*/}
  ext=""
  [ "$os" = windows ] && ext=.exe
  build phase2 "$os" "$arch" "dist/phase2/postqpn-phase2-$os-$arch$ext" "-X main.testBuild=no-tunnel"
  if [ "$os" = windows ]; then
    d=dist/phase3/windows-$arch
    mkdir -p "$d"
    build phase3 "$os" "$arch" "$d/postqpn-phase3-$os-$arch.exe" ""
    unzip -p "$zip" "wintun/bin/$arch/wintun.dll" >"$d/wintun.dll"
    unzip -p "$zip" wintun/LICENSE.txt >"$d/wintun-LICENSE.txt"
  else
    build phase3 "$os" "$arch" "dist/phase3/postqpn-phase3-$os-$arch" ""
  fi
done

cat >dist/phase2/README.txt <<EOF
PostQPN test binaries - PHASE 2 (pairing test build, NO tunnel)
Version 0.1.0-phase2+$commit, built $today from commit $commit.
Experimental, unaudited. Not a release.

These binaries pair two devices through an invite file on your web space,
find a direct path through the NATs, and keep refreshing post-quantum keys.
They never create a network interface and never need administrator rights.
("postqpn version" says: test build without the tunnel.)

Which test: docs/OWNER_TASKS.md, task T1 (two networks, invite file on your
web space). Follow T1 step by step; it has every command.

Pick the file for each machine:
  Windows, Intel or AMD processor        postqpn-phase2-windows-amd64.exe
  Windows on ARM (Snapdragon)            postqpn-phase2-windows-arm64.exe
  Mac with Apple chip (M1, M2, M3, M4)   postqpn-phase2-darwin-arm64
  Mac with Intel chip                    postqpn-phase2-darwin-amd64
  Linux x86-64                           postqpn-phase2-linux-amd64
  Linux ARM64 (e.g. Raspberry Pi 64-bit) postqpn-phase2-linux-arm64

The commands, in short (T1 has the exact ones):
  Inviter:  invite --url https://<your domain>/pq/ --report t1-inviter.txt
  Joiner:   join --report t1-joiner.txt "<the link the inviter printed>"

Check a copied file against SHA256SUMS:
  Windows PowerShell:  Get-FileHash .\postqpn-phase2-windows-amd64.exe
  Mac:                 shasum -a 256 postqpn-phase2-darwin-arm64
  Linux:               sha256sum -c SHA256SUMS --ignore-missing
EOF

cat >dist/phase3/README.txt <<EOF
PostQPN test binaries - PHASE 3 (full build, WITH the tunnel)
Version 0.1.0-phase3+$commit, built $today from commit $commit.
Experimental, unaudited. Not a release.

These binaries create a real network interface: run them as administrator
(Windows: right-click PowerShell, "Run as administrator" / "Ejecutar como
administrador"; Mac and Linux: sudo). Without administrator rights, add
--no-tunnel: pairing and post-quantum keys still run, without an interface.

Which test: docs/OWNER_TASKS.md, task T3 (real Windows PC) and task T4 (real
Mac). Follow them step by step; they have every command.

Pick the file for each machine:
  Windows, Intel or AMD processor   folder windows-amd64\\ (the .exe AND its
                                    wintun.dll must stay in the same folder)
  Windows on ARM (Snapdragon)       folder windows-arm64\\ (same rule)
  Mac with Apple chip (M1-M4)       postqpn-phase3-darwin-arm64
  Mac with Intel chip               postqpn-phase3-darwin-amd64
  Linux x86-64                      postqpn-phase3-linux-amd64
  Linux ARM64                       postqpn-phase3-linux-arm64

wintun.dll is Wintun 0.14.1 by WireGuard LLC, unmodified, redistributed under
its prebuilt-binaries licence (wintun-LICENSE.txt next to it).

The commands, in short (T3/T4 have the exact ones):
  Inviter:  invite --text --report t3-inviter.txt
  Joiner:   join --report t3-joiner.txt "<the PQN1-... code>"
  Then from the other device:  ping 10.77.0.1  (or the address printed in
  the "Tunnel up" line)

Check a copied file against SHA256SUMS:
  Windows PowerShell:  Get-FileHash .\\windows-amd64\\postqpn-phase3-windows-amd64.exe
  Mac:                 shasum -a 256 postqpn-phase3-darwin-arm64
  Linux:               sha256sum -c SHA256SUMS --ignore-missing
EOF

(cd dist/phase2 && sha256sum postqpn-phase2-* >SHA256SUMS)
(cd dist/phase3 && sha256sum postqpn-phase3-* windows-*/postqpn-* windows-*/wintun.dll >SHA256SUMS)

echo "dist: built version 0.1.0-phaseN+$commit"
find dist/phase2 dist/phase3 -type f | sort | while read -r f; do
  printf '%10s  %s\n' "$(wc -c <"$f")" "$f"
done
