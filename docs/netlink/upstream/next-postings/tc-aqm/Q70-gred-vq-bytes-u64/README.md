# Q70: gred shows a virtual queue's byte count modulo 4 GiB

Write-up: [iproute2-tc-aqm.md](../../../iproute2-tc-aqm.md), Q70.

## The bug

The kernel sends `TCA_GRED_VQ_STAT_BYTES` as a u64 (`nla_put_u64_64bit`,
sch_gred.c:876) and `struct tc_gred_info.bytes` is a `__u64`, but
`gred_parse_vqs()` reads it with `rta_getattr_u32()` (tc/q_gred.c:333).
`tc -s qdisc show` (text and JSON `bytes`) wraps at 4 GiB per VQ. Unlike the
other gred findings this is reachable from a real kernel.

Fix: `rta_getattr_u64()`. +1/-1. `Fixes: fdaff63c6a4e` (2018).

## Status (2026-11-27, origin/main 35033e47)

Patch: `0001-tc-gred-read-the-virtual-queue-byte-count-as-64-bits.patch`.

- [x] Crafted gred message laid out as the kernel sends it, VQ 0 with
      STAT_BYTES = 5 GiB (u64), `tc -s monitor file`. Stock:
      `Total packets: 7 (1Gb)`. Patched (plain and ASAN):
      `Total packets: 7 (5Gb)`, rc 0.
- [ ] Not run against a live gred that has passed more than 4 GiB.
- [x] Regression: live output of 15 qdisc setups identical to stock.
- [x] checkpatch: clean.

## Assessment

- Size: XS obvious
- Repro: crafted message here; a live VQ with over 4 GiB sent would show it
- Output change: text and JSON value, only above 4 GiB (the value was wrong)
- Related: Q69 (a u64 read wants an 8-byte payload check if both go in);
  Q68's hunk is two lines above.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: an attribute read with a different width than the kernel writes it

Search: script `../tools/sibling/width.py`: the width of every `nla_put_{u8..u64,s*,be*,u64_64bit}(skb, ATTR` in linux v7.4-rc4 (net, drivers/net, include, kernel, block, fs, lib) against every `rta_getattr_*/mnl_attr_get_*(x[ATTR])` on origin/main, matched by attribute name; 1319 reads compared

| Site | Verdict | How checked |
|---|---|---|
| tc/q_gred.c:334 TCA_GRED_VQ_STAT_BYTES u32 vs u64 | SAME BUG | in the patch |
| ip/link_vti.c:104, ip/link_vti6.c:106 IFLA_VTI_LINK u8 vs u32 | SAME BUG: `ip link change vti1 type vti ikey 5` on a vti bound to ifindex 300 rebinds it to ifindex 44 | ran on stock, vti and vti6 |
| ip/ipaddress.c:924 IFLA_PROTO_DOWN_REASON_VALUE u8 vs u32 | SAME BUG | by reading; already in iproute2-print-json-bugs.md |
| ip/ipmptcp.c:242 MPTCP_PM_ADDR_ATTR_FAMILY u8 vs u16 | SAME BUG (right on little-endian) | by reading; already in iproute2-mptcp-show-paths.md |
| ip/ipmacsec.c:1051 MACSEC_RXSC_ATTR_ACTIVE u32 vs u8 | SAME BUG (reads 3 padding bytes; right on little-endian) | by reading |
| misc/ss.c:2961 MPTCP_SUBFLOW_ATTR_MAP_DATALEN u32 vs u16 | SAME BUG (reads 2 padding bytes; right on little-endian) | by reading |

Result: follow-up: vti/vti6 link (a wrong install, worth its own patch), macsec, ss. Not widened (other tools). Not covered: attributes the kernel writes with `nla_put()` of a struct or under a computed name, and the widths tc itself writes with `addattrN()`.

Unsent.
