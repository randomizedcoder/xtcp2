# AC56: ct helper family and protocol (u8) are read through `int *`

Write-up: [iproute2-tc-action.md](../../../iproute2-tc-action.md), AC56.

## The bug

`ct_print_helper()` does `int *f = RTA_DATA(family)` and the same for the protocol; the kernel puts
both as u8 (act_ct.c:1569). The read takes the three padding bytes too, and on big-endian the value
ends up in the top byte.

What is and is not tc's: on little-endian with zero padding the int read gives the right number, so
`helper ipv4-tcp-ftp` reading back as `ipv6-tcp-ftp` (confirmed live) is NOT caused by the int read.
It comes from the kernel dumping `helper->nfproto`, which is 0 for ftp (K13), plus tc printing
anything that is not AF_INET as `ipv6`. This patch does not change that readback.

Fix: `__u8` locals and `rta_getattr_u8()`. +5/-5. `Fixes: 4cdce041c3f0` (2023; Xin Long added to Cc).

## Status (2026-11-27, origin/main 35033e47)

Patch: `0001-tc-ct-read-the-helper-family-and-protocol-as-u8.patch`.

- [x] Crafted record with non-zero padding after family 2 / proto 6, via `tc monitor file`. Stock:
      `helper ipv6-ipproto-262-ftp`. Patched (ASan): `helper ipv4-tcp-ftp`.
- [x] Family 0 (what the kernel sends for ftp) and family 10: `ipv6-...` before and after.
- [ ] Big-endian behaviour is by inspection; no such host here.
- [x] Regression: live readbacks of all six kinds, text and `-j`, identical to stock.
- [x] checkpatch: clean. Builds with no new warnings.

## Assessment

- Size: XS obvious
- Repro: crafted message; inspection only (big-endian)
- Output change: none on little-endian
- Related: K13 (kernel side). Open question, no patch: what tc should print for family 0 (e.g. no family
  prefix, or `inet`); the parser only takes `ipv4`/`ipv6`. AC55, AC54 (other ct readers).

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: an attribute read at a different width than the kernel writes it

Search: `git grep -n -E '^\s*(int|unsigned|__u(8|16|32|64)|long) \*\w+(, \*\w+)*( = RTA_DATA.*)?;|\((int|unsigned|(__[us])(8|16|32|64)) ?\*\) ?RTA_DATA' origin/main -- tc`; and a join of every `rta_getattr_{u,be,s}N(x[ATTR])` in tc/*.c (231) with every `nla_put_{u,be,s}N(skb, ATTR` in linux v7.4-rc4 net/sched/*.c (269) on the attribute name, listing width mismatches

| Site | Verdict | How checked |
|---|---|---|
| tc/m_ct.c:483, 484 | this patch (the only non-struct, non-char pointer read of an attribute in tc/m_*.c) | - |
| tc/q_gred.c TCA_GRED_VQ_STAT_BYTES (u32 getter, kernel u64) | same bug, fixed by tc-aqm Q70 | the join's only real mismatch |
| tc/q_cake.c TCA_CAKE_STATS_* (32 and 64) | not a mismatch: macro-pasted names, the join cannot tell them apart | by reading |
| tc/q_mqprio.c:358, 367 (`__u16 *`), tc/q_cake.c:495, 628 (`__s32 *`) | widths match the kernel | by reading |
| tc/em_nbyte.c:105, tc/f_flower.c:995 (`__u8 *`) | byte pointers into a byte string | by reading |
| 11 getters with no nla_put_N in net/sched (ife metadata, TCA_CT_ACTION, TCA_IFE_TYPE, TCA_SKBEDIT_FLAGS, TCA_PRIO_MQ, netem 64-bit, ...) | cannot tell from the join (the kernel uses nla_put() or another file); not checked one by one | - |
| flower keys (written with fl_dump_key_val(), raw nla_put) | cannot tell: outside what the join sees | - |

Result: none (search limited to tc and net/sched; ip/ and the genetlink families were not joined)

Unsent.
