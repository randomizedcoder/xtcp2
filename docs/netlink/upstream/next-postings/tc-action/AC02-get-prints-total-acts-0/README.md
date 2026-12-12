# AC2: every `get` prints `total acts 0`

Write-up: [iproute2-tc-action.md](../../../iproute2-tc-action.md), AC2.

## The bug

The count is `TCA_ROOT_COUNT`, which the kernel puts in a dump but not in a get reply. `print_action()`
prints 0 when it is absent, so a get shows `total acts 0` above the action it found.

## No patch

The obvious fix (print the count only when the attribute is there) removes the `{"total acts":0}` element
from `tc -j actions get`, and the kernel selftests match exactly that element: tdc `matchJSON` for
`$TC -j -s actions get action gact index 1` (pedit.json) and `$TC -j actions get action ife index 10`
(ife.json). Direction: leave it, or change it together with tdc; not a small safe fix.

## Status (2026-11-27, `origin/main` `35033e47`)

- Stock: `tc actions get action gact index 3` prints `total acts 0`, then `action order 1: gact action drop`, rc 0.
- tdc grep as above. No patch was built.

## Assessment

- Size: needs discussion
- Repro: command
- Output change: text and JSON (scripts could notice)
- Related: AC1, AC3, AC12.

Unsent.
