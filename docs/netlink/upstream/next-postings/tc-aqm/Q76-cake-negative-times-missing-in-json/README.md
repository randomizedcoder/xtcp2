# Q76: cake leaves a negative drop_next / blue_timer out of the JSON

Write-up: [iproute2-tc-aqm.md](../../../iproute2-tc-aqm.md), Q76.

## The bug

In `cake_print_xstats()` (tc/q_cake.c:690-720) the JSON print of
`drop_next` and `blue_timer` sits in the `else` (non-negative) branch; the
negative branch is `PRINT_FP` only. So `-j` drops the key exactly when the
value is negative. codel (q_codel.c:174) prints `drop_next` with
`print_int(PRINT_JSON, ...)` for any sign.

Fix: one `print_int(PRINT_JSON, ...)` before each `if`, replacing the
`print_uint` in the else branch. +2/-4. `Fixes: 714444c0cb26` (2018).

## Status (2026-11-27, origin/main 35033e47)

Patch: `0001-tc-cake-print-negative-drop_next-and-blue_timer-in-J.patch`.

- [ ] JSON output NOT run: `tc monitor file` prints text only, and a live
      cake flow in the dropping state with a negative time was not
      produced. The JSON change is by inspection.
- [x] Text unchanged: crafted cake class stats with drop_next/blue_timer
      -5000, +5000 and INT_MIN print the same on stock and patched, rc 0.
- [x] Builds with no new warnings; live output (text and JSON) of 15 qdisc
      setups identical to stock (none of them has these two keys).
- [x] checkpatch: clean.

## Assessment

- Size: S (a new signed JSON value where the key used to be absent)
- Repro: inspection only
- Output change: JSON (`drop_next` / `blue_timer` appear, negative)
- Related: Q75 changes the line inside the blue_timer branch (rebase needed
  if both go in).

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: a value printed in text but left out of JSON in one branch

Search: `git grep -nE 'if \([a-z_>.-]+ *< *0\)' -- 'tc/q_*.c'`; `git grep -n -A2 -E '^\s*(\} )?else( \{)?$' -- '*.c' | grep PRINT_JSON` (16 hits, each read)

| Site | Verdict | How checked |
|---|---|---|
| tc/q_cake.c:693-700, 711-718 | SAME BUG | in the patch (both) |
| tc/q_codel.c:174, tc/q_fq_codel.c:305 | already fine: JSON printed before the sign test | by reading |
| devlink/devlink.c:3034, ip/link_gre.c:475, tc/m_gate.c:422,476, tc/f_fw.c:136, tc/m_pedit.c:740, tc/q_cake.c:413,483,533,551 | already fine: both branches print the key | by reading |

Result: none. The grep only sees a JSON print right after an `else`; other shapes of the same omission would be missed. Overlap: the widened Q74 changes line 695, which is context in this patch's first hunk.

Unsent.
