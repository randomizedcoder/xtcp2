# Q38: `tc -j -s class show` has no deficit for a drr class

Write-up: [iproute2-tc-sched.md](../../../iproute2-tc-sched.md), Q38.

## The bug

`drr_print_xstats()` is `print_size(PRINT_FP, NULL, " deficit %s ", ...)`
(q_drr.c:103): text shows `deficit 0b`, JSON drops it.

Fix: `PRINT_ANY` with key `"deficit"`. +1/-1. No `Fixes:` tag (drr never
had JSON output).

## Status (2026-11-27, `origin/main` `35033e47`)

Patch: `0001-tc-drr-print-the-class-deficit-in-JSON.patch`.

- [x] Real kernel (the commands in the message, run as written). Stock: the
      `stats` object ends at `"qlen":0`. Patched: adds `"deficit":0`. Text
      unchanged. rc 0 both. ASan clean.
- [x] checkpatch: clean.
- [ ] Only a deficit of 0 was seen (no traffic was sent through the class).

## Assessment

- Size: XS obvious
- Repro: command
- Output change: JSON (a new key inside `stats`)
- Related: Q37 (same file). The two could be one patch.

Unsent.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: a value printed with `PRINT_FP` only in a JSON-aware printer, so `-j` has no key for it.
Search: the same as Q37 (see its README for the greps and the full table).

| Site | Verdict | How checked |
|---|---|---|
| tc/q_drr.c:103 deficit | this patch | ran |
| tc/q_drr.c:88 quantum | SAME BUG; drafted as Q37 | ran |
| tc/m_police.c:302-318 | SAME BUG, other area; drafted as tc-action AC14 | by reading |
| tc/q_htb.c:333 (`-r` raw buffers, bare `fprintf`) | SAME BUG, different fix | ran on stock |
| ip/ipaddress.c:1139-1147 | SAME BUG, other tool | by reading |
| other tc/q_*.c printers | no further text-only value found by the grep; qfq prints no xstats at all (Q39, no patch) | by reading |

Result: follow-up: as Q37. Cross-reference: Q37 (same file, same fix; could be one patch). Not widened.
