# Q52: mqprio's text label is `"map "`, the JSON key `"map"`

Write-up: [iproute2-tc-sched.md](../../../iproute2-tc-sched.md), Q52.

## The bug

`open_json_array(PRINT_ANY, is_json_context() ? "map" : "map ")`
(q_mqprio.c:337), where taprio uses `"map"` and puts the space in each value.

## No patch

A code-style difference with no output defect: text is `map 0 1 0 1 ...` and
the key is `"map"`, both correct. Aligning it with taprio would move the
spaces around for no visible gain.

## Status (2026-11-27, `origin/main` `35033e47`)

- [x] Real kernel: `tc 2 map 0 1 0 1 0 ...` and `"map":[0,1,0,1,...]`.

## Assessment

- Size: none
- Repro: inspection only (nothing wrong in the output)
- Output change: none
- Related: Q48 (same function)

Unsent.
