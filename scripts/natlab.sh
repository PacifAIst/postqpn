#!/usr/bin/env bash
# SPDX-License-Identifier: AGPL-3.0-only
#
# NAT lab: pairs two PostQPN peers through simulated NATs built from Linux
# network namespaces, and records which NAT combinations connect.
# See docs/TESTING.md section 4.
#
#   sudo scripts/natlab.sh                 # full matrix
#   sudo scripts/natlab.sh easy:hard       # one scenario
#
# Needs: Linux (or WSL2), root, iproute2, iptables (for NAT scenarios).
# Binaries: built with `go` if available, otherwise set POSTQPN_BIN and
# NATLAB_STUN_BIN to prebuilt linux binaries.
#
# Topology (one scenario):
#
#   host-a 10.1.0.2 ── 10.1.0.1 nat-a 198.18.1.2 ──┐
#                                                   inet (STUN 198.18.100.1, .2)
#   host-b 10.2.0.2 ── 10.2.0.1 nat-b 198.18.2.2 ──┘
#
# NAT types: none  = hosts get public 198.18.x addresses directly
#            easy  = MASQUERADE (endpoint-independent mapping)
#            hard  = MASQUERADE --random-fully (endpoint-dependent, "symmetric")
# Linux connection tracking filters by address AND port, which is what most
# home routers do too.

set -euo pipefail

ROOT=$(cd "$(dirname "$0")/.." && pwd)
WORK=$(mktemp -d /tmp/natlab.XXXXXX)
NS=(pq-inet pq-nat-a pq-nat-b pq-host-a pq-host-b)
STUN1=198.18.100.1
STUN2=198.18.100.2
TIMEOUT=100

die() { echo "natlab: $*" >&2; exit 2; }
[ "$(id -u)" -eq 0 ] || die "run as root (it creates network namespaces)"
command -v ip >/dev/null || die "iproute2 (ip) is missing"

if [ -z "${POSTQPN_BIN:-}" ] || [ -z "${NATLAB_STUN_BIN:-}" ]; then
  command -v go >/dev/null || die "no Go toolchain: set POSTQPN_BIN and NATLAB_STUN_BIN to prebuilt linux binaries"
  (cd "$ROOT" && CGO_ENABLED=0 go build -o "$WORK/postqpn" ./cmd/postqpn && CGO_ENABLED=0 go build -o "$WORK/natlab-stun" ./tools/natlab-stun)
  POSTQPN_BIN=$WORK/postqpn
  NATLAB_STUN_BIN=$WORK/natlab-stun
fi

cleanup() {
  for n in "${NS[@]}"; do ip netns pids "$n" 2>/dev/null | xargs -r kill 2>/dev/null || true; done
  for n in "${NS[@]}"; do ip netns del "$n" 2>/dev/null || true; done
}
trap 'cleanup; rm -rf "$WORK"' EXIT

nsx() { local n=$1; shift; ip netns exec "$n" "$@"; }

veth() { # veth NS1 IF1 ADDR1 NS2 IF2 ADDR2
  ip link add "$2" netns "$1" type veth peer name "$5" netns "$4"
  nsx "$1" ip addr add "$3" dev "$2"; nsx "$1" ip link set "$2" up
  nsx "$4" ip addr add "$6" dev "$5"; nsx "$4" ip link set "$5" up
}

setup() { # setup NAT_A NAT_B
  cleanup
  for n in "${NS[@]}"; do ip netns add "$n"; nsx "$n" ip link set lo up; done
  for n in pq-inet pq-nat-a pq-nat-b; do nsx "$n" sysctl -qw net.ipv4.ip_forward=1; done
  nsx pq-inet ip addr add $STUN1/32 dev lo
  nsx pq-inet ip addr add $STUN2/32 dev lo
  veth pq-inet i-a 198.18.1.1/24 pq-nat-a wan 198.18.1.2/24
  veth pq-inet i-b 198.18.2.1/24 pq-nat-b wan 198.18.2.2/24
  for side in a b; do
    local t; [ "$side" = a ] && t=$1 || t=$2
    local i; [ "$side" = a ] && i=1 || i=2
    nsx pq-nat-$side ip route add default via 198.18.$i.1
    if [ "$t" = none ]; then
      # The host sits directly on the public side: route a public /32 to it.
      veth pq-nat-$side lan 198.18.$((i + 10)).1/24 pq-host-$side eth0 198.18.$((i + 10)).2/24
      nsx pq-host-$side ip route add default via 198.18.$((i + 10)).1
      nsx pq-inet ip route add 198.18.$((i + 10)).0/24 via 198.18.$i.2
    else
      command -v iptables >/dev/null || die "iptables is missing (needed for NAT scenarios); try: apt install iptables"
      veth pq-nat-$side lan 10.$i.0.1/24 pq-host-$side eth0 10.$i.0.2/24
      nsx pq-host-$side ip route add default via 10.$i.0.1
      local extra=""; [ "$t" = hard ] && extra="--random-fully"
      nsx pq-nat-$side iptables -t nat -A POSTROUTING -o wan -j MASQUERADE $extra
    fi
  done
  nsx pq-inet "$NATLAB_STUN_BIN" -listen $STUN1:3478 >/dev/null 2>&1 &
  nsx pq-inet "$NATLAB_STUN_BIN" -listen $STUN2:3478 >/dev/null 2>&1 &
  sleep 0.3
}

