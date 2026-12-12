# W41: hfsc `rt`/`ls`/`sc`/`ul` have no duplicate check; a bad `m1` prints two errors

Write-up: [iproute2-tc-write.md](../../../iproute2-tc-write.md), W41.

## The bug

hfsc_parse_class_opt() (tc/q_hfsc.c:148-179) accepts each curve keyword any
number of times; the last one wins, and `sc` overwrites an earlier `rt` (and
`ls`). Separately, a bad `m1` value makes hfsc_get_sc1() print `HFSC: Illegal
"m1"` and return -1; hfsc_get_sc() then tries hfsc_get_sc2() on the same words,
which fails silently (no `umax`/`dmax`/`rate`), and the caller adds `HFSC:
Illegal "rt"`.

No patch. Rejecting a repeated or overlapping curve changes what installs today
(`rt rate 1mbit rt rate 2mbit` and `rt ... sc ...` both succeed), so it needs a
maintainer decision. Direction: a `Duplicate "rt"` error in the style of
q_ets.c's `Duplicate "priomap"`, with `sc` counting as both `rt` and `ls`. The
message part is two lines, the specific one first, which is the common tc
shape; the write-up's "sc2 retries the same words" is right but sc2 prints
nothing, so there is no third line. Not worth a patch on its own.

## Status (2026-11-28, origin/main 35033e47)

- [x] Stock (`unshare -rn`, lo, `qdisc add dev lo root handle 1: hfsc`):
      `class add ... hfsc rt rate 1mbit rt rate 2mbit` rc 0, `tc class show`
      `rt m1 0bit d 0us m2 2Mbit`.
- [x] Stock: `rt rate 1mbit sc rate 2mbit` rc 0, shows `sc m1 0bit d 0us m2 2Mbit`.
- [x] Stock: `rt m1 zz d 1ms m2 1mbit` rc 1, `HFSC: Illegal "m1"` then
      `HFSC: Illegal "rt"`.
- [ ] Patched: no patch.

## Assessment

- Size: discuss
- Repro: command
- Output change: would reject commands that install today
- Related: the taprio duplicate checks (`cycle-time`, `clockid`, `flags`) and
  ets `Duplicate "priomap"` show the existing styles.

Unsent.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: a class/qdisc option keyword accepted twice with the last one winning.
Search: by reading the parse_copt loops of drr, qfq, hfsc and ets (this
increment's scope) for a duplicate check per keyword.

| Site | Verdict | How checked |
|---|---|---|
| tc/q_hfsc.c:148-179 rt/ls/sc/ul | THIS BUG | ran stock |
| tc/q_ets.c (qopt) `quanta`/`priomap`/`bands` | priomap has `Duplicate`; others not read in detail | by reading |
| drr/qfq parse_copt | not checked | — |

Result: not concluded; last-wins repeats are common across tc parsers, so a
sweep belongs with the maintainer decision rather than here.
