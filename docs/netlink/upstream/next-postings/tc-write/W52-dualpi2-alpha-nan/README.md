# W52: `dualpi2 alpha nan` passes tc's range check and is sent as 0

Write-up: [iproute2-tc-write.md](../../../iproute2-tc-write.md), W52.

## The bug

parse_alpha_beta() (tc/q_dualpi2.c:128-135) uses get_float_min_max()
(lib/utils.c:237), whose check `if (res < min || res > max)` is false for NaN,
so `alpha nan` / `beta nan` is accepted and `(uint32_t)(nan * 256)` (undefined;
0 on x86-64) is sent. The kernel refuses 0 (K48: `Error: integer out of
range.`, rc 2), so nothing wrong is installed, but the error comes from the
kernel with no hint which argument. `alpha inf` is caught by tc.

Fix: write the check as `if (!(res >= min && res <= max))`, which NaN fails;
no libm needed. +1/-1, lib/utils.c only (dualpi2 is the only caller).
`Fixes: 3dfc7dad0a6a` ("Add get_float_min_max() in lib/utils.c").

## Status (2026-11-28, origin/main 35033e47)

Patch: `0001-lib-reject-NaN-in-get_float_min_max.patch`
(subject: `lib: reject NaN in get_float_min_max()`).

- [x] Stock (`unshare -rn`, dummy d0): `tc qdisc add dev d0 root dualpi2 alpha nan`
      (also `beta nan`, `alpha -nan`): `Error: integer out of range.`, rc 2.
- [x] Patched: `Illegal "alpha"` / `Illegal "beta"`, rc 1.
- [x] Unchanged: `alpha 0.15` installs `alpha 0.144531`; `alpha inf` `Illegal
      "alpha"`; `alpha 0` warns and gets the kernel's out-of-range, rc 2;
      `alpha 8388607` installs; `alpha 8388608` kernel out-of-range, rc 2.
- [x] Boundary: min/max themselves still accepted (inclusive comparisons
      unchanged for every non-NaN value).
- [x] ASan/UBSan: patched clean. Stock: no report (the NaN-to-u32 cast is
      float-cast-overflow, not in `-fsanitize=undefined`).
- [x] checkpatch: clean. `git am` alone on base: ok.

## Assessment

- Size: XS
- Repro: command
- Output change: the error moves from the kernel (rc 2) to tc (rc 1). The
  write-up's "sent silently" does not hold at runtime on v7.x kernels: K48
  catches it; the bug is that tc sends it.
- Related: K48; W10 (NaN in get_time). Seen while testing, not addressed:
  ALPHA_BETA_MAX is `(2 << 23) - 1` = 16777215 in *scaled* units but tc
  compares the unscaled value against it, so tc accepts up to 16777215 and the
  kernel rejects anything at or above 8388608 (×256 > its limit); and
  `alpha 0.00390625` (=1/256, sent as 1) reads back `alpha 0.000000`.

Unsent.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: a float range check written with `<`/`>` that NaN passes.
Search: `git grep -n -E 'get_float\(|strtod|strtof' base -- tc lib` and the
range checks next to each.

| Site | Verdict | How checked |
|---|---|---|
| lib/utils.c:237 get_float_min_max() | SAME BUG, fixed | ran |
| tc/q_sfb.c:37 get_prob() `d < 0.0 \|\| d > 1.0` | SAME BUG, not patched here | ran stock: `sfb increment nan` rc 0, installs `increment 0` (silently) |
| tc/tc_util.c:177 parse_percent() `*val > 1.0 \|\| *val < 0.0` | SAME KIND (NaN passes); callers not run with nan | by reading |
| lib/utils.c:223 get_float() | different semantics (no range) | by reading |
| tc/tc_red.c:38 eval_P `prob > 1.0` loop | already guarded (NaN never exceeds 1.0, the loop runs out, returns -1) | by reading |

Result: new sites: tc/q_sfb.c get_prob() accepts NaN and installs 0 silently
(rc 0, ran); tc/tc_util.c parse_percent() has the same check (not run).
Follow-up; same one-line fix shape.
