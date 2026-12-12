# Q63: etf's usage leaves out `skip_sock_check`

Write-up: [iproute2-tc-sched.md](../../../iproute2-tc-sched.md), Q63.

## The bug

`explain()` (q_etf.c:25) lists `[offload] [deadline_mode]` but not
`skip_sock_check`, which the parser accepts (q_etf.c:85) and tc-etf(8)
documents.

Fix: add `[skip_sock_check]` on a continuation line of the usage. +1/-0.
`Fixes: d9114263d00d` (2019).

## Status (2026-11-27, `origin/main` `35033e47`)

Patch: `0001-tc-etf-add-skip_sock_check-to-the-usage.patch`.

- [x] `tc qdisc add dev lo root etf help`: stock prints two lines without it,
      rc 1; patched prints the extra `[skip_sock_check]` line, rc 1.
- [x] checkpatch: clean.
- [ ] Not changed: the other half of Q63, `"skip_sock_check %s"` having no
      trailing space. It is the last field, nothing is glued to it
      (`... skip_sock_check on$`), so there is no visible defect to fix.

## Assessment

- Size: XS obvious
- Repro: command
- Output change: usage text only
- Related: Q62 (same file)

Unsent.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: a keyword the parser accepts (and the man page documents) is missing from the usage text.
Search: script over tc/q_*.c, m_*.c, f_*.c, em_*.c, tc_qdisc.c, tc_class.c, tc_filter.c: every word in `strcmp(*argv, "W")` / `matches(*argv, "W")` that appears in no usage or `fprintf(stderr, ...)` string of the same file (about 150 words; aliases, `help`, and `[no]x` spellings dropped by hand), then `tc ... KIND help` on stock for the candidates.

| Site | Verdict | How checked |
|---|---|---|
| tc/q_etf.c:25 skip_sock_check | this patch | ran |
| tc/q_taprio.c:32-43 `explain()`: no `max-sdu`, `cycle-time`, `cycle-time-extension`, `flags` (parsed at :225, 275, 287, 308; max-sdu is in tc-taprio.8) | SAME BUG, other qdisc | ran `tc qdisc add dev lo root taprio help` on stock |
| tc/q_dualpi2.c usage: no `l4s_ect` / `any_ect` (parsed at :216-218) | SAME BUG, other qdisc | ran `... dualpi2 help` on stock |
| tc/q_cake.c:74-89: none of the overhead keywords (`docsis`, `ethernet`, `ether-vlan`, `pppoe-*`, `bridged-*`, `ipoa-*`, `pppoa-*`, `via-ethernet`) | same shape; may be deliberate brevity (the man page lists them) | ran `... cake help` on stock |
| tc/m_mpls.c `dec_ttl`; m_police.c `mpu`, `index`; m_gate.c `index`; m_pedit.c `preserve`; m_csum.c `iph`; f_flower.c `hw_tc`; tc_qdisc.c `link` | flagged by the script and absent from the `help` output; not checked against the parser one by one | ran `help` only |
| q_fq.c `nopacing`, `horizon_cap`; q_fq_codel.c / q_fq_pie.c `noecn`; q_red.c `adaptative`; q_netem.c `drop`; q_htb.c `buffer`, `cbuffer`, `maxburst` | already there in `[no]x` / `{a|b}` form, or undocumented aliases | by reading |
| ip/, bridge/, devlink/ usage texts | not searched | - |

Result: tree-wide (at least 10 files in tc/ alone): separate cleanup. Not widened. Nearest follow-up: tc/q_taprio.c usage (4 keywords), tc/q_dualpi2.c usage (2).
