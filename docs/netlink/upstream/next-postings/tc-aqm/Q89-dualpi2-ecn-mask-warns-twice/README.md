# Q89: dualpi2 warns twice about an ECN mask with neither bit set

Write-up: [iproute2-tc-aqm.md](../../../iproute2-tc-aqm.md), Q89.

## The bug

`dualpi2_print_opt()` (tc/q_dualpi2.c:477-479) calls `get_ecn_type()` for
the text and `get_ecn_type_json()` for the JSON unconditionally. Each one
prints `Warning: Unexpected ecn type %u!` to stderr in its default branch,
so the warning comes out twice in either mode. The kernel's policy limits
the mask to 1-3, so this needs a crafted message.

Fix: call only the getter for the active mode (`is_json_context()`).
+6/-3. `Fixes: 0ad8fef32236` (2025; author in Cc).

Not changed: the text still prints an empty word (two spaces) for such a
mask; what to print instead is a naming choice (see Q85).

## Status (2026-11-27, origin/main 35033e47)

Patch: `0001-tc-dualpi2-warn-once-about-an-unexpected-ECN-mask.patch`.

- [x] Crafted dualpi2 message with ECN_MASK 0, `tc monitor file`. Stock:
      the warning twice, then `limit 10000p  split_gso`. Patched (plain and
      ASAN): the warning once, same stdout. rc 0.
- [x] Masks 1, 2, 3 print `l4s_ect`, `any_ect`, `any_ect` on stock and
      patched.
- [ ] JSON mode not run on the crafted message (`tc monitor` is text only).
- [x] Regression: live output (text and JSON) of 15 qdisc setups identical
      to stock.
- [x] checkpatch: clean.

## Assessment

- Size: XS obvious
- Repro: crafted message
- Output change: none on stdout (one stderr line fewer)
- Related: Q85 (same two getters, no patch), Q83/Q84 (same function).

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: a helper that prints a diagnostic, called once for the text form and once for the JSON form

Search: `git grep -nE 'Warning: Unexpected|fprintf\(stderr, "Warning' -- 'tc/*.c'`; script `../tools/sibling/helper.py`: every function returning `char *` that writes to stderr, and its callers, tree-wide

| Site | Verdict | How checked |
|---|---|---|
| tc/q_dualpi2.c:477,479 (`get_ecn_type`, `get_ecn_type_json`) | SAME BUG | in the patch |
| ip/ipntable.c:351,354 (`ntable_strtime_delta`) | different: called for two different values | by reading |
| lib/bpf_glue.c:87, misc/ifstat.c:909, tipc/bearer.c:326,675,1026, lib/utils.c `get_ifname_rta` | different: one call per value | by reading |
| tc/q_dualpi2.c `get_credit_queue` | fine: no diagnostic | by reading |

Result: none.

Unsent.
