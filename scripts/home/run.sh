#!/usr/bin/env bash
# shellcheck disable=SC2029
# (SC2029: the remote commands are built here on purpose, with sudo or not.)
# SPDX-License-Identifier: MIT
#
# PostQPN: connect this Linux PC or Mac to your VPS, as a VPN. The first
# time, it pairs this computer with the VPS through SSH (deploy.sh set that
# up), so no codes need copying; after that it reconnects without codes.
# Press Ctrl+C to disconnect.
#
#   ./run.sh          connect
#   ./run.sh --pair   pair again (after the VPS was reinstalled or forgot this computer)
set -uo pipefail

HERE=$(cd "$(dirname "$0")" && pwd)
CFG=${XDG_CONFIG_HOME:-$HOME/.config}/postqpn/vps.txt
TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT

ok() { printf '\033[32mOK:\033[0m %s\n' "$*"; }
warn() { printf '\033[33mWARNING:\033[0m %s\n' "$*"; }
fail() {
  printf '\033[31mPROBLEM:\033[0m %s\n' "$1"
  [ -n "${2:-}" ] && printf '\033[33mWhat to do:\033[0m %s\n' "$2"
  exit 1
}

# 1. The program for this computer.
case "$(uname -s) $(uname -m)" in
"Linux x86_64") FOLDER=linux-amd64 ;;
"Linux aarch64") FOLDER=linux-arm64 ;;
"Darwin arm64") FOLDER=macos-apple ;;
"Darwin x86_64") FOLDER=macos-intel ;;
*) fail "this system is not supported: $(uname -sm)" "PostQPN runs on Linux and macOS (x86-64, ARM64), Windows and Android" ;;
esac
BIN=$HERE/$FOLDER/postqpn
[ -f "$BIN" ] || fail "$FOLDER/postqpn is missing" "unzip the whole postqpn-desktop download again and run run.sh from it"
if [ -f "$HERE/SHA256SUMS" ]; then
  want=$(grep " $FOLDER/postqpn\$" "$HERE/SHA256SUMS" | cut -c1-64)
  if command -v sha256sum >/dev/null; then got=$(sha256sum "$BIN" | cut -c1-64); else got=$(shasum -a 256 "$BIN" | cut -c1-64); fi
  [ -z "$want" ] || [ "$want" = "$got" ] || fail "$FOLDER/postqpn does not match its checksum (damaged or changed)" "download postqpn-desktop again"
fi
chmod +x "$BIN" 2>/dev/null
if [ "$(uname -s)" = Darwin ]; then xattr -d com.apple.quarantine "$BIN" 2>/dev/null || true; fi

# 2. Administrator rights (the tunnel needs them).
if [ "$(id -u)" -ne 0 ]; then
  command -v sudo >/dev/null || fail "sudo is missing" "run run.sh as root"
  echo "PostQPN needs administrator rights for the tunnel: type your password if asked (nothing appears while you type)."
  sudo -v || fail "no administrator rights" "run ./run.sh again and type your password"
  SUDO=sudo
else
  SUDO=""
fi
VER=$($SUDO "$BIN" version 2>&1) || fail "postqpn does not start on this computer" "download postqpn-desktop again; on a Mac, allow it in System Settings > Privacy & Security"
ok "$VER"

# 3. Already running?
if pgrep -x postqpn >/dev/null 2>&1; then
  read -r -p "PostQPN is already running here. Stop it and connect again? (yes/no): " ans
  [ "$ans" = yes ] || exit 0
  $SUDO "$BIN" down >/dev/null 2>&1 || true
  sleep 2
  $SUDO pkill -x postqpn 2>/dev/null || true
  ok "the old session was stopped"
fi

# 4. Another VPN fights over the routes (Linux: WireGuard, OpenVPN, Tailscale…).
if [ "$(uname -s)" = Linux ] && command -v ip >/dev/null; then
  other=$(ip -o link show up 2>/dev/null | grep -oE ': (wg[^:@]*|tun[^:@]*|tap[^:@]*|tailscale[^:@]*|nordlynx|proton[^:@]*)' | cut -c3- | tr '\n' ' ')
  [ -z "$other" ] || warn "another VPN seems to be on ($other). Two VPNs at once fight over the routes: turn the other one off."
fi

# 5. The Internet.
if command -v curl >/dev/null; then
  curl -s -m 6 -o /dev/null https://1.1.1.1 || fail "this computer has no Internet connection" "connect to a network, then run run.sh again"
fi

