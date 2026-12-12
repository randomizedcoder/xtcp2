# AC32: skbmod `swap mac` is `"swapmac":null` in JSON

Write-up: [iproute2-tc-action.md](../../../iproute2-tc-action.md), AC32.

## The bug

`print_null(PRINT_ANY, "swapmac", ...)`; `ecn` is the same.

## No patch

Not a bug: a key with a null value is iproute2's usual way to print a flag (`print_null` is used this way
across ip and tc, e.g. skbedit's `inheritdsfield`). Changing it to `true` would be a type change for one
kind only. Recorded only.

## Status (2026-11-27, `origin/main` `35033e47`)

- Stock: `{"order":1,"control_action":{"type":"pipe"},"swapmac":null,"index":17,...}`.

## Assessment

- Size: n/a
- Repro: command
- Output change: none
- Related: AC22.

Unsent.
