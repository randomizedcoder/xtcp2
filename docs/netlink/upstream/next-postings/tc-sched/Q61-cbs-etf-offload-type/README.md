# Q61: `offload` is a number in cbs's JSON and `"on"`/`"off"` in etf's

Write-up: [iproute2-tc-sched.md](../../../iproute2-tc-sched.md), Q61.

## The bug

cbs: `print_int(PRINT_ANY, "offload", "offload %d ", ...)` (q_cbs.c:127).
etf: `print_string(PRINT_ANY, "offload", "offload %s ", ... "on" : "off")`
(q_etf.c:131).

## No patch

Each matches its own command line (cbs takes `offload 0|1`, etf a bare
`offload` flag) and each has been stable since 2018. Making them agree means
changing a JSON type in one of them, which scripts may parse; there is no
single right choice (number, bool, or string). Direction if wanted: JSON
`true`/`false` via `print_bool(PRINT_JSON, ...)` in both, text unchanged.

## Status (2026-11-27, `origin/main` `35033e47`)

- [x] Real kernel: cbs `"offload":0`, etf `"offload":"off"`.

## Assessment

- Size: needs discussion
- Repro: command
- Output change: JSON type if changed
- Related: none

Unsent.