# 6. Paired already? Then reconnect without codes.
if [ "${1:-}" = --pair ] || ! $SUDO "$BIN" devices 2>/dev/null | grep -q 'Remembered servers'; then
  [ -f "$CFG" ] || fail "this computer does not know your VPS yet" "run ./deploy.sh first"
  VPS=$(sed -n 1p "$CFG")
  USER_NAME=$(sed -n 2p "$CFG")
  [ -n "$USER_NAME" ] || USER_NAME=root
  TARGET="$USER_NAME@$VPS"
  RSUDO=""
  [ "$USER_NAME" = root ] || RSUDO="sudo "
  OPTS=(-o BatchMode=yes -o ConnectTimeout=10 -o StrictHostKeyChecking=accept-new)
  ssh "${OPTS[@]}" "$TARGET" true 2>/dev/null || fail "the SSH login to $TARGET does not work" "run ./deploy.sh again"
  remote=$(ssh "${OPTS[@]}" "$TARGET" 'date +%s' 2>/dev/null)
  if [ -n "$remote" ]; then
    d=$((remote - $(date +%s)))
    [ "${d#-}" -le 60 ] || warn "the clocks of this computer and the VPS differ by ${d#-} seconds; turn on automatic time on both, or the connection may be refused"
  fi
  echo "Pairing this computer with your VPS (once; about 20 seconds)..."
  mkfifo "$TMP/in"
  ssh "${OPTS[@]}" -o ServerAliveInterval=15 "$TARGET" "${RSUDO}postqpn invite --text --foreground --offer-exit --remember 2>&1" <"$TMP/in" >"$TMP/vps.out" 2>&1 &
  PID_V=$!
  exec 3>"$TMP/in"
  code=""
  for _ in $(seq 1 400); do
    code=$(grep -oE 'PQN1-[A-Za-z0-9_-]+\.[A-Z2-7]{52}' "$TMP/vps.out" 2>/dev/null | head -1)
    [ -n "$code" ] && break
    kill -0 $PID_V 2>/dev/null || break
    sleep 0.1
  done
  sed 's/^/  [VPS] /' "$TMP/vps.out"
  [ -n "$code" ] || fail "the VPS did not make an invite (its lines are above)" "run ./deploy.sh again; if it keeps failing, report these lines"
  $SUDO "$BIN" join --foreground --remember --exit-after-pings 2 "$code" >"$TMP/pc.out" 2>&1 &
  PID_J=$!
  reply=""
  for _ in $(seq 1 400); do
    reply=$(grep -oE 'PQR1-[A-Za-z0-9_-]{360}' "$TMP/pc.out" 2>/dev/null | head -1)
    [ -n "$reply" ] && break
    kill -0 $PID_J 2>/dev/null || break
    sleep 0.1
  done
  [ -n "$reply" ] && echo "$reply" >&3 # the reply code goes back through SSH
  wait $PID_J
  exec 3>&-
  wait $PID_V
  sed 's/^/  [PC]  /' "$TMP/pc.out"
  sn_pc=$(grep -oE 'Safety number: [0-9]{3} [0-9]{3}' "$TMP/pc.out" | head -1 | cut -c16-)
  sn_vps=$(grep -oE 'Safety number: [0-9]{3} [0-9]{3}' "$TMP/vps.out" | head -1 | cut -c16-)
  [ -z "$sn_pc" ] || [ -z "$sn_vps" ] || [ "$sn_pc" = "$sn_vps" ] ||
    fail "the safety numbers differ ($sn_pc here, $sn_vps on the VPS): someone may be in the middle" "do not use this connection; check your network and run ./run.sh --pair again"
  grep -q 'This server is remembered' "$TMP/pc.out" || fail "the pairing did not finish (the lines are above)" "run ./run.sh again; if it keeps failing, run ./deploy.sh again"
  ok "paired, safety numbers match ($sn_pc); from now on run.sh connects without codes"
fi

echo
echo "Connecting to your VPS. All internet traffic of this computer goes through it until you press Ctrl+C."
echo
rc=0
$SUDO "$BIN" connect --exit-via-peer || rc=$?
echo
case $rc in
0 | 130) ok "disconnected" ;;
5) echo "The VPS did not answer. Check that it is running; if it was reinstalled, run ./deploy.sh, then ./run.sh --pair." ;;
7) echo "The VPS ended the connection. Run ./run.sh again to reconnect." ;;
8) echo "The connection was lost (network change?). Run ./run.sh again to reconnect." ;;
*) echo "PostQPN ended with exit code $rc (the reason is above). See docs/guides/troubleshooting.md." ;;
esac
exit $rc
