# AC9: `tc actions get` sends an empty request and exits 0

Write-up: [iproute2-tc-action.md](../../../iproute2-tc-action.md), AC9.

## The bug

`tc_action_gd()` skips the word after `get` unread. `get`, `get help` and `get action` then find no action
and still send a request with an empty table; tc prints `total acts 0`, rc 0.

Fix: print the usage and return -1 when no action was parsed (`prio == 0`). 1 file(s), +5/-0.

Patch: `0001-tc-actions-refuse-a-get-or-delete-that-names-no-acti.patch`.

## Status (2026-11-27, `origin/main` `35033e47`)

- Stock: `tc actions get`, `get help`, `get action` -> `total acts 0`, rc 0. `tc actions delete` reaches the kernel too (EPERM here).
- Patched: usage text, rc 255 for all four. `get action gact index 3` and `get foo gact index 3` unchanged.
- checkpatch: clean. No `Fixes:`: import era.

## Assessment

- Size: S
- Repro: command
- Output change: text (usage instead of `total acts 0`)
- Related: AC7, AC8. Not changed: the skip itself, so `tc actions get gact index 1` still reads `index` as the kind, and `get action help` still returns -1 with no usage.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: a command that names no object still builds and sends a request, and reports success.

Search: ran the empty forms on the stock build in `unshare -rn`: `tc actions get|del|add|flush|ls`, `tc actions ls action`, `tc filter get|del`, `tc qdisc del`, `tc class del`, `tc chain get dev d0 ingress`.

| Site | Verdict | How checked |
|---|---|---|
| `tc actions del` | this patch (same function as get) | ran: EPERM here, same code |
| `tc actions add` | already guarded (`Illegal "action"`) | ran |
| `tc actions flush`, `ls`, `ls action` | already guarded (usage) | ran |
| `tc filter get` | already guarded (`Must specify filter protocol`) | ran |
| `tc filter del`, `tc qdisc del`, `tc class del` | different semantics: a request for ifindex 0 is sent and the kernel refuses it (`No such device`) | ran |

Result: none.

Unsent.
