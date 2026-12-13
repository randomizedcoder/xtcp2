# AC55: a long ct label writes past a 256-byte stack buffer; a label with no mask is a NULL read

Write-up: [iproute2-tc-action.md](../../../iproute2-tc-action.md), AC55.

## The bug

`ct_print_labels()` (tc/m_ct.c) hex-prints the label and then the mask into
`char out[256]`, taking the label's length for both, and never tests
`mask_attr`. A 64-byte label and mask need 258 bytes: the final `*p = '\0'`
lands at `out[257]`. A label without a mask is `RTA_DATA(NULL)`.
The kernel caps both at 16 bytes and dumps them together, so only a crafted
message reaches it.

Fix: return unless the mask is present, the label is at most 16 bytes and the
mask is at least as long. +4/-1. `Fixes: c8a494314c40` (2019).

## Status (2026-11-27, origin/main 35033e47)

Patch: `0001-tc-ct-check-the-label-and-mask-lengths-before-printin.patch`.

- [x] Crafted RTM_NEWACTION records replayed with `tc monitor file`.
      Stock ASan, 64-byte label+mask: `stack-buffer-overflow ... WRITE of size 1`
      in `ct_print_labels m_ct.c:470`. Stock, 16-byte label and no mask: SEGV
      at m_ct.c:461 (plain build rc 139).
- [x] Patched ASan: both print `ct pipe` with no label, rc 0, no report. A
      16-byte label with a 4-byte mask (stock printed stale bytes as mask) is
      skipped too.
- [x] Regression: 16-byte label with full mask and with `.../ff..00` mask
      print as before (crafted and live `ct commit label A/M` on a matchall
      filter; act_ct loaded here).
- [x] checkpatch: clean.

## Assessment

- Size: S
- Repro: crafted message
- Output change: none for anything the kernel sends
- Related: AC54, AC56 (other ct readers, separate functions). f_flower's
  ct_label printer was not looked at.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: an attribute's length trusted when formatting it into a fixed stack buffer, and a mask attribute used with no presence test

Search: `git grep -n 'hexstring_n2a(' origin/main -- ':!include/uapi'` (9 callers); `git grep -n -E 'memcpy\([^,]+, RTA_DATA' origin/main -- ':!include'` (41 lines)

| Site | Verdict | How checked |
|---|---|---|
| tc/m_ct.c:453, 466 | this patch | - |
| tc/f_flower.c:2630, 2643 (flower_print_ct_label, a copy) | same bug, fixed by tc-flower FL12 with the same shape | FL12 patch read |
| tc/m_tunnel_key.c:576, tc/f_flower.c:2691, ip/iproute_lwtunnel.c:622 (geneve DATA) | different: the buffer is a VLA sized from the whole option list | by reading |
| lib/json_print.c:189, lib/bpf_legacy.c:2845 | already guarded (caller's buffer and length) | by reading |
| ip/ipioam6.c:91-92 (`__u8 data[IOAM6_MAX_SCHEMA_DATA_LEN]`), 121-122 (`data[IOAM6_TRACE_DATA_SIZE_MAX]`) | SAME BUG: `memcpy(data, RTA_DATA(attr), RTA_PAYLOAD(attr))` with no bound and no presence test | by reading |
| ip/ipseg6.c:61-71 (SECRETLEN, ALGID, SECRET) | related: no presence test, and the copy length comes from SECRETLEN (capped at 63), not from SECRET's payload | by reading |
| the other memcpy() lines (tc_util.c stats, q_fq, q_netem, ip/iproute.c, misc/ss.c, ...) | already guarded (MIN with the struct size) or fixed-size copies; not all read | skimmed |

Result: follow-up: ip/ipioam6.c:91-92, 121-122 and ip/ipseg6.c:61-71 (another tool, generic netlink replies)

Unsent.
