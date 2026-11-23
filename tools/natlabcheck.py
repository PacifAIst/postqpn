# SPDX-License-Identifier: AGPL-3.0-only
"""Compare the NAT lab matrix (output of scripts/natlab.sh) with what theory
predicts (docs/TESTING.md section 4) and print one verdict per cell.

A cell PASSES when:
  - it is expected to connect and it connected with a post-quantum key, or
  - it is expected NOT to connect and PostQPN gave up cleanly with the
    documented "no direct path" failure (exit code 5), or it connected anyway
    (better than theory; reported, not a failure).

Anything else (a crash, a different exit code, a setup failure, a missing
row) fails the check. Standard library only.

Usage: python tools/natlabcheck.py matrix.md
"""

import sys

EXPECT_CONNECT = {("none", "none"), ("easy", "easy"), ("none", "hard")}
EXPECT_NO_PATH = {("easy", "hard"), ("hard", "easy"), ("hard", "hard")}


def main():
    sys.stdout.reconfigure(encoding="utf-8")
    rows = {}
    for line in open(sys.argv[1], encoding="utf-8"):
        cells = [c.strip() for c in line.strip().strip("|").split("|")]
        if len(cells) >= 3 and cells[0] in ("none", "easy", "hard"):
            rows[(cells[0], cells[1])] = cells[2]
    print("| NAT A | NAT B | Expected | Got | Verdict |")
    print("|---|---|---|---|---|")
    ok = True
    for cell in sorted(EXPECT_CONNECT | EXPECT_NO_PATH):
        got = rows.get(cell, "row missing")
        connected = got.startswith("connected") and "PQ" in got
        if cell in EXPECT_CONNECT:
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
