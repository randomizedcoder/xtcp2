# Bundle B: tc small fixes

**Applied 2026-12-21.** Sent 2026-12-15 as `[PATCH iproute2 0/9]`; Stephen applied all nine to iproute2 main unchanged (`84a2db24c326`..`c9ea7060108c` at main `dd6815bf`, identical by patch-id; patchwork-bot mail 2026-12-21). `Reviewed-by` from Mohsin Bashir on 3, 4, 5 and 6. Do not send again. The test patches in `tests/` were not sent.

**Retargeted 2026-12-15 to iproute2 main `ee771593` as `[PATCH iproute2]`** (Stephen: bug fixes go through iproute2, not -next). Code and commit messages unchanged; only the subject prefix, `index` lines and hunk offsets differ. Code and tests apply with plain `git am`. 53 rows fail on main, 0 with the bundle; build 32 warnings (stock 35). checkpatch: the known remarks only. Dry run: `verify/dry-run.txt`, recipients unchanged. The iproute2-next files are in `old-next/`. **Not sent.**

Built 2026-12-13 from the queued drafts, for review. **Not sent.** The source drafts are unchanged and stay valid.

Revised 2026-12-13 after review: the four patches of the old bundle E are folded in at the end, and the A subjects use one `ip: <area>:` form. The first version is in [old-bundles-v1](../old-bundles-v1/).

- Cover: [0000-cover-letter.patch](0000-cover-letter.patch), "tc: small fixes"
- Base: iproute2-next `69369c5c`. 9 code patches here, 3 test patches in [tests/](tests/), to send after the fixes land.
- To/Cc: netdev; David Ahern, Stephen Hemminger, Jamal Hadi Salim.
- [send.sh](send.sh) and [tests/send.sh](tests/send.sh) only do a dry run ([output](verify/dry-run.txt)).

## Patches

| # | Subject | Size | Source draft |
|---|---|---|---|
| 1 | [tc: ematch: accept a match that ends the command line](0001-tc-ematch-accept-a-match-that-ends-the-command-line.patch) | +5 -2 | [18-tc-ematch-last-word](../18-tc-ematch-last-word/) patch 1 |
| 2 | [tc: filter: do not ask for a parent in get on a block](0002-tc-filter-do-not-ask-for-a-parent-in-get-on-a-block.patch) | +1 -1 | [series-16-tc-filter-block-get-pfcp](../series-16-tc-filter-block-get-pfcp/) patch 1 |
| 3 | [tc: flower: print the whole pfcp seid in JSON](0003-tc-flower-print-the-whole-pfcp-seid-in-JSON.patch) | +1 -1 | [series-16-tc-filter-block-get-pfcp](../series-16-tc-filter-block-get-pfcp/) patch 2 |
| 4 | [tc: actions: stop after a failed get or delete](0004-tc-actions-stop-after-a-failed-get-or-delete.patch) | +2 -2 | [series-15-tc-action-errors](../series-15-tc-action-errors/) patch 1 |
| 5 | [tc: police: say why rate with avrate is refused](0005-tc-police-say-why-rate-with-avrate-is-refused.patch) | +3 -1 | [series-15-tc-action-errors](../series-15-tc-action-errors/) patch 2 |
| 6 | [tc: tbf: compute the burst time from the 64-bit rate](0006-tc-tbf-compute-the-burst-time-from-the-64-bit-rate.patch) | +1 -1 | [series-3-tc-range-checks](../series-3-tc-range-checks/) patch 1 |
| 7 | [tc: red: send max_P 0xffffffff for a probability of 1](0007-tc-red-send-max_P-0xffffffff-for-a-probability-of-1.patch) | +13 -4 | [series-3-tc-range-checks](../series-3-tc-range-checks/) patch 2 |
| 8 | [tc: filter: refuse a pref above 65535 in show](0008-tc-filter-refuse-a-pref-above-65535-in-show.patch) | +1 -1 | [series-14-tc-filter-pref-handle](../series-14-tc-filter-pref-handle/) patch 1 |
| 9 | [tc: refuse a handle that is not a number for basic, cgroup and matchall](0009-tc-refuse-a-handle-that-is-not-a-number-for-basic-cg.patch) | +3 -13 | [series-14-tc-filter-pref-handle](../series-14-tc-filter-pref-handle/) patch 2 |

## Checks

| Check | Result |
|---|---|
| `git am` of the files here on a fresh `69369c5c` | clean; same tree as the commits they were made from; the tests apply on top |
| Code against the source drafts | A, B, C and D stacked give the source drafts stacked, except the two afstats lines in A patch 3 |
| Build (`nix run path:.#build`), warnings | 32 (stock 35; patch 7 removes 3) |
| Tests, stock against patched | stock fails 53 rows, patched 0 ([log](verify/testsuite-userns.txt)) |
| `checkpatch.pl --no-tree --strict` | nothing new ([output](verify/checkpatch.txt)); the test files get the usual execute-bit and MAINTAINERS remarks |
| No `Fixes:`, Assisted-by or Suggested-by line | checked |

## What differs from the source drafts

- The code and commit messages are the same as in the source drafts.
- Tests: the series 14 test patch is used unchanged. Patches 1, 6 and 7 (posting 18, series 3) have no testsuite test; their hand results are below the line in each patch.
- Below the `---` line, "the test in patch N" now says the test is to follow in a testsuite series.

## For Dave to look at

- Patch 8 turns an exit status of 0 into an error (`tc filter show ... pref 70000`). Patch 9 refuses handles accepted today and is last so it can be dropped alone. Patch 2 makes a refused command work.
- Patch 1 reads bison's `yychar` (renamed `ematch_char` by `-p ematch_`). The note below the line explains it; it is the patch most likely to draw an objection.
