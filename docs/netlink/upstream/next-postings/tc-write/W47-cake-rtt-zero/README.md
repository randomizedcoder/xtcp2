# W47: cake `rtt 0` sends no RTT but a TARGET of 1 us

Write-up: [iproute2-tc-write.md](../../../iproute2-tc-write.md), W47.

## The bug

tc/q_cake.c:131-139: `rtt 0` sets interval 0 and forces `target =
interval / 20` up to 1. At :377 TCA_CAKE_RTT is sent only if interval is
nonzero, so the request carries TARGET 1 and no RTT; the kernel keeps its
default interval (100 ms) and the readback shows `rtt 100ms`, the opposite
of what was asked.

## No patch

`rtt 0` has no sensible meaning (the kernel would clamp it anyway), so the
fix is either an error or "0 means default"; today it is a half-applied
mixture. Which one is the maintainer's choice, and an error refuses a
command that currently installs.

Direction, if wanted: refuse `rtt 0` in the parser (`Illegal "rtt"`), or
track `rtt_set` and send both RTT and TARGET when given. Part of the "zero
means unset" class (W51, W54).

## Status (2026-11-28, origin/main 35033e47)

- [x] Stock (`unshare -rn`, dummy d0): `cake rtt 0` rc 0, reads back
      `... rtt 100ms raw overhead 0` (the default).
- [ ] No patch.

## Assessment

- Size: XS, needs discussion
- Repro: command
- Output change: none
- Related: W51, W54, W50 (`rtt`/preset override each other)

Unsent.

## Sibling check (2026-11-28, origin/main 35033e47)

See [W51](../W51-cake-zero-not-sent/) for the zero-means-unset search; the
same table covers `interval`/`target` in cake, codel, fq_codel, pie, fq_pie.

Result: covered there; no new sites specific to `rtt 0`.
