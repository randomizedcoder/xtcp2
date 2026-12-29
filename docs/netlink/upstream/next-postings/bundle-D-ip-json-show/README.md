# Bundle D: ip JSON for show of one entry

**Held (Dave, 2026-12-28).** JSON output in iproute2 is only partly implemented, and Dave wants it handled as one
dedicated work stream later, not patch by patch. This bundle is out of the send queue until then. The files are
kept as they are; the 70-row `-j` sweep in [verify/2026-12-28/](verify/2026-12-28/) is a starting point for that
work.

**Not sent. Nothing here has been mailed or pushed anywhere. Current draft (2026-12-28): four patches and a
cover, `[PATCH iproute2 0/4]`, on iproute2 main `dd6815bf` (v7.4.0).** Patches 1-3 are unchanged in code and
text (only `n/3` became `n/4`). Patch 4 is new: the whole-tree search of 2026-12-28 found the same gap in
`ip tunnel show NAME`. The 2026-12-27 files are in [old-main-2/](old-main-2/), the 2026-12-15 files in
[old-main-1/](old-main-1/). [send.sh](send.sh) is a dry run only
([output](verify/2026-12-28/dry-run.txt)). Sending needs Dave's explicit word.

- [0000-cover-letter.patch](0000-cover-letter.patch)
- [0001-ip-vrf-print-JSON-for-show-with-a-name.patch](0001-ip-vrf-print-JSON-for-show-with-a-name.patch), +7 -1
- [0002-ip-tcp_metrics-print-JSON-for-show-with-an-address.patch](0002-ip-tcp_metrics-print-JSON-for-show-with-an-address.patch), +2 -0
- [0003-ip-netconf-print-JSON-for-show-with-a-device-and-a-f.patch](0003-ip-netconf-print-JSON-for-show-with-a-device-and-a-f.patch), +2 -0
- [0004-ip-tunnel-print-JSON-for-show-with-a-name.patch](0004-ip-tunnel-print-JSON-for-show-with-a-name.patch), +4 -0 (new)
- [tests/](tests/): one test patch (38 rows in three files), kept to send only if asked for. It has no tunnel
  rows; the tunnel rows are in [tunnel.sh](verify/2026-12-28/tunnel.sh).

## Whole-tree search (2026-12-28)

This answers the open S6 point of the 2026-12-27 rules check ("fix every site of a pattern").

**How.** Two ways, on main `dd6815bf`:

1. By reading: every call that asks the kernel for one object and prints the answer (39 `rtnl_talk()` calls
   with an answer, listed with a short awk script), and each tool's place where the JSON output is opened.
2. By running: [sweep.sh](verify/2026-12-28/sweep.sh), 70 rows of `ip`, `bridge`, `tc` and `genl` commands
   that show one entry (and their list forms), each with `-j`, each expected to print something `jq` can
   parse. Run on a plain gcc build and on an ASan and UBSan build, stock and patched.

**Result, plain build.**

| Build | Rows | Pass | Fail |
|---|---|---|---|
| stock `dd6815bf` ([log](verify/2026-12-28/sweep-stock-plain.txt)) | 70 | 60 | 10 |
| with patches 1-4 ([log](verify/2026-12-28/sweep-patched-plain.txt)) | 70 | 65 | 5 |

The 10 rows that fail on stock:

| Rows | What is printed | In this series? |
|---|---|---|
| `ip vrf show NAME`, `ip tcp_metrics show ADDR`, `ip -4/-6 netconf show dev DEV` (4 rows) | text | yes, patches 1-3 |
| `ip tunnel show NAME` | text | yes, patch 4 (new). The `-6` form does the same ([tunnel.sh](verify/2026-12-28/tunnel.sh)) |
| `ip link afstats dev DEV` | JSON that does not parse: `["ifindex":11,"ifname":"d0",...` (no `{`). The list form prints the same | no: a different problem, not drafted |
| `genl ctrl policy name FAMILY` | JSON that does not parse: `"op":["bits":3,"do":0,"dump":0]` | no: a different problem, not drafted |
| `ip sr tunsrc show`, `ip sr hmac show`, `ip ioam namespace show` (3 rows) | `Operation not permitted` in a user namespace | could not run |

