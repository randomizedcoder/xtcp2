"""Compare report.txt with expected.json: each function's codes must match exactly.

usage: selftest.py EXPECTED_JSON REPORT_TXT
"""

import json
import re
import sys

with open(sys.argv[1]) as fh:
    rows = json.load(fh)
got = {}
with open(sys.argv[2]) as fh:
    for line in fh:
        m = re.search(r"\(in (\w+)\) \[(\w+)\]$", line)
        if m:
            got.setdefault(m.group(1), set()).add(m.group(2))
bad = 0
for r in rows:
    g = sorted(got.pop(r["function"], set()))
    ok = g == sorted(r["expected"])
    bad += not ok
    print(f"{'PASS' if ok else 'FAIL'}  {r['description']}: expected {r['expected']}, got {g}")
for fn, codes in got.items():
    bad += 1
    print(f"FAIL  {fn} has no row, got {sorted(codes)}")
print(f"{len(rows)} rows, {bad} failures")
sys.exit(bool(bad))
