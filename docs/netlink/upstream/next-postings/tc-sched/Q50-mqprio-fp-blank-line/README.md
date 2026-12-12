# Q50: mqprio prints a blank line after the `fp:` list

Write-up: [iproute2-tc-sched.md](../../../iproute2-tc-sched.md), Q50.

## The bug

`dump_tc_entries()` ends with `print_nl()` (q_mqprio.c:313) and
`print_qdisc()` prints another after the options: a blank line in text, `\\`
under `-o`.

Fix: remove the `print_nl()` in `dump_tc_entries()`. +0/-2.
`Fixes: 1dedc6d8cff4` (2023); its author (Vladimir Oltean) is on Cc.

## Status (2026-11-27, `origin/main` `35033e47`)

Patch: `0001-tc-mqprio-drop-the-blank-line-after-the-fp-list.patch`.

- [x] Real kernel (the commands in the message, run as written). Stock: an
      empty line between `fp: E E ...` and the first child qdisc. Patched: none.
      `-o`: `\\` becomes `\`. rc 0 both. ASan clean.
- [x] checkpatch: clean.
- [ ] Not changed: `fp:` lists 16 entries whatever `num_tc` is. The kernel
      sends 16 (K26); trimming to `num_tc` would be a choice, and taprio does
      the same.

## Assessment

- Size: XS (a blank-line change, so maintainers may still call it taste)
- Repro: command
- Output change: text
- Related: Q48 (same block), Q58 (the same thing in taprio)

Unsent.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: a qdisc printer ends with its own line break and the caller prints another (blank line).
Search: as for Q42 (script for printers whose last statement is a line break; live `grep -c '^$'` over 36 qdisc setups).

| Site | Verdict | How checked |
|---|---|---|
| tc/q_mqprio.c:313 | this patch | ran |
| tc/q_taprio.c (schedule entries, max-sdu, fp) | SAME BUG; drafted as Q58 | ran |
| tc/q_hfsc.c:136, tc/q_htb.c:378 | SAME BUG in print_xstats; drafted as Q42 (widened to htb) | ran |
| tc/q_dualpi2.c:527 | SAME BUG; drafted as tc-aqm Q86 | ran on stock |
| tc/q_cake.c statistics; tc/tc_class.c:374-378 | same symptom, different sites (see Q42) | ran on stock |
| the other setups of the live scan | no blank line in `tc [-s|-d] qdisc show` (mq shows cake children only) | ran on stock |

Result: none new; all siblings are covered by Q42, Q58 and tc-aqm Q86, or listed as follow-ups in Q42.
