# MO11: in a batch, `qdisc show dev d0` narrows a later `monitor file`

Write-up: [iproute2-tc-monitor.md](../../../iproute2-tc-monitor.md), MO11.

## The bug

`tc_qdisc.c`, `tc_class.c` and `tc_filter.c` keep file-scope `filter_*`
statics that `show dev X` sets and nothing resets. A later `monitor file` in
the same batch runs the same printers and inherits them.

## Status (2026-11-27, origin/main 35033e47)

- [x] Stock: a batch of `qdisc show dev d0` then `monitor file cap.bin`
      prints d0's qdisc events without `dev d0` (`qdisc htb 1: root ...`) and
      drops all six qdisc events on d1; class and filter events are whole.
      rc 0.

## No patch

A repeat of Q29 and Q30 in
[iproute2-tc-qdisc-class.md](../../../iproute2-tc-qdisc-class.md) and Q29f in
[iproute2-tc-filter.md](../../../iproute2-tc-filter.md), seen through the
monitor. The statics are private to those three files, so there is nothing
to change in tc_monitor.c.

One thing for whoever drafts those: resetting the statics at the start of
each list function (as `tc_class_list()` already does for two of them) fixes
show-after-show but not this case. For the monitor they have to be cleared
when the show returns, or the reset has to be callable from `do_cmd()`.

## Assessment

- Size: S (in the Q29/Q30/Q29f patches)
- Repro: command
- Output change: text, batch only
- Related: Q29, Q30, Q29f; MO2 (a dropped event still gets its stamp)

Unsent.
