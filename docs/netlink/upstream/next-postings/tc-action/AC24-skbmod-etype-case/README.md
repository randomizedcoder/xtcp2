# AC24: skbmod etype is `0xBEEF` in text and `"0xbeef"` in JSON

Write-up: [iproute2-tc-action.md](../../../iproute2-tc-action.md), AC24.

## The bug

`print_0xhex(PRINT_ANY, "etype", "set etype 0x%X ", ...)`: `print_0xhex` takes an `unsigned long long` and
passes it to the caller's format, here `%X` (an `unsigned int` conversion), and formats JSON itself with `%#llx`.

## No patch

The case difference is taste, and the text form is pinned by the kernel selftests (`skbmod pipe set etype
0xFEFE`, tdc skbmod.json). The format/argument mismatch is not specific to skbmod: 24 `print_0xhex` calls in
tc, ip and bridge pass a non-`ll` format. Direction: one tree-wide patch (fix the formats, or have
`print_color_0xhex` take the width), not a skbmod one.

## Status (2026-11-27, `origin/main` `35033e47`)

- Stock: `set etype 0xBEEF`, `"etype":"0xbeef"`. grep count of non-`ll` `print_0xhex` formats: 24.

## Assessment

- Size: needs discussion
- Repro: command
- Output change: none if only the format is fixed
- Related: AC25, AC26, AC31.

Unsent.
