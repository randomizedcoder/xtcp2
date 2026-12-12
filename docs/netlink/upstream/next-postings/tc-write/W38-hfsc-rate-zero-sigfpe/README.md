> **2026-12-03: now patch 6 of [series 3](../../series-3-tc-range-checks/README.md).** Post it from there; the single patch in this folder is the earlier draft.

# W38: hfsc `rt rate 0` dies with SIGFPE

Write-up: [iproute2-tc-write.md](../../../iproute2-tc-write.md), W38.

## The bug

hfsc_get_sc2() (tc/q_hfsc.c:396), the umax/dmax/rate curve form, takes the
convex branch when the concave test fails and computes
`dmax - umax * TIME_UNITS_PER_SEC / rate` in unsigned integers. A rate that
parses to 0 bytes/s divides by zero. Wider than the write-up: any rate below
8bit rounds to 0, so `rt rate 1bit` dies too (`rate 8bit` is fine).

Fix: in the convex branch umax is always 0 when rate is 0 (dmax 0 forces umax
0, and otherwise the concave test catches umax > 0), so d is dmax; skip the
division when rate is 0. The curve then has two zero slopes and hfsc_get_sc()
refuses it with the message the m1/d/m2 form already gives
(`rt m1 0 d 10ms m2 0`). +5/-2, tc/q_hfsc.c only. No `Fixes:`: the line is in
the 2004 hfsc import (7518df00), before the usable history.

## Status (2026-11-28, origin/main 35033e47)

Patch: `0001-tc-hfsc-do-not-divide-by-a-zero-rate.patch`
(subject: `tc: hfsc: do not divide by a zero rate`).

- [x] Stock (`unshare -rn`, lo, `qdisc add dev lo root handle 1: hfsc`):
      `class add ... hfsc rt rate 0`, `rt umax 0 dmax 10ms rate 0`,
      `rt umax 0 dmax 10ms rate 0 ls rate 1mbit` and `rt rate 1bit` are each
      killed by SIGFPE, rc 136; nothing installed.
- [x] Stock UBSan: `q_hfsc.c:396:69: runtime error: division by zero`, then
      `AddressSanitizer: FPE ... q_hfsc.c:396 in hfsc_get_sc2`.
- [x] Patched: all four print `HFSC: Service Curve has two zero slopes` /
      `HFSC: Illegal "rt"`, rc 1 (the same as stock `rt m1 0 d 10ms m2 0 ls
      rate 1mbit`). ASan/UBSan clean.
- [x] Boundary: `rt rate 8bit` rc 0 on both, reads back `rt m1 0bit d 0us m2 8bit`.
- [x] Regression: `rt umax 1500 dmax 10ms rate 1mbit` (concave) rc 0 on both,
      `tc -d class show` `rt m1 1200Kbit d 10ms m2 1Mbit` on both.
- [x] checkpatch: clean. `git am` alone on origin/main: ok.

## Assessment

- Size: XS obvious
- Repro: command
- Output change: none (an error message replaces a crash)
- Related: W39 (same expression: `umax * TIME_UNITS_PER_SEC` wraps in 32 bits;
  not touched here). W21 (sfq avpkt 0, also SIGFPE); W21's sibling check said
  no other integer division by a parsed value in tc/*.c, which missed this one.

Unsent.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: an integer division by a value parsed from the command line.
Search: `git grep -nE '[a-z_)] / [a-z_(]' origin/main -- tc/tc_core.c 'tc/q_*.c'`
and `git grep -nE '/ *\(?(rate|avpkt|bandwidth|limit|quantum|burst|mtu|interval|r2q)\b' origin/main -- 'tc/q_*.c' 'tc/tc_*.c'`.

| Site | Verdict | How checked |
|---|---|---|
| tc/q_hfsc.c:396 `/ rate` | THIS BUG | ran stock and patched |
| tc/q_hfsc.c:382, :387 `/ dmax` (concave) | already guarded (`dmax != 0`; double) | by reading |
| tc/q_red.c:148, q_gred.c:237 `/ (3 * avpkt)` | already guarded (avpkt 0 refused) | by reading (W21) |
| tc/q_sfq.c:164 `/ (3 * avpkt)` | drafted as W21 | cross-reference |
| tc/q_dualpi2.c:310-312 `/ rtt_max` | different semantics (double: inf, no trap) | by reading |
| tc/q_tbf.c:320-323 `/ (double)rate64` | different semantics (double, print side) | by reading |
| tc/tc_core.c:34, :44, :246 | divisors are clock constants, not parsed | by reading |

Result: none (no new sites).
