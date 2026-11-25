#!/usr/bin/env bash
# SPDX-License-Identifier: MIT
#
# NAT lab: pairs two PostQPN peers through simulated NATs built from Linux
# network namespaces, and records which NAT combinations connect.
# See docs/TESTING.md section 4.
#
#   sudo scripts/natlab.sh                 # full matrix
#   sudo scripts/natlab.sh easy:hard       # one scenario
#   sudo scripts/natlab.sh tunnel          # Phase 3: real TUN, ping, 100 MB transfer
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
#            cgnat = double NAT, as in the owner's T1 test (home Wi-Fi behind
#                    a carrier-grade NAT, phone hotspot behind the mobile
#                    carrier's): an "easy" home router (MASQUERADE, keeps the
#                    port) behind a carrier NAT that maps the router's port to
#                    a DIFFERENT public port, the same one for every
#                    destination (endpoint-independent mapping, so STUN says
#                    "easy"), filtering by address and port:
#
#   host-a 10.1.0.2 ── nat-a 100.64.1.2 ── 100.64.1.1 cgn-a 198.18.1.2 ── inet
#
#            cgnat-eif = the same, but the carrier NAT filters nothing: anyone
#                    may send to the mapped port ("full cone"), so the peer's
#                    early probes reach the home router.
# Linux connection tracking filters by address AND port, which is what most
# home routers do too.
#
# NATLAB_PASTE_DELAY=SECONDS waits that long before the reply code is
# "pasted" into the inviter, so the joiner probes alone first, as with a
# human copying the code (default 0).
#
# Every NAT router also has a WAN firewall, like a home router (OpenWrt's
# default rejects unsolicited input on the WAN side): new packets addressed
# to the router itself are dropped. This matters for hole punching. Without
# it, Linux accepts the peer's first unsolicited probe into the router's own
# stack and confirms a conntrack entry for it; MASQUERADE then cannot reuse
# that port pair for our own packets to the same peer and picks another
# port, so an "easy" NAT turns symmetric towards exactly that peer and
# easy:easy fails (seen in CI before the firewall was added). Set
# NATLAB_NO_WAN_FIREWALL=1 to reproduce that behaviour.

set -euo pipefail

ROOT=$(cd "$(dirname "$0")/.." && pwd)
WORK=$(mktemp -d /tmp/natlab.XXXXXX)
NS=(pq-inet pq-cgn-a pq-cgn-b pq-nat-a pq-nat-b pq-host-a pq-host-b)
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

is_cgnat() { [ "$1" = cgnat ] || [ "$1" = cgnat-eif ]; }

# host_port SIDE: the fixed UDP port the host uses in cgnat scenarios (the
# carrier NAT's static mapping needs to know it).
host_port() { [ "$1" = a ] && echo 40001 || echo 40002; }

# cgnat_rules SIDE I TYPE: the carrier NAT in pq-cgn-SIDE (see the header).
cgnat_rules() {
  local ns=pq-cgn-$1 i=$2 t=$3 p q
  p=$(host_port "$1")
  q=$((p + 10000))
  # Endpoint-independent mapping that changes the port: the home router keeps
  # the host's port p, and the carrier NAT maps it to q for every destination.
  nsx "$ns" iptables -t nat -A POSTROUTING -o wan -p udp -s 100.64.$i.2 --sport "$p" -j SNAT --to-source 198.18.$i.2:$q
  # Any other flow (a second socket, say) gets a random port, so it would
  # show up as a hard NAT instead of passing unnoticed.
  nsx "$ns" iptables -t nat -A POSTROUTING -o wan -j MASQUERADE --random-fully
  if [ "$t" = cgnat-eif ]; then
    nsx "$ns" iptables -t nat -A PREROUTING -i wan -p udp --dport "$q" -j DNAT --to-destination 100.64.$i.2:$p
  fi
  # A carrier NAT never accepts packets addressed to itself.
  nsx "$ns" iptables -A INPUT -i wan -m conntrack --ctstate NEW -j DROP
}

