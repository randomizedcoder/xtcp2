# Q88: a gred VQ entry sent with `NLA_F_NESTED` is not found

Write-up: [iproute2-tc-aqm.md](../../../iproute2-tc-aqm.md), Q88.

## The bug

`gred_parse_vqs()` finds each `TCA_GRED_VQ_ENTRY` with plain
`parse_rtattr()` (tc/q_gred.c:310), which does not mask `NLA_F_NESTED` from
`rta_type`. The kernel uses `nla_nest_start_noflag()` (sch_gred.c:865), so
it works today. A flagged entry gives "ERROR: Failed to parse Virtual Queue
entry"; the VQ still prints, but with zero stats and no flags (the write-up
says "nothing prints", which is not what I saw).

Fix: `parse_rtattr_flags(..., NLA_F_NESTED)`. +2/-2.
`Fixes: fdaff63c6a4e` (2018).

## Status (2026-11-27, origin/main 35033e47)

Patch: `0001-tc-gred-accept-virtual-queue-entries-with-NLA_F_NEST.patch`.

- [x] Crafted gred message, both VQ entries with type `1 | NLA_F_NESTED`,
      VQ 0 bytes 5 GiB, `tc -s monitor file`. Stock: the ERROR line twice,
      `Total packets: 7 (0b)` for vq 0, rc 0.
- [x] Patched (plain and ASAN): no error, vq 0 shows `(1Gb)` (the Q70 wrap;
      i.e. the stats are read), rc 0.
- [x] Regression: the unflagged crafted message and the live output of 15
      qdisc setups are identical to stock.
- [x] checkpatch: clean.

## Assessment

- Size: XS obvious (but purely forward-looking; may be seen as not needed)
- Repro: crafted message
- Output change: none with current kernels
- Related: Q71 adds a check two lines above this call (rebase needed if
  both go in). Q68-Q70 are in the same function.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: an attribute type compared without masking `NLA_F_NESTED`

Search: `git grep -nE 'rta_type *(==|!=)|switch \(.*rta_type|rta_type *& *(~NLA_F_NESTED|NLA_TYPE_MASK)'`; `git grep -nE 'parse_rtattr\(\w+, *\w+, *(RTA_DATA\(|\w+ *,)' -- 'tc/*.c'`; `git grep -c 'parse_rtattr('`

| Site | Verdict | How checked |
|---|---|---|
| tc/q_gred.c:310 | SAME BUG (latent) | in the patch |
| tc/q_ets.c:233,262 | same shape | by reading; Q64 changes this walk |
| tc/m_pedit.c:576, tc/q_mqprio.c:382,399, tc/tc_util.c:737,740 (`rta_type ==/!=` a bare type) | same shape, latent: the kernel sends these without the flag | m_pedit by reading, the rest from the grep lines |
| tc/f_flower.c:2963, tc/q_mqprio.c:296, tc/q_taprio.c:527 (compare with `TYPE | NLA_F_NESTED`) | the reverse: fail if the flag is absent; the kernel sets it | by reading |
| bridge/vlan.c:629,740,1292, ip/ipaddress.c:341,557,1325, ip/iplink.c:1614,1627, ip/iplink_bond.c:896, ip/iplink_bridge.c:1019, ip/iplink_macvlan.c:290, ip/ipstats.c:603, lib/ll_map.c:140,176, lib/libnetlink.c:1562 | same shape, latent | by reading the grep lines only |
| bridge/mst.c:87, genl/ctrl.c:138,210,256, misc/ss.c:3623 | already mask the flag | by reading |

Result: tree-wide (107 `parse_rtattr()` callers and about 20 direct compares, none of which mask the flag; none is wrong with a current kernel): separate cleanup. Not widened.

Unsent.
