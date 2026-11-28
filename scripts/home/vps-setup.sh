#!/usr/bin/env bash
# SPDX-License-Identifier: MIT
#
# PostQPN server setup. deploy.ps1 / deploy.sh copy this file and the
# program to the VPS and run it there as root:
#
#   bash vps-setup.sh /tmp/postqpn-upload     install or update, start the service
#   bash vps-setup.sh --uninstall             remove the service and the program
#
# It checks everything a VPS needs for PostQPN, installs what is missing
# (iptables), installs the program as /usr/local/bin/postqpn and runs
# `postqpn serve --offer-exit` as a system service, so remembered devices
# can reconnect (and use this server as their VPN) without anyone logging
# in, also after a reboot. Running it again is safe.
set -euo pipefail

PORT=51900
BIN=/usr/local/bin/postqpn
UNIT=/etc/systemd/system/postqpn-serve.service

ok() { printf 'OK: %s\n' "$*"; }
note() { printf 'NOTE: %s\n' "$*"; }
fail() {
  printf 'PROBLEM: %s\n' "$1"
  [ -n "${2:-}" ] && printf 'What to do: %s\n' "$2"
  exit 1
}

[ "$(id -u)" -eq 0 ] || fail "this setup needs root" "log in as root, or use a user with passwordless sudo"
[ "$(uname -s)" = Linux ] || fail "the server must run Linux (this is $(uname -s))"

if [ "${1:-}" = --uninstall ]; then
  if command -v systemctl >/dev/null; then
    systemctl disable --now postqpn-serve >/dev/null 2>&1 || true
    rm -f "$UNIT"
    systemctl daemon-reload || true
  fi
  if command -v ufw >/dev/null; then ufw delete allow "$PORT/udp" >/dev/null 2>&1 || true; fi
  if command -v firewall-cmd >/dev/null && firewall-cmd --state >/dev/null 2>&1; then
    firewall-cmd --remove-port="$PORT/udp" --permanent >/dev/null 2>&1 && firewall-cmd --reload >/dev/null 2>&1 || true
  fi
  rm -f "$BIN"
  ok "PostQPN removed from this server. Remembered devices are still listed in /var/lib/postqpn; delete that folder to forget them all."
  exit 0
fi

NEW=${1:-}
[ -n "$NEW" ] && [ -s "$NEW" ] || fail "the uploaded program is missing" "run deploy again"

case "$(uname -m)" in
x86_64 | amd64 | aarch64 | arm64) ;;
*) fail "this processor type is not supported: $(uname -m)" "use a VPS with an x86-64 or ARM64 processor" ;;
esac
if ! command -v systemctl >/dev/null || [ ! -d /run/systemd/system ]; then
  fail "this server has no systemd, which keeps PostQPN running" "use a VPS with Ubuntu, Debian, Fedora, Rocky or Alma Linux"
fi
[ -c /dev/net/tun ] || fail "/dev/net/tun is missing, so this VPS cannot create tunnels (some container VPS types, OpenVZ or LXC, lack it)" "ask your provider to enable TUN/TAP, or use a KVM VPS"

if ! command -v iptables >/dev/null; then
  echo "Installing iptables…"
  if command -v apt-get >/dev/null; then
    DEBIAN_FRONTEND=noninteractive apt-get update -qq >/dev/null && DEBIAN_FRONTEND=noninteractive apt-get install -y -qq iptables >/dev/null
  elif command -v dnf >/dev/null; then
    dnf install -y -q iptables >/dev/null
  elif command -v yum >/dev/null; then
    yum install -y -q iptables >/dev/null
  else
    fail "iptables is missing and no package manager was found" "install iptables, then run deploy again"
  fi
  command -v iptables >/dev/null || fail "iptables could not be installed" "install iptables by hand, then run deploy again"
  ok "iptables installed"
fi
iptables -t nat -S >/dev/null 2>&1 || fail "iptables cannot use the NAT table here (some container VPS types forbid it)" "use a KVM VPS"

chmod +x "$NEW"
"$NEW" version >/dev/null 2>&1 || fail "the uploaded program does not run on this server (wrong processor type?)" "run deploy again; it picks the right one"
if [ -x "$BIN" ] && cmp -s "$NEW" "$BIN"; then
  ok "PostQPN is already up to date ($("$BIN" version))"
else
  # A running program cannot be overwritten on Linux, but it can be replaced.
  cp "$NEW" "$BIN.new"
  chmod 755 "$BIN.new"
  mv -f "$BIN.new" "$BIN"
  ok "PostQPN installed: $("$BIN" version)"
fi
rm -f "$NEW"

if command -v ss >/dev/null; then
  other=$(ss -Hulpn "sport = :$PORT" 2>/dev/null | grep -v '"postqpn"' || true)
  [ -z "$other" ] || fail "UDP port $PORT is used by another program: $other" "stop that program, then run deploy again"
fi

cat >"$UNIT" <<EOF
[Unit]
Description=PostQPN: remembered devices reconnect and may use this server as their VPN
After=network-online.target
Wants=network-online.target

[Service]
ExecStart=$BIN serve --offer-exit --port $PORT
Restart=on-failure
RestartSec=3

[Install]
WantedBy=multi-user.target
EOF
systemctl daemon-reload
systemctl enable postqpn-serve >/dev/null 2>&1
systemctl restart postqpn-serve
sleep 1
if ! systemctl is-active --quiet postqpn-serve; then
  journalctl -u postqpn-serve -n 8 --no-pager 2>/dev/null || true
  fail "the PostQPN service did not start (its last lines are above)" "send these lines when you report the problem"
fi
ok "PostQPN service running on UDP $PORT (it starts again after a reboot)"

if command -v ufw >/dev/null && ufw status 2>/dev/null | grep -q "Status: active"; then
  ufw allow "$PORT/udp" >/dev/null && ok "firewall (ufw): UDP $PORT open"
fi
if command -v firewall-cmd >/dev/null && firewall-cmd --state >/dev/null 2>&1; then
  firewall-cmd --add-port="$PORT/udp" --permanent >/dev/null && firewall-cmd --reload >/dev/null && ok "firewall (firewalld): UDP $PORT open"
fi
note "if your VPS provider has a firewall in its web panel, allow UDP $PORT there too."
ok "server ready"
