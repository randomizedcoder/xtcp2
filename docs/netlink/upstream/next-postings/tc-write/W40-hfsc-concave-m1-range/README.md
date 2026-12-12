> **2026-12-03: now patch 8 of [series 3](../../series-3-tc-range-checks/README.md).** Post it from there; the single patch in this folder is the earlier draft.

# W40: `hfsc rt umax 100000 dmax 1us` installs m1 9726Mbit: the concave m1 is not range checked

Write-up: [iproute2-tc-write.md](../../../iproute2-tc-write.md), W40.

## The bug

hfsc_get_sc2() (tc/q_hfsc.c:387) sets `sc->m1 = ceil(1.0 * umax *
TIME_UNITS_PER_SEC / dmax)`, a double, into the `__u32` m1 with no check.
umax 100000 over 1us is 10^11 B/s, stored as 1215752192 (shown as `9726Mbit`).
Out-of-range double to u32 is undefined; x86-64 truncates.

Fix: return `HFSC: umax/dmax is too large.` when the slope exceeds UINT_MAX.
+4/-0, tc/q_hfsc.c only. No `Fixes:`: the unchecked conversion predates
f0bda7e5a52d (2007), which only renamed the constant.

## Status (2026-11-28, origin/main 35033e47)

Patch: `0001-tc-hfsc-reject-a-concave-curve-slope-that-does-not-f.patch`
(subject: `tc: hfsc: reject a concave curve slope that does not fit in 32 bits`).

- [x] Stock (`unshare -rn`, dummy d0, hfsc root 1:):
      `tc class add dev d0 parent 1: classid 1:1 hfsc rt umax 100000 dmax 1us rate 1mbit`
      rc 0, reads `rt m1 9726Mbit d 1us m2 1Mbit`. `umax 4295 dmax 1us` reads `m1 261632bit`.
- [x] Patched: `HFSC: umax/dmax is too large.` / `HFSC: Illegal "rt"`, rc 1,
      no class installed.
- [x] Unchanged: `umax 1500 dmax 10ms rate 1mbit` (`m1 1200Kbit`),
      `umax 5000 dmax 100ms rate 100mbit` (convex), `umax 4294967 dmax 1s`
      (`m1 34359Kbit`, 4294967000 B/s).
- [x] Boundary: `umax 4294 dmax 1us` (4294000000) accepted, `m1 34352Mbit`, as
      before; `umax 4295 dmax 1us` (4295000000 > 2^32-1) rejected.
- [x] ASan/UBSan: patched clean. Stock silent: float-cast-overflow is not in
      `-fsanitize=undefined`.
- [x] checkpatch: clean. `git am` alone on base: ok.

## Assessment

- Size: XS
- Repro: command
- Output change: none (an error for a value that was silently wrong).
- Related: W39 (same function). W43 (another double to u32).

Unsent.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: a computed double stored in a u32 field with no range check.
Search: `git grep -n -E '= *ceil\(|pow\(2, *32\)' base -- tc` and the
`rate64 >= (1ULL << 32)` saturations.

| Site | Verdict | How checked |
|---|---|---|
| tc/q_red.c:174, q_gred.c:267, q_choke.c:159, q_sfq.c:191 (`probability * pow(2, 32)`) | SAME KIND, drafted as W43 | ran |
| tc/q_htb.c:223, q_tbf.c:199, m_police.c:206 rates | already guarded (saturate at ~0U) | by reading |
| tc/q_hfsc.c:396 d (via tc_core_time2ktime) | different bug (W39; negative case noted there) | ran |

Result: no new sites beyond W43.
