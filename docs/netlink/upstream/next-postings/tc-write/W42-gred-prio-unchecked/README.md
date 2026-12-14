# W42: `gred ... prio 300` installs prio 44: prio is strtol'd into a `__u8` unchecked

Write-up: [iproute2-tc-write.md](../../../iproute2-tc-write.md), W42.

## The bug

gred_parse_opt() (tc/q_gred.c:195-199) does `opt.prio = strtol(*argv, NULL,
10); /* some error check here */`. `opt.prio` is the `__u8 prio` of `struct
tc_gred_qopt`. 300 is sent as 44, 256 and `abc` as 0, `-1` as 255, all rc 0.
A prio of 0 is replaced by the kernel's default (8 in grio mode), so `abc`
reads back as `prio 8`.

Fix: get_u8() with `Illegal "prio"`. +4/-2, tc/q_gred.c only. No `Fixes:`: the
line predates 32a121cb ("tc: code cleanup", 2016), which only respaced it.

## Status (2026-11-28, origin/main 35033e47)

Patch: `0001-tc-gred-check-the-per-VQ-prio.patch` (subject: `tc: gred: check the per-VQ prio`).

Setup (`unshare -rn`, dummy d0): `tc qdisc add dev d0 root handle 1: gred setup vqs 4 default 0 grio`,
then `tc qdisc change dev d0 root gred limit 100000 min 10000 max 30000 avpkt 1000 bandwidth 10mbit vq 1 prio P`.

- [x] Stock: P=300 rc 0, `tc -d qdisc show` `vq 1 prio 44`; P=abc rc 0, `prio 8`;
      P=256 rc 0, `prio 8`; P=-1 rc 0, `prio 255`.
- [x] Patched: P=300, 256, abc, -1 each `Illegal "prio"`, rc 1, VQ unchanged.
- [x] Unchanged: P=3 (`prio 3`), P=0 (`prio 8`), P=255 (`prio 255`).
- [x] Boundary: 255 accepted, 256 rejected.
- [x] ASan/UBSan: patched clean; stock silent.
- [x] checkpatch: clean. `git am` alone on base: ok.

## Assessment

- Size: XS
- Repro: command
- Output change: none for valid input. `prio -1` (stock: 255) is now rejected;
  that is the only previously "working" spelling that changes.
- Related: W27 (same narrowing in ets priomap).

Unsent.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: strtol/strtoul with no end-pointer or range check.
Search: `git grep -n -E '= *strto(u?l|ul)\(' base -- tc` (17 hits).

| Site | Verdict | How checked |
|---|---|---|
| tc/q_ets.c:126 priomap (get_unsigned into `__u8`) | SAME KIND, drafted as W27 | ran |
| tc/f_basic.c:43, f_cgroup.c:28, f_matchall.c:43 handle `strtol(handle, NULL, 0)` | same kind (no end check: `handle 1x` is 1), u32 field; not run | by reading |
| tc/em_u32.c:84 offset strtoul(buf, NULL, 0) | same kind, no end check; not run | by reading |
| tc/q_cake.c:301,313, q_netem.c:150, tc_util.c:86-119, f_u32.c:53-67, f_flower.c:1693, m_ematch.c:549, q_dualpi2.c:106 | already guarded (end pointer and/or range checked) | by reading |

Result: no new same-type sites; follow-up: the filter `handle` strtol calls
accept trailing junk (unverified by running).
