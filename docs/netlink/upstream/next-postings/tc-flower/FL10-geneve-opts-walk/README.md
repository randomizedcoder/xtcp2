# FL10: the enc_opts printers read NULL on an option that lacks an attribute

Write-up: [iproute2-tc-flower.md](../../../iproute2-tc-flower.md), FL10. **Depends on FL11** (based on it).

## The bug

`flower_print_geneve_opts()` reads CLASS, TYPE and DATA of each option with no
NULL check, steps by `data_len + 20` (unpadded), and loops `while (rem)`, so a
step past the nest goes negative and never stops cleanly.

`flower_print_vxlan_opts()`, `_erspan_opts()`, `_gtp_opts()` and `_pfcp_opts()`
read their members the same way (added 2026-11-28, see the sibling check).

Fix: geneve: `break` on a missing attribute, step by
`RTA_ALIGN(data_len) + 20`, loop and add the comma while `rem > 0`. vxlan,
erspan, gtp, pfcp: return when a member they read is absent. +23/-4. Five
`Fixes:` tags, one per printer (2018, 2020, 2020, 2022, 2024; the 2024
author is on Cc).

## Status (2026-11-27, `origin/main` `35033e47`)

Patch: `0001-tc-flower-check-the-enc_opts-attributes-before-print.patch` (replaced 2026-11-28; subject was "check each geneve option before printing it", +8/-4).

- [x] Stock, `tc monitor file` with a hand-built RTM_NEWTFILTER record (plain and ASan/UBSan builds): an option with no TYPE, one with 3 data bytes, and an
      unpadded last TYPE each SEGV (ASan: NULL read in `rta_getattr_u8` /
      `rta_getattr_be16`, f_flower.c:2689); plain build dumps core.
- [x] Patched on top of FL11: no crash, no ASan/UBSan report; 3 data bytes
      prints `0102:80:112233/ffff:ff:ffffffff,0103:81:55667788/`.
- [x] Two well-formed crafted options print as stock. Regression: a live dump (text, `-j`, `-j -p`) of 12 flower filters (gtp, pfcp, geneve, vxlan, erspan, ip_flags, ct, mpls, icmp, port range, hw_tc) in `unshare -rn`: identical.
- [x] 2026-11-28, the four added printers, same method: stock SEGVs (ASan:
      NULL read in `rta_getattr_*`; plain dumps core) on vxlan with no GBP
      (key side and mask side), erspan with no VER, v1 with no INDEX, v2 with
      no HWID, gtp with no QFI / no PDU_TYPE, pfcp with no SEID / no TYPE.
      Patched on top of FL11 (plain and ASan): no crash or report; the line is
      dropped, or prints with an empty side (`vxlan_opts 100/`,
      `gtp_opts /ff:ff`). Well-formed crafted vxlan, erspan v1/v2, gtp, pfcp
      and geneve print as stock; the three geneve cases above re-run; live
      dump identical to stock.
- [x] checkpatch: clean (re-run on the widened patch). No compiler warnings.
      `git am` alone on `origin/main`: applies.
- [x] Without FL11 the patch applies to `origin/main` textually, but a
      malformed FIRST option then leaves the key string unwritten and ASan
      reports a heap over-read in `flower_print_enc_parts`. Hence the order.
- [ ] Not fixed: an empty geneve nest still declares zero-length VLAs
      (UBSan note, f_flower.c:2681); CLASS/TYPE payload lengths are not checked.

## Assessment

- Size: S.
- Repro: crafted message (the kernel writes exactly this layout, K3).
- Output change: none for kernel dumps.
- Related: FL11 (prerequisite, caller), FL9.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: a tunnel option member read with `rta_getattr_*(tb[X])` straight after `parse_rtattr()`, no NULL check.
Search: `git grep -n -i 'geneve\|_print_.*opt' origin/main -- tc ip`; `git grep -n 'hexstring_n2a(' origin/main`;
a read of `flower_print_opt()` and every helper it calls, and of every `*_print_opt()` in the other `tc/f_*.c`.

| Site | Verdict | How checked |
|---|---|---|
| tc/f_flower.c:2724 `flower_print_vxlan_opts` (GBP) | SAME BUG: widened | ran (key and mask side) |
| tc/f_flower.c:2744-2751 `flower_print_erspan_opts` (VER; INDEX; HWID, DIR) | SAME BUG: widened | ran (three cases) |
| tc/f_flower.c:2776-2777 `flower_print_gtp_opts` (PDU_TYPE, QFI) | SAME BUG: widened | ran (two cases) |
| tc/f_flower.c:2792-2793 `flower_print_pfcp_opts` (TYPE, SEID) | SAME BUG: widened | ran (two cases) |
| tc/m_tunnel_key.c:572-581 (geneve walk), :611, :632-640 (vxlan, erspan) | SAME BUG, already drafted: tc-action AC46 and AC47 | by reading |
| ip/iproute_lwtunnel.c:618-625 (geneve walk), :650, :670-678 (vxlan, erspan) | SAME BUG, other tool (`ip route`): follow-up; already P12 in iproute2-print-json-bugs.md | by reading |
| rest of tc/f_flower.c (mpls lse, cfm, vlan, ports, ct, ...) and the other eight classifiers | already guarded (`if (tb[X])` or a helper that tests the attribute) | by reading |

Result: widened (+4 sites: the vxlan, erspan, gtp and pfcp printers in tc/f_flower.c); follow-up: ip/iproute_lwtunnel.c
(three printers). The widened patch adds lines to `flower_print_gtp_opts`/`flower_print_pfcp_opts`, which FL01 and FL02
also change; all three still apply alone to origin/main, and FL01 and FL02 apply on top of FL11 + FL10 (`git am`, tried).

Unsent.
