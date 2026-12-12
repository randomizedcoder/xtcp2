# W6: the class request buffer is 4096 bytes, the qdisc one 64 KiB

Write-up: [iproute2-tc-write.md](../../../iproute2-tc-write.md), W6.

## The bug

tc/tc_class.c:56 `char buf[4096]` against `TCA_BUF_MAX` in tc_qdisc_modify().

## No patch

The size difference is on origin/main, but I could not find a request that
reaches it.

- The class parsers do not use `sizeof(req)`; they pass their own bound to
  addattr_l: drr, ets, hfsc 1024; htb up to 4024; qfq 4096. All are within
  the 4096 + headers the buffer holds, so nothing is written past it.
- The largest class request is htb's (two 1024-byte rate tables), about 2.2 KiB.
- So "addattr_l ERROR ... and the truncated request is sent" is a property
  of parsers ignoring addattr_l's result, not of this buffer.

Direction, if wanted: `char buf[TCA_BUF_MAX];` is a one-line change, but with
no failing case it is a consistency cleanup.

## Status (2026-11-27, origin/main 35033e47)

- [ ] By inspection (grep of the addattr bounds in every file with a
      parse_copt). Nothing run.

## Assessment

- Size: XS obvious (as a cleanup)
- Repro: inspection only
- Output change: none
- Related: none

Unsent.
