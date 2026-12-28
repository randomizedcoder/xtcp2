# Bundle D: ip JSON for show of one entry

**Not sent. Current draft (2026-12-27): three patches and a cover, `[PATCH iproute2 0/3]`, on iproute2 main
`dd6815bf` (v7.4.0).** The code is unchanged. The cover letter named a commit id that is no longer in main and is
corrected; the notes below each `---` offer the tests instead of announcing a test series. The 2026-12-15 files
and their logs are in [old-main-1/](old-main-1/). [send.sh](send.sh) is a dry run only
([output](verify/dry-run.txt)). Sending needs Dave's explicit word.

- [0000-cover-letter.patch](0000-cover-letter.patch)
- [0001-ip-vrf-print-JSON-for-show-with-a-name.patch](0001-ip-vrf-print-JSON-for-show-with-a-name.patch), +7 -1
- [0002-ip-tcp_metrics-print-JSON-for-show-with-an-address.patch](0002-ip-tcp_metrics-print-JSON-for-show-with-an-address.patch), +2 -0
- [0003-ip-netconf-print-JSON-for-show-with-a-device-and-a-f.patch](0003-ip-netconf-print-JSON-for-show-with-a-device-and-a-f.patch), +2 -0
- [tests/](tests/): one test patch (38 rows in three files), kept to send only if asked for.

## Critical review (2026-12-27)

**Stephen's rules check (2026-12-27).** Fits S1-S5, S7, S8: a user sees text where JSON was asked for
(`b8a425bf335b` was taken as a fix for the same gap), no tag, no test sent, no code comment. S6 is open: the
series covers three show-one paths and I have not searched the tree again today for a fourth; do that
before a send.

**Correction (2026-12-27, later the same day):** the builds of the first run today were **not instrumented**. I passed the sanitizer flags in `CFLAGS_EXTRA`, which the iproute2 Makefile does not read (the compile rule reads `EXTRA_CFLAGS`), so only the runtime was linked. `run-stock.txt` and `run-patched.txt` are from those plain clang builds. Both trees were rebuilt with [build-san.sh](verify/2026-12-27/build-san.sh), the objects checked for `__asan_report` symbols, and the same script run again: [stock](verify/2026-12-27/run-stock-asan.txt), [patched](verify/2026-12-27/run-patched-asan.txt). The row results are the same (5, 5 and 6 rows fail on stock, 0 on patched) and neither log has an ASan or UBSan report. Row 7 below holds for this second run only.

Verdict: **ready for Dave to read.** No defect found in the code. One error found in the cover letter and fixed.

| # | Question | Answer |
|---|---|---|
| 1 | A bug a maintainer will accept? | Likely as a fix, with one open design point. `-j` gives JSON for the list and text for one entry, so a script that parses the output breaks. The same kind of gap was fixed on main in `b8a425bf335b` ("mptcp: limits: fix JSON support", 2026-11-09). That commit prints a plain object; these print an array of one, as `ip -j link show dev lo` does. **The cover now asks which is wanted.** |
| 2 | Tree and tag | `[PATCH iproute2]`, main, as `b8a425bf335b` went. No `Fixes:` tag. If Stephen reads it as new JSON support, it is `-next` material; the patches apply there too. |
| 3 | What else changes? | Only stdout with `-j` on the three one-entry paths: text becomes JSON. Text without `-j` is the same (rows in each test; vrf prints `"%s %u\n"` as before). Exit statuses do not change. The error paths return before the JSON output is opened (run: `-j vrf show nosuch`, `-j tcp_metrics show 127.0.0.9`, `-j -6 netconf show dev nosuch` print the error only, no `[`). `tcp_metrics delete` and `flush` take other branches (`ack` set, or the flush loop). |
| 4 | One thing? | One file per patch, same idea. Tests offered, not attached (S8). |
| 5 | Does the code do what the message says? | Yes. vrf: the same keys as `ipvrf_print()` (`name`, `table`). tcp_metrics and netconf: the same print callback as the dump, wrapped in `new_json_obj()`/`delete_json_obj()` as the dump branch is. **Cover fixed:** it cited `e33f2e99a9b2`, the id before main was rewritten; that id is not in main `dd6815bf`. Now `b8a425bf335b`, and the text no longer says the commit "did the same" (it prints a plain object). |
| 6 | Does the test fail for the right reason? | Yes, rerun on `dd6815bf`: stock fails 16 of 38 (vrf 5 of 13, tcp_metrics 5 of 12, netconf 6 of 13), each with `text` where `json` is expected; patched 0. The tcp_metrics file ends with rc 2 on both builds: its last line is a flush, which is refused in a user namespace. |
| 7 | Could the run show a problem? | Both builds are ASan and UBSan (clang 21): no report in either log. 1 compiler warning on both, the same line. The cover and commit-message commands were run as written. |
| 8 | Not covered | `ip -j tcp_metrics delete` could not run (EPERM in a user namespace); read only. If `process_msg()` fails after the JSON output is opened, `ip` exits without closing it, as the dump branch does. The sibling sweep of 32 other `-j` show commands is from the source draft ([series 13](../series-13-ip-json-single-object/)) and was not rerun. x86-64, host kernel 7.3.5, no QEMU run today. |
| 9 | Still current? | Applies to main `dd6815bf` and next `f12e5bf3`. Next has one commit in these files (`a5930249`, netconf force_forwarding), which does not touch this path. checkpatch `--strict`: 0 errors; 1 warning each on patches 2 and 3 for the sample output lines over 75 characters, as before. Dry run: 4 mails, To netdev, Cc Stephen and David. **Lore duplicate search not done.** |

