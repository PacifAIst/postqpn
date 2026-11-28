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
#   sudo scripts/natlab.sh exit            # P4: the exit node end to end ("what is my IP")
#   sudo scripts/natlab.sh remember        # P5: pair once, reconnect without codes, old copy refused
#   sudo scripts/natlab.sh multi           # L1: three devices on one exit at once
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
# Any type but none and cgnat takes the suffix +pmp (for example hard+pmp):
# the router then answers PCP and NAT-PMP and forwards the ports its host
# asks for (tools/natlab-pmp, set NATLAB_PMP_BIN), so the host advertises a
# port-mapping candidate (docs/PHASE4.md item A).
#
# NATLAB_PASTE_DELAY=SECONDS waits that long before the reply code is
# "pasted" into the inviter, so the joiner probes alone first, as with a
# human copying the code (default 0).
#
# NATLAB_INVITE=file pairs through an invite file on a plain web folder
# (static-file pairing: python3's http.server on 198.18.100.3 in pq-inet)
# instead of a PQN1 text code. Probing is the same in both modes.
#
# NATLAB_ORDER_SIGNAL=1 gives both devices a signal channel for the probe
# order (docs/PHASE4.md P2: the inviter probes first, then posts go1; the
# joiner waits for it): a file go1 in a folder both namespaces see
# (--test-order-signal), a test-only stand-in for the mailbox. The retry in
# the opposite order is parked (2026-11-27). A failed row says
# "[role-swap hint]" when the exit-5 message suggested swapping the roles.
#
# NATLAB_RELAY=1 runs `postqpn relay` in the lab's Internet core
# (198.18.100.20:3478, docs/PHASE4.md P3) and gives the inviter --relay and
# its key file. A row says "connected (relay)" when the path goes through it.
#
# NATLAB_DIAG=DIR (one-off diagnostics of the parked P2 retry, run once on
# 2026-11-27, docs/PROGRESS.md; its moments assume the retry, git 69d0131):
# at five moments of the probe order (before, after attempt 1, end of the
# pause, early in attempt 2, after attempt 2) the UDP connection tables of
# both home routers and both carrier NATs go to DIR; at the first, second
# and last moment a fresh STUN query from B's own port, to a STUN address B
# has never used, records the public port B's flows get
# (tools/natlab_stunprobe.py); packet captures of the lab's Internet core
# and of B's home-router WAN run throughout. Needs conntrack and tcpdump.
#
# Every NAT router also has a WAN firewall, like a home router (OpenWrt's
# default rejects unsolicited input on the WAN side): new packets addressed
# to the router itself are dropped. This matters for hole punching. Without
# it, Linux accepts the peer's first unsolicited probe into the router's own
# stack and confirms a conntrack entry for it; MASQUERADE then cannot reuse
# that port pair for our own packets to the same peer and picks another
# port, so an "easy" NAT turns symmetric towards exactly that peer and
# easy:easy fails (seen in CI before the firewall was added). Set
# NATLAB_NO_WAN_FIREWALL=1 to reproduce that behaviour on both sides, or
# =a / =b for one side only.
#
# TTL study for the role-order fix (docs/TESTING.md section 4, "TTL
# study"; scripts/natlab-ttl.sh runs the sweep). For cgnat sides only:
#   NATLAB_ACCESS_HOPS_A/B=N  N plain routers between the home router and
#                             the carrier NAT (the carrier's access network)
#   NATLAB_ISP_HOPS_A/B=N     N plain routers between the carrier NAT and
#                             the lab's Internet core (pq-inet, 1 hop)
#   NATLAB_CGN_ACCEPTS=a|b    that side's carrier NAT accepts unsolicited
#                             packets addressed to itself (no INPUT drop)
#   NATLAB_PRE_TTL=T          the candidate fix: the joiner's packets to
#                             the inviter's public address (198.18.1.2) leave
#                             with IP TTL T until a packet comes back on that
#                             flow (conntrack SEEN_REPLY), then with the
#                             normal TTL. Lab model only, no code change.

set -euo pipefail

ROOT=$(cd "$(dirname "$0")/.." && pwd)
WORK=$(mktemp -d /tmp/natlab.XXXXXX)

# hops ACCESS|ISP a|b: the number of extra routers on that side (default 0).
hops() { local v="NATLAB_$1_HOPS_${2^^}"; echo "${!v:-0}"; }

NS=(pq-inet pq-cgn-a pq-cgn-b pq-nat-a pq-nat-b pq-host-a pq-host-b)
for s in a b; do
  for ((k = 1; k <= $(hops ACCESS $s); k++)); do NS+=(pq-acc-$s-$k); done
  for ((k = 1; k <= $(hops ISP $s); k++)); do NS+=(pq-isp-$s-$k); done
done
STUN1=198.18.100.1
STUN2=198.18.100.2
WEB=198.18.100.3 # NATLAB_INVITE=file
RELAYIP=198.18.100.20 # NATLAB_RELAY=1
DIAG_STUN=(198.18.100.11 198.18.100.12 198.18.100.13) # NATLAB_DIAG: one fresh STUN address per query
TIMEOUT=100

