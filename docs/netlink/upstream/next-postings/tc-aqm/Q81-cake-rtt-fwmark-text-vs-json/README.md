# Q81: cake prints `rtt` and `fwmark` always in JSON, in text only when nonzero

Write-up: [iproute2-tc-aqm.md](../../../iproute2-tc-aqm.md), Q81.

## The bug

`cake_print_opt()` (tc/q_cake.c:553-556, 577-579): text prints `rtt` and
`fwmark` only when nonzero; JSON always has `"rtt":N` and
`"fwmark":"0xff"` (a hex string from `print_0xhex`; a zero mark is `"0"`,
not `"0x0"`). Confirmed live: default cake has no `fwmark` in text and
`"fwmark":"0"` in JSON.

## No patch

Text that omits a default while JSON always carries the key is a common
and reasonable pattern in iproute2, so the text/JSON difference is not a
defect by itself. The only odd part is fwmark as a string, and changing a
JSON string to a number is a type change that scripts may depend on
(present since 2019).

Proposed direction: leave as is. If anything, mention the string-typed
fwmark to the maintainers together with Q80.

## Status (2026-11-27, origin/main 35033e47)

- [x] Live `tc qdisc show` and `tc -j qdisc show` of `cake` and
      `cake ... rtt 50ms fwmark 0xff` (stock build) match the description.
- [ ] Nothing else run; no patch, no checkpatch.

## Assessment

- Size: needs discussion
- Repro: command
- Output change: JSON (scripts could notice), if anything were changed
- Related: Q80 (same function).

Unsent.
