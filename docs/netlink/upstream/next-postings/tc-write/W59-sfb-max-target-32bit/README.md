# W59: `sfb target 1000000000` installs max 176258176: default max/target in 32 bits

Write-up: [iproute2-tc-write.md](../../../iproute2-tc-write.md), W59.

## The bug

sfb_parse_opt() (tc/q_sfb.c:119-126) derives a missing max as
`(bin_size * 5 + 1) / 4` and a missing target as `(max * 4 + 3) / 5`,
both in 32 bits. target above 858993458 or max above 1073741823 wraps
silently.

Fix: do both in 64 bits; refuse a target whose derived max exceeds
UINT32_MAX (target > 3435973836), where stock sends max 0. +8/-5.
`Fixes: d7f3299d591e ("tc : SFB flow scheduler")`.

The write-up's second half (`help` is not a keyword: `What is "help"?`)
is cosmetic and not in this patch.

## Status (2026-11-28, origin/main 35033e47)

Patch: `0001-tc-sfb-derive-max-and-target-in-64-bits.patch`
(subject: `tc: sfb: derive max and target in 64 bits`).

- [x] Stock: `tc qdisc add dev lo root sfb target 1000000000` rc 0,
      `tc -d qdisc show`: `max 176258176p target 1000000000p`.
      `sfb max 1100000000`: `target 21006541p`. `sfb target 3435973837`: `max 0p`.
- [x] Patched: `max 1250000000p`; `target 880000000p`; `"target" is too large to derive "max"`, rc 1.
- [x] Unchanged: `sfb` and `sfb target 20` (max 25p target 20p), `sfb max 25`,
      `sfb target 4294967295 max 4294967295` (both explicit).
- [x] Boundary: `target 3435973836` accepted, max 4294967295p (stock 1073741823p);
      `3435973837` rejected. `max 4294967295` gives target 3435973836p (stock 858993459p).
- [x] ASan/UBSan: patched clean; stock reports nothing.
- [x] checkpatch: clean. `git am` alone: ok.

## Assessment

- Size: XS (installed values change only where stock wrapped; one new error above 3435973836)
- Repro: command
- Output change: none
- Related: W53, W56.

Unsent.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern/Search: as W53.

| Site | Verdict | How checked |
|---|---|---|
| tc/q_sfb.c:121, :126 | THE BUG | ran stock and patched |
| tc/q_sfb.c:36 get_prob() | different class (NaN, W52 class) | by reading |
| tc/q_red.c:148, q_gred.c:237, q_dualpi2.c:297 | drafted as W56, W53 | cross-reference |

Result: no new site.
