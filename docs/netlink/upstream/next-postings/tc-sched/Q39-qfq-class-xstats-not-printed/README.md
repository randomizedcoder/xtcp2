# Q39: qfq has no `print_xstats`, so its class xstats never print

Write-up: [iproute2-tc-sched.md](../../../iproute2-tc-sched.md), Q39 (and K24).

## The bug

sch_qfq.c sends `struct tc_qfq_stats {weight, lmax}` as class xstats
(`gnet_stats_copy_app`, sch_qfq.c:663-677). `qfq_qdisc_util` has no
`.print_xstats` (q_qfq.c:105-111), so `tc -s class show` ignores them.

## No patch

Not a small bug fix: it would be new output, and the two values repeat the
class's own `weight` and `maxpkt`, which already print in text and JSON.
Direction, if wanted: a `qfq_print_xstats()` that checks
`RTA_PAYLOAD >= sizeof(struct tc_qfq_stats)` and prints both with `PRINT_ANY`
under keys that do not clash with the options (the class object already has
`weight`/`maxpkt`; `stats` is a separate object). That is a net-next style
addition, or the answer may be that the kernel xstats are redundant (K24).

## Status (2026-11-27, `origin/main` `35033e47`)

- [x] Real kernel: `qfq weight 30 maxpkt 9000`, `tc -s class show` and
      `-j -s`: options print, no xstats line or key. Confirms the finding.
- [x] Kernel side read in v7.4-rc4 source; the xstats bytes themselves were
      not captured here.

## Assessment

- Size: needs discussion
- Repro: command
- Output change: text and JSON if added
- Related: K24

Unsent.
