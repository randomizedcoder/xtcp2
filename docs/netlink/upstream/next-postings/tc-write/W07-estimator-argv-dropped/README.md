# W7: parse_estimator's argv step (dropped)

Write-up: [iproute2-tc-write.md](../../../iproute2-tc-write.md), W7.

## No patch

The write-up marks W7 dropped: parse_estimator()'s two NEXT_ARGs leave argv on
the time constant and the caller's `argc--; argv++` steps past it. Correct as
it is.

## Status (2026-11-27, origin/main 35033e47)

- [ ] Nothing run.

## Assessment

- Size: n/a
- Repro: n/a
- Output change: none
- Related: none

Unsent.
