# Float-to-integer follow-ups (investigated 2026-12-02 night)

Follow-up to lib series 2 ([README](../series-2-lib-overflow/README.md), section "Every float-to-integer conversion in the tree"). Tracker rows 73 to 80 in [summary.md](../../summary.md). **Update 2026-12-03: drafted, not sent:** rows 73, 74, 75, 78, 80 as [series 3](../series-3-tc-range-checks/README.md), row 79 as [21](../21-tc-red-idle-damping-shifts/README.md), rows 76 and 81 as [series 4](../series-4-float-min-max/README.md).

Trees: stock `origin/main` `d7e038f9`; lib series 2 on top (`623a454b`) for the sanitizer runs, so only tc sites report. Sanitizer build: `-fsanitize=undefined,float-cast-overflow`. All runs in `unshare -rn` on `lo`, x86-64. Scripts and outputs: `probe/`.

## Result in one table

| Row | Site | Status | What a normal build does today |
|---|---|---|---|
| 73 | `tc/q_tbf.c:211` latency to limit | **new, not drafted** | `tbf rate 100gbit burst 10k latency 1s` installs `limit 3910075648b`, shown as `lat 313ms` |
| 74 | `probability` in red, gred, choke, sfq | **already drafted: W43**; one gap | `red ... probability 1` installs 0.624995; `1.25` installs 0.25 |
| 75 | `tc/q_hfsc.c:387` m1 | **already drafted: W40** | `umax 5000b dmax 1us` installs `m1 5640Mbit` |
| 75 | `tc/q_hfsc.c:396` d | **already drafted: W38, W39** | `hfsc sc rate 0bit` dies with SIGFPE; `umax 10kb dmax 100ms rate 1mbit` installs `d 86.8ms`, should be 18.1ms |
| 76 | `ip/iplink_can.c` sample-point (3) | low: kernel checks the range | undefined conversion only; see below |
| 78 | `tc/q_tbf.c:332` `lat` text print | **new, not drafted** | `tbf rate 1kbit burst 10k limit 1mb` prints `lat 4.01e+03s`; JSON has 8306688000 us (8307 s) |
| 79 | `tc/tc_red.c:82`, `:90` shifts | **new, not drafted**, low | `red ... bandwidth 1kbit`: `i<<clog` overflows int, then a negative double goes into a `__u8` |
| 80 | `tc/q_tbf.c:220` burst ticks | **new, not drafted**, niche | `tbf rate 100gbit burst 5gb limit 10k` shows `burst 15625000800b` |
| 77 | everything else | closed, no bug | see "Closed" |

## Row 73: tbf latency (new)

`lim = rate64 * latency / 1e6 + burst` is a double stored in the `__u32` `opt.limit` with no check. It wraps once rate x latency reaches 4 GiB, which is 34.4 Gbit/s for one second.

| Command (`tc qdisc add dev lo root tbf ...`) | Wanted limit | Installed | Shown |
|---|---|---|---|
| `rate 4gbit burst 10k latency 8s` | 4.0e9 | correct | `lat 8s` |
| `rate 4gbit burst 10k latency 9s` | 4.5e9 | wrapped | `lat 410ms` |
| `rate 10gbit burst 10k latency 4s` | 5.0e9 | wrapped | `lat 564ms` |
| `rate 100gbit burst 10k latency 1s` | 1.25e10 | 3910075648 | `lat 313ms` |

rc is 0 in every case. The line is from the first import (`aba5acdf`); 64-bit rates made it reachable.

Decision needed: **reject** (`tbf: latency out of range`) or clamp to `UINT_MAX`. I lean to reject: the kernel limit is 32 bits, so the requested latency cannot be honoured, and tbf already refuses `burst out of range` the same way.

## Row 74: probability (drafted as W43, one gap)

[W43](../tc-write/W43-red-max-p-probability-1/) adds `tc_red_max_P()`, which saturates at `UINT32_MAX` for 1 and above, in all four qdiscs. With W43 applied: red, sfq and choke install `probability 1` for 1, 1.5, 5, 7 and `inf`, no sanitizer report.

Gap W43 leaves: `tc_red_eval_P()` returns 0 without looking at the probability when `min == max`, so a negative or NaN value reaches the conversion in red (gred has the same code, by reading):

    tc qdisc add dev lo root red limit 100k min 30k max 30k avpkt 1000 burst 40 probability -0.25

installs `probability 0.75` (stock and with W43; sanitizer report at `tc_red.c:52` with W43). `nan` installs 1. Choke and sfq refuse `min >= max`, so they are not affected.

