# FL16: flower's `get` handle is strict where basic, cgroup and matchall are lax

Write-up: [iproute2-tc-flower.md](../../../iproute2-tc-flower.md), FL16.

## The bug

`flower_parse_opt()` parses the handle with `get_u32()`: `handle 1junk` and
`0x1ffffffff` are `Illegal "handle"`, rc 1. basic, cgroup and matchall use
`strtol(handle, NULL, 0)` and take `1junk` as 1. flower is the correct one.

## Status (2026-11-27, `origin/main` `35033e47`)

- [x] Stock (`unshare -rn`, `dev lo`, clsact): `get ... handle 1junk flower`
      and `... handle 0x1ffffffff flower`: `Illegal "handle"`, rc 1.
      `get ... handle 1junk basic` prints the handle 0x1 filter, rc 0.
- [ ] cgroup and matchall were not run here (a matchall add was refused by
      the kernel in this namespace; not investigated).

## No patch

Nothing to change in flower. The lax side is fixed by the existing unsent
draft [20-tc-filter-handle-check](../../20-tc-filter-handle-check/), which
moves basic, cgroup and matchall to `get_u32()`. That patch still applies to
`origin/main` `35033e47` (`git apply --check`). With it the four kinds agree;
only the message text differs (`Illegal "handle"` vs `Illegal handle "...",
must be numeric.`), which is not worth a patch.

## Assessment

- Size: n/a (covered by posting 20).
- Repro: command.
- Output change: none.
- Related: posting 20 (F5 in iproute2-tc-filter.md).

Unsent.
