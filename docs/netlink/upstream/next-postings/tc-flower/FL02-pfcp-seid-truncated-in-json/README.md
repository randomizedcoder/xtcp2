# FL2: the 64-bit pfcp seid is cut to 32 bits in JSON

**Superseded 2026-12-11:** rebased onto iproute2-next `4ee530ba` with a short message and a test in [series 16](../../series-16-tc-filter-block-get-pfcp/). The patch file here is the old one.

Write-up: [iproute2-tc-flower.md](../../../iproute2-tc-flower.md), FL2.

## The bug

`flower_print_pfcp_opts()` passes the 64-bit seid to `print_uint()`, which
takes an `unsigned int`. seid `0x123456789` prints as `"seid":591751049`
(0x23456789) and its mask `0xffffffffff` as `4294967295`. Text is right.

Fix: `print_u64()`. +1/-1. `Fixes: 976dca372e4c` (2024, so its author is
on Cc).

## Status (2026-11-27, `origin/main` `35033e47`)

Patch: `0001-tc-flower-print-the-whole-pfcp-seid-in-JSON.patch`.

- [x] Stock (`unshare -rn`, `dev lo`): the message's commands as written;
      `"seid":591751049` and `"seid":4294967295`, rc 0.
- [x] Patched (plain and ASan): `"seid":4886718345` and
      `"seid":1099511627775`, rc 0. Text `pfcp_opts 01:123456789/ff:ffffffffff`
      unchanged.
- [x] Regression: a live dump (text, `-j`, `-j -p`) of 12 flower filters (gtp, pfcp, geneve, vxlan, erspan, ip_flags, ct, mpls, icmp, port range, hw_tc) in `unshare -rn`: identical to stock except the two seid values.
- [x] checkpatch: clean. No compiler warnings.

## Assessment

- Size: XS obvious.
- Repro: command.
- Output change: JSON (a wrong value becomes right; values below 2^32 are
  unchanged).
- Related: FL1 (previous function), FL18 (the text form of the same value).

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: a 64-bit value passed to `print_uint()`/`print_int()`/`print_hex()`, whose value parameter is 32 bits.
Search: every .c file of `origin/main` compiled with `gcc -fsyntax-only -Wconversion` (251 files; two generated lex/yacc
files did not compile), then all "conversion from <64-bit type> to int/unsigned int" warnings (911) filtered to those
within three lines of a `print_` call (25), each read. A text grep cannot see the argument's type.

| Site | Verdict | How checked |
|---|---|---|
| tc/f_flower.c:2798 (`seid`) | SAME BUG: this patch | ran |
| tc/tc_util.c:670,674,678,682 (`print_tm`, `tm->x / hz`) | different semantics: u64 jiffies divided to seconds, fits 32 bits for 136 years; already F24 / AC13 (dropped) | by reading |
| devlink/devlink.c:9089,9095,9098 (`occ`, `size_min`, `size_gran`) | SAME BUG, other tool | by reading; already #1 in iproute2-devlink-print-widths.md |
| devlink/devlink.c:8814 (dpipe entry `counter`, u64 with `%u`) | SAME BUG, other tool | by reading |
| devlink/devlink.c:3181 (region chunk `address`, JSON only) | SAME BUG, other tool | by reading |
| devlink/devlink.c:4288 (`index` from `mnl_attr_get_uint`) | cannot tell: the attribute is variable width; whether an index above 2^32 exists was not checked | by reading |
| rdma/utils.c:850,867 (driver s64/u64 through `print_int`) | SAME BUG, other tool | by reading; already P13 in iproute2-print-json-bugs.md |
| rdma/res.c:226 (`print_key`: u64 through `print_hex` with a `PRIx64` format) | SAME BUG, other tool, and the format is wider than the argument | by reading |
| dcb/dcb.c:338,349,360,377 (`size_t i` with `%zd`) | different semantics (loop index; a format mismatch, not a truncation) | by reading |
| bridge/link.c:81, ip/iproute.c:607, misc/ss.c:1361,3119, tc/tc_class.c:262, tc/f_flower.c:2644, tc/m_ct.c:467 | not this pattern (filter noise: the narrowing is in another call) | by reading |

Result: none in tc or ip beyond this site. follow-up (not in tc, not widened): devlink/devlink.c:8814, :3181, :9089/:9095/:9098;
rdma/utils.c:850/:867; rdma/res.c:226. devlink and rdma are not in the stock builds, so none of these was run.

Unsent.