setup() { # setup NAT_A NAT_B
  cleanup
  for n in "${NS[@]}"; do ip netns add "$n"; nsx "$n" ip link set lo up; done
  for n in pq-inet pq-cgn-a pq-cgn-b pq-nat-a pq-nat-b; do nsx "$n" sysctl -qw net.ipv4.ip_forward=1; done
  nsx pq-inet ip addr add $STUN1/32 dev lo
  nsx pq-inet ip addr add $STUN2/32 dev lo
  for side in a b; do
    local t; [ "$side" = a ] && t=$1 || t=$2
    local i; [ "$side" = a ] && i=1 || i=2
    if is_cgnat "$t"; then
      command -v iptables >/dev/null || die "iptables is missing (needed for NAT scenarios); try: apt install iptables"
      veth pq-inet i-$side 198.18.$i.1/24 pq-cgn-$side wan 198.18.$i.2/24
      veth pq-cgn-$side lan 100.64.$i.1/24 pq-nat-$side wan 100.64.$i.2/24
      nsx pq-cgn-$side ip route add default via 198.18.$i.1
      nsx pq-nat-$side ip route add default via 100.64.$i.1
      cgnat_rules "$side" "$i" "$t"
    else
      veth pq-inet i-$side 198.18.$i.1/24 pq-nat-$side wan 198.18.$i.2/24
      nsx pq-nat-$side ip route add default via 198.18.$i.1
    fi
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
      if [ "${NATLAB_NO_WAN_FIREWALL:-}" != 1 ]; then
        # The router's WAN firewall (see the header): dropped in the filter
        # table, so the unsolicited packet's conntrack entry is never confirmed.
        nsx pq-nat-$side iptables -A INPUT -i wan -m conntrack --ctstate NEW -j DROP
      fi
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
  local fa=() fb=() delay=${NATLAB_PASTE_DELAY:-0} expires=1m
  is_cgnat "$a" && fa=(--port "$(host_port a)")
  is_cgnat "$b" && fb=(--port "$(host_port b)")
  [ "$delay" -gt 0 ] && expires=10m
  mkfifo "$fifo"
  # Only the inviter stops after 3 answered pings; the joiner then sees the
  # close. A failing inviter gives up on its own (60 s probing, 30 s for the
  # first post-quantum round).
  nsx pq-host-a "$POSTQPN_BIN" invite --text --expires $expires --exit-after-pings 3 "${flags[@]}" "${fa[@]}" <"$fifo" >"$out_a" 2>&1 &
  local pid_a=$!
  exec 3>"$fifo" # keep the inviter's input open
  local code reply
  code=$(waitgrep "$out_a" 'PQN1-[A-Za-z0-9_-]+\.[A-Z2-7]{52}' 15) || { echo "| $a | $b | setup failed (no invite) | | |"; exec 3>&-; return; }
  nsx pq-host-b "$POSTQPN_BIN" join "${flags[@]}" "${fb[@]}" "$code" >"$out_b" 2>&1 &
  local pid_b=$!
  reply=$(waitgrep "$out_b" 'PQR1-[A-Za-z0-9_-]{360}' 15) || { echo "| $a | $b | setup failed (no reply) | | |"; exec 3>&-; return; }
  sleep "$delay" # the joiner probes alone meanwhile, as in a real test
  echo "$reply" >&3
  local rc_a=0
  timeout $((TIMEOUT + delay)) tail --pid=$pid_a -f /dev/null || true
  wait $pid_a || rc_a=$?
  # Stop the joiner with Ctrl+C (SIGINT), as a person would: a joiner still
  # searching then prints its side of "What the search for a direct path did".
  ip netns pids pq-host-b | xargs -r kill -INT 2>/dev/null || true
  timeout 10 tail --pid=$pid_b -f /dev/null || ip netns pids pq-host-b | xargs -r kill -9 2>/dev/null || true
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

# tunnel_test: Phase 3 data-plane check on Linux (docs/TESTING.md section 6).
# Real kernel TUN interfaces in both namespaces (no NAT, so no iptables), the
# tunnel ON, then: ping both ways through 10.77.0.x and a 100 MB transfer whose
# SHA-256 must match. TUNNEL_SECONDS (default 60) keeps the session open;
# raise it (for example to 2100) for the 30-minute epoch test.
tunnel_test() {
  local secs=${TUNNEL_SECONDS:-60} out_a=$WORK/tun.a out_b=$WORK/tun.b fifo=$WORK/tun.fifo
  setup none none
  local flags=(--stun $STUN1:3478 --stun $STUN2:3478 --no-status)
  local tcpdump_pid=""
  if [ -n "${NATLAB_PCAP:-}" ]; then
    # Capture A's side of the "Internet" link for the whole session
    # (headers and the first payload bytes are enough to classify).
    command -v tcpdump >/dev/null || die "tcpdump is missing (needed for NATLAB_PCAP)"
    nsx pq-inet tcpdump -i i-a -s 96 -B 32768 -U -Z root -w "$NATLAB_PCAP" 2>"$WORK/tcpdump.err" &
    tcpdump_pid=$!
    sleep 1
  fi
  mkfifo "$fifo"
  nsx pq-host-a "$POSTQPN_BIN" invite --text --expires 2m --exit-after-pings "$secs" "${flags[@]}" <"$fifo" >"$out_a" 2>&1 &
  local pid_a=$!
  exec 3>"$fifo"
  local code reply
  code=$(waitgrep "$out_a" 'PQN1-[A-Za-z0-9_-]+\.[A-Z2-7]{52}' 15) || { echo "FAIL: no invite"; cat "$out_a"; return 1; }
  nsx pq-host-b "$POSTQPN_BIN" join "${flags[@]}" "$code" >"$out_b" 2>&1 &
  reply=$(waitgrep "$out_b" 'PQR1-[A-Za-z0-9_-]{360}' 15) || { echo "FAIL: no reply code"; cat "$out_b"; return 1; }
  echo "$reply" >&3
  waitgrep "$out_a" 'Tunnel up on' 30 >/dev/null && waitgrep "$out_b" 'Tunnel up on' 30 >/dev/null ||
    { echo "FAIL: tunnel did not come up"; tail -5 "$out_a" "$out_b"; return 1; }
  echo "tunnel up: $(grep -oE 'Tunnel up on [^:]+' "$out_a" | head -1) (A), $(grep -oE 'Tunnel up on [^:]+' "$out_b" | head -1) (B)"
  echo "overlay: $(grep -E 'Using overlay' "$out_a" | head -1 | sed 's/^ *//')"
  echo "safety numbers: A $(grep -oE '[0-9]{3} [0-9]{3}' "$out_a" | head -1), B $(grep -oE '[0-9]{3} [0-9]{3}' "$out_b" | head -1)"
  # The overlay range is chosen at run time (PROTOCOL.md section 9.8): read
  # both addresses from the inviter's "Tunnel up" line.
  local ip_a ip_b fails=0
  ip_a=$(grep -oE 'this device is [0-9]+(\.[0-9]+){3}' "$out_a" | head -1 | awk '{print $4}')
  ip_b=$(grep -oE 'your peer is [0-9]+(\.[0-9]+){3}' "$out_a" | head -1 | awk '{print $4}')
  [ -n "$ip_a" ] && [ -n "$ip_b" ] || { echo "FAIL: no tunnel addresses in the inviter's output"; return 1; }

  echo "--- ping through the tunnel"
  nsx pq-host-a ping -c 5 -i 0.2 -W 2 "$ip_b" | tail -2 || fails=$((fails + 1))
  nsx pq-host-b ping -c 5 -i 0.2 -W 2 "$ip_a" | tail -2 || fails=$((fails + 1))

  echo "--- 100 MB transfer through the tunnel (HTTP, B serves, A downloads)"
  mkdir -p "$WORK/www"
  head -c 100M /dev/urandom >"$WORK/www/blob"
  nsx pq-host-b python3 -m http.server 8080 --bind "$ip_b" --directory "$WORK/www" >/dev/null 2>&1 &
  sleep 1
  local t0 t1 res
  t0=$(date +%s.%N)
  res=$(nsx pq-host-a curl -s -o "$WORK/got" -w '%{http_code} %{size_download}' "http://$ip_b:8080/blob") || res="curl failed"
  t1=$(date +%s.%N)
  local want got
  want=$(sha256sum <"$WORK/www/blob" | cut -c1-64)
  got=none
  [ -f "$WORK/got" ] && got=$(sha256sum <"$WORK/got" | cut -c1-64)
  echo "http status and bytes: $res; seconds: $(echo "$t1 $t0" | awk '{printf "%.2f", $1-$2}'); Mbit/s: $(echo "$t1 $t0" | awk '{printf "%.0f", 838.8608/($1-$2)}')"
  if [ "$want" = "$got" ]; then echo "sha256 match: yes"; else echo "sha256 match: NO"; fails=$((fails + 1)); fi

  local long=""
  if [ "$secs" -gt 180 ]; then
    # Long run: ping through the tunnel every 2 s for the whole session, so a
    # key switch that disturbed WireGuard would show up as lost packets.
    long=$WORK/long.ping
    nsx pq-host-a ping -i 2 -W 2 -w $((secs - 60)) "$ip_b" >"$long" 2>&1 &
  fi
  echo "--- waiting for the session to end (${secs}s of pings)"
  local rc_a=0
  timeout $((secs + 60)) tail --pid=$pid_a -f /dev/null || true
  wait $pid_a || rc_a=$?
  exec 3>&-
  echo "inviter exit code: $rc_a; last post-quantum epoch seen: $(grep -oE 'post-quantum epoch [0-9]+' "$out_a" | tail -1)"
  if [ -n "$long" ]; then
    echo "continuous ping through the tunnel during the session: $(grep -E 'packets transmitted' "$long")"
    echo "distinct post-quantum epochs seen in the ping lines: $(grep -oE 'post-quantum epoch [0-9]+' "$out_a" | sort -u | wc -l)"
  fi
  if [ -n "$tcpdump_pid" ]; then
    sleep 1
    kill -INT "$tcpdump_pid" 2>/dev/null || true
    wait "$tcpdump_pid" 2>/dev/null || true
    echo "packet capture written to $NATLAB_PCAP ($(grep -E 'captured|dropped' "$WORK/tcpdump.err" | tr '\n' ' '))"
  fi
  cp "$out_a" "$out_b" "${NATLAB_KEEP:-$WORK}/" 2>/dev/null || true
  [ "$rc_a" -eq 0 ] || fails=$((fails + 1))
  if [ "$fails" -eq 0 ]; then echo "RESULT: PASS"; else echo "RESULT: FAIL ($fails checks failed)"; return 1; fi
}

if [ "${1:-}" = tunnel ]; then
  tunnel_test
  exit $?
fi

matrix=("$@")
[ ${#matrix[@]} -gt 0 ] || matrix=(none:none easy:easy easy:hard hard:easy hard:hard none:hard)
if [ "${NATLAB_NO_WAN_FIREWALL:-}" = 1 ]; then
  echo "NAT routers: MASQUERADE without a WAN firewall (NATLAB_NO_WAN_FIREWALL=1)"
else
  echo "NAT routers: MASQUERADE with a WAN firewall (unsolicited input dropped, like a home router)"
fi
if [ "${NATLAB_PASTE_DELAY:-0}" -gt 0 ]; then
  echo "Reply code pasted ${NATLAB_PASTE_DELAY} s after the joiner started probing (NATLAB_PASTE_DELAY)"
fi
echo
echo "| NAT A (inviter) | NAT B (joiner) | Result | A's STUN verdict | B's STUN verdict |"
echo "|---|---|---|---|---|"
for s in "${matrix[@]}"; do
  scenario "${s%%:*}" "${s##*:}"
done
