# Posting 19: `tc filter show pref 70000` shows pref 4464

**Superseded 2026-12-11 by [series 14](../series-14-tc-filter-pref-handle/) (rebased onto iproute2-next `4ee530ba`, new messages, tests). The text below is history.**

Tier 2 row 47 in [summary.md](../../summary.md). Write-up:
[iproute2-tc-filter.md](../../iproute2-tc-filter.md), L40.

## The bug

`tc_filter_list()` reads `pref` with `get_u32()` and no range check.
`TC_H_MAKE(prio << 16, protocol)` keeps only the low 16 bits, so 70000
(0x11170) asks the kernel for pref 0x1170 (4464). `tc_filter_modify()` and
`tc_filter_get()` already test `prio > 0xFFFF`.

Fix: add the same test. +1/-1. No `Fixes:` tag: the line is from the 2004
import. `Assisted-by: Claude:claude-fable-5-2`.

## Status (2026-11-24, `origin/main` `5d131225`)

Patch: `0001-tc-filter-reject-a-pref-above-65535-in-show.patch`.

- [x] Repro (`unshare -rn`, htb, one basic filter at pref 4464). Stock:
      `show ... pref 70000` prints the pref 4464 filter, rc 0. Patched:
      `argument "70000" is wrong: invalid preference`, rc 255. `pref 65535`
      and `pref 4464` behave as before.
- [x] The message's example was run as written on `dev lo`.
- [x] checkpatch: only the usual `Assisted-by` diagnostics.
- [ ] Unsent. To netdev; Cc Stephen, David, Jamal.

**2026-11-24:** the `Assisted-by` trailer was removed from the patch (Stephen: the
kernel dropped the tag). Mentions of it above are history; checkpatch now shows
only the unknown-`Fixes:`-id message, where the patch has a `Fixes:` tag.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: `pref` read with `get_u32()` and shifted into the 16-bit half of `tcm_info` with no range check.
Search: `git grep -n -E 'TC_H_MAKE\(' origin/main -- '*.c'`, and `prio|0xFFFF|get_u32` in tc/tc_filter.c.

| Site | Verdict | How checked |
|---|---|---|
| tc/tc_filter.c:668 `tc_filter_list()` | SAME BUG, fixed by this posting | ran |
| tc/tc_filter.c:146 `tc_filter_modify()`, 474 `tc_filter_get()` | already guarded (`prio > 0xFFFF`) | by reading |
| other `TC_H_MAKE()` uses (tc/tc_filter.c parents, tc/tc_qdisc.c:95, 106, tc/f_flower.c:1702) | different semantics: constants or kernel values | by reading |

Result: none. The wider class (a number parsed at 32 bits and stored in a narrower field) was not enumerated here; the
tc-write and tc-sched folders cover the qdisc parsers.
