# AC57: `ct nat` with neither src nor dst prints `"nat":""`

Write-up: [iproute2-tc-action.md](../../../iproute2-tc-action.md), AC57.

## The bug

`ct_print_nat()` ends with `print_string(PRINT_ANY, "nat", " nat", "")` when nothing was
formatted. Confirmed live (`action ct nat`): text ` nat`, JSON `"nat":""`. The whole nat description
is one JSON string (`"nat":"src addr 10.0.0.1-10.0.0.9 port 1000-2000"`).

## No patch

An empty string is valid JSON and says "nat, no range" unambiguously; the real oddity is that the
range is free text inside a string. Direction: if touched, give nat an object (`{"type":"src",
"addr_min":...}`) under a new key and keep `"nat"` as is.

## Status (2026-11-27, origin/main 35033e47)

- [x] Stock output recorded live.
- [ ] Nothing patched.

## Assessment

- Size: needs discussion
- Repro: command
- Output change: JSON (scripts could notice), if changed
- Related: AC54 (same function, patched).

Unsent.
