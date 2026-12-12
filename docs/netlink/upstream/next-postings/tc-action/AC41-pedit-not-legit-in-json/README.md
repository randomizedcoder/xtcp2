# AC41: pedit with no keys `fprintf`s `is not LEGIT` into `-j` output

Write-up: [iproute2-tc-action.md](../../../iproute2-tc-action.md), AC41.

## The bug

With nkeys 0, `print_pedit()` does `fprintf(f, "\npedit %x keys %d is not LEGIT", ...)` between
`open_json_array("keys")` and its close, so the text lands inside the JSON. The kernel refuses a
pedit with no keys, so only a crafted message reaches it.

Fix: print the same text with `print_hex`/`print_uint(PRINT_FP, ...)`. +2/-2. `Fixes: 081d6c310d3a` (2020).

## Status (2026-11-27, origin/main 35033e47)

Patch: `0001-tc-pedit-keep-the-not-LEGIT-note-out-of-JSON-output.patch`.

- [x] Crafted nkeys-0 record via `tc monitor file`: text output identical, stock and patched
      (`pedit 1 keys 0 is not LEGIT`), rc 0.
- [ ] JSON side by inspection only. `tc monitor file` does not print JSON, so `-j` could not be replayed.
- [x] checkpatch: clean. Builds with no new warnings.
- [ ] ASan build not run.

## Assessment

- Size: XS obvious
- Repro: crafted message (text); inspection only (JSON)
- Output change: JSON (only for a message the kernel does not send)
- Related: AC39, AC42 (same function). The index stays in hex, as before.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: text written with a bare `fprintf()` to the output stream inside a JSON-aware printer

Search: `git grep -n -E 'fprintf\(f,|fprintf\(fp,|fputs\(.*, f\)|[^n]printf\("' origin/main -- tc`

| Site | Verdict | How checked |
|---|---|---|
| tc/m_action.c:486 (`" %s (%d entries)\n"`, the flush line) | SAME BUG; AC04 and AC05 (other set) change the lines around it and leave it | by reading |
| tc/q_htb.c:333 (`-r` buffer/cbuffer) | SAME BUG; Q12 in iproute2-tc-qdisc-class.md, not drafted | by reading |
| tc/tc.c:54, 74, 77 (unknown qdisc / filter) | SAME BUG; Q28 and L46 in the write-ups, not drafted | by reading |
| tc/q_gred.c:440 | same bug, fixed by tc-aqm Q72 | Q72 patch read |
| tc/q_cake.c:756-795 | already guarded (the JSON branch returns first) | by reading |
| tc/m_action.c:568-580 (echo headings) | same bug, fixed by AC04 | AC04 patch read |
| tc/m_pedit.c:192, 218, 343, 432 (`printf`) | different semantics: parse-side, under `pedit_debug` | by reading |
| tc/m_ematch.c:423-483, em_*.c (`fprintf(fd, ...)`) | different semantics: the ematch printers have no JSON at all | by reading |

Result: follow-up: m_action.c:486 (qdisc and filter sites are known as Q12, Q28, L46)

Unsent.
