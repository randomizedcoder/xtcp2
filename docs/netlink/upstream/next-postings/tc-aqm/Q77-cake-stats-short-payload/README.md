# Q77: cake reads short statistics attributes past their payload

Write-up: [iproute2-tc-aqm.md](../../../iproute2-tc-aqm.md), Q77.

## The bug

`GET_STAT_U32/S32/U64` in `cake_print_xstats()` (tc/q_cake.c:627-629) read
4 or 8 bytes from `st[...]` with no payload check. A zero-length
`TCA_CAKE_STATS_*` attribute makes tc print whatever follows it (the next
attribute's header). The kernel never sends short ones.

Fix: after `parse_rtattr_nested()`, NULL every `st[]` entry with a payload
under 4 bytes, and require 8 bytes for `CAPACITY_ESTIMATE64` (the only
u64). +6/-1. `Fixes: 714444c0cb26` (2018).

## Status (2026-11-27, origin/main 35033e47)

Patch: `0001-tc-cake-ignore-statistics-attributes-that-are-too-sh.patch`.

- [x] Crafted cake message: empty MEMORY_USED, MEMORY_LIMIT, MIN/MAX_NETLEN,
      ACTIVE_QUEUES and a 4-byte CAPACITY_ESTIMATE64; `tc -s monitor file`.
      Stock: `memory used: 192Kb of 384Kb`, `capacity estimate: 56bit`,
      `min/max network layer size: 458756 / 1114116`, `active queues:
      131080` (attribute headers read as values), rc 0, ASAN silent (the
      reads stay inside the receive buffer).
- [x] Patched (plain and ASAN): none of those lines print, rc 0.
- [x] Regression: complete crafted message as stock; live output of 15
      qdisc setups (two cake, `-s`) identical to stock.
- [x] checkpatch: clean.
- [ ] Not covered by the patch: the per-tin attributes (`tstat[][]`, same
      function) have the same unchecked reads.

## Assessment

- Size: needs discussion (iproute2 seldom validates sizes; where to stop?)
- Repro: crafted message
- Output change: none for well-formed dumps
- Related: Q78 (tin table, same function, separate hunks); Q79.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: `rta_getattr_uN()` on an attribute whose payload length was not checked

Search: script `../tools/sibling/len.py` (as for Q69); `git grep -nE 'GET_STAT|GET_TSTAT|PRINT_TSTAT' -- tc/q_cake.c`

| Site | Verdict | How checked |
|---|---|---|
| tc/q_cake.c:635-720 (`st[]`, top level) | SAME BUG | in the patch |
| tc/q_cake.c:586-611 and 770-816 (`tstat[][]`, 20 attributes per tin, text and JSON) | SAME BUG | by reading; not in the patch |
| tc/q_cake.c:440-560 (options) | already guarded (`RTA_PAYLOAD() >= sizeof`) | by reading |
| rest of the tree | SAME BUG, 842 of 974 direct reads | script only, see Q69 |

Result: tree-wide (see Q69). Not widened to the per-tin reads: dropping a short per-tin attribute makes a later tin lack what tin 0 has, which is the NULL dereference Q78 fixes, so that change has to go on top of Q78. Follow-up: per-tin length checks, depends on Q78.

Unsent.
