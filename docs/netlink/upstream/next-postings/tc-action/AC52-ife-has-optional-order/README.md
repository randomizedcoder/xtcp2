# AC52: ife tests `has_optional` before DMAC and SMAC set it

Write-up: [iproute2-tc-action.md](../../../iproute2-tc-action.md), AC52.

## The bug

`print_ife()` sets `has_optional` for TYPE, prints the `_SL_\t` break if it is set, and only then sets it
for DMAC and SMAC, where nothing reads it. A crafted action with DMAC and no TYPE prints no break:
`ife encode action pipe dst 02:00:00:00:00:01`. The kernel always puts TYPE (K15), so live output always breaks.

## No patch

Unreachable with a real kernel, and two fixes are equally small: drop the two dead assignments, or
print the break unconditionally and drop the flag. Direction: the second, since TYPE is always there;
best done with whatever AC25 settles on for skbmod.

## Status (2026-11-27, origin/main 35033e47)

- [x] Crafted record (DMAC only) via `tc monitor file`: no break, rc 0. Live: break always there.
- [ ] Nothing patched.

## Assessment

- Size: needs discussion
- Repro: crafted message
- Output change: none live
- Related: AC25 (skbmod, the same pattern, other half of the write-up).

Unsent.
