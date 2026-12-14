# AC61: `tc -o` prints a gate action on four lines

Write-up: [iproute2-tc-action.md](../../../iproute2-tc-action.md), AC61.

## The bug

`print_gate()` writes four breaks as literal newlines (`"%s", "\n"` three times and
`"\n\t index %u"`), which `-o` keeps. The schedule's breaks already use `_SL_`.

Fix: `print_nl()` for all four. +5/-4. `Fixes: 07d5ee70b5b3` (2020).
Not changed: the trailing spaces from `%-8d`, `%-10u` and `"gate-state %s "` (column padding, taste).

## Status (2026-11-27, origin/main 35033e47)

Patch: `0001-tc-gate-use-print_nl-for-the-line-breaks.patch`.

- [x] Stock `-o`: breaks after the order line, the flags, before the index. Patched: one line.
- [x] The message's example was run as written.
- [x] Regression: text and `-j` readbacks of all six kinds identical to stock; only gate `-o` differs.
- [x] checkpatch: clean. Builds with no new warnings.
- [ ] ASan build not run (format only).

## Assessment

- Size: XS obvious
- Repro: command
- Output change: text (`-o` only)
- Related: AC59 (adjacent line; the two apply together), AC60.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: a literal `\n` in a print_*() format, which `-o` does not replace

Search: `git grep -n -E 'print_[a-z0-9_]+\((PRINT_ANY|PRINT_FP),[^;]*\\n' origin/main -- ':!include/uapi'` (130 lines, 38 files; tc 23); `git grep -n -E '"[^"]*\\n' origin/main -- 'tc/m_*.c'` read by hand

| Site | Verdict | How checked |
|---|---|---|
| tc/m_gate.c:465, 491, 522, 534 | this patch (all four in the file) | - |
| tc/m_pedit.c:795, 826; m_bpf.c:204; m_skbmod.c:230 | same bug, fixed by AC39, AC42, AC65, AC26 | patches read |
| tc/q_mqprio.c:361-372 | same bug, fixed by tc-sched Q48 | Q48 patch read |
| tc/f_matchall.c:134-146 (L47), q_gred.c:469, q_cake.c:638, tc_class.c:374, 378, tc_util.c:790, 799 | same idiom, not drafted | by reading |
| ip/, bridge/ (107 lines) | tree-wide idiom, not examined one by one | grep only |

Result: none in the actions; outside them tree-wide (130 lines): separate cleanup. See AC42 for the full table

Unsent.
