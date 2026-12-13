# AC71: a filter's police prints its keys straight into the filter's `options`

Write-up: [iproute2-tc-action.md](../../../iproute2-tc-action.md), AC71.

## The bug

`tc_print_police()` opens no JSON object, so inside a filter `"kind":"police"`, `"index"`,
`"control_action"`, `"overhead"`, `"ref"`, `"bind"` sit beside `"handle"` and `"bytecode"`. Confirmed
live with a bpf filter and `police rate 1mbit burst 10k`.

## No patch

Wrapping the keys in a `"police"` object moves keys scripts may read, and it affects every
classifier with the legacy `police` option, not just bpf. Direction: open the object inside
`tc_print_police()` (one place), as a separate, announced JSON change.

## Status (2026-11-27, origin/main 35033e47)

- [x] Stock `-j filter show` recorded.
- [ ] Nothing patched.

## Assessment

- Size: needs discussion
- Repro: command
- Output change: JSON (scripts could notice), if changed
- Related: AC14, AC37 (police, other half); every classifier that calls `tc_print_police`.

Unsent.
