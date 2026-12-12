# AC34: a get demands an index

Write-up: [iproute2-tc-action.md](../../../iproute2-tc-action.md), AC34.

## The bug

The write-up says `tc_action_gd()` requires `index` although "the kernel would answer" without one.

## No patch

**The write-up is wrong on the kernel side; not a bug.** At v7.4-rc4 `tcf_action_get_1()` refuses a get or
delete without `TCA_ACT_INDEX` ("Invalid TC action index value", act_api.c:1771), and it does so live:
`tc actions get action gact index 0` (tc sends no INDEX for 0) answers exactly that. tc's requirement
matches the kernel. A possible small follow-up: refuse `index 0` in tc with its own message.

## Status (2026-11-27, `origin/main` `35033e47`)

- Stock: `tc actions get action gact` -> `Error: no index specified action: gact`, rc 255.
- Stock: `tc actions get action gact index 0` -> `Error: Invalid TC action index value.`, rc 255 (kernel 7.3.3).

## Assessment

- Size: n/a
- Repro: command
- Output change: none
- Related: AC8, AC9.

Unsent.
