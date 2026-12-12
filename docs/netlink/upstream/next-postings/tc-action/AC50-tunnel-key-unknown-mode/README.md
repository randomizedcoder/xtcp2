# AC50: a tunnel_key t_action other than set or unset prints no mode

Write-up: [iproute2-tc-action.md](../../../iproute2-tc-action.md), AC50.

## The bug

The `switch (parm->t_action)` has no default, so a crafted t_action 9 prints
`action order 1: tunnel_key  pipe`. The kernel only accepts set (1) and release (2).

## No patch

Nothing is read out of bounds; the question is only what to print for a value the kernel never
sends. Direction: a `default:` that prints the number (`mode unknown(9)`), if anything.

## Status (2026-11-27, origin/main 35033e47)

- [x] Crafted record via `tc monitor file`: stock prints `tunnel_key  pipe`, rc 0.
- [ ] Nothing patched.

## Assessment

- Size: needs discussion
- Repro: crafted message
- Output change: text and JSON, if changed
- Related: AC68 (same lines).

Unsent.
