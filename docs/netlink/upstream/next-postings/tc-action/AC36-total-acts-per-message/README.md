# AC36: `total acts` is per netlink message

Write-up: [iproute2-tc-action.md](../../../iproute2-tc-action.md), AC36.

## The bug

The kernel fills `TCA_ROOT_COUNT` per dump message, and `print_action()` prints it per message, so a long
dump has several `total acts` lines and the orders restart at 0 in each.

## No patch

tc prints what the kernel sent. A true total needs tc to buffer the whole dump (or a second pass) and
would change both text and the JSON shape of AC1; with `-br` the messages hold more actions, so the
split points move anyway. Direction: document it in tc-actions(8), or rename nothing and add a final sum
line; both want a maintainer decision.

## Status (2026-11-27, `origin/main` `35033e47`)

- Stock, 704 gact actions: `tc actions ls action gact` prints `total acts 24, 24, 207, 207, 207, 35` and six `action order 0:` lines; `-br` prints `40, 40, 352, 272`.

## Assessment

- Size: needs discussion
- Repro: command
- Output change: text and JSON, if ever changed
- Related: AC1, AC2, AC12.

Unsent.
