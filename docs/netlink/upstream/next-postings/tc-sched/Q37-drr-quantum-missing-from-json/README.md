# Q37: `tc -j class show` has no quantum for a drr class

Write-up: [iproute2-tc-sched.md](../../../iproute2-tc-sched.md), Q37.

## The bug

`drr_print_opt()` prints the quantum with
`print_size(PRINT_FP, NULL, "quantum %s ", ...)` (q_drr.c:88), so JSON has no
quantum at all.

Fix: `PRINT_ANY` with key `"quantum"` (as q_fq.c:427 does). +1/-1. No
`Fixes:` tag: drr never had JSON output; adbe5de96662 only moved the call to
`print_size()`.

## Status (2026-11-27, `origin/main` `35033e47`)

Patch: `0001-tc-drr-print-the-class-quantum-in-JSON.patch`.

- [x] Real kernel (the commands in the message, run as written). Stock:
      `[{"class":"drr","handle":"1:1","root":true}]`. Patched: adds
      `"quantum":1514`. Text `quantum 1514b` unchanged. rc 0 both.
- [x] Regression: the rest of the nine-kind show output is unchanged. ASan clean.
- [x] checkpatch: clean.

## Assessment

- Size: XS obvious
- Repro: command
- Output change: JSON (a new key; the value is bytes as a number)
- Related: Q38 (same file, the xstats)

Unsent.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: a value printed with `PRINT_FP` only (or a bare `fprintf(f, ...)`) in a JSON-aware printer, so `-j` has no key for it.
Search: `git grep -n -E 'print_[a-z0-9_]+\(PRINT_FP, *NULL, *"[^"]*%' origin/main -- ':!include/uapi'` (302 hits; a script kept the tc/ hits with no `PRINT_JSON` in the 4 lines before, 66, and for the other directories the numeric printers with no `PRINT_JSON` within 4 lines before or 5 after, 11; those 77 were read); `git grep -c 'fprintf(f,' origin/main -- 'tc/q_*.c' 'tc/m_*.c' 'tc/f_*.c'`.

| Site | Verdict | How checked |
|---|---|---|
| tc/q_drr.c:88 quantum | this patch | ran |
| tc/q_drr.c:103 deficit | SAME BUG; drafted as Q38 | ran |
| tc/m_police.c:302-318 rate, burst, mtu, peakrate, avrate | SAME BUG, other area; drafted as tc-action AC14 | by reading |
| tc/q_htb.c:333 `buffer [..] cbuffer [..]` under `-r` | SAME BUG, different fix: a bare `fprintf`, so `tc -j -r class show` is invalid JSON (`"cburst":1600buffer [00030d40] cbuffer [00030d40] }`). Write-up Q12 of iproute2-tc-qdisc-class.md, not drafted | ran on stock |
| ip/ipaddress.c:1139-1147 new-netns, new-netnsid, new-ifindex | SAME BUG, other tool (ip) | by reading |
| tc/q_cake.c:578,635-638; q_multiq.c:64; q_prio.c:114; q_hfsc.c:223; q_dualpi2.c:456-484; q_codel.c:179; q_fq_codel.c:311; q_netem.c:773-776; m_police.c:300; ip/iprule.c:429,460,574 | already guarded (a `PRINT_JSON` twin beside it) | by reading |
| tc/tc_util.c:815 requeues; q_dualpi2.c:519 `(L-queue)`; dpll/dpll.c:568-572; genl/ctrl.c:96,166 | different semantics (repeat of a key printed elsewhere, or a label) | by reading |

Result: follow-up: tc/q_htb.c:333, ip/ipaddress.c:1139-1147. Cross-reference: Q38 (same file, same fix; the two could be sent as one patch), AC14. Not widened.
