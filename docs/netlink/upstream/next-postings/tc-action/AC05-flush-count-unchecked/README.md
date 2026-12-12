# AC5: a flush notification without `TCA_FCNT` crashes tc

Write-up: [iproute2-tc-action.md](../../../iproute2-tc-action.md), AC5.

## The bug

`tc_print_action_flush()` does `delete_count = RTA_DATA(tb[TCA_FCNT])` and prints `*delete_count` with no
presence check. The kernel always sends the attribute.

Fix: return with `Missing flush count` when the attribute is missing or shorter than a u32. 1 file(s), +5/-0.

Patch: `0001-tc-actions-check-TCA_FCNT-before-printing-a-flush.patch`.

## Status (2026-11-27, `origin/main` `35033e47`)

- Stock, crafted record read with `tc monitor file` (RTM_DELACTION, NLM_F_ROOT, one order-0 entry with a kind and no TCA_FCNT): SIGSEGV, rc 139; ASan: SEGV in `tc_print_action_flush` m_action.c:486.
- Patched (plain and ASan): `Missing flush count`, rc 0. A record with TCA_FCNT still prints `Flushed table  gact (4 entries)`.
- checkpatch: clean. No `Fixes:`: the read is from the 2004 import (moved in 2014).

## Assessment

- Size: XS obvious
- Repro: crafted message
- Output change: none
- Related: AC11 (reaches the same read through a stale flag), AC4. Not changed here: the count is a u32 printed with `%d`, and the line is an `fprintf` under `-j`.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: an attribute is read (`RTA_DATA(tb[X])`, `rta_getattr_*(tb[X])`) with no test that `tb[X]` is set.

Search: a script over every `.c` on origin/main (`RTA_DATA|rta_getattr_\w+|mnl_attr_get_\w+\(\w+\[X\]\)` with no other mention of `tb[X]` earlier in the function): 258 hits, most in tipc/link.c (71), devlink/devlink.c (61), ip/ipmacsec.c (17), ip/ipaddress.c (17), where a validation callback or the caller does the test. All 27 hits under tc/ were read.

| Site | Verdict | How checked |
|---|---|---|
| tc/m_action.c:485 | this patch | ran |
| tc/q_gred.c:436 `TCA_GRED_DPS` | SAME BUG, drafted: tc-aqm Q67 | cross-reference |
| tc/m_pedit.c:581-582 `KEY_EX_HTYPE/CMD` | SAME BUG, drafted: AC45 | cross-reference |
| tc/m_tunnel_key.c:573-576, 611, 632-640 | SAME BUG, drafted: AC46, AC47 | cross-reference |
| tc/f_flower.c:2688-2691 geneve option | SAME BUG, drafted: tc-flower FL10 | cross-reference |
| tc/f_flower.c:2724 (vxlan gbp), 2744-2752 (erspan), 2776-2777 (gtp), 2792-2793 (pfcp) | SAME BUG, no drafted patch found | by reading |
| tc/em_ipt.c:181, 185, 191 (`NFPROTO`, `MATCH_NAME`, `MATCH_DATA`) | SAME BUG, no drafted patch found | by reading (needs an xtables build) |
| ip/, tipc/, devlink/, vdpa/, misc/ hits (231) | cannot tell: not read one by one | - |

Result: follow-up: tc/f_flower.c:2724-2793 and tc/em_ipt.c:181-191 (other functions and attributes, so not folded into this one-attribute fix). Tree-wide idiom outside tc (231 heuristic hits): separate cleanup.

Unsent.
