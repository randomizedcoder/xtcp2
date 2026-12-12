# Q87: red flags: JSON always has four bools, text shows only the set ones

Write-up: [iproute2-tc-aqm.md](../../../iproute2-tc-aqm.md), Q87.

## The bug

`tc_red_print_flags()` (tc/tc_red.c:98-119) prints `ecn`, `harddrop`,
`adaptive`, `nodrop` as words in text only when set, and as four bools in
JSON always. red, choke, gred and sfq share it. Confirmed live: `red ...
ecn` prints `ecn ` in text and `"ecn":true,"harddrop":false,
"adaptive":false,"nodrop":false` in JSON.

## No patch

I do not think this is a defect. The code is written this way on purpose
(each flag has an explicit `else print_bool(PRINT_ANY, key, NULL, false)`),
JSON bools that are always present are easier for scripts, and text that
omits unset flags matches what the user typed. Changing either side would
alter long-standing output for no gain.

Proposed direction: drop this from the send queue.

## Status (2026-11-27, origin/main 35033e47)

- [x] Live `tc qdisc show` / `tc -j qdisc show` of red (with and without
      `ecn`), choke and gred (stock build) match the description.
- [ ] Nothing else run; no patch, no checkpatch.

## Assessment

- Size: needs discussion (suggest: not a bug)
- Repro: command
- Output change: text or JSON, if anything were changed
- Related: none.

Unsent.
