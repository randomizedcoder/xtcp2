# FL8: the bad-LSE message says `expecting 0x0 (0x1 & 0x8000)`

Write-up: [iproute2-tc-flower.md](../../../iproute2-tc-flower.md), FL8.

## The bug

`flower_print_mpls_opt_lse()` rejects an LSE attribute without NLA_F_NESTED
and prints the type it expected as `LSE & NLA_F_NESTED`, which is always 0.
The test above it uses `|`.

Fix: `|` in the argument and in the format text. +2/-2.
`Fixes: eb09a15c12fb` (2020).

## Status (2026-11-27, `origin/main` `35033e47`)

Patch: `0001-tc-flower-fix-the-expected-type-in-the-MPLS-LSE-mess.patch`.

- [x] Stock, `tc monitor file` with a hand-built RTM_NEWTFILTER record (plain and ASan/UBSan builds) whose LSE has no nested flag:
      `rta_type 0x1, expecting 0x0 (0x1 & 0x8000)`.
- [x] Patched: `rta_type 0x1, expecting 0x8001 (0x1 | 0x8000)`.
- [x] A well-formed crafted LSE still prints `lse depth 1 label 100`.
      Regression: a live dump (text, `-j`, `-j -p`) of 12 flower filters (gtp, pfcp, geneve, vxlan, erspan, ip_flags, ct, mpls, icmp, port range, hw_tc) in `unshare -rn`: identical to stock.
- [x] checkpatch: clean. No compiler warnings.
- [ ] Not reachable from a kernel dump (K2), so no live repro.

## Assessment

- Size: XS obvious.
- Repro: crafted message.
- Output change: text, on stderr only, in a message the kernel never triggers.
- Related: FL9 (the `!!!Deficit` message a few lines below, no patch).

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: `TYPE & NLA_F_NESTED` where `TYPE | NLA_F_NESTED` is meant.
Search: `git grep -n -E '[&|] *NLA_F_NESTED|NLA_F_NESTED *[&|]' origin/main -- ':!include/uapi'`;
`git grep -n -i 'expecting\|expected 0x' origin/main -- ':!include/uapi' ':!man' ':!testsuite'`.

| Site | Verdict | How checked |
|---|---|---|
| tc/f_flower.c:2966 | SAME BUG: this patch | ran |
| tc/f_flower.c:3002, 3032, bridge/link.c:109 (`rta_type & NLA_F_NESTED`) | different semantics (a correct test of the flag) | by reading |
| all other hits (`X \| NLA_F_NESTED` when building or matching a type) | correct | by reading |
| misc/ss.c:3418, 3603, tc/m_mirred.c:144 ("expecting" messages) | different (the printed values are right) | by reading |

Result: none.

Unsent.
