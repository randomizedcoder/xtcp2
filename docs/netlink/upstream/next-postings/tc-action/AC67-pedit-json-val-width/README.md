# AC67: pedit val and mask are `%08x` in text and unpadded in JSON

Write-up: [iproute2-tc-action.md](../../../iproute2-tc-action.md), AC67.

## The bug

`print_hex(PRINT_ANY, "val", " %08x", ...)`: the format only applies to text; JSON goes through
print_hex's own `%x`. Live: text `val 02000000 mask 00000000`, JSON `"val":"2000000","mask":"0"`.

## No patch

Both are the same number; padding the JSON string changes a value scripts may compare as text,
and print_hex has no width argument. Direction: either leave it, or print `val`/`mask` under JSON
with `print_string` of an 8-digit buffer; the maintainers should pick.

## Status (2026-11-27, origin/main 35033e47)

- [x] Stock output recorded live.
- [ ] Nothing patched.

## Assessment

- Size: needs discussion
- Repro: command
- Output change: JSON (scripts could notice), if changed
- Related: AC43; AC31/AC69 (how the lib prints hex in JSON).

Unsent.
