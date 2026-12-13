# Series 4: get_float_min_max() and the CAN sample points (2 patches)

**Status (2026-12-03): drafted and verified, NOT sent.** Tracker rows 76 and 81. Low priority. Base `origin/main` `d7e038f9`; also applies on top of lib series 2.

| # | Patch | On current main | With the patch |
|---|---|---|---|
| 1 | lib: get_float_min_max: reject NaN | `tc qdisc add dev lo root dualpi2 alpha nan` passes the helper, is converted (undefined) and the kernel answers `Error: integer out of range.` | `Illegal "alpha"`, like any other bad value |
| 2 | ip: can: check the range of the sample points | `sample-point nan`, `1e30`, `-1` are cast to `__u32` unchecked; on x86-64 `nan` and `1e30` are sent as 0 (the default sample point) and pass the kernel's range check | `invalid "sample-point" value`; same for `dsample-point`, `xsample-point` |

Found while checking row 76: `get_float_min_max()` is the obvious helper for the CAN fix, but it lets NaN through. Its only other caller is `tc/q_dualpi2.c`.

Limits: the CAN patch was run on a `vcan` device only, which answers `Operation not supported` to any bit timing; a real CAN device was not available. The message says so. Patch 2 allows 0 to 1 inclusive; the kernel refuses exactly 1 (`sample point must be between 0 and 100%`).

Verification (`verify/`): `probe.sh` on stock and patched sanitizer builds (`probe-results.txt`): dualpi2 5 cases, CAN 3 options x 7 values; patched has 0 sanitizer reports; valid values behave as before. Static compare: 0 new. checkpatch clean. `git am` clean on `origin/main`.

To netdev; Cc Stephen Hemminger, David Ahern; 1/2 Chia-Yu Chang (`Fixes:` author); 2/2 Marc Kleine-Budde, Vincent Mailhol, linux-can.
