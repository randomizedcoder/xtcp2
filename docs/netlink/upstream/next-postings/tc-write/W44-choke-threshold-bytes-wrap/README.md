# W44: `choke min 1 max 3 avpkt 2147483648` installs ewma 1 / Plog 0: the thresholds are scaled to bytes in 32 bits

Write-up: [iproute2-tc-write.md](../../../iproute2-tc-write.md), W44.

## The bug

choke's min/max are packets. choke_parse_opt() (tc/q_choke.c:131,140) passes
`opt.qth_min*avpkt` and `opt.qth_max*avpkt` to tc_red_eval_ewma() and
tc_red_eval_P(), multiplied as `unsigned int`. When the product wraps, Wlog
and Plog are computed from the wrapped numbers: either a wrong value is
installed silently, or tc reports `failed to calculate probability` for the
wrong reason.

Fix: reject `"max" times "avpkt" is too large` when `qth_max > UINT_MAX /
avpkt` (qth_min < qth_max is already checked, so one test covers both). +5/-0,
tc/q_choke.c only. `Fixes: a4eca97cff03` ("CHOKe scheduler").

Not shared with W43: different cause; the write-up's "may share a tc_red.c
patch" did not hold (this fix is in q_choke.c).

## Status (2026-11-28, origin/main 35033e47)

Patch: `0001-tc-choke-reject-thresholds-whose-byte-size-overflows.patch`
(subject: `tc: choke: reject thresholds whose byte size overflows`).

`K` = `tc qdisc add dev d0 root choke limit 1000 bandwidth 10mbit` (`unshare -rn`, dummy d0).

- [x] Stock: `K min 1 max 3 avpkt 2147483648` rc 0, reads `min 1p max 3p ewma 1
      probability 0.02 Scell_log 29` (3*2^31 wraps to 2^31 = 1*2^31, so qmax-qmin is 0 and Plog 0);
      `K min 2 max 6 avpkt 1073741824` rc 0, `ewma 2 ... Scell_log 30`.
      With limit 65536: `min 100 max 60000 avpkt 100000` gives
      `failed to calculate probability`, rc 1.
- [x] Patched: all three `"max" times "avpkt" is too large`, rc 1.
- [x] Unchanged: `K min 10 max 30 avpkt 1000` (limit 65536) installs `ewma 3`;
      `min 1000 max 3000 avpkt 1000` (limit 100000) installs `ewma 10` with the
      Burst warning, as before.
- [x] Boundary: `min 1 max 3 avpkt 1431655765` (3*avpkt = 2^32-1) passes the new
      check and fails `failed to calculate probability` as on stock;
      `avpkt 1431655766` is rejected by the new check. Same with max 60000:
      avpkt 71582 passes, 71583 rejected.
- [x] ASan/UBSan: patched clean; stock silent (unsigned wrap is not UB).
- [x] checkpatch: clean. `git am` alone on base: ok.

## Assessment

- Size: XS
- Repro: command (needs an absurd avpkt; the kernel caps choke's limit at
  65536 packets, so only avpkt > 65536 bytes can wrap)
- Output change: none (an error for values that were silently wrong).
- Related: W56 (red/gred default burst `3 * avpkt` wraps), W43.

Unsent.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: a 32-bit product involving avpkt.
Search: `git grep -n -E '\*avpkt|\* avpkt|avpkt \*' base -- tc`.

| Site | Verdict | How checked |
|---|---|---|
| tc/q_choke.c:131,140 | SAME BUG, fixed | ran |
| tc/q_red.c:148, q_gred.c:237 `/ (3 * avpkt)` | same kind, drafted as W56 | cross-reference |
| tc/q_sfq.c:164 `/ (3 * avpkt)` | same kind as W56, other qdisc; not run | by reading |
| tc/tc_red.c:55,59 `qmin/avpkt` | already guarded (division only) | by reading |

Result: no new sites for W44; q_sfq.c:164 belongs with W56.
