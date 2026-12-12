# W27: `ets ... priomap 256` installs band 0: the band is narrowed to a `__u8` before the bound check

Write-up: [iproute2-tc-write.md](../../../iproute2-tc-write.md), W27.

## The bug

ets_parse_opt() (tc/q_ets.c:126-137) parses a priomap band with
get_unsigned() into an `unsigned int`, stores it in `__u8 priomap[]`, and only
later checks `priomap[i] >= nbands`. 256 becomes 0 and passes; 259 becomes 3.

Fix: parse the band with get_u8(), so anything above 255 is `Illegal "priomap"
element`. +2/-2, tc/q_ets.c only. `Fixes: d2773f126154` ("tc: Add support for
ETS Qdisc").

## Status (2026-11-28, origin/main 35033e47)

Patch: `0001-tc-ets-reject-a-priomap-band-that-does-not-fit-in-a-.patch`
(subject: `tc: ets: reject a priomap band that does not fit in a u8`).

- [x] Stock (`unshare -rn`, dummy d0): `tc qdisc add dev d0 root ets bands 4 priomap 256`
      rc 0, `tc -d qdisc show` reads back `priomap 0 3 3 3 ...`.
- [x] Patched: `Illegal "priomap" element`, rc 1, nothing installed.
- [x] Unchanged: `priomap 3 2 1 0` installs as before; `priomap 4` and
      `priomap 255` still `"priomap" element is out of bounds` (rc 1);
      `priomap 4294967296` still `Illegal "priomap" element`.
- [x] Boundary: 255 reaches the bound check as before (out of bounds for 4
      bands); 256 is now rejected at parse time.
- [x] ASan/UBSan: patched clean; stock silent too (the narrowing is
      implementation-defined, not UB).
- [x] checkpatch: clean. `git am` alone on base: ok.

## Assessment

- Size: XS
- Repro: command
- Output change: none (an error for a value that was silently wrong). 256..
  now says `Illegal` rather than `out of bounds`.
- Related: W42 (same narrowing in gred prio).

Unsent.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: a parsed integer stored in a narrower type before (or without) a range check.
Search: `git grep -n -E '= *strto(u?l|ul)\(' base -- tc` (17 hits) and the priomap parsers
(`git grep -n priomap base -- tc`).

| Site | Verdict | How checked |
|---|---|---|
| tc/q_gred.c:197 `opt.prio = strtol()` | SAME BUG, drafted as W42 | ran |
| tc/q_prio.c, q_mqprio.c priomap | already guarded (get_u8 / band check on int) | by reading |
| tc/q_cake.c:301,313 overhead/mpu strtol | already guarded (explicit range check after) | by reading |
| tc/tc_util.c:86-119 get_qdisc_handle/get_tc_classid | already guarded (`> 0xFFFF` checks) | by reading |
| tc/f_u32.c:53-67 htid/hash/nodeid | different semantics (masked into a 32-bit handle) | by reading |
| tc/f_basic.c, f_cgroup.c, f_matchall.c handle strtol | different semantics (u32 handle, no narrowing) | by reading |

Result: no new sites beyond W42.
