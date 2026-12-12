# AC58: ct with no PARMS prints `[NULL ct parameters]` to stdout, no newline

Write-up: [iproute2-tc-action.md](../../../iproute2-tc-action.md), AC58.

## The bug

`print_ct()` uses `print_string(PRINT_FP, ...)` for it and returns -1, so the text joins what follows:
`action order 1: ct[NULL ct parameters]total acts 0`. Every other action but ctinfo writes
`Missing <kind> parameters\n` to stderr. The kernel always puts PARMS.

Fix: `fprintf(stderr, "Missing ct parameters\n")`. +1/-1. `Fixes: c8a494314c40` (2019).

## Status (2026-11-27, origin/main 35033e47)

Patch: `0001-tc-ct-report-missing-parameters-on-stderr.patch`.

- [x] Crafted record via `tc monitor file`. Stock stdout: `ct[NULL ct parameters]total acts 0`. Patched: stderr
      `Missing ct parameters`, stdout `cttotal acts 0` (the caller still prints no newline after a failed action).
- [x] Regression: live readbacks of all six kinds, text, `-o` and `-j`, identical to stock.
- [x] checkpatch: clean. Builds with no new warnings.
- [ ] ASan build not run for this one.

## Assessment

- Size: XS obvious
- Repro: crafted message
- Output change: text (only for a message the kernel does not send)
- Related: AC27 (ctinfo, the same message, other half of the write-up).

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: a printer's "missing parameters" diagnostic written to stdout

Search: `git grep -n -E 'NULL .* parameters|\[NULL|Missing [a-z_]+ parameters' origin/main -- ':!include/uapi'`; `git grep -n -E 'fprintf\(f,' origin/main -- tc`

| Site | Verdict | How checked |
|---|---|---|
| tc/m_ct.c:504 | this patch | - |
| tc/m_ctinfo.c:198 (`[NULL ctinfo action parameters]`, print_string to stdout) | same bug, fixed by AC27 | AC27 subject and diffstat read |
| tc/m_mpls.c:228, tc/m_police.c:284, 289 | already on stderr (police's two have no newline: a different, smaller defect) | by reading |
| the other 15 action printers | already `fprintf(stderr, "Missing <kind> parameters\n")` | grep |
| tc/q_gred.c:440 (`GRED received message smaller than expected` on stdout) | same bug, fixed by tc-aqm Q72 | - |

Result: none

Unsent.
