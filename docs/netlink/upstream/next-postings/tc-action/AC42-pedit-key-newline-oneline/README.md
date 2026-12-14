# AC42: `tc -o` puts each pedit key on its own line

Write-up: [iproute2-tc-action.md](../../../iproute2-tc-action.md), AC42.

## The bug

Each key starts with `print_uint(PRINT_FP, NULL, "\n\t key #%d  at ", i)`: a literal newline that
`-o` keeps. The write-up also notes the u32 offset printed `%+d` and the double space in `#0  at`.

Fix: call `print_nl()` and drop the `\n`. +2/-1. `Fixes: 081d6c310d3a` (2020).
Not changed: `%+d` (the kernel uses the offset as a signed int, and the sign is the separator in
`ipv4+8`), and the double space (21 tdc patterns in `tc-tests/actions/pedit.json` match `key #0  at`).

## Status (2026-11-27, origin/main 35033e47)

Patch: `0001-tc-pedit-use-print_nl-before-each-key.patch`.

- [x] Stock `-o`: a line break before each `key #N`. Patched: `...bind 1\\t key #0  at 8: ...`, rc 0.
- [x] The message's example was run as written.
- [x] Regression: text and `-j` readbacks of all six kinds identical to stock; only pedit `-o` differs.
- [x] checkpatch: clean. Builds with no new warnings.
- [ ] ASan build not run (format only).

## Assessment

- Size: XS obvious
- Repro: command
- Output change: text (`-o` only)
- Related: AC39 (needed as well for one-line output), AC44, AC43.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: a literal `\n` in a print_*() format, which `-o` does not replace

Search: `git grep -n -E 'print_[a-z0-9_]+\((PRINT_ANY|PRINT_FP),[^;]*\\n' origin/main -- ':!include/uapi'` (130 lines, 38 files; tc 23); `git grep -n -E '"[^"]*\\n' origin/main -- 'tc/m_*.c'` read by hand

| Site | Verdict | How checked |
|---|---|---|
| tc/m_pedit.c:826 | this patch | - |
| tc/m_pedit.c:795 | same bug, fixed by AC39 | AC39 patch read |
| tc/m_pedit.c:848 (`"\npedit %x keys %d is not LEGIT"`) | same idiom, crafted-only (nkeys 0). AC41 rewrites this line and keeps the newline | by reading |
| tc/m_gate.c:465, 491, 522, 534; m_bpf.c:204; m_skbmod.c:230 | same bug, fixed by AC61, AC65, AC26 | patches read |
| tc/q_mqprio.c:361-372 | same bug, fixed by tc-sched Q48 | Q48 patch read |
| tc/f_matchall.c:134-146 | SAME BUG; L47 in iproute2-tc-filter.md, not drafted | by reading |
| tc/q_gred.c:469, q_cake.c:638, tc_class.c:374, 378, tc_util.c:790, 799 | same idiom; not run under `-o` | by reading |
| ip/, bridge/ (107 lines, e.g. ip/iplink_bridge.c 16, ip/iplink_bond.c 5) | tree-wide idiom, not examined one by one | grep only |

Result: none in the actions (all eight action sites are in AC39, AC42, AC61, AC65, AC26). Not widened to m_pedit.c:848: AC41 changes that line and each patch must apply alone. Outside the actions: tree-wide (130 lines): separate cleanup

Unsent.
