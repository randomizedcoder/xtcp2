# Series 2: lib, reject rates, sizes and times that overflow or are NaN

**2026-12-08 17:00 PST: v2 SENT** (log in `sent-v2.txt`; the cover also says how it was tested). `[PATCH iproute2-next v2 0/5]`, files `v2-*.patch`, on
iproute2-next `06b62d17`. Stephen on v1: belongs in iproute2-next, `Fixes:` not warranted. v2 drops every `Fixes:` tag,
trims the messages and the Cc list (Stephen, David, Jamal); the code is unchanged (same patch-ids). Re-run on next:
`test-matrix.sh` 9 rows differ on stock, 0 patched; `boundary-test.c` 14 fail, 0; static compare 0 new; builds after each
patch; checkpatch clean. arm64, MSan and fuzz not re-run. v1 as sent 2026-12-02 is in `sent-v1/`.

Everything below describes v1.

`[PATCH iproute2 0/5] reject rates, sizes and times that overflow or are NaN`.
To netdev; Cc Stephen Hemminger, David Ahern, Jamal Hadi Salim, plus `Fixes:` authors: Eric Dumazet (0/5, 1/5, 3/5), Odin Ugedal (0/5, 3/5), Jay Vosburgh (0/5, 2/5). Dave Taht (4/5) is left off: he died in 2025.
Base: `origin/main` `d7e038f9` (2026-12-02). **Sent 2026-12-02.**

| # | Patch | Change |
|---|---|---|
| 1/5 | `lib: get_rate64: reject overflow and NaN` | range and NaN check before the conversion; +3; `Fixes: 8334bb325d51` |
| 2/5 | `lib: get_size: do not copy the size out when get_size64() fails` | `*size` is stored only on success; +1/-2; `Fixes: 8798ab4c4c02` |
| 3/5 | `lib: test for overflow before converting a rate or size` | `get_rate()` and `get_size64()` test first, and cover NaN; +5/-7; `Fixes: a303853e844c`, `e07c57e94e27` |
| 4/5 | `lib: reject a time that does not fit the result type` | `get_time()`, `get_time64()`, `get_time_rtt()`; +9; two `Fixes:` |
| 5/5 | `ip route: reject an rtt or rttvar that overflows when scaled` | `rtt` ×8, `rttvar` ×4; +4/-2; `Fixes: 54e0b2e71d72` |

## Limits (why each comparison is what it is)

| Function | Result | Refused when | Why |
|---|---|---|---|
| `get_rate()` | u32, truncates | `floor(bps) > UINT_MAX` | keeps `UINT_MAX + .5` accepted, as today |
| `get_rate64()`, `get_size64()` | u64 | `>= (double)ULLONG_MAX` | `ULLONG_MAX` rounds to 2^64 as a double; `>` would let 2^64 through. The cast silences clang. |
| `get_time()` | u32, truncates | `>= (double)UINT_MAX + 1` | keeps `UINT_MAX + .5` accepted, as today. The cast is required: without it `UINT_MAX + 1` is 0 and every time is refused (said in the message). Not `floor()`: `lib/utils.c` is linked into `ip`, `bridge` etc. without `-lm` (tested: undefined reference at -O0 to -O2). |
| `get_time64()` | s64 | `>= (double)LLONG_MAX` | `LLONG_MAX` rounds to 2^63 |
| `get_time_rtt()` | u32, rounds up | `> UINT_MAX` | `UINT_MAX + .5` would round up and wrap to 0 |

## How to test

Build stock (`origin/main`) and patched with `-fsanitize=undefined,float-cast-overflow`, then:

- `boundary-test.c`: table-driven, calls the seven helpers directly, exit status is the number of failed rows (build line in its header). Stock: 14 of 40 fail, 6 sanitizer reports (`boundary-stock.txt`). Patched: 0 fail, 0 reports (`boundary-patched.txt`).
- `unshare -rn sh test-matrix.sh TREE assert`: 35 tc/ip commands with the expected result for the patched build. Stock: 9 rows differ, 14 sanitizer reports (`test-stock.txt`). Patched: 0 differ, 0 reports (`test-patched.txt`).

## Verification (2026-12-02 night, `verify/`)

Stock is `origin/main` `d7e038f9`; patched is the series on top. Results are in `verify/results/`.

