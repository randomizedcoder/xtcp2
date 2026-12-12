# Series 3: tc range checks in the tbf, red and hfsc parsers (8 patches)

**Status (2026-12-03): drafted and verified, NOT sent.** Held until asked. Base `origin/main` `d7e038f9`; independent of lib series 2.

Tracker rows 73, 74, 75, 78, 80 in [summary.md](../../../summary.md). Investigation: [../float-to-int-followups/README.md](../../float-to-int-followups/README.md).

| # | Patch | From | On current main | With the patch |
|---|---|---|---|---|
| 1 | tbf: reject a latency whose limit does not fit in 32 bits | new (row 73) | `tbf rate 100gbit burst 10k latency 1s` installs 3910075648 bytes, `lat 313ms` | `tbf: latency out of range` |
| 2 | tbf: compute the burst time from the 64-bit rate | new (row 80) | `tbf rate 100gbit burst 5gb limit 10k` shows `burst 15625000800b` | `burst 5Gb` |
| 3 | tbf: print a latency above 4294 seconds correctly | new (row 78) | `tbf rate 1kbit burst 10k limit 1mb` prints `lat 4.01e+03s` | `lat 8.31e+03s` |
| 4 | red: send max_P 0xffffffff for a probability of 1 | W43, unchanged | `probability 1` installs 0.624995 (red), 0.610347 (sfq), 0.000762893 (choke) | `probability 1` |
| 5 | red: reject a negative or NaN probability when min equals max | new (row 74 gap) | `red ... min 30k max 30k ... probability -0.25` installs 0.75 | `RED: failed to calculate probability.` |
| 6 | hfsc: do not divide by a zero rate | W38, unchanged | `hfsc rt rate 0` dies with SIGFPE | `HFSC: Service Curve has two zero slopes` |
| 7 | hfsc: compute the convex curve's d in floating point | W39, rebased on 6, line wrapped | `umax 10kb dmax 100ms rate 1mbit` installs `d 86.8ms` | `d 18.1ms` |
| 8 | hfsc: reject a concave curve slope that does not fit in 32 bits | W40, unchanged | `umax 100000 dmax 1us` installs `m1 9726Mbit` | `HFSC: umax/dmax is too large.` |

Decisions taken: patch 1 rejects (does not clamp), as tbf already does for `burst out of range`. Patch 4 saturates at 1 (W43's choice). Patch 5 leaves `probability 0` with min == max accepted, as today.

## Recipients

To netdev; Cc Stephen Hemminger, David Ahern, Jamal Hadi Salim on all. `Fixes:` authors: Ioana Lazea (0/8, 2/8), Eric Dumazet (0/8, 4/8), Jakub Kicinski (0/8, 5/8, at kernel.org). Patrick McHardy (7/8) is left off: he has died. Patches 1, 3, 6, 8 have no `Fixes:` (first import, or no single commit).

## Verification (`verify/`)

| Check | How | Result |
|---|---|---|
| Table-driven probe, 43 rows, each with `description`, command, expected stock and patched | `unshare -rn python3 verify/probe.py STOCK PATCHED STOCK_UBSAN PATCHED_UBSAN` | 43 of 43 as expected (`probe-results.txt`) |
| Sanitizer (`-fsanitize=undefined,float-cast-overflow`) on the same rows | same run | patched: 0 reports on every row |
| Every command in a commit message | rows marked "commit message command" | run as written, stock and patched |
| Boundaries | tbf 4.0e9 accepted, 4.5e9 refused; lat 4014 s unchanged, 8307 s fixed; hfsc umax 4096 unchanged, 10240 fixed; m1 4.294e9 accepted, 4.295e9 refused; probability 0.999, 1, 1.5 | in the 43 rows |
| clang-tidy, clang analyzer, cppcheck, `gcc -fanalyzer` on the 7 touched files | `nix run path:.#static`, `#compare` | 4 lines "new", all accounted for, below (`static-compare.txt`) |
| checkpatch `--no-tree`, run in the iproute2 tree | all 9 files | no warnings or errors |
| `git am` on a clean `origin/main` | whole series | clean; tree identical to the tested one |
| `git send-email --dry-run` | recipients | as listed above |

The 4 "new" static lines: the float-to-u32 conversion that patch 4 moves from four qdisc files into `tc_red_max_P()` (4 reports gone, 1 appears, in each of two tools), and the `double` to `__s64` argument of `sprint_time64()` in patch 3 (two tools), which is at most 4.3e18 and so in range.

Sibling search (whole tree):

- `tc_calc_xmittime(opt.*rate.rate`: `q_tbf.c:233` passes the capped peakrate, but `TCA_TBF_PBURST` is always sent and the kernel recomputes; htb and police use the 64-bit rate. No other site.
- `sprint_time()` fed more than 32 bits: `q_sfb.c:153`, `:157` multiply a u32 of milliseconds by 1000 first (row 82, a duplicate of draft Q73, not in this series).
- double stored in a 32-bit option: covered by the float-to-int inventory.

Not checked: gred with a NaN probability and min == max (negative was run); arm64.

## History

- 2026-12-03: drafted from the investigation; W38, W39, W40, W43 moved here from `tc-write/`.
