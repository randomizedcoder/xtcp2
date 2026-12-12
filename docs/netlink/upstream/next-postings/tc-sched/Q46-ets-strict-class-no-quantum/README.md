# Q46: a strict ets band's class prints no quantum

Write-up: [iproute2-tc-sched.md](../../../iproute2-tc-sched.md), Q46 (and K25).

## The bug

`tc class show` on ets prints `class ets 1:1 root` for a strict band and
`... quantum 1500` for the others; the JSON object of a strict class has no
`quantum` key.

## No patch

tc prints what it is sent. The kernel puts an empty TCA_OPTIONS nest on a
strict band's class (sch_ets.c:313-319, K25); a strict band has no quantum, so
there is nothing to print. Not an iproute2 bug.

## Status (2026-11-27, `origin/main` `35033e47`)

- [x] Real kernel: `ets bands 3 strict 1 quanta 1500 3000`: class 1:1 has no
      quantum, 1:2 and 1:3 do, in text and JSON. Confirms the observation.

## Assessment

- Size: none
- Repro: command
- Output change: none
- Related: K25

Unsent.