waitgrep() { # waitgrep FILE REGEX SECONDS: print the first match, or fail
  local i m
  for ((i = 0; i < $3 * 10; i++)); do
    m=$(grep -oE "$2" "$1" 2>/dev/null | head -1 || true)
    if [ -n "$m" ]; then echo "$m"; return 0; fi
    sleep 0.1
  done
  return 1
}

scenario() { # scenario NAT_A NAT_B → prints one result row
  local a=$1 b=$2 out_a=$WORK/$1-$2.a out_b=$WORK/$1-$2.b fifo=$WORK/$1-$2.fifo
  setup "$a" "$b"
  local flags=(--stun $STUN1:3478 --stun $STUN2:3478 --no-status)
  mkfifo "$fifo"
  # Only the inviter stops after 3 answered pings; the joiner then sees the
  # close. A failing inviter gives up on its own (60 s probing, 30 s for the
  # first post-quantum round).
  nsx pq-host-a "$POSTQPN_BIN" invite --text --expires 1m --exit-after-pings 3 "${flags[@]}" <"$fifo" >"$out_a" 2>&1 &
  local pid_a=$!
  exec 3>"$fifo" # keep the inviter's input open
  local code reply
  code=$(waitgrep "$out_a" 'PQN1-[A-Za-z0-9_-]+\.[A-Z2-7]{52}' 15) || { echo "| $a | $b | setup failed (no invite) | | |"; exec 3>&-; return; }
  nsx pq-host-b "$POSTQPN_BIN" join "${flags[@]}" "$code" >"$out_b" 2>&1 &
  local pid_b=$!
  reply=$(waitgrep "$out_b" 'PQR1-[A-Za-z0-9_-]{360}' 15) || { echo "| $a | $b | setup failed (no reply) | | |"; exec 3>&-; return; }
  echo "$reply" >&3
  local rc_a=0
  timeout $TIMEOUT tail --pid=$pid_a -f /dev/null || true
  wait $pid_a || rc_a=$?
  ip netns pids pq-host-b | xargs -r kill 2>/dev/null || true # stop the joiner
  wait $pid_b 2>/dev/null || true
  exec 3>&-
  local verdict_a verdict_b path result
  verdict_a=$(grep -oE '\((easy|hard or symmetric) NAT\)|no NAT' "$out_a" | head -1 || true)
  verdict_b=$(grep -oE '\((easy|hard or symmetric) NAT\)|no NAT' "$out_b" | head -1 || true)
  path=$(grep -oE 'Direct path found \([^)]+\)' "$out_a" | head -1 | sed 's/Direct path found //' || true)
  if [ $rc_a -eq 0 ] && grep -q 'Post-quantum key established' "$out_a"; then
    result="connected ${path} PQ ✔ safety $(grep -oE '[0-9]{3} [0-9]{3}' "$out_a" | head -1)"
  else
    result="no connection (exit $rc_a): $(grep -E '✖ ' "$out_a" | head -1 | sed 's/^✖ //')"
  fi
  echo "| $a | $b | $result | ${verdict_a:-?} | ${verdict_b:-?} |"
  cp "$out_a" "$out_b" "${NATLAB_KEEP:-$WORK}/" 2>/dev/null || true
}

matrix=("$@")
[ ${#matrix[@]} -gt 0 ] || matrix=(none:none easy:easy easy:hard hard:easy hard:hard none:hard)
echo "| NAT A (inviter) | NAT B (joiner) | Result | A's STUN verdict | B's STUN verdict |"
echo "|---|---|---|---|---|"
for s in "${matrix[@]}"; do
  scenario "${s%%:*}" "${s##*:}"
done
