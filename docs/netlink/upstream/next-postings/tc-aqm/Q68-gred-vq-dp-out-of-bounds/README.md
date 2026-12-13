# Q68: a gred `TCA_GRED_VQ_DP` of 16 or more writes past a stack array

Write-up: [iproute2-tc-aqm.md](../../../iproute2-tc-aqm.md), Q68.

## The bug

`gred_parse_vqs()` (tc/q_gred.c:330) reads `TCA_GRED_VQ_DP` and uses it as
the index into `infos[MAX_DPs]` (16 entries, on `gred_print_opt()`'s stack)
with no range check. The stats and flags are then stored at `infos[dp]`.
The kernel only sends DP 0-15 in the VQ list, so this needs a crafted
message (`tc monitor file`) or a kernel change.

Fix: skip an entry whose DP is `>= MAX_DPs`, with a message on stderr like
the neighbouring "without DP attribute" case. +5/-0.
`Fixes: fdaff63c6a4e` (2018).

## Status (2026-11-27, origin/main 35033e47)

Patch: `0001-tc-gred-check-the-virtual-queue-number-in-the-stats.patch`.

- [x] Crafted RTM_NEWQDISC (gred, a VQ entry with DP 4000 and stats
      0x41414141), `tc -s monitor file`. Stock plain: SIGSEGV, rc 139. Stock
      ASAN/UBSAN: "store to address ... with insufficient space" at
      q_gred.c:336-342, then killed.
- [x] Patched (plain and ASAN): `ERROR: Virtual Queue DP 4000 out of range`,
      the two valid VQs print, rc 0, no sanitizer report.
- [x] Regression: a well-formed crafted message prints as stock; the live
      output of 15 qdisc setups (gred included) is identical to stock.
- [x] checkpatch: clean (0 errors, 0 warnings).

## Assessment

- Size: XS obvious
- Repro: crafted message
- Output change: none (a new stderr line for the bad entry only)
- Related: Q67, Q69, Q70, Q71, Q72, Q88 touch the same two functions. Q69
  and Q70 change lines right next to this hunk, so applying them together
  needs a rebase.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: an attribute value used as an array index with no bound check

Search: `git grep -nE '\[ *(rta_getattr_\w+|mnl_attr_get_\w+)\('`; script `../tools/sibling/idx.py` (a variable assigned from `rta_getattr_*`/`mnl_attr_get_u*` and later used as `[var]` in the same function); `git grep -nE 'MAX_DPs|TC_CAKE_MAX_TINS|num_tins'`

| Site | Verdict | How checked |
|---|---|---|
| tc/q_gred.c:330-361 (`info[dp]`, a stack write) | SAME BUG | in the patch |
| tc/q_gred.c:464 (`qopt->DP`) | already guarded | by reading |
| tc/q_cake.c:735 (tins) | already guarded (`i <= TC_CAKE_MAX_TINS`) | by reading |
| tc/q_mqprio.c:281, tc/q_taprio.c:501,508 | already guarded (`tc >= TC_QOPT_MAX_QUEUE`) | by reading |
| ip/ipaddress.c:187, ip/iplink_bond_slave.c:43,66,164,174, ip/iplink_can.c:638, ip/ipnetconf.c:118, netshaper/netshaper.c:163,181, rdma/monitor.c:54 | already guarded | by reading |
| ip/iplink_amt.c:142 (`modename[rta_getattr_u32(IFLA_AMT_MODE)]`, 2 entries) | SAME BUG (a read) | by reading; the kernel only sends 0 or 1 |
| tipc/nametable.c:64 (`scope[mnl_attr_get_u32(TIPC_NLA_PUBL_SCOPE)]`, 4 entries) | SAME BUG (a read) | by reading |
| dcb/dcb_apptrust.c:110 (`selector_names[selector]`) | different: a u8 index into a 256-entry table; in bounds, the entry may be NULL | by reading |

Result: follow-up: ip/iplink_amt.c:142 and tipc/nametable.c:64 (other tools, reads not writes). Not widened. Indexes taken from a struct field (e.g. `qopt->num_tc`) were only checked in gred and cake.

Unsent.
