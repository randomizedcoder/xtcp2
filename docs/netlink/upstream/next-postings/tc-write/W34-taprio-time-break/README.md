# W34: a bad taprio `base-time` silently ends the parse and the request is sent

Write-up: [iproute2-tc-write.md](../../../iproute2-tc-write.md), W34.

## The bug

tc/q_taprio.c:271-296: when `base-time`, `cycle-time` or
`cycle-time-extension` is not a valid s64, the code does `PREV_ARG(); break;`.
The break leaves the whole argument loop, so the rest of argv is never read,
no message is printed and the request goes out. The kernel then complains
about something else (`There should be at least one entry in the schedule.`).

Fix: print `taprio: illegal value for "<word>": "<arg>"` and return -1, the
same shape as the clockid message in the file. +12/-6, tc/q_taprio.c only.
`Fixes: 0dd16449356f` (base-time) and `Fixes: 92f4b6032e79` (cycle-time,
cycle-time-extension).

## Status (2026-11-28, origin/main 35033e47)

Patch: `0001-tc-taprio-reject-a-bad-base-time-cycle-time-or-cycle.patch`
(subject: `tc: taprio: reject a bad base-time, cycle-time or cycle-time-extension`).

- [x] Stock (`unshare -rn`, dummy d0 with 8 tx queues;
      `taprio num_tc 2 map 0 1 queues 4@0 4@4 <word> zz sched-entry S 01 300000 clockid CLOCK_TAI`):
      `base-time zz`, `cycle-time zz`, `cycle-time-extension zz` and
      `base-time 9223372036854775808` all rc 2 with the kernel's
      `Error: There should be at least one entry in the schedule.`, nothing
      installed.
- [x] Patched: `taprio: illegal value for "base-time": "zz"` (and the other
      two words, and the 2^63 value), rc 1. Same under ASan/UBSan.
- [x] Unchanged: `base-time 0`, `base-time 9223372036854775807`,
      `base-time -1 cycle-time 300000 cycle-time-extension 100` install and
      read back as before; a trailing `base-time` with no value is still
      `Command line is not complete`, rc 255.
- [x] ASan/UBSan: no UBSan reports. LeakSanitizer reports 32 bytes from
      create_entry() on the valid rows, stock and patched alike: that is W37,
      not this patch.
- [x] checkpatch: clean. `git am` alone on `base`: ok.

## Assessment

- Size: XS
- Repro: command
- Output change: none (a tc error where the kernel's misleading one was)
- Related: W35 (`flags`/`txtime-delay` return -1 with no message), W37 (leak)

Unsent.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: `PREV_ARG(); break;` after a failed parse of a single-valued option,
which exits the outer loop rather than ending a list.
Search: `git grep -n -B5 -A1 'PREV_ARG();' -- tc ip lib misc bridge`, keeping
hits followed by `break;` (25 sites).

| Site | Verdict | How checked |
|---|---|---|
| tc/q_taprio.c:272,283,295 | the lead (fixed) | ran stock and patched |
| tc/q_taprio.c:178,198,204,218,229; tc/q_mqprio.c:83,103,109,124,175,190 | different: ends an inner list loop (`map`, `queues`, `fp`, `max-sdu`, rates), intended | by reading |
| ip/iplink.c:424; ip/iplink_macvlan.c:155 | different: list terminator (vlan list, MAC list) | by reading |
| ip/iplink.c:535,846 | different: sub-parser rewinds an unknown word for the caller | by reading |
| ip/ipxfrm.c:1167,1370,1473; ip/xfrm_policy.c:145,187; ip/xfrm_state.c:203,238 | different: `/* back track */` sub-parser return | by reading |

Result: no new sites.
