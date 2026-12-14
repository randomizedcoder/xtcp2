# Bundle B: tc small fixes

Built 2026-12-13 from the queued drafts, for review. **Not sent.** The source drafts are unchanged and stay valid.

- Cover: [0000-cover-letter.patch](0000-cover-letter.patch), "tc: small fixes"
- Base: iproute2-next `69369c5c`. 8 code patches here, 3 test patches in [tests/](tests/), to send after the fixes land.
- To/Cc: netdev; David Ahern, Stephen Hemminger, Jamal Hadi Salim.
- [send.sh](send.sh) and [tests/send.sh](tests/send.sh) only do a dry run ([output](verify/dry-run.txt)).

## Patches

| # | Subject | Size | Source draft |
|---|---|---|---|
| 1 | [tc: ematch: accept a match that ends the command line](0001-tc-ematch-accept-a-match-that-ends-the-command-line.patch) | +5 -2 | [18-tc-ematch-last-word](../../18-tc-ematch-last-word/) patch 1 |
| 2 | [tc: filter: do not ask for a parent in get on a block](0002-tc-filter-do-not-ask-for-a-parent-in-get-on-a-block.patch) | +1 -1 | [series-16-tc-filter-block-get-pfcp](../../series-16-tc-filter-block-get-pfcp/) patch 1 |
| 3 | [tc: flower: print the whole pfcp seid in JSON](0003-tc-flower-print-the-whole-pfcp-seid-in-JSON.patch) | +1 -1 | [series-16-tc-filter-block-get-pfcp](../../series-16-tc-filter-block-get-pfcp/) patch 2 |
| 4 | [tc: actions: stop after a failed get or delete](0004-tc-actions-stop-after-a-failed-get-or-delete.patch) | +2 -2 | [series-15-tc-action-errors](../../series-15-tc-action-errors/) patch 1 |
| 5 | [tc: police: say why rate with avrate is refused](0005-tc-police-say-why-rate-with-avrate-is-refused.patch) | +3 -1 | [series-15-tc-action-errors](../../series-15-tc-action-errors/) patch 2 |
| 6 | [tc: tbf: compute the burst time from the 64-bit rate](0006-tc-tbf-compute-the-burst-time-from-the-64-bit-rate.patch) | +1 -1 | [series-3-tc-range-checks](../../series-3-tc-range-checks/) patch 1 |
| 7 | [tc: red: send max_P 0xffffffff for a probability of 1](0007-tc-red-send-max_P-0xffffffff-for-a-probability-of-1.patch) | +13 -4 | [series-3-tc-range-checks](../../series-3-tc-range-checks/) patch 2 |
| 8 | [tc: filter: refuse a pref above 65535 in show](0008-tc-filter-refuse-a-pref-above-65535-in-show.patch) | +1 -1 | [series-14-tc-filter-pref-handle](../../series-14-tc-filter-pref-handle/) patch 1 |

## Checks

| Check | Result |
|---|---|
| `git am` of the files here on a fresh `69369c5c` | clean; same tree as the commits they were made from |
| Code against the source drafts | no change: all five bundles stacked give the same tree as the 16 source drafts stacked |
| Build (`nix run path:.#build`), warnings | 32 (stock 35; patch 7 removes 3) |
| Tests, stock against patched | stock fails 32 of 64 rows, patched 0 ([log](verify/testsuite-userns.txt)) |
| `checkpatch.pl --no-tree --strict` | nothing new ([output](verify/checkpatch.txt)); the test files get the usual execute-bit and MAINTAINERS remarks |
| No `Fixes:`, Assisted-by or Suggested-by line | checked |

## What differs from the source drafts

- The code diffs are the same. The commit messages are the same.
- Below the `---` line, "the test in patch N" now says the test is to follow in a testsuite series.
- Tests: `tests/0003` is the series 14 test without `filter_handle.t`, which goes with bundle E. Patches 1, 6 and 7 (posting 18, series 3) have no testsuite test; their hand results are below the line in each patch.

## For Dave to look at

- Patch 8 turns an exit status of 0 into an error (`tc filter show ... pref 70000`). Patch 2 makes a refused command work.
- Patches 2 and 8 both touch `tc/tc_filter.c`; they apply in this order with no change.