| Check | Script | Stock | Patched |
|---|---|---|---|
| clang-tidy (bugprone, cert, analyzer), Clang analyzer + conversion/lifetime warnings, cppcheck, `gcc -fanalyzer` on the three touched files | `static.sh` | analyzer reports 2/5: `Assigned value is uninitialized` in `get_size()` | that report is gone; **no new finding from any tool** |
| Model comparison, 29094 generated inputs, x86-64, UBSan + float-cast | `difftest.py`, `dump.c` | differs on 5992 rows, 6 sanitizer sites | agrees on every row, 0 reports |
| Same inputs, arm64 (`qemu-aarch64`, real `lib/` cross-built) | `arm64.sh` | differs on 6021 rows (29 more: `get_size64()` accepts 2^64 and up) | agrees on every row |
| Boundary test on arm64 | `arm64.sh` | 15 of 40 fail | 0 fail |
| MemorySanitizer, boundary test | `msan.sh` | 1 report (use of uninitialized value) | 0 reports, 0 fail |
| libFuzzer + ASan + UBSan + float-cast, all seven parsers | `fuzz.sh`, `fuzz.c` | aborts on the first input | 96 million runs in 300 s, clean |

Notes:

- `difftest.py` holds an independent model written from the documented units (scale, then accept only if the result fits; rtt rounds up). It covers decimal forms, `inf` and `nan`; hex input is not modelled. Inputs sit around every limit (three neighbouring doubles each side) for every unit, plus specials and seeded random values.
- The MemorySanitizer report is in the test's `main()`, which reads the size after a failure on purpose. Real callers test the return first, so they do not trip it.
- The lifetime checks from the ClickHouse flake (`-Wdangling*`, `-fexperimental-lifetime-safety`) were run and report nothing here; they target C++ views and owners, and these functions hold no pointers past a call.
- The scripts carry this machine's scratch and nix store paths; treat them as a record, and adjust paths to re-run.

## Every float-to-integer conversion in the tree

`verify/float-to-int.query` (clang-query over the compile database, implicit and explicit casts): 54 sites in 258 files (`results/float-to-int-sites.txt`); the generated `tc/emp_ematch.lex.c` did not parse. `misc/arpd.c` is not built here (no Berkeley DB), so it is not in the count.

| Sites | Count | Status |
|---|---|---|
| `lib/utils.c`, `lib/utils_math.c` | 6 | guarded by this series |
| `netem/*.c` table generators | 9 | build-time tools, no user input |
| `misc/ifstat.c`, `misc/rtacct.c` | 7 | print paths |
| `tc/q_htb.c`, `tc/q_tbf.c` print, `tc/tc_core.c` | 14 | print or kernel-value paths; not triaged further |
| `tc/q_tbf.c:211` | 1 | **new finding**: `tbf rate 4gbit burst 10k latency 4000s` converts 2e12 to u32 (sanitizer report, accepted) |
| `tc/q_red.c:174`, and the same line in `q_gred.c`, `q_choke.c`, `q_sfq.c` | 4 | **new finding**: `probability 1` gives 2^32, which does not fit u32; `probability 2` is accepted (red run; the other three by reading) |
| `tc/q_hfsc.c:387`, `:396` | 2 | **new finding** at `:387`: `hfsc sc umax 4000mb dmax 1us rate 1bit` converts 4e15 to u32 (run); `:396` not triaged |
| `tc/q_netem.c:95`, `tc/q_sfb.c:39`, `tc/q_dualpi2.c` (5), `tc/tc_red.c:90` | 8 | out-of-range input was refused for the options tried (`probe-siblings.sh`: netem loss, sfb, dualpi2); `tc_red.c:90` not triaged |
| `ip/iplink_can.c` (3) | 3 | `sample-point` cast: `get_float()` result times 1000 with no range check, by reading; not run (needs a CAN device) |

The three new findings are tc qdisc option parsing, not the lib helpers: follow-up series, not added here. Investigated later the same night: [../float-to-int-followups/README.md](../float-to-int-followups/README.md) (the red and hfsc ones were already drafted as W43, W40, W38, W39; tbf latency is new).

## Status (2026-12-11): superseded, David asked to drop it

David Ahern asked for a rebase on 2026-12-11. There is nothing to rebase: Andrii Tereshchenko's merged commits
(`b52a59c6`, `f337ebd5`, `c22bc359`) cover every case. `test-matrix.sh` on plain iproute2-next `4ee530ba`: 0 of 35
rows differ from expected ([log](test-next-4ee530ba.txt)). The `get_size()` change of 2/5 is in the tree as well.
[Draft reply](reply-to-david-draft.txt) asks him to drop v1 and v2. Sent 2026-12-11 17:52 PST.

