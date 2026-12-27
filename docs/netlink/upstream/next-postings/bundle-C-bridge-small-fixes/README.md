# Bundle C: bridge small fixes

**2026-12-27: patch 3 is covered upstream; the bundle is now patches 1 and 2. Not sent.** Stephen's argument-check series in iproute2-next (`eef522c8`, `605d1713`, `f887b11b`) replaces every `atoi()` in `bridge/`, including the four show filters patch 3 changes. Patch 3 applies to main `dd6815bf` and conflicts with next `f12e5bf3`. Patches 1 and 2 apply to both.

**Retargeted 2026-12-15 to iproute2 main `ee771593` as `[PATCH iproute2]`** (Stephen: bug fixes go through iproute2, not -next). Code and commit messages unchanged; only the subject prefix, `index` lines and hunk offsets differ. Code and tests apply with plain `git am`. 33 rows fail on main, 0 with the bundle; build 35 warnings. checkpatch: the known remarks only. Dry run: `verify/dry-run.txt`, recipients unchanged. The iproute2-next files are in `old-next/`. **Not sent.**

Built 2026-12-13 from the queued drafts, for review. **Not sent.** The source drafts are unchanged and stay valid.

Revised 2026-12-13 after review: the four patches of the old bundle E are folded in at the end, and the A subjects use one `ip: <area>:` form. The first version is in [old-bundles-v1](../old-bundles-v1/).

- Cover: [0000-cover-letter.patch](0000-cover-letter.patch), "bridge: small fixes"
- Base: iproute2-next `69369c5c`. 3 code patches here, 2 test patches in [tests/](tests/), to send after the fixes land.
- To/Cc: netdev; David Ahern, Stephen Hemminger, Ido Schimmel, Nikolay Aleksandrov, bridge@lists.linux.dev.
- [send.sh](send.sh) and [tests/send.sh](tests/send.sh) only do a dry run ([output](verify/dry-run.txt)).

## Patches

| # | Subject | Size | Source draft |
|---|---|---|---|
| 1 | [bridge: mst: do not end the dump at a port with no MST state](0001-bridge-mst-do-not-end-the-dump-at-a-port-with-no-MST.patch) | +1 -1 | [26-bridge-mst-show](../26-bridge-mst-show/) patch 1 |
| 2 | [bridge: vlan: show the tunnels for tunnelshow with -s](0002-bridge-vlan-show-the-tunnels-for-tunnelshow-with-s.patch) | +1 -1 | [series-12-bridge-vid-filter](../series-12-bridge-vid-filter/) patch 2 |
| 3 | [bridge: check the VLAN ID given to the show filters](0003-bridge-check-the-VLAN-ID-given-to-the-show-filters.patch) | +12 -4 | [series-12-bridge-vid-filter](../series-12-bridge-vid-filter/) patch 1 |

## Checks

| Check | Result |
|---|---|
| `git am` of the files here on a fresh `69369c5c` | clean; same tree as the commits they were made from; the tests apply on top |
| Code against the source drafts | A, B, C and D stacked give the source drafts stacked, except the two afstats lines in A patch 3 |
| Build (`nix run path:.#build`), warnings | 35 (stock 35) |
| Tests, stock against patched | stock fails 33 of 58 rows (10 mst, 14 show_vid, 9 tunnelshow), patched 0 ([log](verify/testsuite-userns.txt)) |
| `checkpatch.pl --no-tree --strict` | nothing new ([output](verify/checkpatch.txt)); the test files get the usual execute-bit and MAINTAINERS remarks |
| No `Fixes:`, Assisted-by or Suggested-by line | checked |

## What differs from the source drafts

- The code and commit messages are the same as in the source drafts. Patch 3 is series 12 patch 1, after patch 2; they apply in this order with no change.
- Tests: the series 12 test patch is used unchanged.
- Below the `---` line, "the test in patch N" now says the test is to follow in a testsuite series.

## For Dave to look at

- Patch 3 refuses a VLAN ID that is accepted today and is last so it can be dropped alone.
- Patch 3 names William Gonzalez's earlier patch "[PATCH] bridge: tighten VLAN parsing" (2026-08-01) by subject and date only. **Add the lore link before sending**: lore refused automated fetches and Gmail has no copy. Consider Cc'ing him.
