# AC60: gate prints negative ipv, max-octets and times as huge unsigned numbers

Write-up: [iproute2-tc-action.md](../../../iproute2-tc-action.md), AC60.

## The bug

ipv (s32) goes through `print_uint "%-10u"`, max-octets (s32) through `print_size()` (u64, so it is
sign-extended), and the three s64 times through `print_lluint()` in JSON. tc's own parser takes
negatives and the kernel stores them. Live, `sched-entry open 200000000ns -2 -3` with
`cycle-time-ext -5` reads back `ipv 4294967294`, `max-octets 1.71799e+10Gb`,
`"cycle_time_ext":18446744073709551611`, `"max_octets":18446744073709551613`.

Fix: `print_int` for ipv, `print_s64` for the times, and treat any negative max-octets like -1
(text `wildcard`, JSON the value): act_gate.c:150 applies the limit only when it is >= 0.
+5/-5. `Fixes: 07d5ee70b5b3` (2020).

## Status (2026-11-27, origin/main 35033e47)

Patch: `0001-tc-gate-print-the-signed-values-as-signed.patch`.

- [x] Stock as above, rc 0. Patched (plain and ASan): `ipv -2`, `max-octets wildcard`, `"cycle_time_ext":-5`,
      `"ipv":-2`, `"max_octets":-3`.
- [x] The message's example was run as written.
- [x] Crafted record with base-time -5000000000 and cycle-time-ext -1: text unchanged (`sprint_time64`
      was already signed).
- [x] Regression: live readbacks of all six kinds, text and `-j`, identical to stock.
- [x] checkpatch: clean. Builds with no new warnings.

## Assessment

- Size: S
- Repro: command
- Output change: text and JSON (only for negative values)
- Related: AC61, AC59 (same file, different lines). Behaviour choice to confirm: text `wildcard` for max-octets
  below -1.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: a signed attribute printed through an unsigned print helper

Search: `git grep -n -E 'rta_getattr_s(8|16|32|64)\(' origin/main -- ':!include'` (20 calls, each followed to its print); `grep -rnoE 'nla_put_s(8|16|32|64)\(' net/sched` in linux v7.4-rc4 (gate, taprio, cake stats only)

| Site | Verdict | How checked |
|---|---|---|
| tc/m_gate.c:403, 406, 494, 502, 510 | this patch | - |
| tc/m_gate.c:470 (priority), 480 (clockid) | already right (print_int; a name) | by reading |
| tc/q_taprio.c:447-466 (s64 times through print_lluint) | same bug, fixed by tc-sched Q59 | Q59 patch read |
| tc/q_taprio.c:610 (txtime-delay) | fixed by tc-sched Q55 (the other way: u32 on the wire) | Q55 subject read |
| tc/q_cake.c signed stats | tc-aqm Q74-Q76 | INDEX.md |
| ip/ipfou.c:284, iplink_bond_slave.c:129, iplink_macvlan.c:266, ipmptcp.c:267, 570, ipnetns.c:300, 307, lib/namespace.c:199 | already right (int variables, print_int or an ifindex lookup) | by reading |

Result: none new (taprio's copies are already Q59 and Q55). A signed attribute read with an unsigned getter would not show in this search outside net/sched

Unsent.
