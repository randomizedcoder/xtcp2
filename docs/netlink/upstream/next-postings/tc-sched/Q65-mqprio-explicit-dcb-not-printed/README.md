# Q65: mqprio prints no mode when TCA_MQPRIO_MODE says dcb

Write-up: [iproute2-tc-sched.md](../../../iproute2-tc-sched.md), Q65.

## The bug

`mode:dcb` is printed when `TCA_MQPRIO_MODE` is absent, `mode:channel` when it
is CHANNEL, and nothing when it is DCB (q_mqprio.c:356-364). The kernel sends
the attribute only when the user gave one (`TC_MQPRIO_F_MODE`,
sch_mqprio.c:602), so an explicit `mode dcb` shows no mode. Same for the shaper.

Fix: add `else if (... == TC_MQPRIO_MODE_DCB)` / `TC_MQPRIO_SHAPER_DCB` branches
that print "dcb". +6/-0. `Fixes: e1ac5b06f26d` (2017).

## Status (2026-11-27, `origin/main` `35033e47`)

Patch: `0001-tc-mqprio-print-an-explicit-dcb-mode-and-shaper.patch`.

- [x] Crafted dump replies via `tools/shim.c` (attributes need `hw 1` and an
      offloading device, which is not available here). `q65-dcb` (MODE 0,
      SHAPER 0): stock prints neither; patched `mode:dcb`, `shaper:dcb` (text and
      JSON). `q65-mix` (MODE 0, SHAPER 1): patched `mode:dcb`, `shaper:bw_rlimit`.
      Unknown values (7) still print nothing.
- [x] Regression: channel/bw_rlimit and absent attributes print as before;
      real software-mode mqprio unchanged. ASan replay clean.
- [x] checkpatch: clean.
- [ ] Not run against real offload hardware.

## Assessment

- Size: XS obvious
- Repro: crafted message
- Output change: text and JSON, only on offload hardware with an explicit dcb
- Related: Q49 changes the neighbouring `} else {` lines; Q48 and Q54 also
  touch these branches. All four conflict textually; pick an order.

Unsent.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: an enum attribute printed for one explicit value and for "absent", but nothing for the explicit default value.
Search: `git grep -n -E 'TC_MQPRIO_(MODE|SHAPER)|TCA_MQPRIO_(MODE|SHAPER)' origin/main -- '*.c'` (only tc/q_mqprio.c); on a one-statement-per-line copy of every .c: `if (x == CONST) print_(string|null|bool)(PRINT_ANY, ...` not followed by an `else` (19 statements, each read).

| Site | Verdict | How checked |
|---|---|---|
| tc/q_mqprio.c:357-373 | this patch | ran (crafted) |
| the 16 `if (n->nlmsg_type == RTM_DEL...) print_bool("deleted")` in ip/, bridge/, tc/ | different semantics (a flag, not an enum with a default) | by reading |
| ip/iplink_geneve.c:355, ip/iplink_vxlan.c:601 `df` (set / inherit printed, unset silent) | different semantics: `unset` is the default value and the dump does not tell an explicit one from an implied one | by reading |
| tc/q_fq.c:400 `nopacing` | different semantics (boolean) | by reading |
| enum attributes printed through other shapes (a `switch`, a name table) | not searched | - |

Result: none.