Suggested: W43 rejects a probability outside 0..1 in the helper's callers, or the helper returns 0 for `!(prob > 0)`. So the earlier question "what should `probability 1` send" is already answered in W43 (saturate); the open point is only negative and NaN.

## Row 75: hfsc (drafted as W38, W39, W40)

With the three drafts applied: `sc rate 0bit` is refused (two zero slopes), `umax 10kb dmax 100ms rate 1mbit` installs `d 18.1ms`, `umax 64kb dmax 1s rate 1mbit` installs `d 476ms` (stock: 991ms), and an m1 above 32 bits is refused. No sanitizer report on any hfsc line tried.

Note for the series: W38 and W39 change the same line and do not apply together as drafted (W39 was merged by hand for this test). They need to be ordered in one series, W38 first.

## Row 76: CAN sample-point

Run on `vcan` with the sanitizer build. `sample-point 5e6`, `-1`, `nan` and `1e30` each report the conversion at `iplink_can.c:163`. The kernel then refuses 5e6 and -1 (`sample point must be between 0 and 100%`). `nan` and `1e30` got past that check (they convert to an in-range value on x86-64) and stopped at `Operation not supported`, which vcan gives for any bit timing, including a valid `0.875`. So: undefined conversion in tc, range enforced by the kernel, effect on a real CAN device not seen. Low priority; a three-line fix with `get_float_min_max()` if wanted.

## Rows 78 to 80 (new, small)

- **78, `q_tbf.c:332`**: the text `lat` goes through `sprint_time(__u32)`, the JSON through `print_u64`. Above 4294 s the text wraps. Reached with a low rate and an explicit `limit`: `tbf rate 1kbit burst 10k limit 1mb`. From `669314e8`.
- **79, `tc_red.c:82` and `:90`**: `1<<clog` and `i<<clog` are int shifts with `clog` up to 31. `red limit 100k min 10k max 30k avpkt 1000 burst 20 bandwidth 1kbit` reports both, and `-1.10876` converted to `unsigned char`; the qdisc is installed with `Scell_log 27`. Needs a bandwidth of about 1 kbit or less, so low.
- **80, `q_tbf.c:220`**: `tc_calc_xmittime(opt.rate.rate, buffer64)` uses the 32-bit rate, which is clamped to `~0U` at 34.4 Gbit/s and above; htb uses `rate64` on the same line. Only matters when the burst is 4 GiB or more, because below that tc sends `TCA_TBF_BURST` and the kernel recomputes. From `063071c4` (64-bit burst, Ioana Lazea, 2026); that commit was written for exactly this case, so it is less niche than first thought.

## Closed (row 77)

| Sites | Verdict |
|---|---|
| `tc/q_htb.c:321-330`, `tc/q_tbf.c:287`, `:292`, `:305`, `:312` | `print_size()` and `sprint_size()` take `__u64`, and the double came from a `__u64`: in range |
| `tc/q_tbf.c:330` | `print_u64`, latency is at most 4.3e15: in range |
| `tc/tc_core.c:39`, `:44` | `clock_factor` is 1 on this kernel (`/proc/net/psched` third field 1000000), so the value is unchanged |
| `tc/tc_core.c:52` | already clamps to `UINT_MAX`; NaN needs rate 0 and size 0 together, which no caller passes (tbf, htb, police tried) |
| `tc/tc_core.c:57` | overflows u64 only for a rate above 6.7e16 B/s with a full 32-bit tick count: not reachable from tc |
| `tc/q_netem.c:95`, `tc/q_sfb.c:39`, `tc/q_dualpi2.c` (5) | refused out-of-range input in the earlier run (`../series-2-lib-overflow/verify/probe-siblings.sh`) |
| `misc/arpd.c`, `tc/emp_ematch.l` | no `float` or `double` in either file |
| htb `burst` over 4 GiB | `htb rate 100gbit burst 5gb` is accepted and prints `burst 5Gb`, no sanitizer report (`probe/fu6.sh`); `cburst` is 32-bit and refuses 6gb |

## Suggested next steps

1. Draft row 73 (tbf latency) once the reject-or-clamp choice is made.
2. Extend W43 for negative and NaN probability (min == max).
3. Put W38, W39, W40 in one ordered hfsc series.
4. Rows 78 to 80 and 76: small single patches, after the above.
5. Run `nix run path:.#static` (see summary.md) on the touched tc files before any of these is called ready.
