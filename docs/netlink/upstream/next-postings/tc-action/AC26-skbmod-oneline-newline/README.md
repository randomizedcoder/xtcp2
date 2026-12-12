# AC26: skbmod ends with a hard newline that `-o` keeps

Write-up: [iproute2-tc-action.md](../../../iproute2-tc-action.md), AC26.

## The bug

`print_skbmod()` ends with `print_string(PRINT_FP, NULL, "\n", NULL)` where the other actions call
`print_nl()`, so `-oneline` output breaks after each skbmod action's `bind N`.

Fix: `print_nl()`. 1 file(s), +1/-1. `Fixes:` da65128998af (2016).

Patch: `0001-tc-skbmod-honour-oneline-at-the-end-of-the-action.patch`.

## Status (2026-11-27, `origin/main` `35033e47`)

- Stock: `tc -o actions ls action skbmod` -> `...index 1 ref 1 bind 1` newline `\tnot_in_hw\`.
- Patched: `...bind 1\\tnot_in_hw\` on one line.
- Regression: every other mode and kind byte-identical; only `-o` of skbmod differs.
- The message's example was run as written. checkpatch: clean.

## Assessment

- Size: XS obvious
- Repro: command
- Output change: text (`-o` only)
- Related: AC25, AC22 (m_skbmod.c).

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: a literal `\n` printed where `print_nl()` is needed for `-oneline`.

Search: `git grep -nE 'print_[a-z0-9_]+\((PRINT_ANY|PRINT_FP),[^;]*\\n' origin/main -- '*.c'` (130 lines tree-wide; tipc/link.c 31, ip/iplink_bridge.c 16, dpll 11, genl 9); `git grep -nE '\\n' origin/main -- 'tc/m_*.c' tc/tc_util.c` with the stderr lines dropped.

| Site | Verdict | How checked |
|---|---|---|
| tc/m_skbmod.c:230 | this patch | ran |
| tc/m_pedit.c:795 | SAME BUG, drafted: AC39 | cross-reference |
| tc/m_pedit.c:826, 848 | SAME BUG, drafted: AC42, AC41 | cross-reference |
| tc/m_gate.c:465, 491, 522, 534 | SAME BUG, drafted: AC61 | cross-reference |
| tc/m_bpf.c:204 | SAME BUG, drafted: AC65 | cross-reference |
| tc/tc_util.c:790, 799 `"\n%s"` before the rate estimator line (`print_tcstats2_attr`) | SAME BUG, shared by qdisc, class and action stats; no drafted patch found | ran: `tc qdisc add dev d0 root est 1sec 8sec pfifo; tc -s -o qdisc show dev d0` breaks the line before ` rate 0bit` |
| tc/m_action.c:486 flush line | different semantics: the end of a one-line event | by reading |

Result: none for skbmod. Follow-up: tc/tc_util.c:790, 799. The idiom is tree-wide (130 lines; many are in tools with no `-oneline`): separate cleanup.

Unsent.