die() { echo "natlab: $*" >&2; exit 2; }
[ "$(id -u)" -eq 0 ] || die "run as root (it creates network namespaces)"
command -v ip >/dev/null || die "iproute2 (ip) is missing"

if [ -z "${POSTQPN_BIN:-}" ] || [ -z "${NATLAB_STUN_BIN:-}" ]; then
  command -v go >/dev/null || die "no Go toolchain: set POSTQPN_BIN and NATLAB_STUN_BIN to prebuilt linux binaries"
  (cd "$ROOT" && CGO_ENABLED=0 go build -o "$WORK/postqpn" ./cmd/postqpn && CGO_ENABLED=0 go build -o "$WORK/natlab-stun" ./tools/natlab-stun &&
    CGO_ENABLED=0 go build -o "$WORK/natlab-pmp" ./tools/natlab-pmp)
  POSTQPN_BIN=$WORK/postqpn
  NATLAB_STUN_BIN=$WORK/natlab-stun
  NATLAB_PMP_BIN=${NATLAB_PMP_BIN:-$WORK/natlab-pmp}
fi

cleanup() {
  for n in "${NS[@]}"; do ip netns pids "$n" 2>/dev/null | xargs -r kill 2>/dev/null || true; done
  for n in "${NS[@]}"; do ip netns del "$n" 2>/dev/null || true; done
  rm -rf /etc/netns/pq-host-b # exit_test's resolv.conf for B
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
  # A carrier NAT normally never accepts packets addressed to itself.
  if [ "${NATLAB_CGN_ACCEPTS:-}" != "$1" ]; then
    nsx "$ns" iptables -A INPUT -i wan -m conntrack --ctstate NEW -j DROP
  fi
}

# no_wan_firewall SIDE: true if that side's home router has no WAN firewall.
no_wan_firewall() {
  case "${NATLAB_NO_WAN_FIREWALL:-}" in 1 | ab | "$1") return 0 ;; esac
  return 1
}

# isp_chain SIDE I: carrier NAT ── isp-SIDE-1 … isp-SIDE-J ── inet.
isp_chain() {
  local s=$1 i=$2 J j n
  J=$(hops ISP "$s")
  if [ "$J" -eq 0 ]; then
    veth pq-inet i-$s 198.18.$i.1/24 pq-cgn-$s wan 198.18.$i.2/24
  else
    veth pq-isp-$s-1 south 198.18.$i.1/24 pq-cgn-$s wan 198.18.$i.2/24
    for ((j = 1; j < J; j++)); do
      n=$((i * 16 + j))
      veth pq-isp-$s-$((j + 1)) south 172.30.$n.1/24 pq-isp-$s-$j north 172.30.$n.2/24
      nsx pq-isp-$s-$j ip route add default via 172.30.$n.1
      nsx pq-isp-$s-$((j + 1)) ip route add 198.18.$i.0/24 via 172.30.$n.2
    done
    n=$((i * 16 + J))
    veth pq-inet i-$s 172.30.$n.1/24 pq-isp-$s-$J north 172.30.$n.2/24
    nsx pq-isp-$s-$J ip route add default via 172.30.$n.1
    nsx pq-inet ip route add 198.18.$i.0/24 via 172.30.$n.2
  fi
  nsx pq-cgn-$s ip route add default via 198.18.$i.1
}

# access_chain SIDE I: home router ── acc-SIDE-1 … acc-SIDE-K ── carrier NAT.
access_chain() {
  local s=$1 i=$2 K k n
  K=$(hops ACCESS "$s")
  if [ "$K" -eq 0 ]; then
    veth pq-cgn-$s lan 100.64.$i.1/24 pq-nat-$s wan 100.64.$i.2/24
  else
    veth pq-acc-$s-1 south 100.64.$i.1/24 pq-nat-$s wan 100.64.$i.2/24
    for ((k = 1; k < K; k++)); do
      n=$((i * 16 + k))
      veth pq-acc-$s-$((k + 1)) south 100.64.$n.1/24 pq-acc-$s-$k north 100.64.$n.2/24
      nsx pq-acc-$s-$k ip route add default via 100.64.$n.1
      nsx pq-acc-$s-$((k + 1)) ip route add 100.64.$i.0/24 via 100.64.$n.2
    done
    n=$((i * 16 + K))
    veth pq-cgn-$s lan 100.64.$n.1/24 pq-acc-$s-$K north 100.64.$n.2/24
    nsx pq-acc-$s-$K ip route add default via 100.64.$n.1
    nsx pq-cgn-$s ip route add 100.64.$i.0/24 via 100.64.$n.2
  fi
  nsx pq-nat-$s ip route add default via 100.64.$i.1
}

