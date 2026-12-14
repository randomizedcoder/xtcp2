# Q57: taprio's admin schedule has no label in text

Write-up: [iproute2-tc-sched.md](../../../iproute2-tc-sched.md), Q57.

## The bug

The admin schedule is printed by the same `print_schedule()` inside a
JSON-only `admin` object (q_taprio.c:616-627). In text, oper and admin are two
`base-time ... index ...` blocks with nothing to tell them apart; with only an
admin schedule it looks like the running one.

## No patch

Any fix adds new text to a format people parse, and the wording and placement
are a choice (`admin` on its own line; `admin base-time ...`; label both as
`oper`/`admin`). Direction: `print_string(PRINT_FP, NULL, "%s", "\tadmin")`
(plus a line break) before the admin `print_schedule()` call.

## Status (2026-11-27, `origin/main` `35033e47`)

- [x] Real kernel: `replace` with a far-future base-time gives oper + admin;
      text shows two unlabelled blocks, JSON has `"admin":{...}`. A fresh qdisc
      with a far-future base-time shows the admin block alone, unlabelled.

## Assessment

- Size: needs discussion
- Repro: command
- Output change: text if changed
- Related: Q58 (touches the same spot)

Unsent.
