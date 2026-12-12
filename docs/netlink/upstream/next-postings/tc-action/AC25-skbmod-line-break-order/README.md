# AC25: skbmod breaks the line after etype only, leaving a line with just a tab

Write-up: [iproute2-tc-action.md](../../../iproute2-tc-action.md), AC25.

## The bug

`if (has_optional) print "%s\t "` runs after etype and before dmac and smac set `has_optional`, so the break
is printed only for an etype, and an etype-only action prints an empty `\t ` line.

## No patch

Where the break belongs is a layout choice (after all three, before them, or not at all), and it moves
text that readers match; the selftests use `\s+` around it, so they would survive. Direction: drop the
break and `has_optional` altogether, since the next `print_nl()` already ends the line.

## Status (2026-11-27, `origin/main` `35033e47`)

- Stock: `action order 0: skbmod pipe set etype 0xBEEF ` / `\t ` / `\t index 16 ref 1 bind 1`.
- No patch was built.

## Assessment

- Size: needs discussion
- Repro: command
- Output change: text
- Related: AC24, AC26.

Unsent.
