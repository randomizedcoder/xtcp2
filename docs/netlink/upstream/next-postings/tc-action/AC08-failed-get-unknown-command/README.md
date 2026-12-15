New draft on iproute2-next: [series 15](../../series-15-tc-action-errors/) (2026-12-11).

# AC8: a failed `get` adds `Command "action" is unknown`

Write-up: [iproute2-tc-action.md](../../../iproute2-tc-action.md), AC8.

## The bug

When the request fails, `tc_action_gd()` returns 1 without consuming its arguments. `do_action()` stops
only on a negative value, so it loops and parses `action` as a command.

Fix: `return -1`, as `tc_action_modify()` does, in both places that returned 1 (the failed request and the reply that cannot be printed). 1 file(s), +2/-2.

Patch: `0001-tc-actions-stop-after-a-failed-get-or-delete.patch`.

## Status (2026-11-27, `origin/main` `35033e47`)

- Stock: `tc actions get action gact index 9` -> the kernel error, `We have an error talking to the kernel`, then `Command "action" is unknown, try "tc actions help".`, rc 255. `del` (EPERM here) the same.
- Patched: the first two lines only, rc 255. A get that succeeds is unchanged.
- checkpatch: clean. No `Fixes:`: 2005.

## Assessment

- Size: XS obvious
- Repro: command
- Output change: text (one stderr line less)
- Related: AC9, AC34 (same function). The `Dump terminated` path a few lines below returned 1 too and is changed with it (by reading: only a reply without `TCA_ACT_TAB` reaches it).

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: a sub-command returns a positive value on failure without consuming its arguments, and its caller loops until a negative one.

Search: `git grep -n 'talking to the kernel' origin/main`; every `return 1` in tc/m_action.c; the callers' loops (`do_action()` is the only command loop of this kind in tc: do_qdisc, do_class and do_filter dispatch once).

| Site | Verdict | How checked |
|---|---|---|
| tc/m_action.c:709 `Dump terminated ... return 1` (same function) | SAME BUG | by reading (needs a reply with no `TCA_ACT_TAB`) |
| tc/m_action.c:838, 857 `return 1` in `tc_act_list_or_flush()` | different semantics: `do_action()` returns that value directly, no loop | by reading |
| tc/tc_filter.c:232, 574 `return 2` | different semantics: no loop | by reading |
| genl/ctrl.c:408, lib/libgenl.c:61, 106 | different semantics: no loop | by reading |

Result: widened (+1 site: the `Dump terminated` return in the same function).

Unsent.
