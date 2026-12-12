# W37: taprio never frees its sched-entry list

Write-up: [iproute2-tc-write.md](../../../iproute2-tc-write.md), W37.

## The bug

taprio_parse_opt() (tc/q_taprio.c:245-267) calloc's one `struct sched_entry`
per `sched-entry` and links it into a list on the stack. Nothing frees the
list, on success or on any of the error returns. Under `tc -batch` that is a
leak per entry per command; LeakSanitizer reports it for every single taprio
command that has a sched-entry, successful or not.

Fix: move the parser body into `__taprio_parse_opt()`, which takes the list,
and free the list in a small `taprio_parse_opt()` wrapper after it returns
(the pattern m_gate.c uses with free_entries(), but in one place instead of at
each return). +23/-7, tc/q_taprio.c only. The message sent is unchanged.
`Fixes: 0dd16449356f` ("tc: Add support for configuring the taprio scheduler").

## Status (2026-11-28, origin/main 35033e47)

Patch: `0001-tc-taprio-free-the-schedule-entries-after-parsing.patch`
(subject: `tc: taprio: free the schedule entries after parsing`).

- [x] Stock ASan (`unshare -rn`, multiqueue dummy d0, `ASAN_OPTIONS=detect_leaks=1`):
      `tc qdisc add dev d0 root taprio sched-entry S 3 1000000 sched-entry S 3
      1000000 flags zz` reports `64 byte(s) leaked in 2 allocation(s)`; a
      successful `taprio num_tc 2 ... sched-entry S 3 1000000 clockid
      CLOCK_TAI` reports `32 byte(s) leaked in 1 allocation(s)`, as do the
      kernel-refused ones.
- [x] Patched ASan: no leak report for any of them (the 12 taprio/mqprio/ets/hfsc
      commands run, zero sanitizer reports).
- [x] Regression: the successful taprio command installs on both and
      `tc -d qdisc show` is the same apart from the handle; `max-sdu` lists as
      in W28.
- [x] Plain build: not observable (no output change), as expected.
- [x] checkpatch: clean. `git am` alone on origin/main: ok.

## Assessment

- Size: S (function split; no behaviour change)
- Repro: ASan/LSan, or RSS growth under `tc -batch`
- Output change: none
- Related: W35 (same function; the two patches apply independently, and
  together by cherry-pick).

Unsent.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: a heap allocation in a tc parse path that is never freed.
Search: `git grep -nE '\b(calloc|malloc|strdup|realloc)\(' origin/main -- 'tc/q_*.c' 'tc/m_*.c' 'tc/f_*.c'` (18 hits).

| Site | Verdict | How checked |
|---|---|---|
| tc/q_taprio.c:105 create_entry() | THIS BUG | LSan stock and patched |
| tc/m_gate.c:91 (gate entries) | already freed (free_entries() at every return) | read + LSan on `action gate sched-entry open 1ms -1 -1` (with and without a trailing bad word): no report |
| tc/m_pedit.c:107, :778 | no leak reported | LSan on `action pedit ex munge ip ttl set 5` |
| tc/q_netem.c:417, :482 dist data | already freed (:423/:487/:647/:655) | by reading |
| tc/q_mqprio.c:96, q_taprio.c:191 strdup tmp | freed on every path | by reading |
| tc/f_flower.c:999, m_tunnel_key.c:173 opts | not checked | — |
| tc/m_ematch.c:185, :524-529; m_action.c:130 | not checked (ematch/action parse; outside this write-up) | — |
| f_flower.c:2812-2848, m_ematch.c:475 | print side, not checked | — |

Result: none confirmed; flower/tunnel_key opts, ematch and m_action allocations
not checked.
