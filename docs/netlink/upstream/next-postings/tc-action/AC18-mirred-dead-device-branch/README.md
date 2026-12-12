# AC18: mirred's "Cannot find device" branch is dead; a deleted device prints `to device *`

Write-up: [iproute2-tc-action.md](../../../iproute2-tc-action.md), AC18.

## The bug

`print_mirred()` tests `dev == 0` after `ll_index_to_name()`, which returns `"*"` for ifindex 0 and `if%u`
for an unknown index, never NULL.

## No patch

Nothing misbehaves: `*` for ifindex 0 is what `ll_index_to_name()` prints everywhere. Removing the four
dead lines is a cleanup, not a fix, and the brief is one bug fix per patch. Direction: drop the branch in
a cleanup, or leave it.

## Status (2026-11-27, `origin/main` `35033e47`)

- Stock: mirror to `d1`, delete `d1`, `tc actions ls action mirred` -> `mirred (Egress Mirror to device *) pipe`; JSON `"to_dev":"*"`.

## Assessment

- Size: XS obvious (as a cleanup)
- Repro: command
- Output change: none
- Related: AC17 (same function).

Unsent.
