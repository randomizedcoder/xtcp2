# W30: a repeated mqprio `queues` adds to the pair count

Write-up: [iproute2-tc-write.md](../../../iproute2-tc-write.md), W30.

## The bug

tc/q_mqprio.c:90-115 restarts `idx` at 0 for each `queues` keyword, so a
second `queues` overwrites count/offset from slot 0, but `cnt_off_pairs` keeps
counting. The check at :209 then compares the sum with num_tc:

    tc qdisc add dev d0 root mqprio num_tc 2 map 0 1 queues 4@0 4@4 queues 4@0 4@4 hw 0
    queues count/offset pair count 4 can not be higher than given num_tc 2   (rc 1)

The same command with one `queues` installs. So a repeat that tc would
otherwise honour (last wins, as for `map`) is refused with a count the user
never gave.

## No patch

The outcome is an error, not a wrong request, and the right semantics for a
repeated list keyword are a choice: last-wins (reset `cnt_off_pairs` at each
`queues`, as `map` already zero-fills its tail) or a duplicate error (as
taprio does for `cycle-time`). `fp` (W28) has the same accumulate-but-restart
shape and should get the same answer in the same patch.

Direction, if wanted: `cnt_off_pairs = 0;` at the top of the `queues` branch
(last wins), or `duplicate "queues"` when it is already nonzero. Either leaves
single-`queues` commands unchanged.

## Status (2026-11-28, origin/main 35033e47)

- [x] Stock (`unshare -rn`, dummy d0 with 8 tx queues): the command above
      rc 1, nothing installed; with one `queues 4@0 4@4 hw 0` rc 0, reads back
      `queues:(0:3) (4:7)`.
- [ ] No patch.

## Assessment

- Size: XS once the semantics are chosen
- Repro: command
- Output change: none
- Related: W28 (`fp` repeat), W29 (taprio `fp`/`max-sdu`)

Unsent.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: a list keyword restarts its index but a running count is not reset.
Search: `grep -n 'idx = 0\|_entries++\|cnt_off_pairs' tc/q_mqprio.c tc/q_taprio.c tc/q_ets.c`.

| Site | Verdict | How checked |
|---|---|---|
| tc/q_mqprio.c `fp` / num_fp_entries | SAME KIND, drafted as W28 | cross-reference |
| tc/q_taprio.c `fp`, `max-sdu` | SAME KIND, drafted as W29 | cross-reference |
| tc/q_taprio.c `queues` | different: no pair count kept; last wins | by reading |
| tc/q_ets.c `quanta`, `priomap` | different: no restart (nquanta keeps growing, W26) | by reading |

Result: no new sites.
