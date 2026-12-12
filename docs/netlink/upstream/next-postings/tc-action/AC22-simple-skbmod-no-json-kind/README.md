# AC22: simple and skbmod have no `"kind"` in JSON

Write-up: [iproute2-tc-action.md](../../../iproute2-tc-action.md), AC22.

## The bug

Every other action starts its JSON object with `"kind"`. simple is `{"order":0,"simple":"hello",...}` and
skbmod starts at `"control_action"`, so a reader of an action list cannot tell what they are.

Fix: add `print_string(PRINT_JSON, "kind", ...)` to both, before the `arg == NULL` return so `-br` has it too. 2 file(s), +2/-0. `Fixes:` 69d55c213da8 and af0ddbfa51f9 (both 2024, Stephen Hemminger, already in Cc).

Patch: `0001-tc-simple-skbmod-print-the-kind-in-JSON.patch`.

## Status (2026-11-27, `origin/main` `35033e47`)

- Stock: `tc -j actions ls action simple` -> `{"order":0,"simple":"hello","index":1,...}`.
- Patched: `{"order":0,"kind":"simple","simple":"hello",...}`, `{"order":0,"kind":"skbmod","control_action":...}`; `-j -br` gains the key too.
- Regression: all text output byte-identical; only `-j` of simple and skbmod (and of filters carrying them) differs.
- The message's example was run as written. checkpatch: clean.

## Assessment

- Size: S
- Repro: command
- Output change: JSON (key added)
- Related: Not changed: nat prints its kind as `"type":"nat"`; renaming that key would break readers, so it is left (direction: add `"kind"` beside it if wanted). In `-br` text, simple and skbmod still print no kind (AC37 is the same for police).

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: an action printer does not print `"kind"` in JSON.

Search: the first `print_string(..., "kind", ...)` and the `arg == NULL` return of every `print_aopt` in `tc/m_*.c` (19 printers).

| Site | Verdict | How checked |
|---|---|---|
| tc/m_simple.c, m_skbmod.c | this patch | ran |
| tc/m_gate.c:455 | SAME BUG, drafted: AC59 | cross-reference |
| tc/m_nat.c:147 `"type":"nat"` | different fix: the key exists under another name; renaming it would break readers | by reading |
| the other 15 printers | already print `"kind"` first | by reading |

Result: none (gate is AC59).

Unsent.
