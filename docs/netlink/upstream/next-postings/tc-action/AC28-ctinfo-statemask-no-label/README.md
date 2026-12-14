# AC28: ctinfo prints the dscp statemask with no label

Write-up: [iproute2-tc-action.md](../../../iproute2-tc-action.md), AC28.

## The bug

`dscp 0xfc000000 0x01000000`: the second number is the statemask.

## No patch

Not a bug: it mirrors the command line (`ctinfo dscp MASK [STATEMASK]`), so the line can be pasted back,
and the selftests match it (`dscp 0xfc000000 0x01000000`, tdc ctinfo.json). JSON has both keys
(`dscpmask`, `dscpstatemask`). Recorded only.

## Status (2026-11-27, `origin/main` `35033e47`)

- Stock: `index 13 ref 1 bind 1 dscp 0xfc000000 0x01000000`.

## Assessment

- Size: n/a
- Repro: command
- Output change: none
- Related: AC31, AC27.

Unsent.