**Patch 4.** `ip/iptunnel.c` and `ip/ip6tunnel.c` each have a branch for one named tunnel that calls
`print_tunnel()` without opening the JSON output; the list branch opens it in `do_tunnels_list()`. This was
already in our notes, under T7/T9 in [iproute2-tunnel-tuntap.md](../../iproute2-tunnel-tuntap.md) but was
not in the bundle. The patch opens and closes the output around the call, +2 lines in each file.
[tunnel.sh](verify/2026-12-28/tunnel.sh), 12 rows: 6 fail on stock, 0 patched, and the three text lines
printed at the end are the same on both builds
([stock](verify/2026-12-28/tunnel-stock-asan.txt), [patched](verify/2026-12-28/tunnel-patched-asan.txt), both ASan builds, no report).

**By reading, the other tools.** `devlink`, `vdpa`, `dcb` and `dpll` open the JSON output once per run or per
command; `rdma` opens it in its two shared dump helpers; `tipc` has JSON in `link` and `nametable` only and
none elsewhere; `netshaper` has no `-j` (known, N2); `ip xfrm` has no JSON (known). None of these were run:
they need hardware or a module that is not loaded on this host.

**Seen on the way, not this pattern.** Dave, 2026-12-28: the small bug is drafted as
[posting 31](../31-genl-ctrl-ops-array/README.md); the two JSON items are held with this bundle.

As written on 2026-12-28 before that decision:

- `genl ctrl list` and `genl ctrl get` end with an ASan stack-buffer-overflow report on the ASan build, stock
  and patched alike ([log](verify/2026-12-28/sweep-stock-asan.txt)): `print_ctrl_ops()` has
  `tb2[GENL_MAX_FAM_OPS]` (256 pointers) and parses with a maximum of 256, so the parser clears 257. The plain
  build prints the list and shows nothing. By Stephen's rules this is next material, not a fix. Not in our
  notes before today.
- The two outputs that do not parse, in the table above. `genl ctrl policy` came with `0f678c6c`
  ("genl: add json support", 2025-11); the `afstats` keys came with `13cd0222` (2022-12).

**Checks on the four files.**

| Check | Result |
|---|---|
| `git am` on main `dd6815bf` and on next `f12e5bf3` | both apply; the tree on main equals the local branch `bundle-d-v3` ([log](verify/2026-12-28/git-am.txt)) |
| `checkpatch.pl --no-tree --strict` | 0 errors; patch 1 and patch 4 clean; the known long sample-output lines in the cover and patches 2 and 3 ([log](verify/2026-12-28/checkpatch.txt)) |
| Dry run | 5 mails, To netdev, Cc Stephen and David; no server contacted ([log](verify/2026-12-28/dry-run.txt)) |
| ASan and UBSan, patched | no report in the rows the series touches; the only reports are the two `genl` rows above, the same on stock ([log](verify/2026-12-28/sweep-patched-asan.txt)) |
| No `Fixes:`, Assisted-by or Suggested-by line | checked |

**What I may have wrong.**

- The sweep is a list I wrote, not a list made from the source. A show command I did not think of is not
  covered. The reading in step 1 only finds paths that use `rtnl_talk()` with an answer; the vrf path
  (a plain `printf`) and the tunnel path (an ioctl) are not of that kind, and both were found by running.
- `ip -j tunnel show gre9` (a `gre` name that does not exist) prints nothing and exits 1 on both builds; a
  name without a known prefix, such as `nosuch`, takes the list branch and prints `[]` with exit 0. Patch 4
  does not change either.
- The tcp_metrics row needs an entry made by a TCP connection over `lo`, and the kernel only saves one on some
  closes; the script tries up to 80 times and prints how many tries it took.
- Not run: arm64, big-endian, a QEMU guest. Lore duplicate search not done.

For Dave to decide:

- Patch 4 in this series (drafted so), or as its own posting.
- The three items "seen on the way".
- As before: main (drafted) or iproute2-next; keep or cut the long sample-output lines.

## Critical review of patches 1-3 (2026-12-27)

**Stephen's rules check (2026-12-27).** Fits S1-S5, S7, S8: a user sees text where JSON was asked for
(`b8a425bf335b` was taken as a fix for the same gap), no tag, no test sent, no code comment. S6 was open on 2026-12-27 and is answered by the
whole-tree search of 2026-12-28 above, which added patch 4.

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
