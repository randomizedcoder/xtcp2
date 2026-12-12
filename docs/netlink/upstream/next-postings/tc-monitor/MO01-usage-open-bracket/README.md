# MO1: `tc monitor help` and `tc chain help` print unbalanced brackets

Write-up: [iproute2-tc-monitor.md](../../../iproute2-tc-monitor.md), MO1.

## The bug

The usage line never closes its first `[` and does not show `file FILENAME`,
the one argument the parser takes (tc(8) documents it). `-tshort` sets
`timestamp` by itself (tc.c), so it does not nest under `-timestamp`.

Widened 2026-11-28 (sibling check): `tc chain help` ends its second line
with `[ block BLOCK_INDEX ] ]`, one `]` too many (tc/tc_filter.c).

Fix: `Usage: tc [-timestamp] [-tshort] monitor [ file FILENAME ]`, and drop
the extra `]` of the chain usage. +2/-2, two files.
`Fixes: 32a6fbe56316` (2015, added the monitor bracket) and `afcd06991db2`
(2018, chain usage).

## Status (2026-11-27, origin/main 35033e47)

Patch: `0001-tc-balance-the-brackets-in-the-monitor-and-chain-usa.patch`
(subject: `tc: balance the brackets in the monitor and chain usage`).

- [x] Stock: `tc monitor help` prints the old line, rc 255.
- [x] Patched (plain and ASan): the new line, rc 255.
- [x] 2026-11-28, `tc chain help`: stock ends with `[ block BLOCK_INDEX ] ]`,
      rc 0; patched (plain and ASan) `[ block BLOCK_INDEX ]`, rc 0.
- [x] checkpatch: clean (only the unknown-commit-id note for the two `Fixes:`).
      The new file applies alone to origin/main with `git am`.
- [ ] Not changed: `help` still exits 255 (the write-up notes it). Every
      `usage()` in tc does that; left alone.

## Assessment

- Size: XS obvious
- Repro: command
- Output change: text (stderr usage line)
- Related: none

Unsent.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: a usage text whose `[ ]`, `{ }` or `( )` do not balance.
Search: a script over `git ls-tree -r origin/main` `*.c` (not include/uapi,
not testsuite): for every function named `*usage*`, `*explain*` or `*help*`
(359 of them) join its string literals and count each bracket pair. Help
text printed from functions with other names, and the man pages, were not
scanned.

| Site | Verdict | How checked |
|---|---|---|
| tc/tc_monitor.c:27 `usage()` | SAME BUG (the original) | ran |
| tc/tc_filter.c:46 `chain_usage()`: `[ block BLOCK_INDEX ] ]` | SAME BUG, same tool: widened | ran `tc chain help`, stock and patched |
| ip/iprule.c:51: `[ sport [ NUMBER[/MASK] \| NUMBER-NUMBER ]` lacks its last ` ]` (the dport line has it) | SAME BUG, other tool (ip) | by reading |
| ip/xfrm_policy.c:43: `[ offload packet dev DEV] } ]` has a stray `} ]` | SAME BUG, other tool (ip xfrm) | by reading |
| genl/genl.c:98: `Usage: genl [ OPTIONS ] OBJECT [help] }` stray `}` | SAME BUG, other tool (genl) | by reading |
| misc/lnstat.c:74: `2 = every 20 lines (default))` | SAME BUG, other tool (lnstat) | by reading |
| the other 353 functions | balanced | script |

Result: widened (+1 site: tc/tc_filter.c `chain_usage()`); follow-up: the
four sites in ip, ip xfrm, genl and lnstat (one small patch per tool). No
other drafted patch touches `chain_usage()`.
