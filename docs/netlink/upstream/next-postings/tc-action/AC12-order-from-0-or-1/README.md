# AC12: a dump numbers actions from 0, a get from 1

Write-up: [iproute2-tc-action.md](../../../iproute2-tc-action.md), AC12.

## The bug

`tc_dump_action()` prints the nest types it receives. The kernel's dump walker numbers from 0
(`act_api.c` `tcf_dump_walker`) and a get echoes the request's 1-based orders.

## No patch

Nothing is wrong in tc: it prints what the kernel sent, and renumbering in tc would change `action order`
and `"order"` for every script. If it is worth changing, it is a kernel-side question, and the 0-based dump
is long-standing uAPI. Recorded only.

## Status (2026-11-27, `origin/main` `35033e47`)

- Stock: `tc actions ls action gact` -> `action order 0:`; `tc actions get action gact index 3` -> `action order 1:`.

## Assessment

- Size: needs discussion
- Repro: command
- Output change: text and JSON, if ever changed
- Related: AC2, AC36.

Unsent.
