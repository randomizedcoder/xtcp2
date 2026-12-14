# Bundle E: refuse four kinds of input that are accepted today

Built 2026-12-13 from the queued drafts, for review. **Not sent.** The source drafts are unchanged and stay valid.

- Cover: [0000-cover-letter.patch](0000-cover-letter.patch), "refuse four kinds of input that are accepted today"
- Base: iproute2-next `69369c5c`. 4 code patches here, 4 test patches in [tests/](tests/), to send after the fixes land.
- To/Cc: netdev; David Ahern, Stephen Hemminger on all. Patch 3 adds Ido Schimmel, Nikolay Aleksandrov, bridge@lists.linux.dev. Patch 4 adds Jamal Hadi Salim. The cover letter has all of them.
- [send.sh](send.sh) and [tests/send.sh](tests/send.sh) only do a dry run ([output](verify/dry-run.txt)).

## Patches

| # | Subject | Size | Source draft |
|---|---|---|---|
| 1 | [ip l2tp: refuse a session_id with del tunnel](0001-ip-l2tp-refuse-a-session_id-with-del-tunnel.patch) | +8 -4 | [series-9-ip-l2tp](../../series-9-ip-l2tp/) patch 3 |
| 2 | [ip: macsec: refuse an address with no port](0002-ip-macsec-refuse-an-address-with-no-port.patch) | +5 -0 | [series-11-macsec-link-options](../../series-11-macsec-link-options/) patch 1 |
| 3 | [bridge: check the VLAN ID given to the show filters](0003-bridge-check-the-VLAN-ID-given-to-the-show-filters.patch) | +12 -4 | [series-12-bridge-vid-filter](../../series-12-bridge-vid-filter/) patch 1 |
| 4 | [tc: refuse a handle that is not a number for basic, cgroup and matchall](0004-tc-refuse-a-handle-that-is-not-a-number-for-basic-cg.patch) | +3 -13 | [series-14-tc-filter-pref-handle](../../series-14-tc-filter-pref-handle/) patch 2 |

## Checks

| Check | Result |
|---|---|
| `git am` of the files here on a fresh `69369c5c` | clean; same tree as the commits they were made from |
| Code against the source drafts | no change: all five bundles stacked give the same tree as the 16 source drafts stacked |
| Build (`nix run path:.#build`), warnings | 35 (stock 35) |
| Tests, stock against patched | with A, B and C but without E: 40 rows fail (l2tp 3, macsec 2, show_vid 14, filter_handle 21). With E: 0 ([log](verify/testsuite-userns.txt)) |
| `checkpatch.pl --no-tree --strict` | nothing new ([output](verify/checkpatch.txt)); the test files get the usual execute-bit and MAINTAINERS remarks |
| No `Fixes:`, Assisted-by or Suggested-by line | checked |

## What differs from the source drafts

- The code diffs are the same. The commit messages are the same.
- Below the `---` line, "the test in patch N" now says the test is to follow in a testsuite series.
- Tests: `tests/0001` and `tests/0002` add rows to files that bundle A's tests create, so E's tests go after A's. `tests/0003` and `tests/0004` are new files.

## For Dave to look at

- These are the four patches from the decisions list: each refuses a command that exits 0 today. They are together so that one "no" costs nothing elsewhere.
- The code patches apply on the plain tip and also on top of A, B, C and D. The files here are generated on the plain tip.
- It mixes ip, bridge and tc, so the cover letter reaches Jamal and the bridge reviewers for patches that are not theirs. If that is unwanted, split it by area into three small postings.
