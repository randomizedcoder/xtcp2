# Q59: taprio prints a negative base-time as a huge unsigned number in JSON

Write-up: [iproute2-tc-sched.md](../../../iproute2-tc-sched.md), Q59.

## The bug

base-time, cycle-time and cycle-time-extension are s64 (`rta_getattr_s64`)
but go through `print_lluint()` with `%lld` (q_taprio.c:449-467): signed in
text, unsigned in JSON. The write-up lists it as latent; it is reachable: the
kernel accepts `base-time -5`.

Fix: `print_s64()` with `PRId64` for all three. +7/-7.
`Fixes: 0dd16449356f` (2018).

## Status (2026-11-27, `origin/main` `35033e47`)

Patch: `0001-tc-taprio-print-the-schedule-times-as-signed-in-JSON.patch`.

- [x] Real kernel (the commands in the message, run as written). Stock:
      `"base_time":18446744073709551611`, text `base-time -5`. Patched:
      `"base_time":-5`, text unchanged.
- [x] Crafted reply with all three negative (`q59`, via `tools/shim.c`): stock
      JSON has three 1844674407370955xxxx values; patched -5, -6, -7.
- [x] Regression: nine-kind show output unchanged (positive values).
- [x] checkpatch: clean.

## Assessment

- Size: XS obvious
- Repro: command
- Output change: JSON (only for negative values, which were wrong)
- Related: Q58 moves `print_nl()` calls in the same file, different lines.

Unsent.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: a signed 64-bit (or 32-bit) value passed to an unsigned JSON printer, so a negative value is a huge number under `-j`.
Search: `git grep -n -E 'rta_getattr_s(8|16|32|64)\(' origin/main` (20 uses); on a one-statement-per-line copy of every .c: `print_(lluint|u64|luint|hu|hhu)\(` with `%d`/`%ld`/`%lld` (5 statements), `print_(int|s64)\(` with `%u` (2); every `__s32` / `__s64` / `int` field of include/uapi/linux/pkt_sched.h traced to its printer in tc/q_*.c.

| Site | Verdict | How checked |
|---|---|---|
| tc/q_taprio.c:448,456,464 | this patch | ran |
| tc/m_gate.c:494-515 base-time, cycle-time, cycle-time-ext (s64 through `print_lluint(PRINT_JSON, ...)`) and ipv, max-octets | SAME BUG, other area (actions); drafted as tc-action AC60 | by reading |
| tc/q_etf.c:130 delta, tc/q_fq.c:421 weights (s32 / int through `print_uint`) | SAME BUG, 32-bit; drafted as Q62 (widened to fq) | ran (crafted) |
| tc/q_cake.c:697 drop_next (negative only in text) | drafted as tc-aqm Q76 | by reading |
| tc/q_fq.c:539 `time_next_delayed_flow` (s64 through `print_lluint`) | already guarded (`> 0`) | by reading |
| tc/q_netem.c:847-852 slot delays (s64 into a `__u64` helper) | cannot tell: tc refuses a negative slot (`Unknown slot parameter: -1ms`), no crafted reply tried | ran the parser only |
| ip/iptuntap.c:412,415 owner, group (`long` through `print_u64`, `%ld`) | already guarded (`!= -1`) | by reading |
| tc/q_cbs.c:122-126, q_htb.c:376-377, q_sfq.c:224,268, q_codel.c:173, q_fq_codel.c:293,305, q_dualpi2.c:517, q_cake.c:679 | already right (`print_int`) | by reading |
| ip/, bridge/, devlink/, rdma/ signed attributes read with other getters | not searched by type | - |

Result: none new in tc qdiscs (the siblings are Q62, AC60, Q76). Not widened. Open: netem slot (cannot tell).
