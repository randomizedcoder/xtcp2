# Q80: cake's JSON `"ack-filter"` is a hyphenated string among underscore bools

Write-up: [iproute2-tc-aqm.md](../../../iproute2-tc-aqm.md), Q80.

## The bug

`cake_print_opt()` (tc/q_cake.c:539-545) prints
`"ack-filter":"disabled"|"enabled"|"aggressive"`, next to `"nat":false`,
`"wash":false`, `"split_gso":true`. Confirmed live on origin/main:
`..."ingress":false,"ack-filter":"disabled","split_gso":true,...`.

## No patch

This is a naming and type choice, not a wrong value: the key has three
states, so a string is defensible, and the key has been in releases since
2018 (714444c0cb26). Renaming it to `ack_filter` or changing the type
breaks any script that reads it.

Proposed direction, if raised at all: ask the maintainers whether an
additional `ack_filter` key is wanted; do not rename the existing one.

## Status (2026-11-27, origin/main 35033e47)

- [x] Live `tc -j qdisc show` of `cake` and `cake ... ack-filter`
      (stock build) shows the key as described.
- [ ] Nothing else run; no patch, no checkpatch.

## Assessment

- Size: needs discussion
- Repro: command (`tc -j qdisc show` on any cake qdisc)
- Output change: JSON (scripts could notice), if anything were changed
- Related: Q81 (same function), Q83 (same class in dualpi2).

Unsent.
