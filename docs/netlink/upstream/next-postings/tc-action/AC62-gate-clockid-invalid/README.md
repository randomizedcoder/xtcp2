# AC62: gate prints `clockid invalid` for both an unknown and a missing CLOCKID

Write-up: [iproute2-tc-action.md](../../../iproute2-tc-action.md), AC62.

## The bug

`clockid` starts as `CLOCKID_INVALID` and `get_clock_name()` returns `invalid` for anything outside
its four names. Crafted: no CLOCKID and CLOCKID 99 both print `clockid invalid`. The kernel always
puts CLOCKID.

## No patch

No wrong read, and the kernel never sends either case. Direction, if wanted: print the number for
an unknown clockid and nothing for a missing one.

## Status (2026-11-27, origin/main 35033e47)

- [x] Crafted records via `tc monitor file`: both print `clockid invalid`, rc 0.
- [ ] Nothing patched.

## Assessment

- Size: needs discussion
- Repro: crafted message
- Output change: text and JSON, if changed
- Related: AC59-AC61 (same function).

Unsent.
