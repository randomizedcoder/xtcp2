# Q67: a gred dump without `TCA_GRED_DPS` dereferences NULL

Write-up: [iproute2-tc-aqm.md](../../../iproute2-tc-aqm.md), Q67.

## The bug

`gred_print_opt()` (tc/q_gred.c:425) returns when `tb[TCA_GRED_PARMS]` is
NULL but then does `RTA_DATA(tb[TCA_GRED_DPS])` and
`RTA_PAYLOAD(tb[TCA_GRED_DPS])` (436-438) with no test. The kernel's
`gred_dump()` always sends DPS, so this needs a crafted message.

Fix: add `|| tb[TCA_GRED_DPS] == NULL` to the existing early return. +1/-1.
`Fixes: 1693a4d39277` (2015).

## Status (2026-11-27, origin/main 35033e47)

Patch: `0001-tc-gred-check-that-TCA_GRED_DPS-is-present-before-us.patch`.

- [x] Crafted gred RTM_NEWQDISC with PARMS and no DPS, `tc -s monitor file`.
      Stock plain: SIGSEGV, rc 139. Stock ASAN: "member access within null
      pointer of type 'struct rtattr'" at q_gred.c:438, SEGV.
- [x] Patched (plain and ASAN): `qdisc gred 1: dev lo root refcnt 0`, rc 0
      (options are skipped silently, as for a missing PARMS).
- [x] Regression: well-formed crafted message as stock; live output of 15
      qdisc setups identical to stock.
- [x] checkpatch: clean.

## Assessment

- Size: XS obvious
- Repro: crafted message
- Output change: none
- Related: Q72 edits the size check five lines below (independent hunks,
  but close). Q68-Q71, Q88 are in `gred_parse_vqs()` in the same file.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: `tb[X]` dereferenced with no NULL test after `parse_rtattr*()`

Search: script `../tools/sibling/nullchk.py` over every `.c` on origin/main: each `RTA_DATA/RTA_PAYLOAD/rta_getattr_*/mnl_attr_get_*(arr[ATTR])` whose function has no `!arr[ATTR]`, `arr[ATTR] &&`, `if (arr[ATTR])`, `== NULL` or `?` before it (heuristic: misses tests made through a copy or a macro)

| Site | Verdict | How checked |
|---|---|---|
| tc/q_gred.c:436 | SAME BUG | in the patch; the only hit in `tc/q_*.c` |
| tc/m_action.c:485 (TCA_FCNT) | SAME BUG | by reading; drafted as AC05 |
| tc/m_pedit.c:581-582 | SAME BUG | by reading; drafted as AC45 |
| tc/m_tunnel_key.c:573-575, 611, 632-640 | SAME BUG | by reading; drafted as AC46, AC47 |
| tc/m_ct.c:417-429 | SAME BUG | by reading; drafted as AC54 |
| tc/f_flower.c:2688-2690 | SAME BUG | by reading; drafted as FL10 |
| tc/f_flower.c:2724, 2744-2752, 2776-2777, 2792-2793 (vxlan, erspan, gtp, pfcp opts) | SAME BUG | by reading; I did not find a draft that covers them |
| tc/em_ipt.c:181-190 | SAME BUG | by reading; no draft found |
| tipc 85, devlink 59, ip 52, misc 10, vdpa 6, bridge 2, rdma 1 hits | not classified one by one | script only |

Result: tree-wide (245 heuristic hits; 30 in tc, 1 in the qdisc files). Not widened: every other site is another printer. Follow-up: flower vxlan/erspan/gtp/pfcp options, em_ipt.

Unsent.
