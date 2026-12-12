# AC59: gate prints no kind; `tc -br actions ls action gate` says "Error printing action"

Write-up: [iproute2-tc-action.md](../../../iproute2-tc-action.md), AC59.

## The bug

`print_gate()` never prints its kind: text has `action order 0: ` and JSON no `"kind"`. With no
options it returns -1 where the others print the kind and return 0, and brief mode passes no
options, so `-br` on any gate action prints `Error printing action` (seen live; not in the write-up).

Fix: print the kind first, return 0 for NULL options. +2/-1. `Fixes: 07d5ee70b5b3` (2020).

## Status (2026-11-27, origin/main 35033e47)

Patch: `0001-tc-gate-print-the-action-s-kind.patch`.

- [x] Stock `-br`: `Error printing action`, order line with no name, rc 0. Patched: `action order 0: gate\t index 1`.
- [x] Stock text `action order 0: ` -> patched `action order 0: gate`; `-j` gains `"kind":"gate"` after `"order"`.
- [x] The message's example was run as written.
- [x] Regression: other kinds identical in text and `-j`. tdc gate patterns are
      `action order [0-9]*: .*priority ...` and still match (read, tdc not run).
- [x] checkpatch: clean. Builds with no new warnings.
- [ ] ASan build not run.

## Assessment

- Size: S
- Repro: command
- Output change: text and JSON (adds a key)
- Related: AC61 (next line; the two patches also apply together, checked with `git apply`). AC37 (police kind in brief).

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: an action printer that prints no kind, or fails when it is given no options (brief mode)

Search: `git grep -n '"kind"' origin/main -- 'tc/m_*.c'` against the 19 `.print_aopt` users; `git grep -n -E -A1 'if \((arg|opt) == NULL\)|if \(!(arg|opt)\)' origin/main -- 'tc/m_*.c' 'tc/f_*.c' 'tc/q_*.c' 'tc/em_*.c'`

| Site | Verdict | How checked |
|---|---|---|
| tc/m_gate.c:455 | this patch; the only action printer that returns -1 for no options | - |
| tc/m_simple.c, tc/m_skbmod.c (no JSON kind) | same bug (the kind half), fixed by AC22 | AC22 patch read |
| tc/m_police.c:277 (kind in JSON only) | same bug (brief text), fixed by AC37 | AC37 subject read |
| tc/m_nat.c:147 (`"type"`, not `"kind"`) | related: the kind is printed under another key. The write-up lists it under AC22; AC22's patch covers simple and skbmod only | by reading |
| filters and qdiscs | none returns -1 for a NULL opt | grep |

Result: none; one related note (m_nat.c:147 key name, AC22's other half)

Unsent.
