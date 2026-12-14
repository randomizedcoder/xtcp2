# W36: taprio `map` and `queues` without `num_tc` are parsed and dropped

Write-up: [iproute2-tc-write.md](../../../iproute2-tc-write.md), W36.

## The bug

tc/q_taprio.c:349 adds TCA_TAPRIO_ATTR_PRIOMAP only when `opt.num_tc > 0`.
`map` and `queues` fill the same struct, so without `num_tc` they are parsed,
validated and silently left out. On `add` the kernel refuses with
`'mqprio' configuration is necessary.`; on `change` of an existing taprio the
request is accepted and the given map is ignored.

## No patch

Leaving out the priomap when num_tc is unset is how `change` keeps the
installed mapping, which is accepted behaviour. The fix is to tell the user,
and the choice of "error" versus "send it anyway and let the kernel decide"
is the maintainer's.

Direction, if wanted: remember that `map` or `queues` was given and, if
num_tc is still 0 after the loop, fail with `"map" and "queues" need
"num_tc"` (keeps today's behaviour for commands without them).

## Status (2026-11-28, origin/main 35033e47)

- [x] Stock (`unshare -rn`, dummy d0 with 8 tx queues):
      `taprio map 0 1 queues 4@0 4@4 base-time 0 sched-entry S 01 300000 clockid CLOCK_TAI`
      kernel `Error: 'mqprio' configuration is necessary.`, rc 2; with
      `num_tc 2` added it installs and reads back `tc 2 map 0 1 ...`.
- [ ] `change` path not run (needs a taprio `change` with a schedule, which
      the kernel restricts); by reading.
- [ ] No patch.

## Assessment

- Size: XS, needs discussion
- Repro: command
- Output change: none
- Related: W51 (a value sent only when nonzero)

Unsent.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: options gathered into a struct that is sent only if one member is
nonzero. Search: `grep -n 'if (opt\.' tc/q_*.c` around addattr calls.

| Site | Verdict | How checked |
|---|---|---|
| tc/q_taprio.c:349 PRIOMAP on num_tc | the lead | ran stock |
| tc/q_mqprio.c TCA_OPTIONS | different: always sent | by reading |
| tc/q_taprio.c:352-363 txtime_delay, base_time, cycle_time(_extension) sent only if nonzero | SAME CLASS as W51 (zero means unset); `base-time 0` equals the kernel default, so harmless here | by reading |

Result: no new sites.
