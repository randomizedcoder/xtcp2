# AC27: ctinfo's printer diagnostics go to stdout, mid-line, with no newline

Write-up: [iproute2-tc-action.md](../../../iproute2-tc-action.md), AC27.

## The bug

`print_ctinfo()` reports a missing `TCA_CTINFO_ACT` and three short masks with `print_string(PRINT_FP, ...)`:
on stdout, inside the action's line. The other printers use `fprintf(stderr, ...)`.

Fix: `fprintf(stderr, "...\n")` for the four messages. 1 file(s), +4/-8. `Fixes:` d7f2bccd0f39 (2019).

Patch: `0001-tc-ctinfo-send-the-printer-s-diagnostics-to-stderr.patch`.

## Status (2026-11-27, `origin/main` `35033e47`)

- Stock, crafted record read with `tc monitor file` (1-byte dscp mask): stdout `action order 1: ctinfo [invalid dscp mask parameter]zone 0 pipe`. No TCA_CTINFO_ACT: stdout `ctinfo [NULL ctinfo action parameters]`.
- Patched: stdout `action order 1: ctinfo zone 0 pipe`; the messages are on stderr, one per line.
- Regression: live `actions ls` of all kinds byte-identical to stock.
- checkpatch: clean.

## Assessment

- Size: XS obvious
- Repro: crafted message
- Output change: none for kernel messages
- Related: AC21 (textual conflict on the TCA_CTINFO_ACT test), AC28, AC31.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: a printer's diagnostic written to stdout, inside the output line.

Search: `git grep -nEi '(print_string\(PRINT_(FP|ANY), [^;]*|fprintf\((f|fp|fd|stdout), *|printf\()"[^"]*(\[NULL|invalid|missing|unknown [a-z]+ |truncated|too short|smaller than|corrupt|not legit|malformed|unexpected|\[unknown)' origin/main -- '*.c'` with the stderr lines dropped (20 lines).

| Site | Verdict | How checked |
|---|---|---|
| tc/m_ctinfo.c:197-231 | this patch | ran (crafted) |
| tc/m_ct.c:504 `[NULL ct parameters]` | SAME BUG, drafted: AC58 | cross-reference |
| tc/m_pedit.c:848 `is not LEGIT` | SAME BUG, drafted: AC41 | cross-reference |
| tc/q_gred.c:440 | SAME BUG, drafted: tc-aqm Q72 | cross-reference |
| tc/tc.c:54, 74; m_ematch.c:437; em_meta.c:468 `[Unknown ...]` | different semantics: a placeholder printed in place of the unknown kind | by reading |
| ip/ipxfrm.c (10), xfrm_monitor.c:142 `(ERROR truncated)`; ip/ipnexthop.c:464, 488 | different semantics: in-line markers, another tool | by reading |

Result: none (the three other tc sites are drafted).

Unsent.
