# Q56: taprio's JSON key `max-sdu` has a hyphen

Write-up: [iproute2-tc-sched.md](../../../iproute2-tc-sched.md), Q56.

## The bug

`open_json_array(PRINT_ANY, "max-sdu")` (q_taprio.c:534): the name is both the
text label and the JSON key, so the key has a hyphen where taprio's other keys
use `_` (`base_time`, `cycle_time`, `txtime_delay`).

## No patch

Renaming a JSON key that has been out since 2023 breaks scripts. Direction if
the maintainers want it: `is_json_context() ? "max_sdu" : "max-sdu"`, as
mqprio does for its labels; text would not change.

## Status (2026-11-27, `origin/main` `35033e47`)

- [x] Real kernel: `"max-sdu":[0,0,...]` in `tc -j qdisc show`.

## Assessment

- Size: needs discussion
- Repro: command
- Output change: JSON key if changed
- Related: Q58 (same function)

Unsent.
