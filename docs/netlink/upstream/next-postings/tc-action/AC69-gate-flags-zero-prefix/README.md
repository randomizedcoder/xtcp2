# AC69: gate `flags %#x` of 0 is `flags 0` and `"flags":"0"`

Write-up: [iproute2-tc-action.md](../../../iproute2-tc-action.md), AC69.

## The bug

`print_0xhex(PRINT_ANY, "flags", "\tflags %#x", flags)`: `%#x` adds no prefix to 0, and the JSON
side is print_0xhex's own `%#llx` (lib/json_print.c:271), with the same result. Confirmed live.

## No patch

The text half could be `"\tflags 0x%x"`, but the JSON half is in the library and shared by every
`print_0xhex` caller (ife's `"type":"0"`, ctinfo). Fixing only gate's text would leave text and JSON
disagreeing. Direction: make `print_color_0xhex` format JSON as `0x%llx` once, with AC31, then fix
the text formats that use `%#x`.

## Status (2026-11-27, origin/main 35033e47)

- [x] Stock output recorded live (text and `-j`).
- [ ] Nothing patched.

## Assessment

- Size: needs discussion
- Repro: command
- Output change: text and JSON, if changed
- Related: AC31 (ctinfo, the same pattern, other half of the write-up); AC51 (ife text, patched).

Unsent.
