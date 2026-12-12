# Q49: software-mode mqprio prints `mode:dcb` and `shaper:dcb`

Write-up: [iproute2-tc-sched.md](../../../iproute2-tc-sched.md), Q49.

## The bug

The mode and shaper defaults print inside `if (len > 0)`, i.e. when any
attribute follows `struct tc_mqprio_qopt` (q_mqprio.c:350-373). That used to
mean hardware mode. Since the kernel dumps a `TCA_MQPRIO_TC_ENTRY` per class
unconditionally (kernel f62af20bed2d, 2023), it is always true, so `hw 0`
shows `mode:dcb` / `shaper:dcb`, which only apply with `hw 1`.

Fix: print the defaults only when `qopt->hw` is set
(`} else if (qopt->hw) {`, twice). +2/-2. `Fixes: e1ac5b06f26d` (2017).

## Status (2026-11-27, `origin/main` `35033e47`)

Patch: `0001-tc-mqprio-do-not-print-mode-dcb-without-hw-offload.patch`.

- [x] Real kernel, dummy with 8 queues, `hw 0` (the commands in the message,
      run as written). Stock: `mode:dcb`, `shaper:dcb` lines and JSON keys.
      Patched: neither; `queues:` and `fp:` unchanged. rc 0 both.
- [x] Crafted replies: `hw 1` without the attributes still prints both
      defaults; channel/bw_rlimit unchanged. ASan run clean.
- [x] checkpatch: clean.
- [ ] Not run against real offload hardware.

## Assessment

- Size: needs discussion. It removes two lines (and two JSON keys) that every
  software mqprio has shown since kernel 6.4. The alternative is to leave it.
- Repro: command
- Output change: text and JSON (scripts could notice)
- Related: Q65, Q48, Q54 (same lines; textual conflicts).

Unsent.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: "some attribute follows the fixed struct" used as a stand-in for a mode flag, so defaults are printed that do not apply.
Search: `git grep -n -E 'RTA_PAYLOAD\([a-z_]+\) *- *(RTA_ALIGN|NLMSG_ALIGN)?\(?sizeof|len *= *RTA_PAYLOAD\(opt\) *-' origin/main -- ':!include/uapi'`; `git grep -n -E 'TC_MQPRIO_(MODE|SHAPER)|TCA_MQPRIO_(MODE|SHAPER)|num_tc|tc_mqprio_qopt' origin/main -- '*.c'`.

| Site | Verdict | How checked |
|---|---|---|
| tc/q_mqprio.c:350-373 | this patch | ran |
| tc/q_netem.c:684-694 (`len > 0` then `parse_rtattr()`) | different semantics: every attribute is tested by itself, no default is printed for a missing one | by reading |
| bridge/mdb.c:74, 312 | different semantics (nested attributes after a struct, no defaults) | by reading |
| tc/q_taprio.c (the other user of `struct tc_mqprio_qopt`) | does not print mode or shaper | by reading |

Result: none.
