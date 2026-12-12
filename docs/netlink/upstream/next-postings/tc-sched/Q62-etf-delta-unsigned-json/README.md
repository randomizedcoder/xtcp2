# Q62: etf delta and fq weights: negative values are unsigned in JSON

Write-up: [iproute2-tc-sched.md](../../../iproute2-tc-sched.md), Q62.

## The bug

`delta` is `__s32` in `struct tc_etf_qopt` but printed with
`print_uint(PRINT_ANY, "delta", "delta %d ", ...)` (q_etf.c:130): `%d` in text,
unsigned in JSON.

Fix: `print_int()`. Widened 2026-11-28 to the fq band weights (`int`, same
`print_uint(..., "%d ", ...)`, q_fq.c:421). +2/-2, two files. `Fixes: 7da5ef22009a`
(2018) and `567eb4e41045` (2023; Eric Dumazet on Cc).

## Status (2026-11-27, `origin/main` `35033e47`)

Patch: `0001-tc-etf-fq-print-signed-values-with-print_int.patch`.

- [x] The kernel refuses a negative delta: `etf delta -5 clockid CLOCK_TAI` gives
      "Error: Delta must be positive.", rc 2. So crafted only.
- [x] Crafted dump reply (`q62`, delta -5, via `tools/shim.c`). Stock: text
      `delta -5`, JSON `"delta":4294967291`. Patched: `"delta":-5`.
- [x] Regression: a real etf (`delta 300000`) prints the same in text and JSON.
- [x] checkpatch: clean.
- [x] Widened 2026-11-28: the new sites were run stock against patched, plain and
      ASan; see "Sibling check" below. checkpatch clean on the new patch.

## Assessment

- Size: XS obvious
- Repro: crafted message
- Output change: none for kernel-sent messages
- Related: Q63 (same file, usage text)

Unsent.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: a signed 32-bit value passed to `print_uint()` with `%d`: signed in text, unsigned in JSON.
Search: on a one-statement-per-line copy of every .c: `print_uint\([^;]*"[^"]*%[0-9]*d` (38 statements: tc 12, ip 9, dcb 4, rdma 4, vdpa 4, genl 3, bridge 2), each tc one read for the type of its argument; every `__s32` / `int` field of include/uapi/linux/pkt_sched.h traced to its printer.

| Site | Verdict | How checked |
|---|---|---|
| tc/q_etf.c:130 delta | this patch | ran (crafted) |
| tc/q_fq.c:421 band weights (`const int *`, kernel `s32`) | SAME BUG: WIDENED | ran (crafted TCA_FQ_WEIGHTS {-5, 1000, 2000} as a dump reply): stock text `weights -5 1000 2000`, JSON `[4294967291,1000,2000]`; patched `[-5,1000,2000]` |
| tc/q_taprio.c:611 txtime-delay, tc/q_netem.c:761 limit | the reverse (u32 with `%d`); drafted as Q55 | ran |
| tc/m_gate.c:403-406 ipv, max-octets | SAME BUG, other area; drafted as tc-action AC60 | by reading |
| tc/q_fq.c:411, q_prio.c:110, f_flower.c:3098-3140, f_route.c:150, m_pedit.c:795,826 | different semantics (unsigned u8 / masked values; only the format letter is off) | by reading |
| tc/q_cbs.c, q_htb.c tokens, q_sfq.c allot, q_codel.c, q_fq_codel.c, q_dualpi2.c credit, q_cake.c deficit | already right (`print_int`) | by reading |
| the 26 statements outside tc/ | read for value range only (see Q55); argument types not checked | - |

Result: widened (+1 site: q_fq.c:421). New subject `tc: etf, fq: print signed values with print_int`, 2 files, +2/-2, second `Fixes: 567eb4e41045`, Eric Dumazet added to Cc (2023 commit).

Re-run for the widened patch (plain and ASan): crafted `q62` (etf delta -5) and `fq-neg` / `fq-ok` (fq weights, added to `../tools/craft.py`) as dump replies through `tools/shim.c`, text and `-j`; values as in the table, a well-formed weights reply unchanged. Live: tc refuses `fq weights -5 1000 2000` (`"weight" element -5 too small`, rc 1), so crafted only; a real `fq weights 500000 100000 50000` and a real etf print the same before and after, text and JSON. checkpatch clean; `git am` alone on origin/main.
Seen while here, not fixed: the JSON keys of the two fq arrays are `"weights "` and `"priomap "`, with a trailing space (q_fq.c:409, 419).
