# AC35: double spaces by kind: `vlan  pop`, `mpls  pop`, `:  police`, `skbedit  priority`

Write-up: [iproute2-tc-action.md](../../../iproute2-tc-action.md), AC35.

## The bug

Each printer ends its kind with a space and starts the next field with one.

## No patch

Layout only, and existing readers match it: the kernel selftests have 31 patterns with `:  police 0x` and 4
with `skbedit  priority` (tdc, v7.4-rc4). Removing the spaces breaks those until tdc is changed in step.
Direction: leave it, or fix all kinds in one series coordinated with tdc.

## Status (2026-11-27, `origin/main` `35033e47`)

- Stock: `vlan  pop pipe`, `mpls  pop protocol ip pipe`, `action order 0:  police 0x2 ...`, `skbedit  priority 1:2 pipe`.
- tdc grep counts as above.

## Assessment

- Size: needs discussion
- Repro: command
- Output change: text
- Related: AC23, AC29, AC20. (The AC39-AC71 half has AC68, the same pattern in tunnel_key.)

Unsent.
