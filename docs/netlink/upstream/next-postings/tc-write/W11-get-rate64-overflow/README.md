# W11: `rate nan` is accepted and `rate inf` is 0: get_rate64() has no range check

Write-up: [iproute2-tc-write.md](../../../iproute2-tc-write.md), W11 (covers W12's
`inf`/`nan`). The function is in lib/utils_math.c:74, not tc_util.c as the
write-up says.

## The bug

get_rate64() converts the double to `__u64` with no check. get_rate() next to
it has had an overflow test since a303853e844c (2013).

Fix: `if (isnan(bps) || bps >= (double)ULLONG_MAX) return -1;` before the conversion (2026-11-28; the earlier draft copied get_rate()'s test after it). +3/-0.
`Fixes: 8334bb325d51` ("htb: support 64bit rates", 2013).

## Status (2026-11-27, origin/main 35033e47)

Patch: `0001-lib-get_rate64-reject-overflow-and-NaN.patch`.

- [x] Stock (`unshare -rn`, lo): `tc qdisc add dev lo root tbf rate nan burst 10k limit 10k`
      rc 0, shows `rate 0bit`. `rate inf` and `rate 1e30bit`: read as 0, so
      `the "rate" parameter is mandatory`. `htb rate nan`: class added, rc 0.
      `htb rate 1mbit ceil inf`: accepted, rc 0.
- [x] Patched: each is `illegal value for "rate"` / `Illegal "rate"` /
      `Illegal "ceil"`, rc 1. Same under ASan/UBSan, no sanitizer report.
- [x] Regression: `rate 1mbit`, `100gbit`, `1.5kbit` show the same values.
- [x] checkpatch: clean.

## Assessment

- Size: XS obvious
- Repro: command
- Output change: none (a new error for values that were silently wrong)
- Related: W12 (same strtod), W10. Like get_rate(), the test converts an
  out-of-range double first, which is formally undefined; it is the idiom
  already used in this file.

Unsent.

## Sibling check (2026-11-28, origin/main 35033e47)

Done in [series-2-lib-overflow](../../series-2-lib-overflow/) (1/2). Result: patch unchanged; its siblings `get_time()`, `get_time64()` and `get_time_rtt()` are fixed by W10, sent with it as 2/2.
