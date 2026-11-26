# SPDX-License-Identifier: MIT
"""Compare the NAT lab matrix (output of scripts/natlab.sh) with what theory
predicts (docs/TESTING.md section 4) and print one verdict per cell.

A cell PASSES when:
  - it is expected to connect and it connected with a post-quantum key, or
  - it is expected NOT to connect and PostQPN gave up cleanly with the
    documented "no direct path" failure (exit code 5), or it connected anyway
    (better than theory; reported, not a failure).

Anything else (a crash, a different exit code, a setup failure, a missing
row) fails the check. Standard library only.

Usage: python tools/natlabcheck.py matrix.md [full|t1]

  full  the default matrix (none, easy, hard on each side)
  t1    the owner's T1 networks: double NAT with a carrier NAT that changes
        the port (cgnat, cgnat-eif), run with NATLAB_PASTE_DELAY; every cell
        must connect
  pmp   port mapping: a hard NAT whose router forwards the port (PCP or
        NAT-PMP, tools/natlab-pmp) connects to a plain hard NAT, both ways
"""

import sys

EXPECT_CONNECT = {("none", "none"), ("easy", "easy"), ("none", "hard")}
EXPECT_NO_PATH = {("easy", "hard"), ("hard", "easy"), ("hard", "hard")}
T1_CONNECT = {
    ("cgnat", "cgnat"),
    ("cgnat-eif", "cgnat"),
    ("cgnat", "cgnat-eif"),
    ("cgnat-eif", "cgnat-eif"),
    ("easy", "easy"),
}
PMP_CONNECT = {("hard+pmp", "hard"), ("hard", "hard+pmp")}
MATRICES = {"full": (EXPECT_CONNECT, EXPECT_NO_PATH), "t1": (T1_CONNECT, set()), "pmp": (PMP_CONNECT, set())}
TYPES = ("none", "easy", "hard", "cgnat", "cgnat-eif", "easy+pmp", "hard+pmp")


def main():
    sys.stdout.reconfigure(encoding="utf-8")
    expect_connect, expect_no_path = MATRICES[sys.argv[2] if len(sys.argv) > 2 else "full"]
    rows = {}
    for line in open(sys.argv[1], encoding="utf-8"):
        cells = [c.strip() for c in line.strip().strip("|").split("|")]
        if len(cells) >= 3 and cells[0] in TYPES:
            rows[(cells[0], cells[1])] = cells[2]
    print("| NAT A | NAT B | Expected | Got | Verdict |")
    print("|---|---|---|---|---|")
    ok = True
    for cell in sorted(expect_connect | expect_no_path):
        got = rows.get(cell, "row missing")
        connected = got.startswith("connected") and "PQ" in got
        if cell in expect_connect:
            expected = "connect"
            verdict = "PASS" if connected else "FAIL"
        else:
            expected = "no direct path (exit 5)"
            if connected:
                verdict = "PASS (connected: better than theory)"
            elif got.startswith("no connection (exit 5)"):
                verdict = "PASS"
            else:
                verdict = "FAIL"
        if verdict == "FAIL":
            ok = False
        print(f"| {cell[0]} | {cell[1]} | {expected} | {got} | {verdict} |")
    print("\nNAT lab matrix: " + ("PASS" if ok else "FAIL"))
    sys.exit(0 if ok else 1)


if __name__ == "__main__":
    main()
