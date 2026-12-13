# AC1: `total acts` is its own JSON object, keyed with a space

Write-up: [iproute2-tc-action.md](../../../iproute2-tc-action.md), AC1.

## The bug

`print_action()` opens one JSON object for `"total acts"` and a second for `"actions"`:
`[{"total acts":1},{"actions":[...]}]`. The key has a space and the count is not in the object it counts.

## No patch

Renaming the key or merging the two objects changes JSON that scripts parse, and the kernel selftests do:
tdc `matchJSON` expects `{"total acts": 0}` as its own element (`tc-tests/actions/pedit.json`, `ife.json`).
Direction: leave the shape; if it is ever changed, add a second key (`"total_acts"`) inside the `"actions"`
object first and keep the old object for a release.

## Status (2026-11-27, `origin/main` `35033e47`)

- Stock: `tc -j actions ls action gact` prints `[{"total acts":1},{"actions":[{"order":0,...`, rc 0 (`unshare -rn`, actions created through `tc filter add ... matchall action ...` (a standalone `tc actions add` is EPERM in a user namespace)).
- tdc grep: `"total acts": 0` in `matchJSON` of pedit.json and ife.json (linux v7.4-rc4).

## Assessment

- Size: needs discussion
- Repro: command
- Output change: JSON (scripts could notice)
- Related: AC2, AC3, AC36 (same lines of `print_action`).

Unsent.
