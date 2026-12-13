# Q78: cake's text tin table dereferences NULL when a later tin lacks a stat

Write-up: [iproute2-tc-aqm.md](../../../iproute2-tc-aqm.md), Q78.

## The bug

`PRINT_TSTAT` (tc/q_cake.c:771-778) and the `thresh` row (790-796) test
`tstat[0][attr]` only, then call `rta_getattr_*()` on `tstat[i][attr]` for
every tin. A tin other than the first that lacks the attribute is a NULL
dereference in text mode. The JSON path (`cake_print_json_tin`) tests each
tin. The kernel sends the same set for every tin, so this is crafted-only.

Fix: add `&& GET_TSTAT(i, attr)` to the two loop conditions, so the row
stops at the first tin without the value. +2/-2.
`Fixes: 714444c0cb26` (2018).

## Status (2026-11-27, origin/main 35033e47)

Patch: `0001-tc-cake-do-not-read-a-tin-statistic-that-a-later-tin.patch`.

- [x] Crafted cake RTM_NEWQDISC with TCA_STATS2/APP, 3 tins, tin 1 without
      TARGET_US; and a second one without THRESHOLD_RATE64.
      `tc -s monitor file`. Stock plain: SIGSEGV, rc 139 (both). Stock
      ASAN: "load of null pointer of type '__u32'", SEGV.
- [x] Patched (plain and ASAN): the row prints tin 0's value and stops
      (`  target            5ms`), the other rows are complete, rc 0.
- [x] Regression: complete crafted message as stock; live output of 15
      qdisc setups (two cake ones, `-s`) identical to stock.
- [x] checkpatch: clean.

## Assessment

- Size: S (a truncated row is one choice; printing a placeholder for the
  missing tin is another)
- Repro: crafted message
- Output change: none for well-formed dumps
- Related: Q77 (payload checks in the same function), Q79 (newlines in the
  same function); no overlapping hunks.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: an attribute tested in the first element of a list and then read in every element

Search: `git grep -nE '\[0\]\[[A-Z_]+\]|\(0, *[A-Z_]+\)\)'`; `git grep -nE 'GET_TSTAT' -- tc/q_cake.c`; the Q67 script for untested reads in general

| Site | Verdict | How checked |
|---|---|---|
| tc/q_cake.c:771-778 (PRINT_TSTAT), 790-796 (thresh) | SAME BUG | in the patch (both) |
| tc/q_cake.c:586-589 (JSON) | already guarded: each tin tested | by reading |

Result: none found with this shape. Untested reads in general are the Q67 pattern.

Unsent.
