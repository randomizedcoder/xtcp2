# Q75: cake prints a negative blue_timer as `-4.29e+03s`

Write-up: [iproute2-tc-aqm.md](../../../iproute2-tc-aqm.md), Q75.

## The bug

`cake_print_xstats()` (tc/q_cake.c:711-713) prints a negative `blue_timer`
as `" blue_timer -%s"` with `sprint_time(blue_timer, b1)`: the sign is
printed but the value is not negated, so the `__u32` parameter gets
2^32 - |v|. `drop_next` (694-695) negates. The kernel sends
`now - blue_timer` truncated to s32 us, so a negative value needs about
2147 s since the last BLUE event on a flow whose p_drop is still nonzero;
I did not produce that live.

Fix: `sprint_time(-(__u32)blue_timer, b1)`. +1/-1.
`Fixes: 714444c0cb26` (2018).

## Status (2026-11-27, origin/main 35033e47)

Patch: `0001-tc-cake-negate-a-negative-blue_timer-before-printing.patch`.

- [x] Crafted cake message with class stats, BLUE_TIMER_US = -5000,
      `tc -s monitor file`. Stock: `blue_timer -4.29e+03s`. Patched (plain
      and ASAN): `blue_timer -5ms`. rc 0.
- [x] +5000 prints `blue_timer 5ms` on both; INT_MIN prints `-2.15e+03s` on
      both, and the patched line raises no UBSAN report.
- [x] Regression: live output of 15 qdisc setups identical to stock.
- [x] checkpatch: clean.

## Assessment

- Size: XS obvious
- Repro: crafted message
- Output change: text, negative values only (the value was wrong)
- Related: Q76 edits the same if/else (rebase needed if both go in). Q74:
  line 695's `-drop_next` has the INT_MIN overflow and is left alone here.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: a minus sign printed in front of a value that is not negated

Search: `git grep -nE '"[^"%]* -%[0-9.]*(s|u|d|llu|lu|f|g)'`; `git grep -nE 'sprint_time(64)?\( *-'`

| Site | Verdict | How checked |
|---|---|---|
| tc/q_cake.c:712-713 (blue_timer) | SAME BUG | in the patch |
| tc/q_cake.c:694-695, tc/q_codel.c:176-177, tc/q_fq_codel.c:308-309 (drop_next) | already negated | by reading; their INT_MIN case is Q74 |

Result: none (these four are the only `-%s` formats in the tree). 60204c81e47d fixed the same mistake for cake's drop_next in 2021 and left blue_timer.

Unsent.
