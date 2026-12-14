> **2026-12-03: now patch 7 of [series 3](../../series-3-tc-range-checks/README.md).** Post it from there; the single patch in this folder is the earlier draft.

# W39: `hfsc rt umax 5000 dmax 100ms rate 100mbit` installs d 99.9ms, not 99.6ms: `umax * TIME_UNITS_PER_SEC` is 32-bit

Write-up: [iproute2-tc-write.md](../../../iproute2-tc-write.md), W39.

## The bug

hfsc_get_sc2() (tc/q_hfsc.c:396) computes the convex curve's
`d = dmax - umax * TIME_UNITS_PER_SEC / rate`. umax is `unsigned int` and
TIME_UNITS_PER_SEC is 1000000, so the product wraps for umax > 4294 bytes:
5000*10^6 mod 2^32 = 705032704, /12500000 = 56 us, d = 99944 us instead of
99600 us. The concave branch two lines above already uses `1.0 * umax`. The
2007 commit f0bda7e5a52d replaced `umax * 1000000.0` by `umax *
TIME_UNITS_PER_SEC` here and dropped the double.

Fix: `1.0 * umax * TIME_UNITS_PER_SEC / rate`. +1/-1, tc/q_hfsc.c only.
`Fixes: f0bda7e5a52d` ("Introduce TIME_UNITS_PER_SEC to represent internal
clock resolution").

## Status (2026-11-28, origin/main 35033e47)

Patch: `0001-tc-hfsc-compute-the-convex-curve-s-d-in-floating-poi.patch`
(subject: `tc: hfsc: compute the convex curve's d in floating point`).

- [x] Stock (`unshare -rn`, dummy d0, `qdisc add ... root handle 1: hfsc`):
      `tc class add dev d0 parent 1: classid 1:1 hfsc rt umax 5000 dmax 100ms rate 100mbit`
      rc 0, `tc -d class show` reads `rt m1 0bit d 99.9ms m2 100Mbit`.
- [x] Patched: same command, rc 0, `d 99.6ms` (the correct value).
- [x] Unchanged: `umax 4294 dmax 100ms rate 100mbit` (`d 99.7ms`),
      `umax 1500 dmax 10ms rate 1mbit` (concave, `m1 1200Kbit d 10ms`),
      `rt rate 1mbit` (`d 0us`).
- [x] Boundary: umax 4294 (product 4294000000 < 2^32) reads the same on both;
      umax 4295 is the first to differ: stock `d 100ms` (wrapped), patched `d 99.7ms`.
- [x] ASan/UBSan: patched clean; stock silent (unsigned wrap is not UB).
- [x] checkpatch: clean. `git am` alone on base: ok.

## Assessment

- Size: XS
- Repro: command
- Output change: a convex curve with umax > 4294 bytes now gets the right d
  (a different value sent for an already-accepted command; the old one was wrong).
- Related: W40 (m1 of the concave branch, same function). Not addressed:
  `dmax < umax/rate` gives a negative `ceil()` into tc_core_time2ktime()'s
  unsigned argument.

Unsent.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: a 32-bit integer multiplied by TIME_UNITS_PER_SEC (or another large
constant) before conversion to double.
Search: `git grep -n TIME_UNITS_PER_SEC base -- tc`.

| Site | Verdict | How checked |
|---|---|---|
| tc/q_hfsc.c:382,387 (concave m1) | already done in double (`1.0 *`); range is W40 | by reading, ran |
| tc/q_tbf.c:203,206,320,323 | already guarded (double casts) | by reading |
| tc/tc_core.c:51,57 | already guarded (double casts) | by reading |
| tc/q_dualpi2.c:311-312 | different semantics (float arithmetic) | by reading |
| tc/tc_estimator.c:24 `(1<<interval)*(TIME_UNITS_PER_SEC/4)` | cannot tell: interval is bounded small by the loop; not run | by reading |

Result: no new sites.
