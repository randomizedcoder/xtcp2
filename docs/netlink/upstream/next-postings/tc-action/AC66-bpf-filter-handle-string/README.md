# AC66: bpf filter handle is the JSON string `"0x1"`; classid is keyed `"flowid"`

Write-up: [iproute2-tc-action.md](../../../iproute2-tc-action.md), AC66.

## The bug

f_bpf.c prints the handle with `print_0xhex` (`"handle":"0x1"`), where matchall prints a number
(`"handle":1`). Both key the classid `"flowid"`. Confirmed live with both filters on one device.

## No patch

A JSON type change. Filters disagree among themselves: matchall and flower print a number, basic, flow and
cgroup a hex string, so there is no single right answer for bpf alone. Direction: decide once for all classifiers; text
(`handle 0x1`) should stay.

## Status (2026-11-27, origin/main 35033e47)

- [x] Stock `-j filter show` recorded for bpf and matchall.
- [ ] Nothing patched.

## Assessment

- Size: needs discussion
- Repro: command
- Output change: JSON (scripts could notice), if changed
- Related: AC71; the filter write-up (iproute2-tc-filter.md) for the other classifiers' handles.

Unsent.
