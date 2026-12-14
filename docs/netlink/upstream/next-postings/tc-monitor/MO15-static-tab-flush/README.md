# MO15: after an odd flush event, the next action event prints as a flush

Write-up: [iproute2-tc-monitor.md](../../../iproute2-tc-monitor.md), MO15.

## The bug

`print_action()` sets the static `tab_flush` on a flush event; only
`tc_print_action_flush()` clears it, and only a tab holding order 0 alone
reaches that. A flush of another shape leaves it set for the next event.
The kernel's flush always sends order 0 alone, so this is latent.

## Status (2026-11-27, origin/main 35033e47)

- [x] Stock (plain and ASan), crafted file: a flush with orders 0 and 1, then
      an add with order 0. The add prints `Added action  gact (7 entries)`
      (its attribute 6 read as a flush count). rc 0, no ASan report.
- [x] With AC11's patch applied (not mine), same file: the add prints
      `Added action` and `action order 0: gact ...`. So AC11 covers this.

## No patch

The same defect as AC11 in
[iproute2-tc-action.md](../../../iproute2-tc-action.md), reached through the
monitor instead of a batch. The patch is
`../../tc-action/AC11-stale-tab-flush/` (it clears `tab_flush` at the top of
`print_action()`); nothing monitor-specific is left to draft.

## Assessment

- Size: XS obvious (AC11's patch)
- Repro: crafted message
- Output change: none for what the kernel sends
- Related: AC11, AC5 (the unchecked TCA_FCNT read behind it), MO9

Unsent.
