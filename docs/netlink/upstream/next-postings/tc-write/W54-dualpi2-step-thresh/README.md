# W54: dualpi2 `step_thresh`: bare number is time, 0 is not sent, stale errno

Write-up: [iproute2-tc-write.md](../../../iproute2-tc-write.md), W54.

## The bug

tc/q_dualpi2.c:220-233 tries get_time() first, so `step_thresh 10` is 10 us
and only `10p` is packets. At :358 the attribute is sent only if
`step_thresh` is nonzero, so `step_thresh 0` and `0p` install the kernel
default (1ms). get_packets() (:96-121) tests `errno == ERANGE` after strtoul
without clearing errno first; the following `res > 0xFFFFFFFF` check makes
that harmless on LP64, so no wrong result was found.

## No patch

The bare-number-is-time rule is documented (`step_thresh TIME|PACKETS`) and
matches the kernel's unit split, so it is not a bug. `0` not being sent is
W51's class and needs the same decision (a `step_set` flag would send 0, and
the kernel would accept a 0 threshold, a behaviour change). The errno nit can
ride along with any change to get_packets() (`errno = 0;` before strtoul).

Direction, if wanted: track `step_set` and send the attribute whenever the
word was given; add `errno = 0;` in get_packets().

## Status (2026-11-28, origin/main 35033e47)

- [x] Stock (`unshare -rn`, dummy d0), all rc 0: `step_thresh 10` reads back
      `step_thresh 10us`; `10p` reads back `step_thresh 10p`; `0` and `0p`
      read back `step_thresh 1ms` (the default).
- [ ] errno: by reading only; no input found where it changes the result.
- [ ] No patch.

## Assessment

- Size: XS, needs discussion
- Repro: command
- Output change: none
- Related: W51 (sibling table there), W47

Unsent.

## Sibling check (2026-11-28, origin/main 35033e47)

Zero-means-unset: see [W51](../W51-cake-zero-not-sent/). Stale errno:
`git grep -n -B3 'errno == ERANGE' -- tc lib` for a strto* without a
preceding `errno = 0`.

| Site | Verdict | How checked |
|---|---|---|
| tc/q_dualpi2.c:115 get_packets() | the lead; masked by the u32 check | by reading |

Result: no new sites checked beyond the lead (the wider errno grep was not
walked site by site).
