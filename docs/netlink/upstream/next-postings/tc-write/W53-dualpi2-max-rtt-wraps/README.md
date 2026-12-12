# W53: `dualpi2 typical_rtt 716s` installs max_rtt 1.03s: typical_rtt * 6 wraps

Write-up: [iproute2-tc-write.md](../../../iproute2-tc-write.md), W53.

## The bug

When only typical_rtt is given, dualpi2_parse_opt() (tc/q_dualpi2.c:297)
derives `rtt_max = rtt_typ * RTT_TYP_TO_MAX` (6) in a `uint32_t`. Above
715.827882s it wraps, and target/tupdate/alpha/beta are computed from the
wrapped max_rtt. The write-up's example (2147.483648s, max_rtt 0) is only
the case that happens to be refused; most wrapped values are installed:
`typical_rtt 716s` installs with max_rtt 1.03s, `715.827883s` with
max_rtt 2us and alpha 25000.

Fix: refuse a typical_rtt above `UINT32_MAX / RTT_TYP_TO_MAX` before the
multiply (`Illegal "typical_rtt"`). The if/else chain gets braces for
checkpatch. +7/-3, tc/q_dualpi2.c only.
`Fixes: 0ad8fef32236 ("tc: add dualpi2 scheduler module")`.

## Status (2026-11-28, origin/main 35033e47)

Patch: `0001-tc-dualpi2-reject-a-typical_rtt-whose-max_rtt-does-n.patch`
(subject: `tc: dualpi2: reject a typical_rtt whose max_rtt does not fit`).

- [x] Stock (`unshare -rn`, lo): `tc qdisc add dev lo root dualpi2 typical_rtt 716s`
      rc 0, `Auto-config [max_rtt: 1.03s, typical_rtt: 716s]: target=716s tupdate=344ms alpha=0.032278 beta=0.290500`;
      `tc -d qdisc show`: `target 716s tupdate 344ms alpha 0.027344 beta 0.285156`.
      `typical_rtt 715.827883s` rc 0, shows `tupdate 1us alpha 24999.996094 beta 150000.000000`.
      `typical_rtt 2147.483648s` rc 1, `max_rtt=0us is too low and cause beta to overflow!`.
- [x] Patched: all three `Illegal "typical_rtt"`, rc 1, nothing installed.
- [x] Unchanged: `typical_rtt 10ms`, `max_rtt 100ms`, `typical_rtt 10ms max_rtt 100ms`
      (same Auto-config line and readback).
- [x] Boundary: `typical_rtt 715.827882s` (last that fits) behaves as stock
      (`Large max_rtt=4.29e+03s rounds down alpha...`, rc 1); `715.827883s` (first
      that wraps) now rejected.
- [x] ASan/UBSan: patched clean on all of the above; stock ASan build reports
      nothing (unsigned wrap is defined).
- [x] checkpatch: clean. `git am` alone on base: ok.

## Assessment

- Size: XS
- Repro: command
- Output change: none (a new error for values that were silently wrong)
- Related: W10 (get_time() itself wraps above 4294.967295s; separate).

Unsent.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: a 32-bit derived default (a parsed value times a constant) with no overflow check.
Search: `git grep -n -E '\* *avpkt|avpkt *\*|_TO_MAX|\* 5 \+|\* 4 \+' origin/main -- tc`
and the multiplications in q_dualpi2.c.

| Site | Verdict | How checked |
|---|---|---|
| tc/q_dualpi2.c:297 rtt_typ * 6 | THE BUG | ran stock and patched |
| tc/q_dualpi2.c:295 rtt_max / 6 | different semantics (division) | by reading |
| tc/q_dualpi2.c:307-312 tupdate/alpha/beta | already double | by reading |
| tc/q_red.c:148, q_gred.c:237 default burst | SAME KIND, drafted as W56 | cross-reference |
| tc/q_sfb.c:121,126 default max/target | SAME KIND, drafted as W59 | cross-reference |
| tc/q_choke.c:131,140 qth * avpkt | SAME KIND, W44 (not drafted here) | cross-reference |
| tc/q_red.c:144 qth_min * 3 | same kind, unreachable: any min that wraps is refused (EWMA eval / kernel) | ran `red limit 4000000000 min 1431655766 avpkt 1000`: rc 1 stock and patched |

Result: no new site for this lead.
