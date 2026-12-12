# MO6: no qdisc event ever prints `added` or `replaced`

Write-up: [iproute2-tc-monitor.md](../../../iproute2-tc-monitor.md), MO6 (and K19, K20).

## The bug

`print_qdisc()` prints `replaced` for CREATE and REPLACE together and `added`
for CREATE and EXCL. The kernel's `qdisc_notify()` sends a NEWQDISC with
`old ? NLM_F_REPLACE : 0` (net/sched/sch_api.c:1115, v7.4-rc4), never the
request's flags, so neither test can be true.

## Status (2026-11-27, origin/main 35033e47)

- [x] Stock, live: `qdisc add`, `change` and `replace` (root and under a prio
      class) all print a bare `qdisc pfifo ...`; a replace shows only as the
      `deleted qdisc` line before it.
- [x] Flags read from an rtmon capture: NEWQDISC is 0x100 (REPLACE) for
      `add dev d0 root` over the default noqueue and for `replace`, 0x0 for
      `change`. No CREATE, no EXCL.

## No patch

No small safe fix on the tc side:

- Testing REPLACE alone would be a one-line change, but the kernel sets it
  whenever there was an old qdisc, including the default one. Then the first
  `tc qdisc add dev d0 root ...` prints `replaced`, and `added` stays dead
  code because an add and a change both arrive with flags 0.
- Making `added` work needs the kernel to pass the request's flags, as filter
  and action events do (K22). That changes what existing listeners receive.
- Or remove the two dead tests from tc.

Which of the three is a maintainer decision (Jamal for the kernel side).

## Assessment

- Size: needs discussion
- Repro: command
- Output change: text and JSON, if anything is changed
- Related: MO7 (the three printers' rules), K19, K20

Unsent.
