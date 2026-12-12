# AC14: police JSON has no rate, burst, mtu, peakrate or avrate

Write-up: [iproute2-tc-action.md](../../../iproute2-tc-action.md), AC14.

## The bug

`print_police()` prints the five with `PRINT_FP`, so `tc -j` shows a policer as index, control_action and
overhead only.

Fix: `PRINT_ANY` with the keys `rate`, `burst`, `mtu`, `peakrate`, `avrate` (the first four are tbf's keys; numbers
in bytes and bytes/s, as tbf prints them). 1 file(s), +5/-5. `Fixes:` 0d5cf51e0d6c (2021).

Patch: `0001-tc-police-print-the-rates-and-sizes-in-JSON.patch`.

## Status (2026-11-27, `origin/main` `35033e47`)

- Stock: `tc -j actions ls action police` -> `{"order":0,"kind":"police","index":9,"control_action":{"type":"reclassify"},"overhead":0,...}`.
- Patched: `..."index":9,"rate":125000,"burst":10240,"mtu":1500,"peakrate":250000,"control_action":...`; parses as JSON.
- Regression: text output of police (plain, `-o`, `-br`, `-s -d`, `filter show`) byte-identical; only `-j` of police differs.
- Not run: `avrate` (the kernel refused `police avrate 1mbit` without an estimator: Invalid argument).
- The message's example was run as written. checkpatch: clean.

## Assessment

- Size: S
- Repro: command
- Output change: JSON (keys added, none removed)
- Related: AC16 (a pps-only policer now shows `"rate":0,"burst":0,"mtu":4294967295` in JSON, as the text does), AC15, AC17, AC37.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: a value printed with `PRINT_FP` only, so it is missing from JSON.

Search: `git grep -nE 'print_[a-z0-9_]+\(PRINT_FP, NULL, *"[^"]*%' origin/main -- '*.c'` (302 lines tree-wide); a script dropped those with a literal argument or with `PRINT_JSON` / `is_json_context` / `open_json` within five lines, leaving 39 (tc 17, ip 18, others 4). All tc/m_*.c lines and the 17 tc ones were read.

| Site | Verdict | How checked |
|---|---|---|
| tc/m_police.c:302-318 | this patch | ran |
| tc/m_police.c:307 `[%08x]` raw burst | different semantics: `-r` debug text, as q_tbf.c does | by reading |
| tc/m_mirred.c:324, m_gate.c (11), m_pedit.c:826/837, m_tunnel_key.c (3), m_ife.c, m_skbmod.c:190, m_bpf.c | already paired with a JSON print, or layout text | by reading |
| tc/q_drr.c:88, 103 | SAME BUG, drafted: tc-sched Q37, Q38 | cross-reference |
| tc/f_flower.c:2484, q_fq_codel.c:311, q_netem.c:776, q_cake.c:635, 793, tc_qdisc.c:268, tc_util.c:566, 848 | already paired, raw or layout text | by reading |
| ip/ipaddress.c:1139-1147 `new-netns`, `new-netnsid`, `new-ifindex` | SAME BUG, another tool: no JSON key | by reading |
| ip/iprule.c:429, 460, 574-575 | already paired (`PRINT_JSON` just above) | by reading |
| the other 13 ip/, devlink, genl, rdma, tipc lines of the 39 | cannot tell: not read | - |

Result: none in tc beyond Q37/Q38. Follow-up: ip/ipaddress.c:1139-1147. The idiom is tree-wide (302 lines, almost all paired).

Unsent.
