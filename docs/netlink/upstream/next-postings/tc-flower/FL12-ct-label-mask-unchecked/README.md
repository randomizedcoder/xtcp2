# FL12: ct_label reads a mask it never checked

Write-up: [iproute2-tc-flower.md](../../../iproute2-tc-flower.md), FL12.

## The bug

`flower_print_ct_label()` does `RTA_DATA(mask_attr)` with no NULL test, reads
the key's length from the mask, and advances `p` by twice the key length past
`out[128]` when the key is longer than 31 bytes.

Fix: return unless the mask is present and at least as long as the key, and
`data_len * 4 + 2` fits in `out`. +4/-1. `Fixes: 2fffb1c03056` (2019).

## Status (2026-11-27, `origin/main` `35033e47`)

Patch: `0001-tc-flower-check-the-ct_label-attributes-before-readi.patch`.

- [x] Stock, `tc monitor file` with a hand-built RTM_NEWTFILTER record (plain and ASan/UBSan builds): label with no mask: SEGV at f_flower.c:2638; 4-byte mask
      under a 16-byte label: prints `/ffffffff080016000800000000000000` (the
      next attributes); 80-byte label: UBSan out-of-bounds stores at :2642/:2647.
- [x] Patched: none of the three prints a ct_label line; no crash or report.
      A 31-byte label and mask (the largest that fits) still prints in full.
- [x] A 16-byte crafted pair prints as stock. Regression: a live dump (text, `-j`, `-j -p`) of 12 flower filters (gtp, pfcp, geneve, vxlan, erspan, ip_flags, ct, mpls, icmp, port range, hw_tc) in `unshare -rn` (includes a live
      `ct_label .../...`): identical.
- [x] checkpatch: only "Unknown commit id" for the `Fixes:` tag.

## Assessment

- Size: S (the long-label overflow is not in the write-up; found while
  testing. Dropping the line rather than printing the key alone follows
  `flower_print_matching_flags`, but is a choice).
- Repro: crafted message (the kernel puts 16 + 16 bytes, K1).
- Output change: none for kernel dumps.
- Related: FL13 (the function above).

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: a mask attribute read without a NULL test and with the key's length; hex written into a fixed buffer.
Search: `git grep -n -E '(RTA_DATA|RTA_PAYLOAD|rta_getattr_[a-z0-9]+)\([^;]*(mask|msk|MASK)' origin/main -- ':!include/uapi'`;
`git grep -n 'hexstring_n2a(' origin/main`.

| Site | Verdict | How checked |
|---|---|---|
| tc/f_flower.c:2638-2644 | SAME BUG: this patch | ran |
| tc/m_ct.c:453-467 `ct_print_labels` (a copy of this function, `out[256]`) | SAME BUG, already drafted: tc-action AC55 | by reading |
| tc/tc_util.c:883 `print_masked_type` | already guarded (`mask_attr ? ... : type_max`) | by reading |
| ip/iprule.c (10 mask reads), ip/ipxfrm.c:640, tc/f_flow.c:313, tc/f_fw.c:131, tc/m_skbedit.c:216, tc/m_ctinfo.c:205-225, tc/q_fq.c:392, tc/q_fq_codel.c:215, tc/q_dualpi2.c:475, ip/iplink_bridge*.c | already guarded (`if (tb[X])`) | by reading |
| other `hexstring_n2a()` callers (flower/tunnel_key/lwtunnel geneve data, lib/json_print.c:189, lib/bpf_legacy.c:2845) | already guarded (buffer sized from the input) | by reading |

Result: none new (the one sibling is AC55).

Unsent.
