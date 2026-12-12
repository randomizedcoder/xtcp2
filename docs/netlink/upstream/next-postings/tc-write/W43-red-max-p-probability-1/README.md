> **2026-12-03: now patch 4 of [series 3](../../series-3-tc-range-checks/README.md).** Post it from there; the single patch in this folder is the earlier draft.

# W43: `red ... probability 1` installs probability 0.915513: 2^32 does not fit max_P

Write-up: [iproute2-tc-write.md](../../../iproute2-tc-write.md), W43.

## The bug

red (tc/q_red.c:174), gred (tc/q_gred.c:267), choke (tc/q_choke.c:159) and,
found by the sibling check, sfq (tc/q_sfq.c:191) all do
`max_P = probability * pow(2, 32)` into a `__u32`. For probability 1 that is
2^32, an undefined double-to-u32 conversion; x86-64 sends 0, which the kernel
reads as "derive max_P from Plog", so the qdisc runs at whatever probability
Plog rounds to. tc_red_eval_P() also accepts a probability above 1, which
wraps the same way (`probability 2` reads back 0.831041).

Fix: a helper tc_red_max_P() in tc/tc_red.c that returns UINT32_MAX for
`prob >= 1.0`, used at all four sites. +10/-4 (tc_red.c, tc_red.h, q_red.c,
q_gred.c, q_choke.c, q_sfq.c). Fixes: e7e4abea3e9f (red), 1b6f0bb5be5d (gred),
650252d8c364 (choke), 6987ecf0832d (sfq).

W44 (choke's threshold products) is a different cause in q_choke.c and has its
own patch: [W44](../W44-choke-threshold-bytes-wrap/).

## Status (2026-11-28, origin/main 35033e47)

Patch: `0001-tc-red-send-max_P-0xffffffff-for-a-probability-of-1.patch`
(subject: `tc: red: send max_P 0xffffffff for a probability of 1`).

`R` = `tc qdisc add dev d0 root red limit 400000 min 30000 max 90000 avpkt 1000 bandwidth 10mbit` (`unshare -rn`, dummy d0).

- [x] Stock: `R probability 1` rc 0, `tc -d qdisc show` `probability 0.915513`;
      `R probability 2` rc 0, `probability 0.831041`;
      `choke limit 1000 bandwidth 10mbit probability 1` rc 0, `probability 0.000637016`;
      gred VQ `probability 1` rc 0, `probability 0.610347`;
      `sfq limit 1000 redflowlimit 100000 min 10000 max 30000 avpkt 1000 depth 64 headdrop probability 1`
      rc 0, `probability 0.610347`.
- [x] Patched: each of these rc 0 and reads back `probability 1`.
- [x] Unchanged: `R probability 0.02`, `R` (default 0.02), choke
      `probability 0.5`, sfq `probability 0.5` and default.
- [x] Boundary: `R probability 0.99999999999` (largest tried below 1) reads
      `probability 1` on both (rounds to 0xffffffff either way); 1 is the first
      value that differs.
- [x] ASan/UBSan: patched clean. Stock silent: float-cast-overflow is not in
      `-fsanitize=undefined`.
- [x] checkpatch: clean. `git am` alone on base: ok.

## Assessment

- Size: S (four qdiscs, one new helper)
- Repro: command
- Output change: `probability 1` (and > 1) now sends 0xffffffff instead of 0;
  the readback changes from a Plog-derived value to `probability 1`.
- Related: W40 (double to u32). The write-up named red, gred and choke; sfq is
  the same line and is included.

Unsent.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: `probability * pow(2, 32)` (or any double scaled to 2^32) into a u32.
Search: `git grep -n 'pow(2, *32)\|<< *32\|4294967296' base -- tc`.

| Site | Verdict | How checked |
|---|---|---|
| tc/q_red.c:174, q_gred.c:267, q_choke.c:159 | SAME BUG, fixed | ran stock and patched |
| tc/q_sfq.c:191 | SAME BUG, widened | ran stock and patched |
| tc/q_red.c:221, q_gred.c:483, q_choke.c:196, q_sfq.c:233 | different semantics (printing) | by reading |
| tc/q_htb.c, q_tbf.c, m_police.c, q_netem.c `1ULL << 32` | already guarded (saturate) | by reading |
| tc/q_sfb.c:37 get_prob() `(__u32)(d * SFB_MAX_PROB + 0.5)` | already range checked for 0..1, but NaN passes (W52 pattern) | ran stock: `sfb increment nan` rc 0, reads `increment 0` |

Result: widened (+1 site: sfq). Follow-up: sfb get_prob() NaN (see W52).
