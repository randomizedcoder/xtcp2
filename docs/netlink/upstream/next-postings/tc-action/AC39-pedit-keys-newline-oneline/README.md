# AC39: `tc -o` still breaks the line after pedit's `keys N`

Write-up: [iproute2-tc-action.md](../../../iproute2-tc-action.md), AC39.

## The bug

`print_pedit()` prints the key count with `"keys %d\n"`. The newline is in the format, so `-o`
(which swaps `print_nl()` breaks for `\`) keeps it. The `%d` for a u32 is harmless: nkeys is a u8.

Fix: drop the `\n` and call `print_nl()`. +2/-1. `Fixes: 081d6c310d3a` (2020).

## Status (2026-11-27, origin/main 35033e47)

Patch: `0001-tc-pedit-use-print_nl-after-the-key-count.patch`.

- [x] Stock `-o`: line ends after `keys 1`, rc 0. Patched: `keys 1\ \t index 1 ref 1 bind 1`, rc 0.
- [x] The message's example was run as written (in `unshare -rn`, on `lo`).
- [x] Regression: text and `-j` readbacks of all six kinds identical to stock; only pedit `-o` differs.
- [x] checkpatch: clean. Builds with no new warnings.
- [ ] ASan build not run for this one (format only).

## Assessment

- Size: XS obvious
- Repro: command
- Output change: text (`-o` only)
- Related: AC42 (the other hard newline in the same function; both are needed for one-line pedit output, and the two patches apply together). AC41, AC40.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: a literal `\n` inside a print format where `print_nl()` is needed for `-oneline`.

Search: as for AC26: `git grep -nE 'print_[a-z0-9_]+\((PRINT_ANY|PRINT_FP),[^;]*\\n' origin/main -- '*.c'` (130 lines tree-wide) and `git grep -nE '\\n' origin/main -- 'tc/m_*.c' tc/tc_util.c`.

| Site | Verdict | How checked |
|---|---|---|
| tc/m_pedit.c:795 | this patch | ran |
| tc/m_pedit.c:826, 848 | SAME BUG, drafted: AC42, AC41 | cross-reference |
| tc/m_skbmod.c:230 | SAME BUG, drafted: AC26 | cross-reference |
| tc/m_gate.c:465, 491, 522, 534; m_bpf.c:204 | SAME BUG, drafted: AC61, AC65 | cross-reference |
| tc/tc_util.c:790, 799 (rate estimator line) | SAME BUG, no drafted patch found | ran (see AC26) |

Result: none for this site. Follow-up: tc/tc_util.c:790, 799 (listed under AC26). Tree-wide (130 lines): separate cleanup.

Unsent.
