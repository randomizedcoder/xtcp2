# Q53: a mqprio rate nest of more than 16 members overflows a stack array

Write-up: [iproute2-tc-sched.md](../../../iproute2-tc-sched.md), Q53.

## The bug

`mqprio_print_opt()` copies each member of the `TCA_MQPRIO_MIN_RATE64` and
`TCA_MQPRIO_MAX_RATE64` nests with `*(min++) = rta_getattr_u64(r)` into
`__u64 min_rate64[TC_QOPT_MAX_QUEUE]` on the stack, with no bound
(tc/q_mqprio.c:380-384, 397-401). The kernel sends `num_tc` (at most 16)
members, so only a malformed message reaches it.

Fix: `break` out of each loop once the array is full. +4/-0.
`Fixes: e1ac5b06f26d` (2017).

## Status (2026-11-27, `origin/main` `35033e47`)

Patch: `0001-tc-mqprio-bound-the-min_rate-and-max_rate-loops.patch`.

- [x] Crafted record (`tools/craft.py`: `q53-min`, `q53-max`, 40 members each),
      replayed with `tc monitor file`. Stock ASan: stack-buffer-overflow WRITE at
      q_mqprio.c:384 and :401, rc 1. Stock plain build: SIGSEGV, rc 139.
- [x] Patched plain and ASan: prints the first `num_tc` rates, rc 0, no report.
- [x] Regression: 2-member and 16-member nests print as before; the
      nine-kind show script output is unchanged.
- [x] checkpatch: clean.
- [ ] Not done: the short-payload read of each member (`rta_getattr_u64` with
      no length check) is left alone; it stays inside the receive buffer.

## Assessment

- Size: XS obvious
- Repro: crafted message (`tc monitor file`)
- Output change: none
- Related: Q54 (same function; `num_tc` bounds the print loops over the same
  arrays). Independent patches; both touch q_mqprio.c but not the same lines.

Unsent.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: members of a netlink nest copied into a fixed-size array with no bound on the count.
Search: on a one-statement-per-line copy of every .c: `grep -E '\+\+\] *=[^=]|\+\+\) *=[^=]'` (16 stores outside argv handling); `git grep -n -E 'RTA_OK\(' origin/main` (37 hits in 20 files), looking at the 7 lines after each for an indexed store or memcpy; the mnl loops (`git grep -n mnl_attr_for_each`, 53 hits) were covered only by the first grep.

| Site | Verdict | How checked |
|---|---|---|
| tc/q_mqprio.c:384, 401 | this patch | ran (crafted, ASan) |
| dcb/dcb_apptrust.c:113 `table->selectors[table->nselectors++] = selector` (256-entry array, one store per attribute of the reply, no bound) | SAME BUG, other tool (dcb); needs a reply with more than 256 selectors | by reading |
| tc/q_mqprio.c:271-275 and tc/q_taprio.c:491-495 (`fp[tc]`, `max_sdu[tc]`) | already guarded (`tc >= TC_QOPT_MAX_QUEUE`) | by reading |
| tc/m_pedit.c:572-584 (`keys_ex`) | already guarded (`if (!n) return -1`) | by reading |
| dpll/dpll.c:1812 | already guarded (counted first, then allocated) | by reading |
| tc/q_ets.c:121,134; tc/q_prio.c:74; tc/q_netem.c:160; dcb/dcb_app.c:116,140; ip/ipstats.c:912,1056 | different semantics (command line or own data, not a reply) | by reading |
| the other RTA_OK / mnl loops | no indexed store in the loop head; not read to the end | - |

Result: follow-up: dcb/dcb_apptrust.c:113. Not widened.
