# AC7: `list` and `flush` skip their second word unread and ignore trailing words

Write-up: [iproute2-tc-action.md](../../../iproute2-tc-action.md), AC7.

## The bug

`do_action()` passes `argv + 2` to `tc_act_list_or_flush()`, so the word after `list` is never looked at, and
after the kind only `since` is read: `tc actions list foo gact bar` lists gact. `tc actions list gact`
(no `action`) is a usage error because of the `argc <= 2` test.

## No patch

Checking that the skipped word is `action` and refusing trailing words would break command lines that
work today (any word is accepted there, and the usage text says `ACTNAMESPEC := action <ACTNAME>`).
Direction: (1) require `action` or accept the kind directly, as `get` would after AC9; (2) reject unknown
trailing words. Both change accepted syntax, so it wants a maintainer decision.

## Status (2026-11-27, `origin/main` `35033e47`)

- Stock: `tc actions list foo gact bar` lists the gact action, rc 0; `tc actions list gact` prints the usage, rc 255.
- No patch was built.

## Assessment

- Size: needs discussion
- Repro: command
- Output change: none
- Related: AC9 (the same skip in get and delete), AC6.

Unsent.
