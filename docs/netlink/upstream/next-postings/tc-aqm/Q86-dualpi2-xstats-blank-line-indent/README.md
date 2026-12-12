# Q86: dualpi2 statistics start in column 0 and end with a blank line

Write-up: [iproute2-tc-aqm.md](../../../iproute2-tc-aqm.md), Q86.

## The bug

`dualpi2_print_xstats()` (tc/q_dualpi2.c:504-525) prints its five lines
with no leading spaces and finishes with `print_nl()`; `print_qdisc()`
(tc_qdisc.c:339) then adds its own. `tc -s qdisc show` gets an empty line
after every dualpi2 qdisc, and the lines are not indented like codel's,
pie's or cake's (two spaces).

Fix: two leading spaces on each line's first format, and drop the last
`print_nl()`. +5/-6. `Fixes: 0ad8fef32236` (2025; author in Cc).

## Status (2026-11-27, origin/main 35033e47)

Patch: `0001-tc-dualpi2-indent-the-statistics-and-drop-the-blank-.patch`.

- [x] `unshare -rn`, the commit message's two commands as written. Stock:
      five lines from column 0, then an empty line. Patched (plain and
      ASAN): five lines indented by two spaces, no empty line. rc 0.
- [x] JSON (`-s -j`) identical to stock; `-o -s` loses the trailing `\`.
- [x] Regression: the other 13 live setups identical to stock.
- [x] checkpatch: clean.

## Assessment

- Size: needs discussion (the blank line is a clear slip; the indent is
  taste, and could be split off)
- Repro: command
- Output change: text (`-s` only)
- Related: Q83 (dualpi2 key names, no patch) is in the same function.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: qdisc statistics that start in the first column or end with their own newline

Search: ran `tc -s qdisc show` with the stock tc on 28 kinds (pfifo, bfifo, pfifo_fast, red, gred, choke, sfq, sfb, codel, fq_codel, fq, pie, fq_pie, hhf, cake, dualpi2, skbprio, htb, hfsc, drr, qfq, ets, prio, tbf, netem, cbs, etf, plug) and flagged every line that is empty or does not start with a space; the same for `tc -s class show` on htb, hfsc, drr, ets, fq_codel, cake, prio

| Site | Verdict | How checked |
|---|---|---|
| tc/q_dualpi2.c:504-525 | SAME BUG (5 unindented lines, 1 blank line) | in the patch |
| tc/q_cake.c:776,795 (tin table ends with `_SL_`, the caller adds a newline) | same blank line at the end; cannot tell if it is wanted (it has separated cake's table since 2018) | ran on stock |
| tc/q_htb.c:375-378 (class stats end with `print_nl()`, tc_class.c:378 adds one) | same blank line after each class; long-standing | ran on stock |
| tc/q_hfsc.c (class stats) | same blank line | drafted as Q42 |
| the other 25 kinds | fine | ran on stock |

Result: follow-up (needs discussion, not widened): the trailing blank line of cake's and htb's statistics. No other kind is unindented. multiq and sfq with red options could not be set up here; mqprio and taprio need a multi-queue device and were not run.

Unsent.
