#!/usr/bin/env bash
# SPDX-License-Identifier: MIT
#
# TTL study for the role-order fix (docs/TESTING.md section 4, "TTL study";
# PROGRESS.md, "T1 first run"). For ONE topology, set with the NATLAB_*
# variables of scripts/natlab.sh, run one NAT-lab cell:
#
#   - once without the candidate fix (baseline), and
#   - once per TTL in TTLS, with the joiner's probes to the inviter's
#     public address leaving with that TTL until it hears back
#     (NATLAB_PRE_TTL),
#
# and print one markdown row: ✔ connected, ✖ not connected.
#
#   sudo env NATLAB_NO_WAN_FIREWALL=a NATLAB_ACCESS_HOPS_B=2 ... \
#     NATLAB_PASTE_DELAY=20 scripts/natlab-ttl.sh NAME cgnat-eif:cgnat
#
# Each failing run takes about 90 s (paste delay plus 60 s of probing), so
# a full sweep of one topology takes up to about 20 minutes. Output files
# go to NATLAB_KEEP/<run>/ when NATLAB_KEEP is set.

set -euo pipefail

name=$1
cell=$2
ttls=${TTLS:-"2 3 4 5 6 7 8 9 10 11 12 13 14"}
here=$(cd "$(dirname "$0")" && pwd)
keep=${NATLAB_KEEP:-}

run() { # run LABEL [TTL] → ✔ or ✖
  local label=$1 ttl=${2:-} row dir=""
  if [ -n "$keep" ]; then dir=$keep/$label; mkdir -p "$dir"; fi
  row=$(NATLAB_PRE_TTL=$ttl NATLAB_KEEP=$dir bash "$here/natlab.sh" "$cell" |
    grep -E '^\| (none|easy|hard|cgnat)' | tail -1 || true)
  if [ -n "$dir" ]; then echo "$row" >"$dir/row.md"; fi
  case "$row" in *"| connected"*) echo "✔" ;; *) echo "✖" ;; esac
}

topo="access B ${NATLAB_ACCESS_HOPS_B:-0}, ISP B ${NATLAB_ISP_HOPS_B:-0}, ISP A ${NATLAB_ISP_HOPS_A:-0}, access A ${NATLAB_ACCESS_HOPS_A:-0}"
line="| $name | $cell | $topo | $(run baseline) |"
for t in $ttls; do
  line="$line $(run "ttl-$t" "$t") |"
done
header="| Topology | Cell | Extra routers | No fix |"
sep="|---|---|---|---|"
for t in $ttls; do header="$header TTL $t |"; sep="$sep---|"; done
echo "$header"
echo "$sep"
echo "$line"
