# FL20: `-br` and the action index

Write-up: [iproute2-tc-flower.md](../../../iproute2-tc-flower.md), FL20 and K4.

## No patch

The write-up marks FL20 dropped: the plan expected an index after `gact `
under `-br`, but `tc_print_one_action()` prints it only when the kernel sends
TCA_ACT_INDEX, and a filter's terse dump does not (K4). tc prints what it is
given.

## Status (2026-11-27, `origin/main` `35033e47`)

- [x] By inspection only (tc/m_action.c). Nothing was run.

## Assessment

- Size: n/a.
- Repro: inspection only.
- Output change: none.
- Related: K4 (a kernel note, not in this set).

Unsent.
