# W32: too few `min_rate`/`max_rate` values are caught only at the end of argv

Write-up: [iproute2-tc-write.md](../../../iproute2-tc-write.md), W32.

## The bug

tc/q_mqprio.c:181,196 refuse a short rate list only when
`idx < opt.num_tc && !NEXT_ARG_OK()`, i.e. when nothing follows. With any
word after the list the short list is accepted and the remaining slots are
sent as 0:

    ... hw 1 mode channel shaper bw_rlimit min_rate 1mbit          -> Incomplete arguments, min_rate values expected (rc 1)
    ... hw 1 mode channel shaper bw_rlimit min_rate 1mbit hw 1     -> sent (kernel: Device does not support hardware offload, rc 2)

The check also uses num_tc as parsed so far, so `min_rate ... num_tc 2` is
checked against 0.

## No patch

Making the check unconditional (`if (idx < opt.num_tc)`, or after the loop
against the final num_tc) would start refusing commands that are accepted
today and that a driver may accept with zeros in the unused slots. Whether a
short list is an error is the maintainer's call; the man page says one rate
per traffic class.

Direction, if wanted: record the count per list and check it after the loop
against the final num_tc, for both lists, dropping the `!NEXT_ARG_OK()` term.

## Status (2026-11-28, origin/main 35033e47)

- [x] Stock (`unshare -rn`, dummy d0, num_tc 2): both rows above, for
      `min_rate` and `max_rate` (same results). The dummy has no offload, so
      what the driver would do with the zero slot is not shown.
- [ ] No patch.

## Assessment

- Size: S, needs discussion
- Repro: command (kernel acceptance needs an offload-capable NIC)
- Output change: none
- Related: W31 (same gating on the value so far)

Unsent.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: a completeness check that depends on `!NEXT_ARG_OK()`.
Search: `git grep -n 'NEXT_ARG_OK()' -- 'tc/q_*.c'` filtered to `if (... && !NEXT_ARG_OK())`.

| Site | Verdict | How checked |
|---|---|---|
| tc/q_mqprio.c:181 `min_rate` | the lead | ran stock |
| tc/q_mqprio.c:196 `max_rate` | SAME BUG, folded in | ran stock |
| tc/q_mqprio.c:157 `shaper bw_rlimit` "Incomplete shaper arguments" | different: only asks that something follows | by reading |
| tc/q_mqprio.c / q_taprio.c `map`, `queues` | different: no count check at all (short lists zero-filled; mqprio queues checked against num_tc after the loop) | by reading |

Result: no new sites beyond the pair.
