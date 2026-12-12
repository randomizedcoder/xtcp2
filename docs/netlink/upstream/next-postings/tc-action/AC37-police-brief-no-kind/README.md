# AC37: `tc -br actions ls` prints no kind for police, simple and skbmod

Write-up: [iproute2-tc-action.md](../../../iproute2-tc-action.md), AC37.

## The bug

`print_police()` prints `"kind"` with `PRINT_JSON` and returns when there are no options, which is every
action of a terse dump. The text line is `action order 0: \t index 9`; other kinds print their name first.

`print_simple()` and `print_skbmod()` return there before printing anything, so they have the same line.

Fix: print the kind in text before that return in all three. 3 file(s), +9/-3. `Fixes:` ea130da81ee1 (2020, the terse dump) and 0d5cf51e0d6c (2021).

Patch: `0001-tc-police-simple-skbmod-print-the-kind-in-brief-text.patch`.

## Status (2026-11-27, `origin/main` `35033e47`)

- Stock: `tc -br actions ls action police` -> `\taction order 0: \t index 9`; mirred -> `\taction order 0: mirred \t index 9`.
- Patched: `\taction order 0: police \t index 9`; simple and skbmod (2026-11-28) went from `\taction order 0: \t index 11` to `\taction order 0: simple \t index 11` and `... skbmod \t index 16`, plain and ASan.
- Regression: only `-br` text of police, simple and skbmod differs; full text (` police 0x9 rate ...`), `-j` and `filter show` identical.
- The message's example was run as written. checkpatch: clean.

## Assessment

- Size: XS obvious
- Repro: command
- Output change: text (`-br` only)
- Related: AC14, AC35. Conflicts textually with AC22 (it adds the JSON kind on the line above in m_simple.c and m_skbmod.c); each applies alone. gate prints no kind either and fails under `-br`: AC59.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: an action printer prints no kind in text when the dump is terse (`-br`, `arg == NULL`).

Search: the lines up to the `arg == NULL` return of every `print_aopt` in `tc/m_*.c` (19 printers); `tc -br actions ls action K` for 13 kinds.

| Site | Verdict | How checked |
|---|---|---|
| tc/m_simple.c:164 | SAME BUG | ran: `action order 0: \t index 11` |
| tc/m_skbmod.c:168 | SAME BUG | ran: `action order 0: \t index 16` |
| tc/m_gate.c:455 (returns -1 before any print) | SAME BUG, drafted: AC59 | cross-reference |
| the other 15 printers (nat prints ` nat `) | already print the kind first | by reading; ran 13 kinds |

Result: widened (+2 sites: m_simple.c, m_skbmod.c). The widened patch conflicts textually with AC22 (same two functions); each applies alone.

Unsent.
