# Series 2: lib, reject rates, sizes and times that overflow or are NaN

`[PATCH iproute2 0/3] lib: reject rates, sizes and times that overflow or are NaN`. To netdev; Cc
Stephen Hemminger, David Ahern, Jamal Hadi Salim. Created 2026-11-28 by the
sibling check: the `get_rate64()` fix (was 4/5 of series 1, finding W11) has
three siblings, fixed in the widened W10.

| # | Patch | Change |
|---|---|---|
| 1/3 | `lib: get_rate64: reject overflow and NaN` | range and NaN check before the conversion; +3; `Fixes: 8334bb325d51` |
| 2/3 | `lib: get_size64: test for overflow before converting` | the test moves before the conversion and also covers NaN; +2/-4; `Fixes: e07c57e94e27` |
| 3/3 | `lib: reject a time that does not fit the result type` | range checks in `get_time()`, `get_time64()`, `get_time_rtt()`, NaN in the first two; +9; two `Fixes:` |

## Status (2026-11-28, origin/main 35033e47)

- [x] Stock: `fq_codel target 5000s` installs 705s; `ip route ... rto_min
      5000000s` installs 705033s; `netem delay 1s 10000000000s` gets the
      kernel's "negative jitter"; `tbf rate nan` installs 0bit.
      Patched: all four rejected by the tool. Valid values (`target 5ms`,
      `delay 100ms 10ms`, `rto_min 300ms`) unchanged.
- [x] `git am` on clean `origin/main`; checkpatch has only the expected
      out-of-tree `Fixes:`-id warnings; dry run OK (3 mails).
- [x] m_gate (`get_time64()` caller): `action gate cycle 1e30s` is rc 0 on
      stock, rejected when patched; a valid gate is unchanged.
