# AC15: police with a conform action prints `"control_action"` twice in one object

Write-up: [iproute2-tc-action.md](../../../iproute2-tc-action.md), AC15.

## The bug

`print_police()` calls `print_action_control()` for the exceed action and, with `TCA_POLICE_RESULT`, again
for the conform action. Both write the key `"control_action"`, so the object has it twice and most parsers
keep only the second.

## No patch

The fix needs a new key for the second action, and its name and shape are a choice: e.g. wrap the second
call in `open_json_object("notexceed")` (`"notexceed":{"control_action":{"type":"pipe"}}`), or give
`print_action_control()` a key argument. Either changes which value a script reads from `control_action`
today (the conform one). Direction: keep `control_action` for the exceed action and add `notexceed`.

## Status (2026-11-27, `origin/main` `35033e47`)

- Stock: `action police rate 1mbit burst 10k conform-exceed drop/pipe`, `tc -j actions ls action police` -> `"control_action":{"type":"drop"},"control_action":{"type":"pipe"}`.
- No patch was built.

## Assessment

- Size: needs discussion
- Repro: command
- Output change: JSON (scripts could notice)
- Related: AC14, AC17 (RESULT is also read with no length check; not covered there).

Unsent.
