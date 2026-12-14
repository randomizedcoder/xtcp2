# Q79: `tc -o -s qdisc show` still breaks cake's statistics over nine lines

Write-up: [iproute2-tc-aqm.md](../../../iproute2-tc-aqm.md), Q79.

## The bug

`cake_print_xstats()` ends the memory, capacity, min/max size, active queues
and header-offset lines with a literal `"\n"` (tc/q_cake.c:638-677), and the
3-tin and 4-tin table headers too (756, 760; the write-up does not list
these two). The tin rows use `_SL_`. So `-o` output is half one-line, half
not.

Fix: move each `"\n"` to `print_nl()` (two for the `"\n\n"`), and `%s`/`_SL_`
in the two `fprintf` headers. +24/-11. `Fixes: 714444c0cb26` (2018).

Not changed: the blank line before the tin table and the caller's extra
newline after it (the second half of the write-up's Q79). That is taste, and
the patch keeps output without `-o` byte-identical.

## Status (2026-11-27, origin/main 35033e47)

Patch: `0001-tc-cake-honour-oneline-in-the-statistics.patch`.

- [x] `unshare -rn`, the commit message's two commands as written. Stock:
      8 newlines inside the record. Patched (plain and ASAN): none; every
      break is `\`. Also run with `diffserv4` and `diffserv8` (ASAN build).
- [x] Without `-o`: live `-s` text and JSON of two cake setups, and a
      crafted cake stats message, are byte-identical to stock.
- [x] Regression: the other 13 live setups identical to stock.
- [x] checkpatch: clean.

## Assessment

- Size: S (mechanical, but 35 lines)
- Repro: command
- Output change: text, `-o` only
- Related: Q77 and Q78 touch the same function (Q77's `if` on
  CAPACITY_ESTIMATE64 conflicts with this patch's braces; rebase needed).

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: a literal `\n` in a tc printer, so `-oneline` still breaks the line

Search: script `../tools/sibling/nl.py`: every statement with `\n` in a `print_*()`, `fprintf()` or `printf()` (not stderr) inside a tc function whose header has print/dump/show/xstats

| Site | Verdict | How checked |
|---|---|---|
| tc/q_cake.c:639,650,658,667,673,678,756,760 | SAME BUG | in the patch (all 8) |
| tc/q_gred.c:372,378,389,403,469 | SAME BUG: `tc -o -s qdisc show` prints gred over 6 lines | ran on stock |
| tc/q_mqprio.c:361,363,370,372 | SAME BUG | drafted as Q48 |
| tc/m_gate.c (4), tc/m_pedit.c (3), tc/m_skbmod.c (1) | SAME BUG | drafted as AC61, AC39/AC42, AC26 |
| tc/f_matchall.c (5), tc/m_ematch.c (4), tc/tc_class.c (4), tc/tc_util.c (2), tc/m_action.c (1), tc/m_bpf.c (1) | not classified one by one | script only |

Result: tree-wide (43 statements in 12 tc files; ip, bridge and the other tools were not counted): separate cleanup. Not widened. Follow-up: gred (5 sites, confirmed).

Unsent.
