# W8: any option to pfifo_fast is "does not support option parsing", rc 255

Write-up: [iproute2-tc-write.md](../../../iproute2-tc-write.md), W8.

## The bug

`pfifo_fast_qdisc_util` (tc/q_fifo.c) has no parse_qopt, so tc_qdisc_modify()
(tc/tc_qdisc.c:162) prints the generic message and returns -1, where other
kinds print their own message and return 1.

## No patch

Present on origin/main, but the behaviour is right: pfifo_fast takes no
options and tc says so and fails. Only the exit status differs from other
kinds, which is W4.

Direction, if wanted: fold into whatever W4 decides.

## Status (2026-11-27, origin/main 35033e47)

- [x] Stock (`unshare -rn`, dummy d0): `tc qdisc add dev d0 root pfifo_fast limit 5`
      prints `qdisc 'pfifo_fast' does not support option parsing`, rc 255.
- [ ] No patch, nothing else run.

## Assessment

- Size: needs discussion
- Repro: command
- Output change: none
- Related: W4 (same exit-status question)

Unsent.
