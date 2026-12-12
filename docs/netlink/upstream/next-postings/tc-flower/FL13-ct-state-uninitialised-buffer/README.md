# FL13: ct_state prints stack contents when the mask has no known bit

Write-up: [iproute2-tc-flower.md](../../../iproute2-tc-flower.md), FL13.

## The bug

`flower_print_ct_state()` writes `out` only for mask bits in
`flower_ct_states[]`, then prints it. With none of them set, `SPRINT_BUF(out)`
is never written.

Fix: `out[0] = '\0'` before the loop. +1/-0. `Fixes: 2fffb1c03056` (2019).

## Status (2026-11-27, `origin/main` `35033e47`)

Patch: `0001-tc-flower-start-ct_state-with-an-empty-string.patch`.

- [x] Stock, `tc monitor file` with a hand-built RTM_NEWTFILTER record (plain and ASan/UBSan builds) with mask 0x8000 and with mask 0: the plain build prints
      `ct_state ipv4` (left over from the eth_type line); the ASan build
      happens to print an empty string and reports nothing.
- [x] Patched: `ct_state ` (empty) on both builds.
- [x] Crafted `+trk+est` prints as stock. Regression: a live dump (text, `-j`, `-j -p`) of 12 flower filters (gtp, pfcp, geneve, vxlan, erspan, ip_flags, ct, mpls, icmp, port range, hw_tc) in `unshare -rn` (includes a live
      `ct_state +trk+est`): identical.
- [x] checkpatch: clean. No compiler warnings.
- [ ] Not reachable from the kernel today: its policy admits only the bits in
      tc's table. A new ct flag in the kernel would reach it.

## Assessment

- Size: XS obvious.
- Repro: crafted message.
- Output change: none for kernel dumps.
- Related: FL12 (the function below).

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: a string buffer filled only inside a loop over known flags, then printed.
Search: `git grep -n -E '\+= *s?n?printf\(' origin/main -- ':!include/uapi'` (7 hits);
`git grep -n -E 'str(l|n)?cat\(' origin/main`; `git grep -n 'SPRINT_BUF(out)\|char out\[' origin/main -- 'tc/f_*.c'`.

| Site | Verdict | How checked |
|---|---|---|
| tc/f_flower.c:2606-2609 | SAME BUG: this patch | ran |
| tc/m_ct.c:405-408 `ct_print_nat` | already guarded (`char out[256] = ""`) | by reading |
| tc/f_flower.c:2707-2710, 2820 (enc_opts strings) | same family, fixed by FL11 (`key[0] = msk[0] = 0`) | ran, see FL11 |
| the other eight `out` buffers in tc/f_flower.c | already guarded (written on every path before the print) | by reading |
| rdma/stat.c:83-102, tc/em_meta.c:205-214, tc/tc_class.c:187-286, rdma/res-srq.c:72-136, ip/ipxfrm.c:962-1034 (strcat builders) | already guarded (buffer zeroed or started with a string) | by reading |

Result: none.

Unsent.
