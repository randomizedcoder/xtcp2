# Q83: dualpi2's JSON keys are hyphenated and differ from its text names

Write-up: [iproute2-tc-aqm.md](../../../iproute2-tc-aqm.md), Q83.

## The bug

`dualpi2_print_opt()` and `dualpi2_print_xstats()` (tc/q_dualpi2.c:404-524)
use keys such as `memory-limit`, `step-thresh-us`, `min-qlen-step`,
`drop-overload`, `c-protection`, `ecn-mask`, `delay-c`, `pkts-in-c`, while
the text says `memlimit %uB`, `coupling_factor` (JSON `coupling`),
`classic_protection` (JSON `c-protection`). The rest of tc uses
underscores. Confirmed live on origin/main.

## No patch

Renaming JSON keys is a design decision with several consistent choices
(underscore everything; match the text names; match the command-line
keywords) and it changes output that scripts parse. dualpi2 only landed in
2025 (0ad8fef32236), so a rename is still cheap, but it needs the author
and maintainers to pick the scheme.

Proposed direction: ask on the list (Cc Chia-Yu Chang) whether the keys
should move to underscores matching the command-line keywords
(`memlimit`, `coupling_factor`, `classic_protection`, ...) before more
users depend on them. One patch for all keys once agreed.

## Status (2026-11-27, origin/main 35033e47)

- [x] Live `tc -s -j qdisc show` of `dualpi2` (stock build) shows the
      hyphenated keys.
- [ ] Nothing else run; no patch, no checkpatch.

## Assessment

- Size: needs discussion
- Repro: command
- Output change: JSON (scripts could notice), if anything were changed
- Related: Q84 (`split-gso`), Q85/Q89 (`ecn-mask` values), Q86.

Unsent.
