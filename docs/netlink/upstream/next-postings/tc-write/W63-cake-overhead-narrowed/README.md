# W63: `cake overhead 4294967296` installs overhead 0: strtol narrowed to int before the range check

Write-up: [iproute2-tc-write.md](../../../iproute2-tc-write.md), W63.

## The bug

cake_parse_opt() (tc/q_cake.c:301, :313) stores strtol()'s long in the
int `overhead` / `mpu` and range-checks the int. On LP64,
4294967296 becomes 0 and 4294967552 becomes 256, both in range. An empty
argument is accepted as 0 too (strtol consumes nothing; `*p` is the NUL).

Fix: parse into a `long val`, check `p == *argv` and the range on the
long, then assign. +8/-4, tc/q_cake.c only.
`Fixes: 714444c0cb26 ("Add support for CAKE qdisc")`. The literal
`\\n` in the same messages is W62, untouched.

## Status (2026-11-28, origin/main 35033e47)

Patch: `0001-tc-cake-range-check-overhead-and-mpu-before-narrowin.patch`
(subject: `tc: cake: range-check overhead and mpu before narrowing to int`).

- [x] Stock: `tc qdisc add dev lo root cake overhead 4294967296` rc 0, shows
      `overhead 0`; `overhead 4294967552` rc 0, `overhead 256`; `overhead ''`
      rc 0, `overhead 0`; `mpu 4294967296` and `mpu ''` rc 0, no mpu.
- [x] Patched: all five `Illegal "overhead"` / `Illegal "mpu"`, rc 1.
- [x] Unchanged: `overhead 18 mpu 64`, `ethernet` (overhead 38 mpu 84).
- [x] Boundary: `overhead 256`, `-64`, `mpu 256` accepted; `overhead 257`,
      `-65`, `mpu 257` rejected; same on both.
- [x] ASan/UBSan: patched clean; stock reports nothing (narrowing is
      implementation-defined, not UB).
- [x] checkpatch: clean. `git am` alone: ok.

## Assessment

- Size: XS
- Repro: command
- Output change: none
- Related: W62 (same messages), W42 (gred prio strtol into a u8).

Unsent.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: strtol()/strtoul() result stored in a narrower type before (or without) a range check.
Search: `git grep -n -E '= *strto(l|ul)\(' origin/main -- tc` (17 hits).

| Site | Verdict | How checked |
|---|---|---|
| tc/q_cake.c:301 overhead, :313 mpu | THE BUG | ran stock and patched |
| tc/q_gred.c:197 prio | SAME KIND, W42 (not drafted here) | cross-reference |
| tc/q_dualpi2.c:106 | already guarded (unsigned long, ERANGE and empty checked) | by reading |
| tc/q_netem.c:150 (distribution file) | same kind (long into an int16 table, no range check), but it reads a distribution file, not argv | by reading |
| tc/f_basic.c:43, f_cgroup.c:28, f_matchall.c:43 handle | same kind (long into u32 handle, no end check), other subsystem | by reading |
| tc/tc_util.c:86-119, f_u32.c:53-67, em_u32.c:84, m_ematch.c:549, f_flower.c:1693 | handle/hex parsers, out of scope | by reading |

Result: no new site in the qdisc parsers; filter handle parsers noted as a follow-up.
