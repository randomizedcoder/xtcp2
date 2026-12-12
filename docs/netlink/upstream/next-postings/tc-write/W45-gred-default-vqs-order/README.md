# W45: gred `default` is checked against the `vqs` seen so far, not the final one

Write-up: [iproute2-tc-write.md](../../../iproute2-tc-write.md), W45.

## The bug

tc/q_gred.c:65-77 (init_gred) checks `default < vqs` when it reads `default`.
A later `vqs` replaces the count with no recheck, so
`setup vqs 4 default 3 vqs 2` sends DPs 2 with def_DP 3. The kernel refuses it
(K47: `default virtual queue above virtual queue count`), so nothing wrong is
installed; tc just skips its own check.

Fix: move the `def_DP >= DPs` check after the loop. +4/-3, tc/q_gred.c only.
No `Fixes:` tag: the in-loop order predates eb6d7d6a (2015), which only
reworded it, and goes back to the 2004 import.

## Status (2026-11-28, origin/main 35033e47)

Patch: `0001-tc-gred-check-default-against-the-final-vqs.patch`
(subject: `tc: gred: check default against the final vqs`).

- [x] Stock (`unshare -rn`, dummy d0): `gred setup vqs 4 default 3 vqs 2`
      kernel `Error: sch_gred: default virtual queue above virtual queue
      count.`, rc 2.
- [x] Patched: `"default" must be less than "vqs"`, rc 1. Same under
      ASan/UBSan, no reports.
- [x] Unchanged: `vqs 4 default 1 grio`, `vqs 4 default 3 vqs 4`,
      `vqs 16 default 15`, `vqs 4 default 1 grio limit 100k` install as
      before; `vqs 4 default 4` (`must be less`), `vqs 17 default 1`
      (`only 16 VQs`), `default 1 vqs 4` (`must be defined after`), `vqs 4`
      (`Illegal gred setup parameters`) give the same errors, rc 1.
- [x] Boundary, message change: `vqs 16 default 16` was `"default" must be
      less than "vqs"` and is now `Illegal gred setup parameters` (def_DP 16
      equals the MAX_DPs "unset" marker, and that check runs first). Still
      rc 1.
- [x] checkpatch: clean. `git am` alone on `base`: ok.

## Assessment

- Size: XS
- Repro: command
- Output change: none (tc's error replaces the kernel's)
- Related: W46 (same function's caller), K47

Unsent.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: a cross-field check made inside the option loop against a value a
later word can still change.
Search: `git grep -n -E '"[^"]*(must be (less|defined|greater)|can not be higher|exceed)' -- 'tc/q_*.c'`,
plus the band checks in q_prio.c and q_ets.c.

| Site | Verdict | How checked |
|---|---|---|
| tc/q_gred.c:75 default vs vqs | the lead (fixed) | ran stock and patched |
| tc/q_prio.c:66 priomap element vs `bands` | SAME KIND, new: `prio bands 4 priomap 3 ... bands 2` passes tc's check; and a `bands` after `priomap` calls explain() without returning, so the request is still sent (kernel EINVAL, rc 2) | ran stock |
| tc/q_mqprio.c:209 pair count vs num_tc | different: after the loop (W30 is the count) | by reading |
| tc/q_ets.c:150,156 | different: after the loop | by reading |

Result: +1 new site, tc/q_prio.c (both the in-loop check and the
explain()-without-return). Not fixed here.
