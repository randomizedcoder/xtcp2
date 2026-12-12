# W10: `target 5000s` installs 705s: the time parsers do not check the range

Write-up: [iproute2-tc-write.md](../../../iproute2-tc-write.md), W10.

## The bug

get_time() (lib/utils.c:1696) scales the value to microseconds as a double and
stores it in an `unsigned int` with no range check. 5000s is 5000000000 us,
stored as 705032704; 4294.967296s is stored as 0.

Widened 2026-11-28: get_time64() (lib/utils.c:1795, `*time = nsec` into an
`__s64`) and get_time_rtt() (lib/utils.c:311, `*val = t` into an `unsigned int`)
have the same gap. `fq horizon 10000000000s` installs 1.87e+03s;
`ip route ... rto_min 4294968s` installs 705ms.

Fix: return -1 when the value is out of range, in all three (`> UINT_MAX`
twice; `>= (double)LLONG_MAX`, i.e. 2^63, in get_time64). +9/-0, lib/utils.c
only. `Fixes: abf70ef494fd` (2018) covers get_time64() only; get_time() is the
2004 import and get_time_rtt()'s line predates its 2011 rename, so no tag for
those two.

## Status (2026-11-27, origin/main 35033e47)

Patch: `0001-lib-reject-a-time-that-does-not-fit-the-result-type.patch`
(subject: `lib: reject a time that does not fit the result type`).

- [x] Stock (`unshare -rn`, lo): `tc qdisc add dev lo root fq_codel target 5000s`
      rc 0, shows `target 705s`; `interval 4294.967296s` rc 0, sent as 0.
- [x] Patched: `Illegal "target"` / `Illegal "interval"`, rc 1, nothing
      installed. Same under ASan/UBSan.
- [x] Regression: `target 4294s`, `target 5ms`, `target 4294967295us` accepted
      as before; `4294967296us` now rejected; `netem delay 5000s` (get_time64)
      unchanged.
- [x] 2026-11-28, widened patch (`unshare -rn`, lo; plain and ASan/UBSan):
      - stock `tc qdisc add dev lo root fq horizon 10000000000s` rc 0, shows
        `horizon 1.87e+03s`; patched `Illegal "horizon"`, rc 1. `horizon 5s` as before.
      - stock `netem delay 10000000000s` and `delay 9223372037s`: the kernel's
        `Error: negative latency.`, rc 2; patched `Illegal "latency"`, rc 1.
        `delay 9223372036s` and `delay 100ms 10ms` install as before.
      - stock `ip route add 10.10.0.0/24 dev lo rto_min 4294968s` rc 0, shows
        `rto_min lock 705ms`; `rto_min 4294967296` shows `1ms`; `rtt 5000000s`
        shows `rtt 168162s`. Patched: `Error: argument "..." is wrong: "rto_min"
        value is invalid` (or `"rtt"`), rc 255. `rto_min 4294967s`,
        `rto_min 4294967295`, `rto_min 3.5ms rtt 300ms rttvar 2s` as before.
      - the get_time() cases above re-run, same results. `git am` alone on
        origin/main: ok. m_gate (the other get_time64 caller) not run.
- [x] checkpatch: clean.

## Assessment

- Size: S (every caller of get_time(), get_time64() and get_time_rtt(), in tc
  and in `ip route`, now rejects what used to wrap)
- Repro: command
- Output change: none (a new error for values that were silently wrong)
- Related: W11 (same kind of check in get_rate64). `nan` still passes
  get_time(); not addressed. `floor()` was avoided: `ip` does not link libm.

Unsent.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: a parsed `double` is scaled and stored in an integer with no range check.
Search: `git grep -n -E 'strtod|strtold|strtof|atof|sscanf\([^)]*%l?[fg]' origin/main -- ':!include/uapi'`
(17 hits) and `git grep -n -E 'get_time64|get_time_rtt|get_ticks|time2tick|time2ktime' origin/main`.

| Site | Verdict | How checked |
|---|---|---|
| lib/utils.c:1795 get_time64() | SAME BUG, widened | ran stock and patched (fq horizon, netem delay) |
| lib/utils.c:311 get_time_rtt() | SAME BUG, widened | ran stock and patched (ip route rto_min, rtt) |
| lib/utils_math.c:76 get_rate64() | SAME BUG, drafted as W11 | cross-reference |
| lib/utils_math.c:42 get_rate(), :109 get_size64() | already guarded (`!= floor()`) | by reading |
| lib/utils_math.c:150 get_size() | already guarded (`> UINT_MAX`) | by reading |
| lib/utils.c:230, 244 get_float*() | different semantics (stored as float) | by reading |
| tc/q_sfb.c:36 get_prob(), tc/tc_util.c:177 parse_percent() | already guarded (0..1) | by reading |
| tc/q_red.c:94, q_gred.c:190, q_choke.c:90, q_sfq.c:129 (`%lg` probability) | different semantics (a probability; tc_red_eval_P() bounds the result; trailing text is the W18 pattern) | by reading |
| ip/iproute.c:1335-1341 (`rtt`: get_time_rtt() result times 8, `rttvar` times 4, in a u32) | SAME KIND, different fix (in the caller) | ran: patched `ip route add 10.10.0.0/24 dev lo rtt 1000000s` still shows `rtt 463129s` |
| tc/tc_core.c:37 tc_core_time2ktime() (`time * clock_factor` returned as unsigned; hfsc `d`) | cannot tell: clock_factor is 1 here, `hfsc ... d 5s` reads back 5s | ran stock |
| misc/arpd.c:614 (`poll_timeout = 1000 * strtod()`) | same kind, other tool, int result | by reading |
| misc/nstat.c:126 | different semantics (reads its own history file) | by reading |

Result: widened (+2 sites: get_time64(), get_time_rtt()). Follow-up: ip/iproute.c
`rtt`/`rttvar` multiply after the parse and still wrap; misc/arpd.c:614.

**2026-11-28 (later):** message rewritten fix-first; the earlier widened text
credited `fq horizon` to `get_time64()`, but horizon uses `get_time()`. The
three commands now in the message were run as written on stock and patched.
Two `Fixes:` tags (get_time_rtt `54e0b2e71d72`, get_time64 `abf70ef494fd`);
`get_time()` predates the history. Also queued as 2/2 of
[series-2-lib-overflow](../../series-2-lib-overflow/).

**2026-11-28 (later):** NaN rejection added (`isnan()` in `get_time()` and `get_time64()`); the patch here is the same as `series-2-lib-overflow` 2/2.
