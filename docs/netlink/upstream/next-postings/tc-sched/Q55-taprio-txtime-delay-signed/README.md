# Q55: taprio txtime-delay, netem limit and htb quantum above 2^31 print as negative

Write-up: [iproute2-tc-sched.md](../../../iproute2-tc-sched.md), Q55.

## The bug

`TCA_TAPRIO_ATTR_TXTIME_DELAY` is NLA_U32 in the kernel and parsed with
`get_u32()`, but printed with `rta_getattr_s32()` into a `__u32` and
`print_uint(..., " txtime delay %d", ...)` (q_taprio.c:610-611). Text is signed,
JSON unsigned.

Fix: `rta_getattr_u32()` and `%u`. Widened 2026-11-28 to netem `limit` (`%d` -> `%u`,
q_netem.c:761) and htb `prio`, `quantum`, `r2q` (`print_int` -> `print_uint`,
q_htb.c:292-294, 340). +7/-7, three files. `Fixes: a5e6ee3b3422` (2019) for taprio
only; the netem and htb formats are `%d` since the 2004 import.

## Status (2026-11-27, `origin/main` `35033e47`)

Patch: `0001-tc-print-u32-qdisc-options-as-unsigned.patch`.

- [x] Real kernel, dummy with 8 queues, `flags 0x1 txtime-delay 4000000000` (the
      commands in the message, run as written). Stock: `txtime delay -294967296`,
      JSON `"txtime_delay":4000000000`, rc 0. Patched: `txtime delay 4000000000`.
- [x] Regression: the rest of the nine-kind show output is unchanged; ASan
      run shows the same value (only a taprio parser leak that stock also has).
- [x] checkpatch: clean.
- [x] Widened 2026-11-28: the new sites were run stock against patched, plain and
      ASan; see "Sibling check" below. checkpatch clean on the new patch.
- [ ] Not changed: the three spellings (`txtime-delay` keyword, `txtime delay`
      text, `txtime_delay` key). Renaming any is a script-visible choice.

## Assessment

- Size: S (three qdiscs; the htb part changes JSON for values above 2147483647)
- Repro: command
- Output change: text (taprio, netem, htb) and JSON (htb), only for values above 2147483647
- Related: Q42 also touches q_htb.c (other function; both orders apply)

Unsent.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: a u32 printed through a signed format (`%d` with `print_uint()`, or `print_int()`), so values above 2147483647 show as negative.
Search: `git grep -n -E 'rta_getattr_s(8|16|32|64)\(' origin/main` (20 uses, each read); on a one-statement-per-line copy of every .c: `print_uint\([^;]*"[^"]*%[0-9]*d` (38 statements: tc 12, ip 9, dcb 4, rdma 4, vdpa 4, genl 3, bridge 2), `print_(lluint|u64|luint|hu|hhu)\(` with a signed format (5), `print_(int|s64)\(` with an unsigned format (2). `print_int()` given a u32 with `%d` cannot be found by grep; the htb lines come from write-up Q11 of iproute2-tc-qdisc-class.md.

| Site | Verdict | How checked |
|---|---|---|
| tc/q_taprio.c:610-611 txtime-delay | this patch | ran |
| tc/q_netem.c:761 `limit %d` (write-up Q7) | SAME BUG: WIDENED | ran: `netem limit 3000000000` shows `limit -1294967296`, JSON 3000000000; patched 3000000000 |
| tc/q_htb.c:292-294 prio, quantum; :340 r2q (write-up Q11) | SAME BUG (`print_int`, so text and JSON): WIDENED | ran for quantum: `quantum 3000000000` shows `-1294967296` in `-d` text and JSON; patched 3000000000. prio and r2q cannot be made large on a live kernel (capped), changed for the type only |
| tc/q_htb.c:327 `level` (`print_int`, u32, at most 7) | same idiom, left alone | by reading |
| tc/f_u32.c:1329 mark `success` (`print_int`), tc/em_cmp.c:169, tc/em_meta.c:445 (`%d`) (write-ups F11, F10 of iproute2-tc-filter.md) | SAME BUG, other area (filters, ematch) | by reading |
| tc/q_fq.c:411, q_prio.c:110, f_flower.c:3098-3140, f_route.c:150, m_pedit.c:795 | different semantics (u8 or masked values, cannot reach 2^31) | by reading |
| bridge/fdb.c:290 link-netnsid; ip/iplink_can.c:457-458; ip/ipmptcp.c:416,423; rdma/res-qp.c:35,61; dcb/dcb_pfc.c:102; vdpa/vdpa.c:575,804,809 | same idiom, other tools, values below 2^31 in practice; not classified further | by reading |
| tc/q_taprio.c:595 clockid, ip/ipfou.c:284, ip/iplink_bond_slave.c:129, ip/iplink_macvlan.c:266, ip/ipmptcp.c:267,570, ip/ipnetns.c:300,307 | already right (signed attributes read as signed) | by reading |
| tc/m_gate.c:403-510 | signed values printed unsigned (the reverse); drafted as tc-action AC60 | by reading |

Result: widened (+4 sites in 2 files: q_netem.c:761, q_htb.c:292, 294, 340). New subject `tc: print u32 qdisc options as unsigned`, 3 files, +7/-7. Follow-up: tc/f_u32.c:1329, tc/em_cmp.c:169, tc/em_meta.c:445.

Re-run for the widened patch (plain and ASan): the commands in the message as written; `netem limit 3000000000`; an htb class with `quantum 3000000000 prio 3` under `tc -d class show` and `-j -d`; `tc -d qdisc show` for r2q. Stock and patched values as in the table; small values (`limit 100`, `prio 3`, `r2q 5`) print the same; the nine-kind show output differs only in the txtime line; checkpatch clean; `git am` alone on origin/main; Q42 (also q_htb.c), Q54-taprio, Q58 and Q59 apply on top of it, and it applies on top of Q42. ASan shows only the taprio parser leak that stock has.
