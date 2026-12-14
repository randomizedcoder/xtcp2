# Q44: hfsc's `d` is `10ms` in text and `10000` in JSON

Write-up: [iproute2-tc-sched.md](../../../iproute2-tc-sched.md), Q44.

## The bug

`hfsc_print_sc()` prints `d` with `sprint_time()` in text and as the raw
microsecond count in JSON (q_hfsc.c:223-224).

## No patch

This is the usual iproute2 convention (human units in text, a plain number in
JSON; `m1`/`m2` in the same object do the same through `tc_print_rate`), and
it is new code from 2026-03 (3ebe6ec196b6) that was reviewed in that form.
Nothing to fix. The only open point is that the unit (microseconds) is not in
the key name.

## Status (2026-11-27, `origin/main` `35033e47`)

- [x] Real kernel: `rt m1 1mbit d 10ms m2 500kbit` prints `d 10ms` and
      `"d":10000`. Confirms the observation.

## Assessment

- Size: needs discussion (none proposed)
- Repro: command
- Output change: none
- Related: Q43

Unsent.
