# Q82: cake prints an unknown mode as `(?diffserv?)` glued to the next word

Write-up: [iproute2-tc-aqm.md](../../../iproute2-tc-aqm.md), Q82.

## The bug

`cake_print_mode()` (tc/q_cake.c:414) prints an out-of-table diffserv or
flow mode as `"(?%s?)"` with no trailing space; the known-mode branch uses
`"%s "`. Only a mode newer than tc's tables reaches it.

Fix: `"(?%s?) "`. +1/-1. `Fixes: 714444c0cb26` (2018).

## Status (2026-11-27, origin/main 35033e47)

Patch: `0001-tc-cake-add-a-space-after-an-unknown-diffserv-or-flo.patch`.

- [x] Crafted cake message with DIFFSERV_MODE 99 and FLOW_MODE 99,
      `tc monitor file`. Stock: `bandwidth unlimited
      (?diffserv?)(?flowmode?)nonat nowash ...`. Patched (plain and ASAN):
      `bandwidth unlimited (?diffserv?) (?flowmode?) nonat nowash ...`.
      rc 0.
- [x] Regression: live output of 15 qdisc setups identical to stock.
- [x] checkpatch: clean.

## Assessment

- Size: XS obvious
- Repro: crafted message
- Output change: text, unknown modes only
- Related: none (Q80/Q81 are in `cake_print_opt()`, no patch).

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: a fallback for an unknown value printed without the separator the known values get

Search: `git grep -nE '"\(\?|\?\)"|"\[?unknown[^ "]*"|"\?+"'` (tree-wide; the tc hits read)

| Site | Verdict | How checked |
|---|---|---|
| tc/q_cake.c:414 | SAME BUG | in the patch |
| tc/q_cake.c:460 (`(?autorate?) `) | already has the space | by reading |
| tc/q_mqprio.c:309, tc/q_taprio.c:548 (`?`) | already fine: printed with the same ` %s` as P and E | by reading |
| tc/m_pedit.c:734 (`unknown(%d)`) | already fine: same `%s` as the known names | by reading |
| tc/m_mirred.c:58,72,86, tc/tc_util.c:166,599 | different: return a string, the caller adds the separator | by reading |

Result: none in tc. The hits in ip, devlink, dpll, rdma, dcb, genl, lib and misc were listed but not read.

Unsent.
