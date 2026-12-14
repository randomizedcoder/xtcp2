# AC44: `action order 0:  pedit` has two spaces

Write-up: [iproute2-tc-action.md](../../../iproute2-tc-action.md), AC44.

## The bug

`print_string(PRINT_ANY, "kind", " %s ", "pedit")` after the caller's `action order N: `.
Confirmed live. Same pattern as nat (AC23) and police (AC35).

## No patch

The fix is one character, but 21 patterns in the kernel's `tc-tests/actions/pedit.json` match
`action order [0-9]+:  pedit` with both spaces, so it would fail tdc until those are changed too.
Direction: change tdc to `: +pedit` first (or together), then `" %s "` -> `"%s "`.

## Status (2026-11-27, origin/main 35033e47)

- [x] Stock output recorded: `\taction order 0:  pedit action pipe keys 1`.
- [ ] Nothing patched.

## Assessment

- Size: needs discussion
- Repro: command
- Output change: text, if changed
- Related: AC23, AC35 (siblings, other half of the write-up); AC68 (tunnel_key, patched).

Unsent.
