# Bundle C: bridge small fixes

Built 2026-12-13 from the queued drafts, for review. **Not sent.** The source drafts are unchanged and stay valid.

- Cover: [0000-cover-letter.patch](0000-cover-letter.patch), "bridge: mst show and vlan tunnelshow -s"
- Base: iproute2-next `69369c5c`. 2 code patches here, 2 test patches in [tests/](tests/), to send after the fixes land.
- To/Cc: netdev; David Ahern, Stephen Hemminger, Ido Schimmel, Nikolay Aleksandrov, bridge@lists.linux.dev.
- [send.sh](send.sh) and [tests/send.sh](tests/send.sh) only do a dry run ([output](verify/dry-run.txt)).

## Patches

| # | Subject | Size | Source draft |
|---|---|---|---|
| 1 | [bridge: mst: do not end the dump at a port with no MST state](0001-bridge-mst-do-not-end-the-dump-at-a-port-with-no-MST.patch) | +1 -1 | [26-bridge-mst-show](../../26-bridge-mst-show/) patch 1 |
| 2 | [bridge: vlan: show the tunnels for tunnelshow with -s](0002-bridge-vlan-show-the-tunnels-for-tunnelshow-with-s.patch) | +1 -1 | [series-12-bridge-vid-filter](../../series-12-bridge-vid-filter/) patch 2 |

## Checks

| Check | Result |
|---|---|
| `git am` of the files here on a fresh `69369c5c` | clean; same tree as the commits they were made from |
| Code against the source drafts | no change: all five bundles stacked give the same tree as the 16 source drafts stacked |
| Build (`nix run path:.#build`), warnings | 35 (stock 35) |
| Tests, stock against patched | stock fails 19 of 30 rows (10 mst, 9 tunnelshow), patched 0 ([log](verify/testsuite-userns.txt)) |
| `checkpatch.pl --no-tree --strict` | nothing new ([output](verify/checkpatch.txt)); the test files get the usual execute-bit and MAINTAINERS remarks |
| No `Fixes:`, Assisted-by or Suggested-by line | checked |

## What differs from the source drafts

- The code diffs are the same. The commit messages are the same.
- Below the `---` line, "the test in patch N" now says the test is to follow in a testsuite series.
- Tests: `tests/0002` is the series 12 test without `show_vid.t`, which goes with bundle E.

## For Dave to look at

- Patch 2 is series 12 patch 2 without patch 1. Both touch `bridge/vlan.c`; it applies alone with no change.
