# Q60: multiq prints `bands 8/8` in text, `bands` and `max_bands` in JSON

Write-up: [iproute2-tc-sched.md](../../../iproute2-tc-sched.md), Q60.

## The bug

`multiq_print_opt()` formats `"%u/%u"` for text and prints two JSON numbers
(q_multiq.c:62-66).

## No patch

Nothing is lost or wrong: both values are in both outputs, and split numbers
are the right JSON form. The write-up itself says "not a loss".

## Status (2026-11-27, `origin/main` `35033e47`)

- [x] Real kernel: `bands 8/8` and `{"bands":8,"max_bands":8}`.

## Assessment

- Size: none
- Repro: command
- Output change: none
- Related: none

Unsent.
