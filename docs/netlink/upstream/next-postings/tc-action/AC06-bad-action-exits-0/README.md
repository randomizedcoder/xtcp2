# AC6: `tc actions ls action nosuch` prints `bad action nosuch` and exits 0

Write-up: [iproute2-tc-action.md](../../../iproute2-tc-action.md), AC6.

## The bug

`tc_act_list_or_flush()` jumps to its exit label on an unknown kind with `ret` still 0. `flush` is the same.

Fix: set `ret = -1` before both jumps. 1 file(s), +2/-0.

Patch: `0001-tc-actions-fail-list-and-flush-of-an-unknown-action-.patch`.

## Status (2026-11-27, `origin/main` `35033e47`)

- Stock: `tc actions ls action nosuch` -> `bad action nosuch`, rc 0; `flush action nosuch` and `ls action gac` the same.
- Patched: same message, rc 255 for all three; `ls action gact` rc 0.
- checkpatch: clean. No `Fixes:`: 2004 import.

## Assessment

- Size: XS obvious
- Repro: command
- Output change: none (exit status only)
- Related: AC10 (same function), AC7.

Unsent.

## Sibling check (2026-11-28, origin/main 35033e47)

Done in [series-1-tc-small-fixes](../../series-1-tc-small-fixes/) (3/4). Result: none within `tc_act_list_or_flush()`; the wider shape (an error path that returns 0) was not searched tree-wide.
