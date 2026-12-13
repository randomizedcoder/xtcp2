# W28, W29: repeated mqprio/taprio `fp` or taprio `max-sdu` reads past the 16-entry array

Write-up: [iproute2-tc-write.md](../../../iproute2-tc-write.md), W28 and W29.

## The bug

In mqprio_parse_opt() (tc/q_mqprio.c:116-130) and taprio_parse_opt()
(tc/q_taprio.c:212-235) every keyword restarts `idx` at 0, but `fp` and
`max-sdu` keep adding to `num_fp_entries` / `num_max_sdu_entries`. Each list is
bounded to 16 by idx, the count is not: `fp` + 16 entries + `fp P` leaves the
count at 17, and add_tc_entries() (q_mqprio.c:39, q_taprio.c:124) reads
`fp[16]` / `max_sdu[16]`, past the 16-element stack arrays. Up to 16 in total a
repeat overwrites from index 0 and the count is the sum (`fp E fp P` sends P
then 0), which the kernel accepts; that is left alone.

Fix: after each `fp` / `max-sdu` list, return an error (`"fp" has more than 16
entries`) when the running count exceeds `TC_QOPT_MAX_QUEUE`. One patch for
both files, +15/-0.
`Fixes:` 1dedc6d8cff4 (mqprio fp), 5fbca3b469ec (taprio fp), b10a6509c195
(taprio max-sdu).

## Status (2026-11-28, origin/main 35033e47)

Patch: `0001-tc-mqprio-taprio-reject-more-than-16-fp-or-max-sdu-e.patch`
(subject: `tc: mqprio, taprio: reject more than 16 fp or max-sdu entries`).

Device: `ip link add d0 numtxqueues 8 numrxqueues 8 type dummy` under
`unshare -rn`. taprio uses `num_tc 2 map 0 1 queues 1@0 1@1 base-time 0
sched-entry S 3 1000000 clockid CLOCK_TAI` (TP below).

- [x] Stock plain: `mqprio hw 0 ... fp E x16 fp P` rc 2 (`Error: mqprio
      TCA_OPTIONS can only contain netlink attributes in hardware mode.`; a dummy
      has no mqprio offload, so mqprio is kernel-refused for any fp);
      `TP fp E x16 fp P` rc 2 `Error: integer out of range.`;
      `TP max-sdu 0 x16 max-sdu 0` rc 2, same.
- [x] Stock ASan/UBSan: mqprio `q_mqprio.c:43:3: runtime error: load of address
      ... with insufficient space` + `stack-buffer-overflow ... q_mqprio.c:43 in
      add_tc_entries`; both taprio forms `stack-buffer-overflow` in the memcpy of
      addattr_l() from add_tc_entries().
- [x] Patched: `"fp" has more than 16 entries` (mqprio and taprio) and
      `"max-sdu" has more than 16 entries`, rc 1, nothing sent; ASan clean.
- [x] Boundary: `TP max-sdu 0 x16` rc 0 on both, `tc -d qdisc show` the same
      (`max-sdu 0 ... 0` x16); `TP max-sdu 0 x8 max-sdu 0 x8` (16 in total via a
      repeat) rc 0 on both; 17 rejected.
- [x] Regression: `TP max-sdu 0 0` and `TP max-sdu 0 max-sdu 0 0` install on
      both; `TP fp E P` gives the kernel's `Preemption only supported with full
      offload.` on both; mqprio `fp E P` and `fp E P fp P` the kernel error above
      on both. The fp readback could not be checked (needs an offloading device).
- [x] checkpatch: clean. `git am` alone on origin/main: ok.

## Assessment

- Size: XS obvious
- Repro: command (ASan for the overread; the plain build is refused by the kernel)
- Output change: none (a tc error replaces a kernel error)
- Related: W26 (ets quanta). Not changed: the sum-of-repeats count for repeats
  within 16 (`fp E fp P` sends two entries); whether a repeated `fp` should be
  an error is a separate question.

Unsent.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: a list keyword that restarts its index but keeps a running count used
later as an array bound.
Search: `git grep -nE 'num_[a-z_]+\+\+|entries\+\+' origin/main -- tc/` (4 hits),
plus every `idx` loop in q_mqprio.c and q_taprio.c.

| Site | Verdict | How checked |
|---|---|---|
| tc/q_mqprio.c:127 `num_fp_entries++` | THIS BUG (W28) | ran stock and patched, ASan |
| tc/q_taprio.c:221 `num_fp_entries++` | THIS BUG (W29) | ran stock and patched, ASan |
| tc/q_taprio.c:232 `num_max_sdu_entries++` | THIS BUG (W29) | ran stock and patched, ASan |
| tc/q_cake.c:738 `num_tins++` | print side, bounded by `TC_CAKE_MAX_TINS` | by reading |
| q_mqprio.c / q_taprio.c `map`, `queues`, `min_rate`, `max_rate` | bounded by idx, no running count | by reading |

Result: none beyond the three sites in the write-up.
