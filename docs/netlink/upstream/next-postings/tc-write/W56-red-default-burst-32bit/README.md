# W56: red/gred default burst divides by `3 * avpkt` in 32 bits

Write-up: [iproute2-tc-write.md](../../../iproute2-tc-write.md), W56.

## The bug

red_parse_opt() (tc/q_red.c:148) and gred_parse_opt() (tc/q_gred.c:237)
compute the default `burst = (2 * qth_min + qth_max) / (3 * avpkt)` in
32 bits. avpkt 1431655766 makes `3 * avpkt` 2, so burst is computed
against avpkt 2 and the EWMA eval fails without saying why.

Correction to the write-up: nothing is ever installed with the wrapped
value. Every input that wraps is refused (by tc's EWMA eval, or by the
kernel's red_check_params for a huge min/max), so the effect is the
diagnostic only.

Fix: do both products in 64 bits (`2ULL`, `3ULL`). +2/-2.
`Fixes: ab15aeacf5a1 ("red: make burst optional")` (it added both lines).

## Status (2026-11-28, origin/main 35033e47)

Patch: `0001-tc-red-gred-compute-the-default-burst-in-64-bits.patch`
(subject: `tc: red, gred: compute the default burst in 64 bits`).

- [x] Stock: `tc qdisc add dev lo root red limit 4000000 avpkt 1431655766` rc 1,
      `RED: failed to calculate EWMA constant.`; nothing installed. gred
      (`setup vqs 2 default 0`, then `change ... avpkt 1431655766 DP 0`):
      `GRED: set burst to 250000`, `failed to calculate EWMA constant`, rc 1.
- [x] Patched: same rc 1, now preceded by `tc_red_eval_ewma() burst 0 is too small ? Try burst 1`
      (gred: `set burst to 0`), the same text stock prints for avpkt 1431655765.
- [x] `red limit 4000000000 min 1500000000 max 1500000000 avpkt 1000`: stock
      burst wraps to 68344 and tc refuses (rc 1); patched burst 1500000, kernel
      refuses (`RTNETLINK answers: Invalid argument`, rc 2).
- [x] Unchanged: `red limit 4000000 avpkt 1000` (min 333333b max 1000000b ewma 8),
      `red limit 4000000 min 100000 max 300000 avpkt 1000` (ewma 7), gred DP 1
      `avpkt 1000` (`set burst to 166`).
- [x] Boundary: avpkt 1431655765 (last that fits) same on both; 1431655766 (first
      that wraps) now the burst-0 diagnostic.
- [x] ASan/UBSan: patched clean; stock reports nothing.
- [x] checkpatch: clean. `git am` alone: ok.

## Assessment

- Size: XS
- Repro: command
- Output change: diagnostic text only (no accepted command changes)
- Related: W44 (choke's 32-bit qth*avpkt), W53, W59.

Unsent.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: as W53 (32-bit derived default).
Search: as W53.

| Site | Verdict | How checked |
|---|---|---|
| tc/q_red.c:148, tc/q_gred.c:237 | THE BUG | ran stock and patched |
| tc/q_red.c:144 qth_min * 3 | same kind, unreachable (min that wraps is refused anyway) | ran stock and patched |
| tc/q_choke.c:119 (2*min+max)/3 | SAME KIND, not fixed here (needs min+max > ~1.4e9 packets; W44 territory) | by reading, not run |
| tc/q_dualpi2.c:297, tc/q_sfb.c:121,126 | drafted as W53, W59 | cross-reference |

Result: one same-kind site left as a follow-up (q_choke.c:119); q_red.c:144 unreachable.
