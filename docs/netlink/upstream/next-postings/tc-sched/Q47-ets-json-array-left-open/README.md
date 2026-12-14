# Q47: an ets list with a missing band aborts `tc -j qdisc show`

Write-up: [iproute2-tc-sched.md](../../../iproute2-tc-sched.md), Q47.

## The bug

`ets_print_opt_quanta()` and `ets_print_opt_priomap()` `return -1` after
`open_json_array()` when no band attribute is found from the current offset
(q_ets.c:236-238, 265-267). `print_qdisc()` ignores the result and closes the
options object. On origin/main the result is not just invalid JSON: the writer
asserts (`jsonw_destroy: Assertion 'self->depth == 0' failed`) and tc aborts
with no output.

Fix: `close_json_array(PRINT_JSON, NULL)` before each `return -1`. +2/-0.
`Fixes: d2773f126154` (2020).

## Status (2026-11-27, `origin/main` `35033e47`)

Patch: `0001-tc-ets-close-the-JSON-array-when-a-band-is-missing.patch`.

- [x] Crafted dump reply (`tools/craft.py` `q47-quanta`, `q47-priomap`), fed
      to `tc -j qdisc show dev lo` with the `tools/shim.c` LD_PRELOAD (tc
      monitor has no JSON mode). Stock: "No ETS band quantum", assertion, rc 134.
      Patched: `"quanta":[1500]}}]`, valid JSON, rc 0.
- [x] Text output and a canonical record: unchanged. ASan replay: clean.
- [x] checkpatch: clean.

## Assessment

- Size: XS obvious
- Repro: crafted message
- Output change: none for kernel-sent messages
- Related: Q64 rewrites both loops and removes these error paths. Send Q64 or
  Q47, not both; they conflict.

Unsent.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: `return` (or `goto` past the close) from inside an open JSON array or object, which later trips the json_writer `depth == 0` assertion.
Search: awk over every .c on origin/main, tracking `open_json_(array|object)(` / `close_json_(array|object)(` per function and listing each `return` / `goto` seen at depth > 0 (50 lines in 21 files; read as noted below).

| Site | Verdict | How checked |
|---|---|---|
| tc/q_ets.c:238, 267 | this patch | ran (crafted) |
| tc/m_pedit.c:831 (`keys` array and key object open) | same shape, but only when `asprintf()` fails in `print_pedit_location()`: not reachable in practice | by reading |
| dcb/dcb_apptrust.c:272,278; dcb_buffer.c:193,206; dcb_ets.c:374,408; dcb_maxrate.c:159,166; dcb_pfc.c:235,257 (`dcb -j X show dev D help` or an unknown word returns with the object open; dcb_app.c and dcb_rewr.c use `goto out` and close it) | SAME BUG, other tool (dcb), 5 files | by reading (needs a DCB device; not run) |
| ip/ipaddress.c:1750 (`addr_info` array open, short RTM_NEWADDR) | SAME BUG, other tool, crafted only | by reading |
| rdma/stat.c:308,311 (`lqpn` array), rdma/stat-mr.c:30 | SAME BUG, other tool, malformed reply only | by reading |
| bridge/mdb.c:204 (entry object open, `rt_addr_n2a_r()` NULL) | SAME BUG, other tool, not reachable for the three families handled | by reading |
| ip/ipstats.c:776 (`goto out` with the per-device object open when `desc->show()` fails) | SAME BUG, other tool, error path | by reading |
| bridge/mdb.c:476-498 (`delete_json_obj()` with the top object, and at :483 the `mdb` array, still open when the dump fails) | probably SAME BUG, other tool, error path | by reading; not run |
| dpll/dpll.c:496,714,721; ip/iptuntap.c:280-301; rdma/stat.c:862; ip/iprule.c:536,539 | already guarded or a false hit of the awk (conditional open, label outside the object, the word `goto` in a format) | by reading |
| ip/ipmptcp.c:528; ip/ipneigh.c:396; lib/bpf_legacy.c:185; tipc/link.c:971 | cannot tell: the label or callee was not read to the end | - |

Result: follow-up: dcb (5 files), ip/ipaddress.c:1750, ip/ipstats.c:776, rdma/stat.c:308-311 and stat-mr.c:30, bridge/mdb.c:204 and 476-498. Not widened: no further reachable site in tc. Q64 still supersedes this patch for ets.
