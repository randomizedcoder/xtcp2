# W14: `stab mtu 1500` alone fails with no message

Write-up: [iproute2-tc-write.md](../../../iproute2-tc-write.md), W14.

## The bug

parse_size_table() (tc/tc_stab.c:92) returns -1 when check_size_table_opts() is
false (no overhead, mpu or linklayer), and tc_qdisc_modify() returns -1 too.
Neither prints anything.

Fix: print `stab: overhead, mpu or linklayer is required`. +3/-1.
`Fixes: 839c8456fbe0` (2008).

## Status (2026-11-27, origin/main 35033e47)

Patch: `0001-tc-stab-print-a-message-when-the-options-are-not-eno.patch`.

- [x] Stock (`unshare -rn`, lo): `tc qdisc add dev lo root stab mtu 1500 pfifo`,
      `stab tsize 4 pfifo` and `stab pfifo`: no output, rc 255.
- [x] Patched: the message, rc 255, for all three. Same under ASan/UBSan.
- [x] Regression: `stab overhead 8 pfifo` installs; `stab help` prints its usage.
- [x] checkpatch: clean.

## Assessment

- Size: S (the wording is new text; the maintainers may want another)
- Repro: command
- Output change: text (a new stderr line)
- Related: W13 (stab)

Unsent.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: a parser returns an error with no message, so tc exits non-zero and prints nothing.
Search: a script over tc/q_*.c, tc_qdisc.c, tc_class.c, tc_stab.c, tc_util.c, tc_core.c,
tc_red.c, m_estimator.c, then tc/m_*.c, f_*.c, e*_*.c, tc_filter.c: every `return -1;` /
`return 1;` outside a print function with no fprintf/explain/invarg/usage/NEXT_ARG/goto in
the four lines above (68 hits in the first set, 164 in the second). The first set was read;
the ones a command reaches without a caller's message were run.

| Site | Verdict | How checked |
|---|---|---|
| tc/tc_stab.c:92 | this patch | ran |
| tc/q_taprio.c:314-316 (`flags x`), :325-327 (`txtime-delay x`) | SAME BUG, other qdisc, other fix (an `Illegal`-style message per option) | ran stock: `tc qdisc add dev lo root taprio flags x` and `... txtime-delay x`: no output, rc 1 |
| tc/q_netem.c:424, :488 (empty distribution) | SAME BUG, drafted as W25 | cross-reference |
| tc/q_ets.c:120, tc/q_hfsc.c:327/375/410, tc/q_red.c:178, tc/q_dualpi2.c get_packets(), tc/q_sfb.c get_prob(), tc/tc_util.c helpers | already guarded: the callee or the caller prints | ran stock (`ets quanta x`, `hfsc sc foo`, `red ... qevent foo`, `dualpi2 limit x`) or by reading |
| tc/q_netem.c:572-654 (addattr_l failures), :417/:482 (calloc), tc/tc_core.c:205 (malloc) | cannot tell: no command reaches them | by reading |
| tc/m_*.c, f_*.c, em_*.c (164 script hits) | not examined one by one; most are helpers whose caller prints | script only |

Result: follow-up: tc/q_taprio.c:314-316 and :325-327 (silent on a bad `flags` /
`txtime-delay`). The idiom itself is tree-wide (232 bare `return -1`/`return 1` in tc parsers by the script):
separate cleanup; not widened.
