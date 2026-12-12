# Q69: gred reads short VQ attributes as u32 (a short DP takes the next header as the index)

Write-up: [iproute2-tc-aqm.md](../../../iproute2-tc-aqm.md), Q69.

## The bug

`gred_parse_vqs()` (tc/q_gred.c:330-362) calls `rta_getattr_u32()` on every
`TCA_GRED_VQ_*` attribute with no payload check. A payload under 4 bytes
reads whatever follows. A zero-length `TCA_GRED_VQ_DP` followed by another
attribute reads that attribute's header (0x00040008) as the queue number,
which then also hits Q68. The kernel never sends short attributes.

Fix: after `parse_rtattr_nested()`, set to NULL every VQ attribute (DP to
MAX) whose payload is under `sizeof(__u32)`. +5/-0.
`Fixes: fdaff63c6a4e` (2018).

## Status (2026-11-27, origin/main 35033e47)

Patch: `0001-tc-gred-ignore-virtual-queue-attributes-that-are-too.patch`.

- [x] Crafted message A (empty DP, then PACKETS). Stock plain: SIGSEGV,
      rc 139; stock ASAN: out-of-bounds store at q_gred.c:336 (the DP read
      was 0x00040008). Patched: `ERROR: Virtual Queue without DP attribute`,
      rc 0, no sanitizer report.
- [x] Crafted message B (DP 1, empty FLAGS, then PACKETS). Stock: vq 1
      prints a spurious `nodrop`. Patched: no flags printed, rc 0.
- [ ] A read past the end of the message buffer was not shown: the bytes
      read are inside the 16K receive buffer, so ASAN is silent.
- [x] Regression: well-formed crafted message as stock; live output of 15
      qdisc setups identical to stock.
- [x] checkpatch: clean.

## Assessment

- Size: S (iproute2 seldom validates attribute sizes; may be declined)
- Repro: crafted message
- Output change: none
- Related: Q68 (the index check; either patch alone stops message A's
  crash). Q70 makes `STAT_BYTES` a u64 read: if both go in, BYTES needs an
  8-byte check. Hunks sit next to Q68/Q71/Q88's; rebase needed.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: `rta_getattr_uN()` on an attribute whose payload length was not checked

Search: script `../tools/sibling/len.py`: every `rta_getattr_<int>(arr[ATTR])` on origin/main, and whether its function has `RTA_PAYLOAD(arr[ATTR])`

| Site | Verdict | How checked |
|---|---|---|
| tc/q_gred.c:330-361 (11 reads) | SAME BUG | in the patch |
| other `tc/q_*.c`: 18 of 115 reads unchecked (q_ets 5, q_taprio 6, q_mqprio 2, q_prio 2, q_qfq 2, q_drr 1) | SAME BUG | script only; mqprio/taprio are partly in Q54, ets in Q64 |
| tc/q_cake.c statistics (macro reads, not seen by the script) | SAME BUG | Q77 |
| rest of the tree: 813 of 848 reads unchecked (ip 583, tc other 96, bridge 66, misc 35, genl 18, lib 8, netshaper 6, devlink 1) | SAME BUG | script only |

Result: tree-wide (842 of 974 reads; iproute2 does not check attribute sizes as a rule): separate cleanup, if wanted at all. Not widened.

Unsent.
