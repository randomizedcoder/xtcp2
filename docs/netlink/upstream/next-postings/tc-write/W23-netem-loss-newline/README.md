# W23: netem's duplicate loss error has a newline inside the quotes

Write-up: [iproute2-tc-write.md](../../../iproute2-tc-write.md), W23.

## The bug

tc/q_netem.c:237: `explain1("duplicate loss argument\n")`. explain1() prints
`Illegal "%s"\n`, so the closing quote lands on the next line.

Fix: drop the `\n`. +1/-1. `Fixes: 3c7950af598b` (2011).

## Status (2026-11-27, origin/main 35033e47)

Patch: `0001-tc-netem-drop-a-newline-from-the-duplicate-loss-erro.patch`.

- [x] Stock (`unshare -rn`, lo): `tc qdisc add dev lo root netem loss 1% loss 2%`
      prints `Illegal "duplicate loss argument` and `"` on two lines, rc 1.
- [x] Patched: `Illegal "duplicate loss argument"` on one line, rc 1. Same
      for `loss gemodel 1% loss 2%`, and under ASan/UBSan.
- [x] Regression: `netem loss 1%` installs.
- [x] checkpatch: clean.

## Assessment

- Size: XS obvious
- Repro: command
- Output change: text (error message)
- Related: W22, W25 (same file)

Unsent.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: a message helper that adds its own newline is passed a string ending in `\n`.
Search: `git grep -n -E '(explain1|invarg|duparg2?|missarg|incomplete_command|bad_format|bad_err)\(.*\\n"' origin/main -- '*.c'`
(259 hits) and the helpers' bodies (`invarg()` in lib/utils.c:822 ends its format with `\n`;
the `explain1()` in q_htb, q_netem, q_qfq, q_tbf, q_cbs, q_etf all do).

| Site | Verdict | How checked |
|---|---|---|
| tc/q_netem.c:237 `explain1("...\n")` | this patch; the only `explain1()` call with a newline | grep |
| `invarg("...\n", ...)`: ip 241, bridge 11, tc 6 (tc/f_flower.c:362/367, tc/m_action.c:295/311, tc/m_ct.c:212/217) | same kind, milder: a blank line after the error, not a split quote | ran stock: `ip link set lo mtu x` and `tc actions add action pass cookie zz` both print the error then an empty line; the rest by the grep |

Result: none for `explain1()`. `invarg()` with a trailing newline is tree-wide (258 sites on
one-line calls; calls split over two lines are not counted): separate cleanup; not widened.
