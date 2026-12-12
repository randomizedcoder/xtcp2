# AC53: ife reads a metadata value as u32/u16 whatever its length

Write-up: [iproute2-tc-action.md](../../../iproute2-tc-action.md), AC53.

## The bug

`print_ife()` reads SKBMARK and PRIO with `rta_getattr_u32()` and TCINDEX with `_u16()` whenever the
length is not 0. A shorter value is read with its padding. (It stays inside the padded attribute, so
this is a wrong value, not an out-of-bounds read.) The kernel puts a full value or none.

Fix: read only when `len >= sizeof(value)`; print `allow` only for length 0. +6/-6.
`Fixes: d3e511223fc5` (2016).

## Status (2026-11-27, origin/main 35033e47)

Patch: `0001-tc-ife-check-a-metadata-value-s-length-before-readin.patch`.

- [x] Crafted record via `tc monitor file` (1-byte mark and tcindex, 2-byte prio, non-zero padding).
      Stock: `use mark 3434850823 use tcindex 43529 use prio 4007461377`. Patched (ASan): nothing printed for them.
- [x] Regression: full-size and empty values print as before (crafted and live).
- [x] Regression: live readbacks of all six kinds, text and `-j`, identical to stock.
- [x] checkpatch: clean. Builds with no new warnings.

## Assessment

- Size: S
- Repro: crafted message
- Output change: none for anything the kernel sends
- Related: AC52, AC51 (same function). Not addressed: JSON `"mark"` is a number or the string `"allow"`; a typed
  fix needs a new key and a decision.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: an attribute's length used only as a present/absent flag, then read at full width

Search: `git grep -n -E 'len = RTA_PAYLOAD|!RTA_PAYLOAD\(|RTA_PAYLOAD\([^;]*\) *(> *0|!= *0|== *0)|if \(RTA_PAYLOAD\([^<>=]*\)\) *\{?$' origin/main -- ':!include/uapi'` (44 lines, read by hand)

| Site | Verdict | How checked |
|---|---|---|
| tc/m_ife.c:258, 269, 281 | this patch (all three) | - |
| tc/m_ct.c:382, tc/m_tunnel_key.c:485 (`len == 4` / `len == 16`) | already guarded | by reading |
| ip/ipl2tp.c:371, 375; ip/iplink.c:253; ip/iplink_macvlan.c:286; misc/ss.c:2978-4239 | different semantics: the length is the value's size or is bounded before use | by reading (ss.c only skimmed) |
| getters with no length check at all (1124 `rta_getattr_*` calls against 212 lines that compare an `RTA_PAYLOAD`) | tree-wide idiom | counts only |

Result: none for this form ("allow" vs "use" by length is ife's alone). The general unchecked-width read is tree-wide: separate cleanup

Unsent.
