# Q58: taprio's text output ends in a blank line

Write-up: [iproute2-tc-sched.md](../../../iproute2-tc-sched.md), Q58.

## The bug

Each schedule entry, the `max-sdu` list and the `fp` list end with
`print_nl()` (q_taprio.c:435, 539, 552) and `print_qdisc()` adds another. The
blank line is there with or without max-sdu/fp (an admin-only dump has it
after the last schedule entry).

Fix: print the break before each entry / list instead of after; before the
admin schedule only when an oper entry list was printed. +5/-8.
`Fixes: 0dd16449356f` (2018).

## Status (2026-11-27, `origin/main` `35033e47`)

Patch: `0001-tc-taprio-do-not-end-the-options-with-a-blank-line.patch`.

- [x] Real kernel, four shapes: oper only (the commands in the message, run as
      written), oper + admin (`replace` with a far-future base-time), admin
      only, txtime-assist (`flags 0x1`). The only differences from stock are
      the four removed blank lines, and `\\` becoming `\` under `-o`. JSON
      identical (md5).
- [x] ASan: only the taprio parser leak that stock also reports.
- [x] checkpatch: clean.
- [ ] A crafted reply with nothing after the `queues` line still ends in a
      blank line (that newline is printed by `taprio_print_opt()` itself). A
      schedule list with zero entries was not tested.

## Assessment

- Size: needs discussion (moves newlines in three functions; a blank-line change)
- Repro: command
- Output change: text
- Related: Q50 (mqprio twin), Q57 (admin label would go at the same spot),
  Q59 (same file, other lines)

Unsent.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: a qdisc printer ends with its own line break and the caller prints another (blank line).
Search: as for Q42 (script for printers whose last statement is a line break; live `grep -c '^$'` over 36 qdisc setups).

| Site | Verdict | How checked |
|---|---|---|
| tc/q_taprio.c (schedule entries, max-sdu, fp) | this patch | ran |
| tc/q_mqprio.c:313 | SAME BUG; drafted as Q50 | ran |
| tc/q_hfsc.c:136, tc/q_htb.c:378 | SAME BUG in print_xstats; drafted as Q42 (widened to htb) | ran |
| tc/q_dualpi2.c:527 | SAME BUG; drafted as tc-aqm Q86 | ran on stock |
| tc/q_cake.c statistics; tc/tc_class.c:374-378 | same symptom, different sites (see Q42) | ran on stock |
| tc/m_gate.c:378-534 (the action with the same schedule layout) | different semantics (action printers end their own line); its `-o` newlines are tc-action AC61 | by reading |

Result: none new; siblings are covered by Q50, Q42 and tc-aqm Q86, or listed as follow-ups in Q42.
