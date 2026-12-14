# W51: cake `mpu 0`, `memlimit 0` and `fwmark 0` are never sent

Write-up: [iproute2-tc-write.md](../../../iproute2-tc-write.md), W51.

## The bug

tc/q_cake.c:375-387 send TCA_CAKE_MPU only if `mpu > 0` and MEMORY/FWMARK
only if nonzero. An explicit 0 is therefore indistinguishable from "not
given". On `change` this means the value cannot be reset: after
`cake ethernet` (mpu 84), `change ... cake mpu 0` is rc 0 and still reads back
`mpu 84`; after `memlimit 1m`, `change ... memlimit 0` still reads back
`memlimit 1Mb`.

**Write-up correction:** on `add`, `cake ethernet mpu 0` does not keep
ethernet's mpu 84 as the write-up says: the parser's `mpu` is overwritten
with 0, nothing is sent, and the new qdisc reads back with no mpu (the
kernel default, 0). The observable bug is on `change`.

## No patch

Sending 0 when the word was given needs a `*_set` flag per option and
changes what `change` does for scripts that pass 0 today expecting "leave
it". For memlimit, 0 in the kernel means "use the default", so sending it is
also a behaviour change on `add`. A decision on "explicit 0 = reset" for cake
(and the same class elsewhere) is needed first.

Direction, if wanted: `bool mpu_set, memlimit_set, fwmark_set`, set in the
keyword branches, and send when set.

## Status (2026-11-28, origin/main 35033e47)

- [x] Stock (`unshare -rn`, dummy d0):
      - `add ... cake ethernet mpu 0` rc 0, reads back `noatm overhead 38`
        (no mpu).
      - `add ... cake ethernet`, then `change ... cake mpu 0`: rc 0, reads back
        `overhead 38 mpu 84`.
      - `change ... cake memlimit 1m`, then `change ... cake memlimit 0`: rc 0,
        reads back `memlimit 1Mb`.
      - `add ... cake memlimit 0 fwmark 0` rc 0, neither in the readback.
- [ ] fwmark reset on change not run (same code shape).
- [ ] No patch.

## Assessment

- Size: S, needs discussion (class-wide)
- Repro: command
- Output change: none
- Related: W47 (rtt 0), W54 (dualpi2 step_thresh 0), W36

Unsent.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: a parsed option sent only when nonzero, so 0 cannot be set.
Search: `git grep -n -E '^\s+if \((mpu|memlimit|fwmark|step_thresh|interval|target|limit|quantum|flows|txtime_delay|base_time|cycle_time)( > 0)?\)$' -- 'tc/q_*.c'` (32 hits).

| Site | Verdict | How checked |
|---|---|---|
| tc/q_cake.c:375,384,387 mpu, memlimit, fwmark | the lead | ran stock |
| tc/q_cake.c:377,379 interval, target | SAME CLASS, drafted as W47 | ran stock |
| tc/q_dualpi2.c:358 step_thresh | SAME CLASS, drafted as W54 | ran stock |
| tc/q_dualpi2.c:338,344 limit, target | SAME CLASS; 0 is not a useful value for either | by reading |
| tc/q_codel.c:82-86, q_fq_codel.c:131-139, q_fq_pie.c:140-153, q_pie.c:104,108, q_hhf.c:96,99 (limit, flows, quantum, interval, target) | SAME CLASS, known (write-up's "zero means unset" note, ec-129/130); 0 is out of range for most | by reading |
| tc/q_ets.c:213 quantum | different: per-class, 0 refused by the kernel | by reading |
| tc/q_gred.c:110,457 limit | SAME CLASS; limit 0 not useful | by reading |
| tc/q_taprio.c:352-363 txtime_delay, base_time, cycle_time | SAME CLASS; noted in W36 | by reading |
| tc/q_cake.c:553-577 | different: print side | by reading |

Result: no new sites beyond the class the write-up already names.
