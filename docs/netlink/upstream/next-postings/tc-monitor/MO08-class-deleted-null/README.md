# MO8: a deleted class is `"deleted":null` in JSON, qdisc and filter say `true`

Write-up: [iproute2-tc-monitor.md](../../../iproute2-tc-monitor.md), MO8.

## The bug

`print_class()` uses `print_null(PRINT_ANY, "deleted", ...)` where
`print_qdisc()` and `print_filter()` use `print_bool(..., true)`. Only a
monitor prints DELTCLASS, and the monitor has no JSON today (MO4), so this is
latent.

Fix: `print_bool()` as the other two. +1/-1. `Fixes: 010a8388aea1` (2023, so
its author is in Cc).

## Status (2026-11-27, origin/main 35033e47)

Patch: `0001-tc-class-print-deleted-as-a-bool-in-JSON.patch`.

- [x] Text: `tc monitor file cap.bin` prints the same bytes for
      `deleted class htb 1:1 ...`, stock and patched (plain, ASan).
- [x] JSON, only with the MO4 experiment applied on top (not part of this
      patch): without the fix `{"deleted":null,"class":"htb",...}`, with it
      `{"deleted":true,"class":"htb",...}`.
- [x] checkpatch: clean.

## Assessment

- Size: XS obvious
- Repro: inspection only on origin/main (needs a JSON monitor to show)
- Output change: none today; JSON once MO4 is addressed
- Related: MO4

Unsent.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: an event word printed with `print_null()` where the sister printers use `print_bool(..., true)`.
Search: `git grep -nE '"deleted"|"Deleted' origin/main -- ':!include/uapi'`,
`git grep -nE 'print_null\(' origin/main -- ':!include/uapi'`,
`git grep -nE '"(Flushed|Deleted|Added|Replaced|deleted|added|replaced)[^"]* "' origin/main -- ':!include/uapi'`

| Site | Verdict | How checked |
|---|---|---|
| "deleted" in tc_qdisc.c:250, tc_filter.c:284, bridge (5 sites), ip (12 sites) | already `print_bool` | by reading |
| "added" / "replaced" in tc_qdisc.c, tc_filter.c | already `print_bool`; tc_class.c prints neither | by reading |
| tc/m_action.c:568-580, ip/xfrm_policy.c:541, ip/xfrm_state.c:1015 (`fprintf` words) | different semantics: not JSON at all (AC4 for the action words) | by reading |
| the other 50 `print_null()` calls (flags such as "offload", "ecn", "router") | different semantics: tree-wide idiom for a flag, no sister printing the same key as a bool | by reading the list |

Result: none.
