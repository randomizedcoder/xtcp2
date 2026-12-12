# W24: netem `loss state P13` / `loss gemodel P` set 1-p "unchecked"

Write-up: [iproute2-tc-write.md](../../../iproute2-tc-write.md), W24.

## The bug (as written)

tc/q_netem.c:261-275 call `set_percent(&gimodel.p31, 1. - p13)` and
`set_percent(&gemodel.r, 1. - p)` with no range check.

## No patch

Not confirmed on origin/main. `p13` and `p` come from parse_percent()
(tc/tc_util.c:173), which returns 1 for a value outside [0, 1], so `1 - p` is
in [0, 1] as well.

What I did see: parse_percent() lets `nan` through (both comparisons are
false), so `loss state nan` is accepted and installs `p13 0% p31 0%`. That is
a parse_percent() matter, shared by every percent option, and is not W24.
Direction, if wanted: `if (!(*val >= 0.0 && *val <= 1.0)) return 1;` there.

## Status (2026-11-27, origin/main 35033e47)

- [x] Stock (`unshare -rn`, lo): `netem loss state 150%`, `loss state -5%`:
      `Illegal "loss p13"`, rc 1. `loss gemodel 150%`: `Illegal "loss gemodel p"`,
      rc 1. `loss state 30%` shows `p13 30% p31 70%`; `loss gemodel 30%` shows
      `p 30% r 70%`. `loss state nan`: rc 0, `p13 0% p31 0%`; no report from
      the ASan/UBSan build.
- [ ] No patch.

## Assessment

- Size: n/a
- Repro: command (shows the check works)
- Output change: none
- Related: W22, W23

Unsent.
