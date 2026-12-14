# W26: a 17th ets quantum is written past `quanta[16]`

Write-up: [iproute2-tc-write.md](../../../iproute2-tc-write.md), W26.

## The bug

ets_parse_opt() (tc/q_ets.c:121) stores each quantum with
`quanta[nquanta++] = quantum` and never checks nquanta against the array size,
`TCQ_ETS_MAX_BANDS` (16). A 17th quantum is a stack buffer overflow; what tc
then sends depends on the stack layout. `priomap` in the same parser has its
bound check.

Fix: return an error (`"quanta" has more than 16 elements`) before the store
when nquanta is already 16. +5/-0, tc/q_ets.c only.
`Fixes: d2773f126154` ("tc: Add support for ETS Qdisc").

## Status (2026-11-28, origin/main 35033e47)

Patch: `0001-tc-ets-reject-more-than-16-quanta.patch`
(subject: `tc: ets: reject more than 16 quanta`).

- [x] Stock (`unshare -rn`, lo): `tc qdisc add dev lo root ets quanta 1 2 ... 17`
      rc 2, `Error: sch_ets: Invalid number of bands.` (the plain build survives
      the write, as the write-up says).
- [x] Stock ASan/UBSan: `q_ets.c:121:10: runtime error: index 16 out of bounds
      for type '__u32 [16]'`, then `AddressSanitizer: stack-buffer-overflow ...
      q_ets.c:121 in ets_parse_opt`.
- [x] Patched: `"quanta" has more than 16 elements`, rc 1, nothing sent. ASan/UBSan
      build: no report.
- [x] Boundary: 16 quanta (`quanta 1 ... 16`) rc 0 on both, `tc qdisc show` the
      same (`bands 16 quanta 256 ... 256`, the kernel's minimum); 17 rejected.
- [x] Regression: `bands 16 quanta 1 2 3` installs and reads back the same on
      stock and patched.
- [x] checkpatch: clean (the `Unknown commit id` notes from `--no-tree` aside).
- [x] `git am` alone on origin/main: ok.

## Assessment

- Size: XS obvious
- Repro: command
- Output change: none (a tc error replaces a kernel error)
- Related: W28/W29 (the same kind of overrun in mqprio and taprio `fp`/`max-sdu`).

Unsent.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: an array store `a[n++] = x` with no bound on n.
Search: `git grep -nE '\[[a-z_]+\+\+\] *=' origin/main -- tc/` (6 hits).

| Site | Verdict | How checked |
|---|---|---|
| tc/q_ets.c:121 `quanta[nquanta++]` | THIS BUG | ran stock and patched, plain and ASan |
| tc/q_ets.c:134 `priomap[nprio++]` | already guarded (`nprio > TC_PRIO_MAX`) | by reading |
| tc/q_prio.c:74 `opt.priomap[idx++]` | already guarded (`idx > TC_PRIO_MAX`) | by reading |
| tc/q_netem.c:160 `data[n++]` | already guarded (`n >= maxdata`) | by reading |
| tc/m_ematch.c:189 `argv[i++]` | bounded by the argc it counted and calloc'd | by reading |
| tc/emp_ematch.l:54 `strbuf[strbuf_index++]` | already guarded (enlarges first) | by reading |

Result: none (no new sites).
