# W1: `help` in a qdisc or class add prints the usage and still installs

Write-up: [iproute2-tc-write.md](../../../iproute2-tc-write.md), W1.

## The bug

The `help` arm of the argument loop in `tc_qdisc_modify()` (tc/tc_qdisc.c:133)
and `tc_class_modify()` (tc/tc_class.c:105) calls `usage()` and goes on, so
the rest of the line is parsed and the request is sent.

Fix: `return 0;` after `usage()` in both, as `tc_filter_modify()` has. +2/-0,
two files. No `Fixes:` (2004 import).

## Status (2026-11-27, origin/main 35033e47)

Patch: `0001-tc-return-after-help-in-qdisc-and-class-add.patch`.

- [x] Stock (`unshare -rn`, lo): `tc qdisc add dev lo root handle 1: help pfifo`
      prints usage, rc 0, and `qdisc show` lists the pfifo. Same for
      `tc class add dev lo parent 1: classid 1:1 help htb rate 1mbit` (class added).
- [x] Patched: usage, rc 0, nothing installed (qdisc and class). Same under ASan/UBSan.
- [x] Regression: plain qdisc/class add, `tc qdisc help`, `tc class help`,
      `tc qdisc add dev lo root pfifo help` unchanged.
- [x] Side effect: `tc qdisc add help` was usage then a failed request, rc 2;
      now usage, rc 0.
- [x] checkpatch: clean.

## Assessment

- Size: XS obvious
- Repro: command
- Output change: none (exit status of `tc qdisc add help` 2 -> 0)
- Related: W3 (same loop). The `show` loops (tc_qdisc.c:399, tc_class.c:436)
  also carry on after `help`, but only list; left alone.

Unsent.

## Sibling check (2026-11-28, origin/main 35033e47)

Done in [series-1-tc-small-fixes](../../series-1-tc-small-fixes/) (4/4), which is now the current form of this fix. Result: widened +3 sites (`tc qdisc|class|filter show dev X help`). The single patch in this folder is the older add-only version: superseded.
