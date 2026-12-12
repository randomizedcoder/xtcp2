# MO7: qdisc, filter and action each decide "replaced" differently

Write-up: [iproute2-tc-monitor.md](../../../iproute2-tc-monitor.md), MO7 (and K22).

## The bug

- qdisc: CREATE and REPLACE (never true, MO6);
- filter and chain: CREATE and not EXCL;
- action: REPLACE.

Filter events carry the request's flags, so the word reports which tc
command was typed, not what happened.

## Status (2026-11-27, origin/main 35033e47)

- [x] Stock, live, basic filter on a prio qdisc:
      `filter add` prints `added filter ...`;
      `filter change` prints `filter ...` with no word, though it changed the
      filter (flowid 1:1 to 1:2);
      `filter replace` of an existing filter prints `replaced filter ...`;
      `filter replace` at a new pref, which creates a filter, also prints
      `replaced filter ...`.
- [ ] Not run: action events (the test namespace may not create actions;
      `tc actions add` gives EPERM there). The action rule is from the source.

## No patch

No small safe fix. A consistent rule needs a decision on what the words mean
(the request's flags, or what the kernel did), and for a `change` (flags 0)
there is no word today at all. Since tc only sees the copied request flags,
"what happened" needs the kernel to say so; aligning the three tests in tc
alone would change `replaced`/`added` in text and JSON for existing users
without making them more accurate.

## Assessment

- Size: needs discussion
- Repro: command
- Output change: text and JSON, if anything is changed
- Related: MO6, K22

Unsent.
