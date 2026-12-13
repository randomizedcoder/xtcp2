# Q74: codel, fq_codel and cake negate a signed `drop_next` (undefined at INT_MIN)

Write-up: [iproute2-tc-aqm.md](../../../iproute2-tc-aqm.md), Q74.

## The bug

`codel_print_xstats()` (tc/q_codel.c:175-177), `fq_codel_print_xstats()`
(tc/q_fq_codel.c:307-309) and `cake_print_xstats()` (tc/q_cake.c:693-695)
print a negative `drop_next` (`__s32`) as `-` plus `sprint_time(-drop_next)`.
For INT_MIN the negation is signed overflow. In practice it wraps to itself
and the output is right; only UBSAN notices.

Fix: negate as `__u32` at the three sites. +3/-3, three files.
`Fixes: 185d88f99b16` (2012), `c3524efc14e3` (2012), `60204c81e47d` (2021).

## Status (2026-11-28, origin/main 35033e47; widened from codel only)

Patch: `0001-tc-do-not-negate-a-signed-drop_next.patch`.

- [x] Crafted codel, fq_codel (class stats) and cake (class stats)
      RTM_NEWQDISC with `drop_next` = INT_MIN, `tc -s monitor file`. Stock
      UBSAN, all three: "runtime error: negation of -2147483648 cannot be
      represented in type 'int'". Stock plain: `drop_next -2.15e+03s`, rc 0.
- [x] Patched: no UBSAN report for any of the three; same text
      (`-2.15e+03s`). drop_next -5000 and 5000 print `-5ms` / `5ms` on stock
      and patched, all three kinds.
- [x] Regression: live output of 15 qdisc setups identical to stock; no
      sanitizer report.
- [x] Applies alone to origin/main with `git am`.
- [x] checkpatch: clean.

## Assessment

- Size: XS obvious (cosmetic: no visible symptom without a sanitizer)
- Repro: crafted message, UBSAN build
- Output change: none
- Related: Q75 fixes cake's blue_timer a few lines below (no overlap). Q76's
  first hunk has the cake line as context: Q76 needs a rebase if this goes
  in first.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: `-x` on a signed value from the kernel (undefined for INT_MIN)

Search: `git grep -nE 'sprint_time(64)?\( *-'`; `git grep -nE '" *[a-z_ ]* -%s'`; `git grep -nE '\(-[a-z_>.-]+\)|, *-[a-z_]+(->|\.)[a-z_.>-]+[,)]|, -[a-z_]+[,)]' -- 'tc/*.c' 'ip/*.c' 'misc/ss.c' 'bridge/*.c'` (print lines only)

| Site | Verdict | How checked |
|---|---|---|
| tc/q_codel.c:177 | SAME BUG | in the patch; UBSAN report on stock, none patched |
| tc/q_fq_codel.c:309 | SAME BUG | now in the patch; crafted fq_codel class stats, UBSAN report on stock, none patched |
| tc/q_cake.c:695 | SAME BUG | now in the patch; crafted cake class stats, UBSAN report on stock, none patched |
| tc/q_cake.c:713 (blue_timer) | different: not negated at all | Q75 |
| ip/ipnexthop.c:701,827 (`strerror(-err)`) | different: an errno | by reading |

Result: widened (+2 sites: tc/q_fq_codel.c:309, tc/q_cake.c:695). The cake line is context in Q76's first hunk, so Q76 no longer applies on top of this patch (each still applies alone to origin/main; Q75, Q77, Q78, Q79 apply on top).

Unsent.
