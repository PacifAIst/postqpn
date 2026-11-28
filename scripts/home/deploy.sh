#!/usr/bin/env bash
# shellcheck disable=SC2029
# (SC2029: the remote commands are built here on purpose, with sudo or not.)
# SPDX-License-Identifier: MIT
#
# PostQPN: set up your VPS once, from a Linux PC or a Mac. It asks for the
# VPS's address, sets up a password-free SSH login, copies PostQPN to the
# VPS and installs it there as a service (vps-setup.sh). After that,
# ./run.sh connects. Running it again updates the VPS.
#
#   ./deploy.sh               set up or update the VPS
#   ./deploy.sh --uninstall   remove PostQPN from the VPS
set -uo pipefail

HERE=$(cd "$(dirname "$0")" && pwd)
CFG_DIR=${XDG_CONFIG_HOME:-$HOME/.config}/postqpn
CFG=$CFG_DIR/vps.txt

ok() { printf '\033[32mOK:\033[0m %s\n' "$*"; }
fail() {
  printf '\033[31mPROBLEM:\033[0m %s\n' "$1"
  [ -n "${2:-}" ] && printf '\033[33mWhat to do:\033[0m %s\n' "$2"
  exit 1
}

echo "PostQPN: setting up your VPS"
echo
if ! command -v ssh >/dev/null || ! command -v scp >/dev/null; then
  fail "the SSH client is missing" "install it (Debian/Ubuntu: sudo apt install openssh-client; macOS has it)"
fi
for f in linux-amd64/postqpn linux-arm64/postqpn vps-setup.sh; do
  [ -f "$HERE/$f" ] || fail "this folder is incomplete: $f is missing" "unzip the whole postqpn-desktop download again and run deploy.sh from it"
done

VPS=""
USER_NAME=root
if [ -f "$CFG" ]; then
  VPS=$(sed -n 1p "$CFG")
  u=$(sed -n 2p "$CFG")
  [ -n "$u" ] && USER_NAME=$u
fi
read -r -p "Your VPS address (its IP address or name)${VPS:+ [$VPS]}: " in
[ -n "$in" ] && VPS=$in
[ -n "$VPS" ] || fail "no VPS address given" "your VPS provider shows it in its panel, for example 203.0.113.10"
for try in 1 2 3; do
  read -r -p "Login user on the VPS: press Enter for $USER_NAME (not the password: SSH asks for it later): " in
  [ -z "$in" ] && break
  if [[ $in =~ ^[a-z_][a-z0-9_.-]{0,31}$ ]]; then
    USER_NAME=$in
    break
  fi
  echo "That does not look like a user name (if it was the password: do not type it here, SSH asks for it later)."
  [ "$try" = 3 ] && fail "no valid user name given" "press Enter for root, or type the user name your VPS provider gave you"
done
TARGET="$USER_NAME@$VPS"
OPTS=(-o StrictHostKeyChecking=accept-new -o ConnectTimeout=10)

echo "Checking that $VPS answers on port 22 (SSH)..."
if command -v nc >/dev/null; then
  nc -z -w 8 "$VPS" 22 2>/dev/null || fail "$VPS does not answer on port 22 (SSH)" "check the address, that the VPS is running, and that SSH is allowed in its firewall"
fi

KEY=$HOME/.ssh/id_ed25519
if [ ! -f "$KEY" ]; then
  mkdir -p "$HOME/.ssh" && chmod 700 "$HOME/.ssh"
  ssh-keygen -q -t ed25519 -N "" -f "$KEY" || fail "could not create an SSH key"
  ok "SSH key created for this computer"
fi
if ! ssh "${OPTS[@]}" -o BatchMode=yes "$TARGET" true 2>/dev/null; then
  echo "Installing this computer's key on the VPS. Type the VPS password when asked (only this once)."
  ssh "${OPTS[@]}" "$TARGET" 'umask 077; mkdir -p ~/.ssh && cat >> ~/.ssh/authorized_keys' <"$KEY.pub"
  ssh "${OPTS[@]}" -o BatchMode=yes "$TARGET" true 2>/dev/null ||
    fail "the login to $TARGET still asks for a password" "check the user and password; some VPS allow only keys: add $KEY.pub in your provider's panel"
fi
ok "SSH login to $TARGET works without a password"

SUDO=""
if [ "$USER_NAME" != root ]; then
  ssh "${OPTS[@]}" -o BatchMode=yes "$TARGET" 'sudo -n true' 2>/dev/null ||
    fail "$USER_NAME cannot use sudo without a password" "log in as root, or allow passwordless sudo for this user"
  SUDO="sudo "
fi

if [ "${1:-}" = --uninstall ]; then
  scp "${OPTS[@]}" -q "$HERE/vps-setup.sh" "$TARGET:/tmp/postqpn-setup.sh" || fail "copying to the VPS failed"
  ssh "${OPTS[@]}" "$TARGET" "${SUDO}bash /tmp/postqpn-setup.sh --uninstall; rc=\$?; rm -f /tmp/postqpn-setup.sh; exit \$rc" ||
    fail "removing PostQPN from the VPS failed (see above)"
  rm -f "$CFG"
  ok "PostQPN removed from the VPS"
  exit 0
fi

ARCH=$(ssh "${OPTS[@]}" -o BatchMode=yes "$TARGET" 'uname -sm')
case "$ARCH" in
"Linux x86_64" | "Linux amd64") FOLDER=linux-amd64 ;;
"Linux aarch64" | "Linux arm64") FOLDER=linux-arm64 ;;
*) fail "the VPS runs '$ARCH'; PostQPN needs Linux on x86-64 or ARM64" ;;
esac

echo
printf '\033[33m%s\033[0m\n' "Your devices will send their internet traffic out through this VPS, so websites see the VPS address."
printf '\033[33m%s\033[0m\n' "That traffic looks like yours to the rest of the Internet: you are responsible for it. Use it only for your own devices or people you trust; your VPS provider's terms apply."
read -r -p "Type yes to continue: " ans
[ "$(printf '%s' "$ans" | tr '[:upper:]' '[:lower:]')" = yes ] || fail "not confirmed, nothing was changed" "run deploy.sh again when you are ready"

echo "Copying PostQPN to the VPS..."
scp "${OPTS[@]}" -q "$HERE/$FOLDER/postqpn" "$TARGET:/tmp/postqpn-upload" || fail "copying the program to the VPS failed" "check that the VPS has free disk space"
scp "${OPTS[@]}" -q "$HERE/vps-setup.sh" "$TARGET:/tmp/postqpn-setup.sh" || fail "copying the setup script to the VPS failed"
ssh "${OPTS[@]}" "$TARGET" "${SUDO}bash /tmp/postqpn-setup.sh /tmp/postqpn-upload; rc=\$?; rm -f /tmp/postqpn-setup.sh; exit \$rc" ||
  fail "the VPS setup did not finish (the reason is above)"

mkdir -p "$CFG_DIR"
printf '%s\n%s\n' "$VPS" "$USER_NAME" >"$CFG"
echo
ok "your VPS is ready. Next: ./run.sh to connect"
