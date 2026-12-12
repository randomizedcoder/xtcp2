# FL14: matching flags checks the mask, then reads a NULL key

Write-up: [iproute2-tc-flower.md](../../../iproute2-tc-flower.md), FL14.

## The bug

`flower_print_matching_flags()` returns unless the mask attribute is present
and 4 bytes, then calls `rta_getattr_u32(attr)` on the key with no test.

Fix: add `!attr ||` to the existing test. +1/-1. `Fixes: 22a8f019891c`
(2016; the unchecked read is already in that commit, the later refactor
`08f66c80c094` only moved it).

## Status (2026-11-27, `origin/main` `35033e47`)

Patch: `0001-tc-flower-check-the-matching-flags-key-before-readin.patch`.

- [x] Stock, `tc monitor file` with a hand-built RTM_NEWTFILTER record (plain and ASan/UBSan builds) with KEY_FLAGS_MASK and no KEY_FLAGS: SEGV, NULL read at
      f_flower.c:2463 (ASan); plain build dumps core.
- [x] Patched: the filter prints without an ip_flags line, rc 0, both builds.
- [x] Crafted key + mask prints `ip_flags frag` as stock. Regression: a live dump (text, `-j`, `-j -p`) of 12 flower filters (gtp, pfcp, geneve, vxlan, erspan, ip_flags, ct, mpls, icmp, port range, hw_tc) in `unshare -rn` (includes
      a live `ip_flags frag/nofirstfrag`): identical.
- [x] checkpatch: clean. No compiler warnings.
- [ ] The key's length is still not checked (only its presence).
- [ ] The `Fixes:` line was corrected by hand in the patch file after
      `format-patch` (the diff is untouched; it still applies).

## Assessment

- Size: XS obvious.
- Repro: crafted message (the kernel puts both or neither, K1).
- Output change: none for kernel dumps.
- Related: none.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: of a key/mask (or min/max) attribute pair, one is tested and the other is read.
Search: `git grep -n -E '(RTA_DATA|RTA_PAYLOAD|rta_getattr_[a-z0-9]+)\([^;]*(mask|msk|MASK)' origin/main -- ':!include/uapi'`,
and a read of every two-attribute printer in tc/f_flower.c and of the hits' callers.

| Site | Verdict | How checked |
|---|---|---|
| tc/f_flower.c:2460-2463 | SAME BUG: this patch | ran |
| tc/f_flower.c eth_addr, ip_addr, port, port_range, tcp_flags, ct_state, masked_u8, tc_util.c `print_masked_type` | already guarded (key tested, mask optional or tested) | by reading |
| tc/f_flower.c:2638 ct_label (key tested, mask read) | SAME family: FL12 | ran, see FL12 |
| tc/m_ct.c:457 ct labels; tc/m_ct.c:417 nat (MAX tested, MIN read) | SAME family, already drafted: tc-action AC55, AC54 | by reading |
| ip/ipxfrm.c:636 `xfrm_output_mark_print` | already guarded (both callers test XFRMA_OUTPUT_MARK) | by reading |
| ip/iprule.c, tc/m_skbedit.c:210-217, tc/q_fq_codel.c:212-216 | already guarded | by reading |

Result: none new.

Unsent.