setup() { # setup NAT_A NAT_B
  cleanup
  for n in "${NS[@]}"; do ip netns add "$n"; nsx "$n" ip link set lo up; done
  for n in "${NS[@]}"; do
    case $n in pq-host-*) ;; *) nsx "$n" sysctl -qw net.ipv4.ip_forward=1 ;; esac
  done
  nsx pq-inet ip addr add $STUN1/32 dev lo
  nsx pq-inet ip addr add $STUN2/32 dev lo
  for side in a b; do
    local t; [ "$side" = a ] && t=$1 || t=$2
    local i; [ "$side" = a ] && i=1 || i=2
    local pmp=""
    case $t in *+pmp) pmp=1; t=${t%+pmp} ;; esac
    if is_cgnat "$t"; then
      command -v iptables >/dev/null || die "iptables is missing (needed for NAT scenarios); try: apt install iptables"
      isp_chain "$side" "$i"
      access_chain "$side" "$i"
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
      if ! no_wan_firewall "$side"; then
        # The router's WAN firewall (see the header): dropped in the filter
        # table, so the unsolicited packet's conntrack entry is never confirmed.
        nsx pq-nat-$side iptables -A INPUT -i wan -m conntrack --ctstate NEW -j DROP
      fi
      if [ -n "$pmp" ]; then
        # The router answers PCP/NAT-PMP and forwards mapped ports (tools/natlab-pmp).
        [ -n "${NATLAB_PMP_BIN:-}" ] || die "set NATLAB_PMP_BIN for the +pmp NAT types"
        nsx pq-nat-$side "$NATLAB_PMP_BIN" -listen 10.$i.0.1:5351 -external 198.18.$i.2 >"$WORK/pmp-$side.log" 2>&1 &
      fi
    fi
  done
  nsx pq-inet "$NATLAB_STUN_BIN" -listen $STUN1:3478 >/dev/null 2>&1 &
  nsx pq-inet "$NATLAB_STUN_BIN" -listen $STUN2:3478 >/dev/null 2>&1 &
  if [ -n "${NATLAB_DIAG:-}" ]; then
    local ip
    for ip in "${DIAG_STUN[@]}"; do
      nsx pq-inet ip addr add "$ip/32" dev lo
      nsx pq-inet "$NATLAB_STUN_BIN" -listen "$ip:3478" >/dev/null 2>&1 &
    done
  fi
  if [ "${NATLAB_RELAY:-}" = 1 ]; then
    nsx pq-inet ip addr add $RELAYIP/32 dev lo
    nsx pq-inet "$POSTQPN_BIN" relay --listen $RELAYIP:3478 --key-file "$WORK/relay.key" >>"$WORK/relay.log" 2>&1 &
    local w
    for ((w = 0; w < 50; w++)); do
      [ -s "$WORK/relay.key" ] && grep -q 'Relay listening' "$WORK/relay.log" 2>/dev/null && break
      sleep 0.1
    done
  fi
  if [ "${NATLAB_INVITE:-text}" = file ]; then
    nsx pq-inet ip addr add $WEB/32 dev lo
    mkdir -p "$WORK/web/pq"
    nsx pq-inet python3 -I -m http.server 8080 --bind $WEB --directory "$WORK/web" >"$WORK/web.log" 2>&1 &
    sleep 0.7
  fi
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

# diag_snap NAME [STUN_IP]: connection tables, and a fresh STUN query from
# B's own port (NATLAB_DIAG, see the header).
diag_snap() {
  local d=$NATLAB_DIAG n
  for n in pq-nat-b pq-cgn-b pq-nat-a pq-cgn-a; do
    { echo "# $1, $n, $(date -u +%T.%N)"; nsx "$n" conntrack -L -p udp 2>&1 || true; } >"$d/ct-$1-$n.txt"
  done
  if [ -n "${2:-}" ]; then
    echo "$1 $(date -u +%T.%N) fresh STUN query from 10.2.0.2:$(host_port b) to $2: $(nsx pq-host-b python3 -I "$ROOT/tools/natlab_stunprobe.py" 10.2.0.2 "$(host_port b)" "$2" 3478 eth0 || true)" >>"$d/stun.txt"
  fi
}

# diag_watch B_OUTPUT: takes the snapshots at the moments of the probe
# order, found in B's output (attempt 1, a 60 s pause, attempt 2).
diag_watch() {
  local out=$1
  waitgrep "$out" 'PQR1-' 30 >/dev/null && diag_snap 0-before "${DIAG_STUN[0]}"
  if waitgrep "$out" 'No direct path in the first attempt' 120 >/dev/null; then
    sleep 1
    diag_snap 1-after-attempt-1 "${DIAG_STUN[1]}"
    sleep 54
    diag_snap 2-end-of-pause
    if waitgrep "$out" 'Second attempt' 30 >/dev/null; then
      sleep 2
      diag_snap 3-early-attempt-2
    fi
  fi
  waitgrep "$out" 'What the search for a direct path did|Post-quantum key established' 120 >/dev/null || true
  diag_snap 4-after-attempt-2 "${DIAG_STUN[2]}"
}