For Dave to decide:

- Main (drafted) or iproute2-next.
- Keep the long sample-output lines in patches 2 and 3, or cut them.

Logs: [run.sh](verify/2026-12-27/run.sh) (needs `nc` and `dash`), [stock](verify/2026-12-27/run-stock.txt),
[patched](verify/2026-12-27/run-patched.txt), [checkpatch](verify/2026-12-27/checkpatch.txt).

## History (superseded by the section above)

**Retargeted 2026-12-15 to iproute2 main `ee771593` as `[PATCH iproute2]`** (Stephen: bug fixes go through iproute2, not -next). Code and commit messages unchanged; only the subject prefix, `index` lines and hunk offsets differ. Code and tests apply with plain `git am`. 16 rows fail on main, 0 with the bundle; build 35 warnings. checkpatch: the known remarks only. Dry run: `verify/dry-run.txt`, recipients unchanged. The iproute2-next files are in `old-next/`. **Not sent.**

Built 2026-12-13 from the queued drafts, for review. **Not sent.** The source drafts are unchanged and stay valid.

Revised 2026-12-13 after review: the four patches of the old bundle E are folded in at the end, and the A subjects use one `ip: <area>:` form. The first version is in [old-bundles-v1](../old-bundles-v1/).

- Cover: [0000-cover-letter.patch](old-main-1/0000-cover-letter.patch), "ip: print JSON for show of one vrf, tcp_metrics or netconf entry"
- Base: iproute2-next `69369c5c`. 3 code patches here, 1 test patches in [tests/](tests/), to send after the fixes land.
- To/Cc: netdev; David Ahern, Stephen Hemminger.
- [send.sh](old-main-1/send.sh) and [tests/send.sh](tests/send.sh) only do a dry run ([output](old-main-1/verify/dry-run.txt)).

## Patches

| # | Subject | Size | Source draft |
|---|---|---|---|
| 1 | [ip: vrf: print JSON for show with a name](old-main-1/0001-ip-vrf-print-JSON-for-show-with-a-name.patch) | +7 -1 | [series-13-ip-json-single-object](../series-13-ip-json-single-object/) patch 1 |
| 2 | [ip: tcp_metrics: print JSON for show with an address](old-main-1/0002-ip-tcp_metrics-print-JSON-for-show-with-an-address.patch) | +2 -0 | [series-13-ip-json-single-object](../series-13-ip-json-single-object/) patch 2 |
| 3 | [ip: netconf: print JSON for show with a device and a family](old-main-1/0003-ip-netconf-print-JSON-for-show-with-a-device-and-a-f.patch) | +2 -0 | [series-13-ip-json-single-object](../series-13-ip-json-single-object/) patch 3 |

## Checks

| Check | Result |
|---|---|
| `git am` of the files here on a fresh `69369c5c` | clean; same tree as the commits they were made from; the tests apply on top |
| Code against the source drafts | A, B, C and D stacked give the source drafts stacked, except the two afstats lines in A patch 3 |
| Build (`nix run path:.#build`), warnings | 35 (stock 35) |
| Tests, stock against patched | stock fails 16 of 38 rows, patched 0 ([log](old-main-1/verify/testsuite-userns.txt)); tcp_metrics needs `nc` |
| `checkpatch.pl --no-tree --strict` | nothing new ([output](old-main-1/verify/checkpatch.txt)); the test files get the usual execute-bit and MAINTAINERS remarks |
| No `Fixes:`, Assisted-by or Suggested-by line | checked |

## What differs from the source drafts

- This is series 13 with the test moved to `tests/`. The cover letter is the old one without the test paragraph, and now gives the 12-character commit id `e33f2e99a9b2`.
- Below the `---` line, "the test in patch N" now says the test is to follow in a testsuite series.

## For Dave to look at

- checkpatch: long lines in patches 2 and 3 are sample command output. Same as in the source draft.
- The test series is one patch with a cover letter; the cover could be dropped.
