# FL15: u8 fields printed through `print_uint` with `%d`

Write-up: [iproute2-tc-flower.md](../../../iproute2-tc-flower.md), FL15.

## No patch

The write-up marks FL15 dropped: `num_of_vlans`, `vlan_prio` and `cvlan_prio`
are u8 values, promoted and printed with `%d`; every value fits, so text and
JSON are the same as with `%u`. Nothing visible, nothing to fix.

## Status (2026-11-27, `origin/main` `35033e47`)

- [x] By inspection only (f_flower.c:3098 and the two `*_prio` prints).
      Nothing was run.

## Assessment

- Size: n/a.
- Repro: inspection only.
- Output change: none.
- Related: none.

Unsent.
