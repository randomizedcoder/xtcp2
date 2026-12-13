# Q72: gred's "message smaller than expected" warning goes to stdout, inside the JSON

Write-up: [iproute2-tc-aqm.md](../../../iproute2-tc-aqm.md), Q72.

## The bug

`gred_print_opt()` (tc/q_gred.c:440) reports a short `TCA_GRED_DPS` or
`TCA_GRED_PARMS` with `fprintf(f, "\n GRED received message smaller than
expected\n")`, and `f` is stdout. Under `-j` the text lands inside the open
`"options":{` object. The kernel never sends a short one.

Fix: `fprintf(stderr, ...)`, without the leading newline and space. +1/-1.
`Fixes: 6475e6a5800b` (2018, the commit that added JSON here; the stdout
print itself is from the 2004 import).

## Status (2026-11-27, origin/main 35033e47)

Patch: `0001-tc-gred-print-the-short-message-warning-to-stderr.patch`.

- [x] Crafted gred message with PARMS 4 bytes short, `tc -s monitor file`.
      Stock: stdout is `qdisc gred 1: dev lo root refcnt 0 \n GRED received
      message smaller than expected\n\n`, rc 0.
- [x] Patched (plain and ASAN): stdout is the qdisc line only; the warning
      is on stderr; rc 0.
- [ ] The invalid JSON was NOT reproduced: `tc monitor` does not emit JSON
      and a live kernel does not send a short PARMS. By inspection
      (`print_qdisc` opens "options" before calling `print_qopt`).
- [x] Regression: live output of 15 qdisc setups identical to stock.
- [x] checkpatch: clean.

## Assessment

- Size: XS obvious
- Repro: crafted message (text); inspection only (JSON)
- Output change: text (the warning moves from stdout to stderr)
- Related: Q67 edits the NULL check five lines above (separate hunks).

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: a parse diagnostic written to stdout from a printer, which lands inside JSON output

Search: `git grep -nE 'fprintf\((f|fp|stdout), *"' -- 'tc/q_*.c'`; a tree-wide `git grep -nE` for string literals with `NULL |Missing |smaller than|too short|truncated|malformed|invalid |unexpected |error|ERROR|failed|cannot ` minus the lines with `stderr`, `invarg`, `PARSE_ERR` and the like (messages whose text is on a continuation line are not seen)

| Site | Verdict | How checked |
|---|---|---|
| tc/q_gred.c:440 | SAME BUG | in the patch |
| tc/q_htb.c:333 (`-r`'s `buffer [..] cbuffer [..]`, a bare `fprintf(f)`) | same effect, not a diagnostic: `"cburst":1600buffer [00030d40] ...` | ran `tc -j -r class show` on stock; Q12 in iproute2-tc-qdisc-class.md |
| tc/m_ct.c:504 (`[NULL ct parameters]`) | SAME BUG | by reading; drafted as AC58 |
| tc/m_ctinfo.c | SAME BUG | drafted as AC27 (not re-read here) |
| ip/ipnexthop.c:464, 488 (`<nexthop id %u invalid ...>` with `fprintf(fp)`) | SAME BUG | by reading |
| ip/ipxfrm.c `(ERROR truncated)` x12, ip/xfrm_monitor.c:142 | different: xfrm has no JSON output | by reading |
| tc/q_cake.c:756-795 | different: text-only tin table, after the JSON return | by reading |

Result: follow-up: ip/ipnexthop.c:464, 488 (another tool). Not widened.

Unsent.
