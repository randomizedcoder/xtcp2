# W17: htb and tbf build the rate table from the 32-bit-clamped rate

Write-up: [iproute2-tc-write.md](../../../iproute2-tc-write.md), W17.

## The bug

tc/q_htb.c:239,249 and tc/q_tbf.c:216,229 call tc_calc_rtable() with
`opt.rate`/`opt.ceil`/`opt.peakrate`, whose `.rate` is clamped to 2^32-1 when
the real rate is sent in the RATE64 attribute. For 40gbit the table describes
a 34 Gbit/s rate.

## No patch

Present on origin/main, with no visible effect. In linux v7.4-rc4 sch_htb.c
only passes the table to qdisc_get_rtab() to detect the link layer of an old
tc ("Keeping backward compatible with rate_table based iproute2 tc"), and
both htb and tbf compute from the 64-bit rate with psched_ratecfg_precompute().
tc_calc_rtable() takes a `struct tc_ratespec` with a 32-bit rate, so a correct
table needs a 64-bit variant of it or a decision to stop sending the table.

Direction, if wanted: leave as is, or add a comment at the two call sites
that the table is legacy and built from the clamped rate.

## Status (2026-11-27, origin/main 35033e47)

- [ ] By inspection of tc and of the kernel source. Nothing run.

## Assessment

- Size: needs discussion
- Repro: inspection only
- Output change: none
- Related: W11 (64-bit rates)

Unsent.
