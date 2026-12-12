# W57: red accepts `max` above `limit` and `min == max` (choke refuses both)

Write-up: [iproute2-tc-write.md](../../../iproute2-tc-write.md), W57.

## The bug

red_parse_opt() (tc/q_red.c:143-146) checks neither `qth_max <= limit`
nor `qth_min < qth_max`; choke_parse_opt() (tc/q_choke.c:121-129) refuses
both. A red whose max is above its limit never reaches the forced-drop
region; min == max leaves no probabilistic region.

No patch. The kernel accepts both (red_check_params() refuses only
`qth_max < qth_min`, include/net/red.h:179), so these are configurations
a user can run today; refusing them changes accepted behaviour. Whether
red should match choke (hard error), warn, or stay permissive is a
maintainer decision. Direction: a warning on stderr for `max > limit`
and `min == max`, keeping rc 0, is the least disruptive; matching choke's
errors is the consistent one. `min > max` is already refused (by tc's
EWMA eval, not by an explicit check).

## Status (2026-11-28, origin/main 35033e47)

No patch.

- [x] Stock (`unshare -rn`, lo): `tc qdisc add dev lo root red limit 10000 max 90000 avpkt 1000`
      rc 0, `tc -d qdisc show`: `limit 10000b min 30000b max 90000b ewma 5`.
- [x] Stock: `red limit 400000 min 90000 max 90000 avpkt 1000` rc 0, `min 90000b max 90000b ewma 1`.
- [x] Stock: `red limit 400000 min 90001 max 90000 avpkt 1000` rc 1,
      `tc_red_eval_ewma() burst 90 is too small ? Try burst 91` (refused, but
      not by a min/max check).
- [x] choke for comparison: `choke limit 1000 max 2000 bandwidth 10mbit` rc 1
      `"max" is larger than "limit"`; `min 200 max 200` rc 1 `"min" is not smaller than "max"`.

## Assessment

- Size: discuss
- Repro: command
- Output change: would refuse (or warn on) commands that install today
- Related: W44 (choke), gred (q_gred.c has the same gap, not run).

Unsent.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: RED-family thresholds with no limit/min/max ordering check.
Search: `git grep -n -E 'qth_max *>|qth_min *>=|qth_max *< ' origin/main -- tc`.

| Site | Verdict | How checked |
|---|---|---|
| tc/q_red.c:143-146 | THE BUG | ran stock |
| tc/q_choke.c:121-129 | already guarded | ran stock |
| tc/q_sfq.c:166-171 (sfq red mode) | already guarded | by reading (grep hit) |
| tc/q_gred.c (per-DP min/max/limit) | SAME KIND (no ordering check found) | by reading, not run |

Result: +1 same-kind site (gred), same decision applies.