- [x] 2026-11-28 (review): NaN added to 2/2 (`isnan()` in `get_time()` and
      `get_time64()`; still +9). Stock `fq_codel target nan` is rc 0 and
      installs the default, `netem delay nan` reaches the kernel ("negative
      latency"); patched rejects both. `get_time_rtt()` already rejects
      `nan` (ran `nan`, `nan.`, `.nan`, `nans`, `nan(1)`, `1.nan`).
      Rebuilt, re-ran the message commands, `git am` on `origin/main`
      `35033e47`, checkpatch as before. The review copy mailed earlier
      predates this change.

## Sibling check

Pattern: parsed double stored in an integer with no range check. Search:
`git grep -n 'strtod(' origin/main -- lib tc ip bridge` (8 sites).
Already guarded: `get_rate()`, `get_size64()`, `get_size()`, sfb `get_prob()`.
Follow-ups, not in this series:
- `ip/iproute.c:1335-1341`: `rtt` is multiplied by 8 (and `rttvar` by 4) after
  the parse and still wraps (`rtt 1000000s` shows 463129s on the patched build).
- `misc/arpd.c:614`: `1000 * strtod()` into an int, by reading.
- netem shows `delay 1s 9000000000s` as jitter 2.15s (accepted, under 2^63 ns);
  not looked into.

Unsent. Review copies mailed to Dave only (2026-11-28).

**2026-11-28 (second review):** cover letter now says the first three
helpers also accept NaN (subject "... overflow or are NaN"); checked that
`get_rate()` and `get_size64()` reject NaN (`red bandwidth nan`,
`fq_codel memory_limit nan` fail on stock). `git am` on `origin/main`
`35033e47` and the real-header dry run OK (3 mails); fresh review copies
mailed to Dave only.

**2026-11-28 (third review):** 1/2 retitled `lib: get_rate64: reject
overflow and NaN` (file renamed): its example is NaN, and on stock an
overflowing `tbf rate 1e30bit` already fails, with the wrong error ("rate
parameter is mandatory"). Code unchanged; W11 copy synced.

## Fourth review (2026-11-28, night)

Finding: 1/2 tested after the conversion, as `get_rate()` does. Converting an
out-of-range double is undefined, and on AArch64 it saturates: `2^64` becomes
`UINT64_MAX`, which converts back to `2^64`, so the test passed. Reproduced
with a small harness under `qemu-aarch64`. 1/2 now checks
`isnan(bps) || bps >= (double)ULLONG_MAX` before the conversion.

- Run (x86, stock vs patched): `tbf rate nan`, `1e30bit`,
  `147573952589676412928bit` (2^64 bytes/s) and `infbit` are refused with
  `illegal value for "rate"`; `1mbit` and `100gbit` unchanged. The time checks
  of 2/2 re-run, unchanged.
- Run with `-fsanitize=undefined,float-cast-overflow` (GCC leaves the second
  out of `undefined`): no report on any of the commands above.
- Sibling, not fixed here: `get_size64()` has the same test-after-conversion,
  so on AArch64 a size that rounds to exactly `2^64` is accepted as
  `UINT64_MAX` (harness only; not run through tc). `get_rate()` (32-bit) is
  not affected: the saturated value never equals the input. Follow-up
  candidate.

## get_size64() added as 2/3 (2026-11-29)

Dave asked for it, so the series is complete for Stephen. Order is now rate,
size, time; the time patch is unchanged and became 3/3. Earlier sections that
say 1/2 and 2/2 mean today's 1/3 and 3/3.

- Run, the real `lib/utils_math.c` built for AArch64 with a small `main()`
  under `qemu-aarch64`: stock `get_size64("18446744073709551616")` returns 0
  with `UINT64_MAX`; patched returns -1. `1e30`, `nan`, `inf` are refused by
  both; `10k`, `1.5k`, `16777216kb` and `18446744073709549568` are unchanged.
- Run, x86 tc in `unshare -rn`: tbf `burst` of 2^64, `nan`, `1e30`, `10k`,
  tbf `limit 1e30` and `4gb`, bfifo `limit 5000000000` and `100k`: stock and
  patched give the same result. So 2/3 changes nothing visible on x86.
- Run with `-fsanitize=undefined,float-cast-overflow`: no report on any of the
  rate, size or time commands.
- Not run: tc itself on AArch64 hardware.
- Sibling: `get_rate()` keeps its test after the conversion. Its result is
  32-bit, so a saturated or wrapped value never equals the input and the test
  still works; left alone.
- `git am` on `35033e47`, checkpatch clean, no LLM line, dry run to netdev,
  Stephen Hemminger, David Ahern, Jamal Hadi Salim.

## Fifth review (2026-11-29)

Ready. Two README corrections: 2/3 is +2/-4 (the cover's +5/-4 for
`lib/utils_math.c` is 1/3 and 2/3 together); the m_gate `rc 0` result needs
`act_gate` in the kernel, without it only the parse-level difference shows.
The reviewer's sanitizer run on stock reports `float-cast-overflow` at exactly
the five conversions the series guards, and nothing when patched.

## Now four patches (2026-12-02, origin/main `d7e038f9`)

Reworked from what the reviews so far taught us. **This section replaces the table at the top**; the earlier three-patch files are in `old-3-patch-version/`.

| # | Patch | Change |
|---|---|---|
| 1/4 | `lib: get_rate64: reject overflow and NaN` | code unchanged (+3); message now says why the `(double)` cast is there (Stephen asked about a cast on posting 3) |
| 2/4 | `lib: test for overflow before converting a rate or size` | was `get_size64()` only; now also `get_rate()`, the same convert-then-test code (+5/-7); second `Fixes: a303853e844c` |
| 3/4 | `lib: reject a time that does not fit the result type` | code unchanged (+9); message trimmed to three commands (netem dropped) |
| 4/4 | `ip route: reject an rtt or rttvar that overflows when scaled` | new: `rtt` ×8 and `rttvar` ×4 wrapped after the parse (+4/-2); `Fixes: 54e0b2e71d72` |

- [x] Stock vs patched, both built with `-fsanitize=undefined,float-cast-overflow`, `unshare -rn`: `test-matrix.sh`, results in `test-stock.txt` and `test-patched.txt`. Stock: 12 sanitizer reports; patched: 0. Every command in the messages was run as written.
- [x] 2/4 `get_rate()`: `red ... bandwidth 1e30`, `nan` and 2^32 bytes/s were already refused on stock (with a sanitizer report) and still are; `UINT_MAX` and `UINT_MAX + 0.5` bytes/s are accepted by both; `10mbit` unchanged. So no visible change on x86, as for `get_size64()`.
- [x] 4/4: stock `rtt 1000000s` installs `rtt 463129s`, `rttvar 2000000s` installs `rttvar 926258s`, `rtt 536870912ms` installs no rtt at all; patched refuses all three. Largest values that fit (`rtt 536870911ms`, `rttvar 1073741823ms`), a raw `rtt 4000000000` and `rtt 300ms rttvar 50ms` are unchanged.
- [x] clang 21 build of `lib` and `ip`: no warning in the touched files. Without the casts clang warns (`-Wimplicit-const-int-float-conversion`); gcc is silent either way.
- [x] checkpatch: 0 errors, 0 warnings on all four. `git am` on `d7e038f9`: OK. No LLM line.
- [x] Review copy mailed to Dave only (5 mails; dry run first, every `RCPT TO` was Dave).
- [ ] Before sending: fetch, re-check apply, dry run of recipients.

Still open, not in this series: `misc/arpd.c:614` (`1000 * strtod()` into an int, by reading). `ip/iproute.c` rtt scaling is no longer a follow-up: it is 4/4.

Held, unsent.

## After the 4-patch version

The 5-patch rework and the three external review rounds of 2026-12-02 are recorded in the History section of [README.md](README.md); the verification pass is in `verify/`.
