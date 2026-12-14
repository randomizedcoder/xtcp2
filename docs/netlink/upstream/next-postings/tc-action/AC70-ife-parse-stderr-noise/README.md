# AC70: adding an ife or skbmod action writes what it parsed (`IFE type 0xED3E`, the MACs, `skbmod etype`) to stderr

Write-up: [iproute2-tc-action.md](../../../iproute2-tc-action.md), AC70.

## The bug

`parse_ife()` has four `fprintf(stderr, ...)` that report what was parsed, including
`IFE type 0xED3E` when no type was given. They print on every successful add.
`parse_skbmod()` has three of the same (`skbmod etype 0x%x`, `dst MAC address <%s>`, `src MAC address <%s>`),
found by the sibling check on 2026-11-28 and added to the patch.

Fix: remove them. 2 files, +0/-9. `Fixes: d3e511223fc5` (ife, 2016; two of the four lines came in later
commits) and `Fixes: da65128998af` (skbmod, 2016).

## Status (2026-11-27, origin/main 35033e47)

Patch: `0001-tc-ife-skbmod-do-not-report-the-parsed-arguments-on-.patch` (widened 2026-11-28; the ife-only file is gone).

- [x] Stock: add with `dst` prints `dst MAC address <02:00:00:00:00:01>` and `IFE type 0xED3E` on stderr, rc 0.
      Patched: nothing on stderr, rc 0, and the action reads back the same.
- [x] 2026-11-28, skbmod: stock `action skbmod set etype 0x800 dmac 02:00:00:00:00:01` prints `skbmod etype 0x800`
      and `dst MAC address <02:00:00:00:00:01>`, rc 0; `smac` prints `src MAC address <...>`. Patched: nothing, rc 0.
- [x] The message's example (now both adds) was run as written on stock; its four lines are the output.
- [x] Regression: `filter show` of the four filters identical, stock vs patched; live readbacks of the six kinds identical.
- [x] checkpatch: clean. Builds with no new warnings.
- [x] ASan build: same result. (Its readback also prints UBSan "misaligned address ... struct tc_skbmod" at
      m_skbmod.c:178; that is the printer's cast, not this patch, and was not looked into.)

## Assessment

- Size: S
- Repro: command
- Output change: text (stderr only)
- Related: AC51-AC53 (m_ife.c), AC21, AC22, AC26 (m_skbmod.c, other hunks; all apply together). Someone may consider the lines informative; hence S, not XS.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: parse-side `fprintf(stderr, ...)` that reports what was parsed, on a successful add

Search: `git grep -n -E 'fprintf\(stderr' origin/main -- 'tc/m_*.c' 'tc/q_*.c' 'tc/f_*.c' 'tc/em_*.c' 'tc/tc_*.c' 'tc/p_*.c'` minus lines with an error word (invalid, illegal, missing, unknown, cannot, ...), rest read by hand; `git grep -n -E 'MAC address <' origin/main`

| Site | Verdict | How checked |
|---|---|---|
| tc/m_ife.c:117, 127, 137, 179 | the original patch | ran |
| tc/m_skbmod.c:79, 93, 107 (`skbmod etype 0x%x`, `dst MAC address <%s>`, `src MAC address <%s>`) | SAME BUG, same shape: WIDENED | ran: stock prints them on a successful add, rc 0; patched (plain and ASan) prints nothing, rc 0, readback identical |
| tc/m_pedit.c:635 (`while pedit (%d:%s)`), tc/m_pedit.c printf() x4 | different semantics: only under `pedit_debug` | by reading |
| tc/m_estimator.c:55 (`[estimator i=.. e=..]`) | different semantics: only under `-r` | by reading |
| tc/q_gred.c:238, 242, tc/q_red.c:151 (`GRED: set burst to %u`, `set bandwidth to 10Mbit`) | different semantics: they report a default tc chose, not what the user typed | by reading |
| ip/, bridge/ and the other tools | not searched for this (no error-word filter that works tree-wide) | - |

Result: widened (+1 site group: tc/m_skbmod.c:79, 93, 107). New subject `tc: ife, skbmod: do not report the parsed arguments on stderr`, 2 files, +0/-9. Applies alone to origin/main with `git am`; also applies together with AC21, AC22, AC26 (m_skbmod.c) and AC51, AC53 (m_ife.c). checkpatch clean

Unsent.
