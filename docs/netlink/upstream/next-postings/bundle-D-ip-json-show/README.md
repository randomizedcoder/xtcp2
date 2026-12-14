# Bundle D: ip JSON for show of one entry

Built 2026-12-13 from the queued drafts, for review. **Not sent.** The source drafts are unchanged and stay valid.

Revised 2026-12-13 after review: the four patches of the old bundle E are folded in at the end, and the A subjects use one `ip: <area>:` form. The first version is in [old-bundles-v1](../old-bundles-v1/).

- Cover: [0000-cover-letter.patch](0000-cover-letter.patch), "ip: print JSON for show of one vrf, tcp_metrics or netconf entry"
- Base: iproute2-next `69369c5c`. 3 code patches here, 1 test patches in [tests/](tests/), to send after the fixes land.
- To/Cc: netdev; David Ahern, Stephen Hemminger.
- [send.sh](send.sh) and [tests/send.sh](tests/send.sh) only do a dry run ([output](verify/dry-run.txt)).

## Patches

| # | Subject | Size | Source draft |
|---|---|---|---|
| 1 | [ip: vrf: print JSON for show with a name](0001-ip-vrf-print-JSON-for-show-with-a-name.patch) | +7 -1 | [series-13-ip-json-single-object](../series-13-ip-json-single-object/) patch 1 |
| 2 | [ip: tcp_metrics: print JSON for show with an address](0002-ip-tcp_metrics-print-JSON-for-show-with-an-address.patch) | +2 -0 | [series-13-ip-json-single-object](../series-13-ip-json-single-object/) patch 2 |
| 3 | [ip: netconf: print JSON for show with a device and a family](0003-ip-netconf-print-JSON-for-show-with-a-device-and-a-f.patch) | +2 -0 | [series-13-ip-json-single-object](../series-13-ip-json-single-object/) patch 3 |

## Checks

| Check | Result |
|---|---|
| `git am` of the files here on a fresh `69369c5c` | clean; same tree as the commits they were made from; the tests apply on top |
| Code against the source drafts | A, B, C and D stacked give the source drafts stacked, except the two afstats lines in A patch 3 |
| Build (`nix run path:.#build`), warnings | 35 (stock 35) |
| Tests, stock against patched | stock fails 16 of 38 rows, patched 0 ([log](verify/testsuite-userns.txt)); tcp_metrics needs `nc` |
| `checkpatch.pl --no-tree --strict` | nothing new ([output](verify/checkpatch.txt)); the test files get the usual execute-bit and MAINTAINERS remarks |
| No `Fixes:`, Assisted-by or Suggested-by line | checked |

## What differs from the source drafts

- This is series 13 with the test moved to `tests/`. The cover letter is the old one without the test paragraph, and now gives the 12-character commit id `e33f2e99a9b2`.
- Below the `---` line, "the test in patch N" now says the test is to follow in a testsuite series.

## For Dave to look at

- checkpatch: long lines in patches 2 and 3 are sample command output. Same as in the source draft.
- The test series is one patch with a cover letter; the cover could be dropped.