scenario() { # scenario NAT_A NAT_B → prints one result row
  local a=$1 b=$2 out_a=$WORK/$1-$2.a out_b=$WORK/$1-$2.b fifo=$WORK/$1-$2.fifo
  setup "$a" "$b"
  if [ -n "${NATLAB_PRE_TTL:-}" ]; then
    # The candidate fix (see the header): low TTL towards the inviter's public
    # address until the joiner has heard back on that flow.
    nsx pq-host-b iptables -t mangle -A OUTPUT -p udp -d 198.18.1.2 \
      -m conntrack ! --ctstatus SEEN_REPLY -j TTL --ttl-set "$NATLAB_PRE_TTL"
  fi
  local flags=(--stun $STUN1:3478 --stun $STUN2:3478 --no-status --foreground) # the lab runs sessions in the foreground, never through a daemon
  local fa=() fb=() delay=${NATLAB_PASTE_DELAY:-0} expires=1m extra=0
  is_cgnat "$a" && fa=(--port "$(host_port a)")
  is_cgnat "$b" && fb=(--port "$(host_port b)")
  if [ "${NATLAB_RELAY:-}" = 1 ]; then
    fa+=(--relay $RELAYIP:3478 --relay-key-file "$WORK/relay.key")
  fi
  [ "$delay" -gt 0 ] && expires=10m
  if [ "${NATLAB_ORDER_SIGNAL:-}" = 1 ]; then
    rm -rf "$WORK/order" && mkdir -p "$WORK/order"
    flags+=(--test-order-signal "$WORK/order")
    extra=40 # the joiner waits for go1, then the one attempt
    expires=10m
  fi
  local mode=(--text) codere='PQN1-[A-Za-z0-9_-]+\.[A-Z2-7]{52}'
  if [ "${NATLAB_INVITE:-text}" = file ]; then
    rm -f "$WORK"/web/pq/invite-*.pqn
    mode=(--dir "$WORK/web/pq" --url "http://$WEB:8080/pq/")
    codere="http://$WEB:8080/pq/invite-[a-z2-7]{10}\.pqn#k=[A-Z2-7]{52}"
  fi
  mkfifo "$fifo"
  local diag_pid=""
  if [ -n "${NATLAB_DIAG:-}" ]; then
    command -v conntrack >/dev/null && command -v tcpdump >/dev/null || die "NATLAB_DIAG needs conntrack and tcpdump"
    mkdir -p "$NATLAB_DIAG"
    nsx pq-inet tcpdump -i any -nn -U -s 160 -w "$NATLAB_DIAG/inet.pcap" udp >/dev/null 2>&1 &
    nsx pq-nat-b tcpdump -i wan -nn -U -s 160 -w "$NATLAB_DIAG/natb-wan.pcap" udp >/dev/null 2>&1 &
    sleep 0.5
  fi
  # Only the inviter stops after 3 answered pings; the joiner then sees the
  # close. A failing inviter gives up on its own (60 s probing, 30 s for the
  # first post-quantum round).
  nsx pq-host-a "$POSTQPN_BIN" invite "${mode[@]}" --expires $expires --exit-after-pings 3 "${flags[@]}" "${fa[@]}" <"$fifo" >"$out_a" 2>&1 &
  local pid_a=$!
  exec 3>"$fifo" # keep the inviter's input open
  local code reply
  code=$(waitgrep "$out_a" "$codere" 15) || { echo "| $a | $b | setup failed (no invite) | | |"; exec 3>&-; return; }
  nsx pq-host-b "$POSTQPN_BIN" join "${flags[@]}" "${fb[@]}" "$code" >"$out_b" 2>&1 &
  local pid_b=$!
  if [ -n "${NATLAB_DIAG:-}" ]; then
    diag_watch "$out_b" &
    diag_pid=$!
  fi
  reply=$(waitgrep "$out_b" 'PQR1-[A-Za-z0-9_-]{360}' 15) || { echo "| $a | $b | setup failed (no reply) | | |"; exec 3>&-; return; }
  sleep "$delay" # the joiner probes alone meanwhile, as in a real test
  echo "$reply" >&3
  local rc_a=0
  timeout $((TIMEOUT + delay + extra)) tail --pid=$pid_a -f /dev/null || true
  wait $pid_a || rc_a=$?
  if [ -n "$diag_pid" ]; then
    wait "$diag_pid" || true # its last snapshot comes before the joiner is stopped
  fi
  # Stop the joiner with Ctrl+C (SIGINT), as a person would: a joiner still
  # searching then prints its side of "What the search for a direct path did".
  ip netns pids pq-host-b | xargs -r kill -INT 2>/dev/null || true
  timeout 10 tail --pid=$pid_b -f /dev/null || ip netns pids pq-host-b | xargs -r kill -9 2>/dev/null || true
  wait $pid_b 2>/dev/null || true
  exec 3>&-
  local verdict_a verdict_b path result hint=""
  verdict_a=$(grep -oE '\((easy|hard or symmetric) NAT\)|no NAT' "$out_a" | head -1 || true)
  verdict_b=$(grep -oE '\((easy|hard or symmetric) NAT\)|no NAT' "$out_b" | head -1 || true)
  path=$(grep -oE 'Direct path found \([^)]+\)' "$out_a" | head -1 | sed 's/Direct path found //' || true)
  if grep -q 'goes through your relay' "$out_a"; then path="(relay)"; fi
  if grep -q 'roles swapped' "$out_a"; then hint=" [role-swap hint]"; fi
  if [ $rc_a -eq 0 ] && grep -q 'Post-quantum key established' "$out_a"; then
    result="connected ${path} PQ ✔ safety $(grep -oE '[0-9]{3} [0-9]{3}' "$out_a" | head -1)"
  else
    result="no connection (exit $rc_a)${hint}: $(grep -E '✖ ' "$out_a" | head -1 | sed 's/^✖ //')"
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
  local flags=(--stun $STUN1:3478 --stun $STUN2:3478 --no-status --foreground) # the lab runs sessions in the foreground, never through a daemon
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

# exit: the exit node end to end (docs/PHASE4.md P4). A, on a public
# address like a VPS, offers the exit (--offer-exit); B, behind a home NAT,
# asks for it (--exit-via-peer). A "what is my IP" web server in the lab's
# Internet must see B's NAT address before the session, A's address during
# it, and B's again after it. B's DNS must go to its (public) resolv.conf
# server through the tunnel; at the end B's routes and A's forwarding
# rules must be gone.
exit_test() {
  local out_a=$WORK/exit.a out_b=$WORK/exit.b fifo=$WORK/exit.fifo fails=0
  local nat_b=198.18.2.2 addr_a=198.18.11.2 whoami=http://$WEB:8081/
  setup none easy # its cleanup removes /etc/netns/pq-host-b, so B's resolv.conf comes after
  mkdir -p /etc/netns/pq-host-b
  echo "nameserver 198.18.100.53" >/etc/netns/pq-host-b/resolv.conf # bind-mounted by ip netns exec
  # A new namespace inherits the host's IPv4 forwarding (a CI runner with
  # Docker has it on). Start A with it off: the exit turns it on and must
  # turn it off again at the end.
  nsx pq-host-a sysctl -qw net.ipv4.ip_forward=0
  local fwd_a=0
  nsx pq-inet ip addr add $WEB/32 dev lo
  printf '%s\n' \
    'import http.server' \
    'class H(http.server.BaseHTTPRequestHandler):' \
    '    def do_GET(self):' \
    '        b = self.client_address[0].encode()' \
    '        self.send_response(200); self.send_header("Content-Length", str(len(b))); self.end_headers(); self.wfile.write(b)' \
    '    def log_message(self, *a): pass' \
    "http.server.HTTPServer(('$WEB', 8081), H).serve_forever()" >"$WORK/whoami.py"
  nsx pq-inet python3 -I "$WORK/whoami.py" >"$WORK/whoami.log" 2>&1 &
  sleep 0.7
  check() { # check WHAT GOT WANT
    if [ "$2" = "$3" ]; then echo "ok: $1: $2"; else echo "FAIL: $1: got '$2', want '$3'"; fails=$((fails + 1)); fi
  }
  check "B's address seen on the Internet before" "$(nsx pq-host-b curl -s -m 5 $whoami || true)" $nat_b

  local flags=(--stun $STUN1:3478 --stun $STUN2:3478 --no-status --foreground)
  mkfifo "$fifo"
  nsx pq-host-a "$POSTQPN_BIN" invite --text --expires 2m --exit-after-pings 25 --offer-exit "${flags[@]}" <"$fifo" >"$out_a" 2>&1 &
  local pid_a=$!
  exec 3>"$fifo"
  local code reply
  code=$(waitgrep "$out_a" 'PQN1-[A-Za-z0-9_-]+\.[A-Z2-7]{52}' 15) || { echo "FAIL: no invite"; cat "$out_a"; return 1; }
  nsx pq-host-b "$POSTQPN_BIN" join --exit-via-peer "${flags[@]}" "$code" >"$out_b" 2>&1 &
  local pid_b=$!
  reply=$(waitgrep "$out_b" 'PQR1-[A-Za-z0-9_-]{360}' 15) || { echo "FAIL: no reply code"; cat "$out_b"; return 1; }
  echo "$reply" >&3
  waitgrep "$out_b" 'IPv6 (is kept off|could not be kept off)' 40 >/dev/null ||
    { echo "FAIL: B's traffic was not routed into the tunnel"; tail -8 "$out_a" "$out_b"; return 1; }
  echo "A: $(grep -m1 -E 'sends its internet traffic out through this one' "$out_a" | sed 's/^ *//')"
  echo "B: $(grep -m1 -E 'All internet traffic of this device' "$out_b" | sed 's/^ *//')"
  echo "B: $(grep -m1 -E 'DNS lookups go to|DNS:' "$out_b" | sed 's/^ *//')"
  echo "B: $(grep -m1 -E 'IPv6 (is kept off|could not be kept off)' "$out_b" | sed 's/^ *//')"
  grep -q 'DNS lookups go to 198.18.100.53, through the tunnel' "$out_b" ||
    { echo "FAIL: B's DNS line"; fails=$((fails + 1)); }
  check "B's address seen on the Internet while connected" "$(nsx pq-host-b curl -s -m 5 $whoami || true)" $addr_a
  nsx pq-host-b ping -c 3 -i 0.2 -W 2 $WEB | tail -1 || { echo "FAIL: ping through the exit"; fails=$((fails + 1)); }
  check "B's route to A (the pin)" "$(nsx pq-host-b ip -o route show $addr_a/32 | awk '{print $1, $2, $3}')" "$addr_a via 10.2.0.1"

  local rc_a=0 rc_b=0
  timeout 90 tail --pid=$pid_a -f /dev/null || true
  wait $pid_a || rc_a=$?
  timeout 20 tail --pid=$pid_b -f /dev/null || true
  wait $pid_b || rc_b=$?
  exec 3>&-
  echo "exit codes: A $rc_a, B $rc_b (B ends when A closes the session: 7)"
  [ "$rc_a" -eq 0 ] || fails=$((fails + 1))
  [ "$rc_b" -eq 7 ] || fails=$((fails + 1))
  check "B's address seen on the Internet after" "$(nsx pq-host-b curl -s -m 5 $whoami || true)" $nat_b
  check "B's routes left over" "$(nsx pq-host-b ip route show | grep -cE '^(0\.0\.0\.0/1|128\.0\.0\.0/1|198\.18\.11\.2 )' || true)" 0
  check "A's exit rules left over" "$(nsx pq-host-a iptables-save | grep -c '10\.77\.' || true)" 0
  check "A's IPv4 forwarding after (as before)" "$(nsx pq-host-a sysctl -n net.ipv4.ip_forward)" "$fwd_a"
  cp "$out_a" "$out_b" "${NATLAB_KEEP:-$WORK}/" 2>/dev/null || true
  if [ "$fails" -eq 0 ]; then echo "RESULT: PASS"; else echo "RESULT: FAIL ($fails checks failed)"; return 1; fi
}

# --- Remembered devices (P5) and several devices on one VPS (L1) ---------

LOGDIR=${NATLAB_KEEP:-$WORK} # the remember and multi cells write their logs here directly
LABFLAGS=(--stun $STUN1:3478 --stun $STUN2:3478 --no-status --foreground)

check_eq() { # check_eq WHAT GOT WANT: counts into the caller's $fails
  if [ "$2" = "$3" ]; then echo "ok: $1: $2"; else echo "FAIL: $1: got '$2', want '$3'"; fails=$((fails + 1)); fi
}

result() {
  if [ "$fails" -eq 0 ]; then echo "RESULT: PASS"; else echo "RESULT: FAIL ($fails checks failed)"; return 1; fi
}

# start_whoami: a "what is my IP" web server in the lab's Internet.
start_whoami() {
  nsx pq-inet ip addr add $WEB/32 dev lo 2>/dev/null || true
  printf '%s\n' \
    'import http.server' \
    'class H(http.server.BaseHTTPRequestHandler):' \
    '    def do_GET(self):' \
    '        b = self.client_address[0].encode()' \
    '        self.send_response(200); self.send_header("Content-Length", str(len(b))); self.end_headers(); self.wfile.write(b)' \
    '    def log_message(self, *a): pass' \
    "http.server.HTTPServer(('$WEB', 8081), H).serve_forever()" >"$WORK/whoami.py"
  nsx pq-inet python3 -I "$WORK/whoami.py" >"$WORK/whoami.log" 2>&1 &
  sleep 0.7
}

whoami_of() { nsx "pq-host-$1" curl -s -m 5 "http://$WEB:8081/" || true; }

# wait_or_kill PID SECONDS: wait for a background job, killing it (and its
# children) if it runs longer; returns the job's exit code. A backgrounded
# nsx is a subshell, so the program may be its child.
wait_or_kill() {
  local pid=$1 secs=$2 rc=0
  if ! timeout "$secs" tail --pid="$pid" -f /dev/null; then
    echo "(still running after ${secs}s: stopped)"
    pkill -TERM -P "$pid" 2>/dev/null || true
    kill -TERM "$pid" 2>/dev/null || true
    sleep 2
    pkill -KILL -P "$pid" 2>/dev/null || true
    kill -KILL "$pid" 2>/dev/null || true
  fi
  wait "$pid" || rc=$?
  return $rc
}

# stop_serve PID: Ctrl+C for A's postqpn serve (signalled by its command
# line: $! of the backgrounded nsx is a subshell that would not pass it on).
stop_serve() {
  pkill -INT -f -- "serve --offer-exit --state-dir $WORK/state-a" 2>/dev/null || true
  wait_or_kill "$1" 30 || true
}

# add_side NAME I: one more home network, an easy NAT with a WAN firewall
# like side b's (public 198.18.I.2, LAN 10.I.0.0/24). Its namespaces must
# be in NS before setup.
add_side() {
  local s=$1 i=$2
  veth pq-inet i-$s 198.18.$i.1/24 pq-nat-$s wan 198.18.$i.2/24
  nsx pq-nat-$s ip route add default via 198.18.$i.1
  veth pq-nat-$s lan 10.$i.0.1/24 pq-host-$s eth0 10.$i.0.2/24
  nsx pq-host-$s ip route add default via 10.$i.0.1
  nsx pq-nat-$s iptables -t nat -A POSTROUTING -o wan -j MASQUERADE
  nsx pq-nat-$s iptables -A INPUT -i wan -m conntrack --ctstate NEW -j DROP
}

# add_host_behind b NAME: a second device behind side b's NAT (10.2.1.2).
add_host_behind() {
  veth pq-nat-$1 lan2 10.2.1.1/24 pq-host-$2 eth0 10.2.1.2/24
  nsx pq-host-$2 ip route add default via 10.2.1.1
}

# pair_remember HOST: HOST pairs with A, both with --remember, HOST wanting
# A as its exit. Each device keeps its records in $WORK/state-NAME.
pair_remember() {
  local h=$1 out_a=$LOGDIR/pair.$1.a out_h=$LOGDIR/pair.$1.h fifo=$WORK/pair.$1.fifo code reply
  mkfifo "$fifo"
  nsx pq-host-a "$POSTQPN_BIN" invite --text --expires 2m --exit-after-pings 3 --offer-exit --remember \
    --state-dir "$WORK/state-a" "${LABFLAGS[@]}" <"$fifo" >"$out_a" 2>&1 &
  local pid=$!
  exec 4<>"$fifo" # read-write: never blocks, even if the invite already ended
  code=$(waitgrep "$out_a" 'PQN1-[A-Za-z0-9_-]+\.[A-Z2-7]{52}' 15) || { echo "FAIL: no invite for $h"; cat "$out_a"; return 1; }
  nsx pq-host-$h "$POSTQPN_BIN" join --remember --exit-via-peer --state-dir "$WORK/state-$h" "${LABFLAGS[@]}" "$code" >"$out_h" 2>&1 &
  local pid_h=$!
  reply=$(waitgrep "$out_h" 'PQR1-[A-Za-z0-9_-]{360}' 15) || { echo "FAIL: no reply code from $h"; cat "$out_h"; return 1; }
  echo "$reply" >&4
  wait_or_kill $pid 60 || true
  wait_or_kill $pid_h 20 || true
  exec 4>&-
  grep -q 'This server is remembered' "$out_h" || { echo "FAIL: $h did not remember A"; tail -6 "$out_a" "$out_h"; return 1; }
  echo "ok: $h paired once with A, both remembered"
}

# remember: B pairs once with A (--remember on both); then A runs
# `postqpn serve --offer-exit` and B reconnects twice with `postqpn
# connect`, no codes, seeing A's address on the Internet each time. A copy
# of B's first record is refused once B has used its new keys.
remember_test() {
  local fails=0 addr_a=198.18.11.2 nat_b=198.18.2.2
  setup none easy
  nsx pq-host-a sysctl -qw net.ipv4.ip_forward=0
  start_whoami
  pair_remember b || return 1
  cp -r "$WORK/state-b" "$WORK/state-b-old"
  nsx pq-host-a "$POSTQPN_BIN" serve --offer-exit --state-dir "$WORK/state-a" >"$LOGDIR/serve.a" 2>&1 &
  local pid_s=$! i rc
  sleep 0.5
  for i in 1 2; do
    nsx pq-host-b "$POSTQPN_BIN" connect "${LABFLAGS[@]}" --exit-after-pings 8 --state-dir "$WORK/state-b" >"$LOGDIR/connect.b$i" 2>&1 &
    local pid_c=$!
    if waitgrep "$LOGDIR/connect.b$i" 'IPv6 (is kept off|could not be kept off)' 40 >/dev/null; then
      grep -q 'no codes needed' "$LOGDIR/connect.b$i" && echo "ok: reconnect $i without codes" || { echo "FAIL: reconnect $i"; fails=$((fails + 1)); }
      check_eq "B's address on the Internet while reconnected ($i)" "$(whoami_of b)" $addr_a
    else
      echo "FAIL: reconnect $i did not route B's traffic into the tunnel"; tail -8 "$LOGDIR/connect.b$i" "$LOGDIR/serve.a"; fails=$((fails + 1))
    fi
    rc=0
    wait_or_kill $pid_c 60 || rc=$?
    check_eq "reconnect $i exit code" "$rc" 0
    sleep 1 # A's session ends and stores B's next key
  done
  check_eq "B's address after" "$(whoami_of b)" $nat_b
  rc=0
  nsx pq-host-b timeout 40 "$POSTQPN_BIN" connect "${LABFLAGS[@]}" --exit-after-pings 3 --state-dir "$WORK/state-b-old" >"$LOGDIR/connect.old" 2>&1 || rc=$?
  check_eq "an old copy of B's record (exit 5: no answer)" "$rc" 5
  grep -q 'do not open: an old copy' "$LOGDIR/serve.a" && echo "ok: the server reported the old copy" ||
    { echo "FAIL: the server did not report the old copy"; fails=$((fails + 1)); }
  stop_serve $pid_s
  check_eq "A's exit rules left over" "$(nsx pq-host-a iptables-save | grep -c postqpn-exit || true)" 0
  check_eq "A's IPv4 forwarding after" "$(nsx pq-host-a sysctl -n net.ipv4.ip_forward)" 0
  result
}

# multi (L1): three devices use A as their exit at the same time, two of
# them behind the same NAT. Each sees A's address; when one leaves, the
# others keep working; at the end A has no tunnel, rule or forwarding left.
multi_test() {
  NS+=(pq-nat-c pq-host-c pq-host-b2)
  local fails=0 addr_a=198.18.11.2 h
  setup none easy
  add_side c 3
  add_host_behind b b2
  nsx pq-host-a sysctl -qw net.ipv4.ip_forward=0
  start_whoami
  for h in b c b2; do pair_remember $h || return 1; done
  nsx pq-host-a "$POSTQPN_BIN" serve --offer-exit --state-dir "$WORK/state-a" >"$LOGDIR/serve.a" 2>&1 &
  local pid_s=$!
  sleep 0.5
  declare -A pid
  for h in b c b2; do
    local n=45
    [ $h = b2 ] && n=12
    nsx pq-host-$h "$POSTQPN_BIN" connect "${LABFLAGS[@]}" --exit-after-pings $n --state-dir "$WORK/state-$h" >"$LOGDIR/multi.$h" 2>&1 &
    pid[$h]=$!
  done
  for h in b c b2; do
    waitgrep "$LOGDIR/multi.$h" 'IPv6 (is kept off|could not be kept off)' 40 >/dev/null ||
      { echo "FAIL: $h did not connect"; tail -8 "$LOGDIR/multi.$h"; fails=$((fails + 1)); }
  done
  for h in b c b2; do check_eq "$h's address with three devices connected" "$(whoami_of $h)" $addr_a; done
  check_eq "A's tunnel interfaces" "$(nsx pq-host-a ip -o link show | grep -c ': pqn' || true)" 3
  check_eq "A's exit sessions (masquerading rules)" "$(nsx pq-host-a iptables -t nat -S POSTROUTING | grep -c postqpn-exit || true)" 3
  echo "A's tunnel ranges: $(nsx pq-host-a ip -o -4 addr show | grep -oE 'pqn[0-9]+ +inet [0-9./]+' | tr -s ' ' | tr '\n' ';')"
  wait_or_kill "${pid[b2]}" 60 || true
  echo "b2 has left"
  sleep 1
  for h in b c; do check_eq "$h's address after b2 left" "$(whoami_of $h)" $addr_a; done
  check_eq "A's IPv4 forwarding while b and c remain" "$(nsx pq-host-a sysctl -n net.ipv4.ip_forward)" 1
  for h in b c; do
    wait_or_kill "${pid[$h]}" 90 || true
  done
  sleep 1
  stop_serve $pid_s
  check_eq "A's tunnel interfaces after" "$(nsx pq-host-a ip -o link show | grep -c ': pqn' || true)" 0
  check_eq "A's exit rules after" "$(nsx pq-host-a iptables-save | grep -c postqpn-exit || true)" 0
  check_eq "A's IPv4 forwarding after" "$(nsx pq-host-a sysctl -n net.ipv4.ip_forward)" 0
  result
}

if [ "${1:-}" = tunnel ]; then
  tunnel_test
  exit $?
fi
if [ "${1:-}" = exit ]; then
  exit_test
  exit $?
fi
if [ "${1:-}" = remember ]; then
  remember_test
  exit $?
fi
if [ "${1:-}" = multi ]; then
  multi_test
  exit $?
fi

matrix=("$@")
[ ${#matrix[@]} -gt 0 ] || matrix=(none:none easy:easy easy:hard hard:easy hard:hard none:hard)
if [ -n "${NATLAB_NO_WAN_FIREWALL:-}" ]; then
  echo "NAT routers: MASQUERADE without a WAN firewall (NATLAB_NO_WAN_FIREWALL=${NATLAB_NO_WAN_FIREWALL})"
else
  echo "NAT routers: MASQUERADE with a WAN firewall (unsolicited input dropped, like a home router)"
fi
if [ "${NATLAB_PASTE_DELAY:-0}" -gt 0 ]; then
  echo "Reply code pasted ${NATLAB_PASTE_DELAY} s after the joiner started probing (NATLAB_PASTE_DELAY)"
fi
echo "Invite: ${NATLAB_INVITE:-text} (NATLAB_INVITE)"
if [ "${NATLAB_RELAY:-}" = 1 ]; then
  echo "Relay: postqpn relay on $RELAYIP:3478, offered by the inviter (NATLAB_RELAY=1)"
fi
if [ "${NATLAB_ORDER_SIGNAL:-}" = 1 ]; then
  echo "Probe order: signal channel (NATLAB_ORDER_SIGNAL=1, test-only stand-in for the mailbox: the inviter goes first)"
fi
for v in NATLAB_ACCESS_HOPS_A NATLAB_ACCESS_HOPS_B NATLAB_ISP_HOPS_A NATLAB_ISP_HOPS_B NATLAB_CGN_ACCEPTS NATLAB_PRE_TTL; do
  if [ -n "${!v:-}" ]; then echo "$v=${!v}"; fi
done
echo
echo "| NAT A (inviter) | NAT B (joiner) | Result | A's STUN verdict | B's STUN verdict |"
echo "|---|---|---|---|---|"
for s in "${matrix[@]}"; do
  scenario "${s%%:*}" "${s##*:}"
done
