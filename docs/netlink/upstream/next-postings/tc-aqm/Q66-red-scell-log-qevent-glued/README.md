# Q66: `tc -d` on red with a qevent prints `Scell_log 14qevent early_drop`

Write-up: [iproute2-tc-aqm.md](../../../iproute2-tc-aqm.md), Q66.

## The bug

`red_print_opt()` (tc/q_red.c:224) prints `"Scell_log %u"` with no trailing
space and then calls `qevents_print()`, whose first word is `qevent`. With
`-d` and a bound qevent the two run together. gred's format has the space.
choke (q_choke.c:200) has the same format string but prints nothing after
it, so there is no glued word there and the patch leaves it alone.

Fix: `"Scell_log %u "`. +1/-1. `Fixes: d0e450438571` (2020).

## Status (2026-11-27, origin/main 35033e47)

Patch: `0001-tc-red-add-a-space-between-Scell_log-and-the-qevents.patch`.

- [x] `unshare -rn`, the two commands of the commit message, as written.
      Stock: `... probability 0.02 Scell_log 14qevent early_drop block 10 `.
      Patched (plain and ASAN): `... Scell_log 14 qevent early_drop block
      10 `. rc 0.
- [x] Regression: live output of the other setups identical to stock,
      except that `-d` red without a qevent now ends in `Scell_log 14 `
      (one trailing space). JSON unchanged.
- [x] checkpatch: clean.

## Assessment

- Size: XS obvious
- Repro: command
- Output change: text (`-d` only): a separator space; a trailing space when
  there is no qevent
- Related: none.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: a value printed with no trailing space while more output follows on the same line

Search: `git grep -nE 'qevents_print|qevents_dump|qevents_init'`; `git grep -nE 'Scell_log %|ewma %u|Plog %'`; `git grep -nE 'print_\w+\(PRINT_(FP|ANY), [^,]*, *"[^"]*[^ "\\n(:=/\[<,-]"' -- 'tc/q_*.c'` (21 hits, each read)

| Site | Verdict | How checked |
|---|---|---|
| tc/q_red.c:224 | SAME BUG | in the patch |
| tc/q_choke.c:200 (`Scell_log %u`) | different: it is the last thing choke prints; red is the only qevents user | by reading |
| tc/q_gred.c:487 | already has the space | by reading |
| tc/q_htb.c:330-333 (`cburst %s` then `-r`'s `buffer [..]`) | SAME BUG: `cburst 1600bbuffer [00030d40]` | ran `tc -r class show` on stock |
| tc/q_htb.c:322,325 (`%u` then `mpu`) | SAME BUG: `burst 1600b/1mpu 0b cburst 1600b/1mpu 0b` | ran `tc -d class show` on stock |
| q_fq_codel.c:218, q_htb.c:340, q_taprio.c:596, q_netem.c:761, q_etf.c:135, q_fifo.c:66,68, q_dualpi2.c:506-524 | different: next print starts with a space or `/`, or it is the end of the line | by reading |

Result: follow-up: htb (another qdisc, own Fixes; line 333 is also Q12 in iproute2-tc-qdisc-class.md). Not widened. Only `tc/q_*.c` was searched for this shape; actions and filters were not.

Unsent.
