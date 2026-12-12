# Q54: mqprio and taprio read num_tc, mode, shaper and the priomap unchecked

Write-up: [iproute2-tc-sched.md](../../../iproute2-tc-sched.md), Q54.

## The bug

- mqprio: `num_tc` from the message indexes the 16-entry `count[]`/`offset[]`
  and the stack `min_rate64[]`/`max_rate64[]` (q_mqprio.c:342, 387, 404);
  `TCA_MQPRIO_MODE`/`SHAPER` are read as `__u16` with no length check (:358, :367).
- taprio: `TCA_TAPRIO_ATTR_PRIOMAP` is cast to `struct tc_mqprio_qopt` with no
  length check (q_taprio.c:570) and `num_tc` indexes the arrays (:582).

Fix: two patches, one per file, each applies to origin/main on its own.
mqprio: refuse `num_tc > TC_QOPT_MAX_QUEUE` (message on stderr, return -1) and
compare mode/shaper only when the payload holds a u16; +8/-2,
`Fixes: e1ac5b06f26d`. taprio: return -1 when the priomap is short or
`num_tc` is above 16; +4/-1, `Fixes: 0dd16449356f`.

## Status (2026-11-27, `origin/main` `35033e47`)

- [x] mqprio, crafted records via `tc monitor file`. `q54-tc17` (num_tc 17 and a
      min_rate nest): stock ASan stack-buffer-overflow READ at q_mqprio.c:388;
      patched prints `mqprio: invalid num_tc 17` and no options, rc 0.
      `q54-tc200`: stock prints 200 queue pairs (UBSan index out of bounds at
      :345). `q54-stale` (an empty MODE as the last attribute of a second
      message): stock prints `mode:channel` from the previous message's bytes;
      patched prints no mode.
- [x] taprio. `q54-taprio-short` (4-byte priomap): stock prints
      `map 0 0 0 8 0 5 0 11 ...` (the next attribute's header); patched prints no
      options. `q54-taprio-tc200`: stock prints 200 queues (UBSan at :585);
      patched none.
- [x] Regression: valid records and the nine-kind show script are unchanged.
- [x] checkpatch: clean, both.
- [ ] The over-reads other than the rate arrays stay inside libnetlink's 16K
      receive buffer, so ASan itself does not flag them; evidence is the output.

## Assessment

- Size: S
- Repro: crafted message
- Output change: none for kernel-sent messages
- Related: Q53 (same function, independent); Q65/Q49/Q48 touch the adjacent
  mode/shaper lines in q_mqprio.c and will need a rebase if sent together.

Unsent.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: (a) a count taken from the message bounds a loop over a fixed array; (b) an attribute payload cast to a struct or scalar with no length check.
Search: (a) `git grep -n -E 'for \(.*[<] *=? *[a-z_0-9]+(->|\.)[a-zA-Z_0-9]+ *; *[a-z_]+\+\+' origin/main -- tc ip bridge lib misc genl` (46 loops) and `git grep -n -E 'num_tc|tc_mqprio_qopt' origin/main -- '*.c'`; (b) awk over every .c for `x = RTA_DATA(...)` with no `RTA_PAYLOAD` / `rta_len` in the 8 lines before or 4 after (124 lines: tc 49, ip 53, misc 17, bridge 2, genl 2, lib 1), and `git grep -n -E '(__u8|__u16|__u32|__u64|__s32|int) \*[a-z_0-9]+ *= *RTA_DATA' origin/main`.

| Site | Verdict | How checked |
|---|---|---|
| tc/q_mqprio.c:342,387,404 (num_tc), 358, 367 (mode, shaper) | the mqprio patch | ran (crafted, ASan) |
| tc/q_taprio.c:570, 582 | the taprio patch | ran (crafted) |
| tc/q_netem.c:717, 719 (`NETEM_LOSS_GI`, `NETEM_LOSS_GE` cast to their structs; CORR, REORDER, CORRUPT and RATE beside them are checked) | SAME BUG (b), other qdisc, crafted only | by reading |
| tc/f_u32.c:1337 (`sel->nkeys` keys read, only the header length checked) | SAME BUG (a), other area (filters); write-up L5 of iproute2-tc-filter.md | by reading |
| tc/m_pedit.c:813 (`sel->nkeys`) | SAME BUG (a); drafted as tc-action AC40 | by reading |
| tc/m_mirred.c:330 and the other action PARMS casts | SAME BUG (b); drafted as tc-action AC17, AC21 | by reading |
| ip/iplink_can.c (27 scalar pointers), misc/ss.c:4240,4367,4625, misc/ifstat.c:209 | same idiom (b), other tools; not classified one by one | - |
| tc/q_fq.c:416 weights; tc/em_nbyte.c:119,123 | already guarded | by reading |
| no other user of `num_tc` / `struct tc_mqprio_qopt` | - | grep |

Result: (a) follow-up: tc/f_u32.c:1337 (m_pedit is AC40). (b) tree-wide (124 unchecked casts by the awk, and every `rta_getattr_*()` call is unchecked too): separate cleanup; nearest follow-up tc/q_netem.c:717-719. Neither patch widened.