## Status (2026-12-02)

**SENT 2026-12-02 22:40 PST** to netdev (Cc Stephen Hemminger, David Ahern, Jamal Hadi Salim, Eric Dumazet, Odin Ugedal, Jay Vosburgh) with the user's approval: `[PATCH iproute2 0/5] reject rates, sizes and times that overflow or are NaN`, cover Message-ID `20261203064014.2272012-1-…`, on `origin/main` `d7e038f9`. All six accepted (250). Log in `sent.txt`. Next: wait for review; check Gmail and `origin/main`.

- [x] Both tests above run on stock and patched. Every command in the commit messages was run as written.
- [x] 2/5: all 28 callers of `get_size()` test its return value (`git grep`), so none relied on the copied-out value. The harness shows stock overwrites the caller's value on failure and patched leaves it alone. The uninitialized read itself was not run under MemorySanitizer.
- [x] 3/5: no visible change on x86 for valid or invalid input; it removes the undefined conversion (stock reports it under the sanitizer). The arm64 `get_size64()` case (2^64 accepted as `UINT64_MAX`) was run earlier with a harness under `qemu-aarch64`, not with tc on arm64 hardware (see HISTORY.md).
- [x] 4/5: `fq_codel target 4294967295.5us` is still accepted (truncates), `4294967296us` is refused.
- [x] clang 21 build of `lib` and `ip`: no warning in the touched files. gcc: none.
- [x] checkpatch: 0 errors, 0 warnings on all five. `git am` on `d7e038f9`: OK. No LLM line.
- [x] Fetched 2026-12-02 evening: `origin/main` still `d7e038f9`; `git am` OK, tree identical to the tested one.
- [x] 2/5: the uninitialized read is now confirmed by the Clang analyzer and MemorySanitizer (see Verification).
- [x] 3/5: the arm64 claim is now run with the real `lib/` code under `qemu-aarch64` (still not tc on arm64 hardware).
- Note: the `Error: negative jitter.` text in `test-stock.txt` comes from this host's kernel; other kernels print a different error for the same row (same rc, same sanitizer report).
- [x] Before sending: fetched, apply and dry run checked right before the send.
- [x] Cc (user, 2026-12-02): Eric Dumazet `edumazet@kernel.org` (kernel MAINTAINERS) on 0/5, 1/5, 3/5; Odin Ugedal `odin@uged.al` (his latest kernel commits, 2021) on 0/5, 3/5; Jay Vosburgh on 2/5. Dave Taht (4/5) left off: he died in 2025. Dry run shows these recipients.

Not in the patches: no testsuite test is included (project practice so far: fix first, tests later); the two tests here are local. Still open: `misc/arpd.c:614` (`1000 * strtod()` into an int, by reading).

## History

- 2026-12-02 (late night): fourth external review: nothing to fix; it re-ran the model comparison, analyzers, libFuzzer and the three tc findings and got the same results. `verify/__pycache__` removed. Pre-send check done: fetched, `origin/main` still `d7e038f9`, `git am` OK with the tree identical to the tested one, dry run gives the expected recipients. Note: run checkpatch with the iproute2 tree as the working directory; elsewhere it cannot look up the `Fixes:` ids and warns about their style.
- 2026-12-02 (late night): cover letter gains three lines naming the tools run (static analysers, MemorySanitizer, libFuzzer). Patches 1-5 unchanged.
- 2026-12-02 (night): third review applied: Jay Vosburgh on the cover Cc; 4/5 says why `floor()` is not used; 2/5 cites the analyzer report; cover letter mentions the model comparison. No code change. Verification pass added (`verify/`).
- 2026-12-02 (evening): second external review applied (previous files in `old-5-patch-first-version/`): 2/5 message says which failures leave the size unwritten and that every caller tests the return; 4/5 message says the `get_time()` cast is required and why `get_time_rtt()` cannot see NaN (three rows added to `boundary-test.c`); cover letter drops the `lib:` prefix, accounts for patch 2 and says how it was tested. No code change.
- 2026-12-02: external review applied: new 2/5 (`get_size()` wrapper), `get_time()` keeps truncation at the limit, messages state the 2^64 / 2^63 rounding, asserting tests, this README.
- 2026-12-02: four patches (`old-4-patch-version/`): cast explained, `get_rate()` added, time message trimmed, rtt scaling added.
- 2026-11-28 to 2026-11-29: three patches (`old-3-patch-version/`); five review rounds in `HISTORY.md`.
