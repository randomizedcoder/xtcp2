# FL11: enc_opts trusts the mask nest: NULL read, uninitialised and overflowed heap

Write-up: [iproute2-tc-flower.md](../../../iproute2-tc-flower.md), FL11.

## The bug

`flower_print_enc_opts()` parses the mask attribute without testing it, fills
`msk` only if the mask holds the key's kind, sizes `msk` from the key, and
`flower_print_enc_parts()` prints a missing mask token with `%s`.

Fix: return when the mask is missing or larger than the key; start `key` and
`msk` as empty strings; print a NULL mask token as `""`. +6/-2.
`Fixes: 56155d4df86d` (2018).

## Status (2026-11-27, `origin/main` `35033e47`)

Patch: `0001-tc-flower-do-not-trust-the-shape-of-the-enc_opts-mas.patch`.

- [x] Stock, `tc monitor file` with a hand-built RTM_NEWTFILTER record (plain and ASan/UBSan builds):
      no mask: SEGV at f_flower.c:2853; mask of another kind: heap over-read
      (ASan; the plain build happened to print an empty mask); fewer mask
      options: `.../(null)`; mask larger than key: heap overflow WRITE (ASan);
      empty key nest: garbage bytes printed.
- [x] Patched: no crash or ASan report in any of these. No mask or a larger
      mask prints no enc_opts line; other kind prints `0102:80:11223344/`;
      fewer options prints `...,0103:81:55667788/`.
- [x] A well-formed crafted geneve pair prints as stock. Regression: a live dump (text, `-j`, `-j -p`) of 12 flower filters (gtp, pfcp, geneve, vxlan, erspan, ip_flags, ct, mpls, icmp, port range, hw_tc) in `unshare -rn`: identical.
- [x] checkpatch: clean. No compiler warnings.
- [ ] Not covered here: NULL reads inside the vxlan/erspan/gtp/pfcp printers
      when their inner attribute is absent. FL10 now covers them (2026-11-28).

## Assessment

- Size: S (the "mask larger than key" overflow is not in the write-up; found
  while testing. Dropping the line when the mask is absent is a choice).
- Repro: crafted message (the kernel always dumps a same-size mask, K3).
- Output change: none for kernel dumps.
- Related: FL10 (based on this), FL1, FL2.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: a key/mask pair of nests where the mask is parsed without a NULL test and assumed to have the key's kind,
count and size (and a `strsep()` token printed with `%s` when it may be NULL).
Search: `git grep -n 'parse_rtattr_nested(' origin/main -- 'tc/f_*.c'`; `git grep -n 'strsep(' origin/main`;
`git grep -n -E '(RTA_DATA|RTA_PAYLOAD|rta_getattr_[a-z0-9]+|parse_rtattr_nested)\([^;]*(mask|msk|MASK)' origin/main`.

| Site | Verdict | How checked |
|---|---|---|
| tc/f_flower.c:2853 | SAME BUG: this patch | ran |
| tc/m_tunnel_key.c:662, ip/iproute_lwtunnel.c:697 (option nests) | different semantics: no mask nest, and the caller tests the attribute | by reading |
| the other `parse_rtattr_nested()` in tc/f_*.c (9) | already guarded (`opt` is tested first) | by reading |
| other `strsep()` users (ip/iproute_lwtunnel.c, ip/iptunnel.c, tc/em_ipset.c, flower's parsers) | different semantics (parsing argv, token tested) | by reading |
| vxlan/erspan/gtp/pfcp printers called from here (inner attribute absent) | SAME family, now fixed by FL10 (widened 2026-11-28) | ran, see FL10 |

Result: none.

Unsent.
