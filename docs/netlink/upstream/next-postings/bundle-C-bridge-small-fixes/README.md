# Bundle C: bridge small fixes

**Not sent. Current draft (2026-12-27): two patches, `[PATCH iproute2 0/2] bridge: fix two show commands` (reworded the same day, see below), on
iproute2 main `dd6815bf` (v7.4.0).** Patch 3 of the old bundle (VLAN ID check in the show filters) is taken out:
Stephen's argument-check series in iproute2-next (`eef522c8`, `605d1713`, `f887b11b`) replaces every `atoi()` in
`bridge/`. The three-patch files and their logs are in [old-main-3/](old-main-3/). [send.sh](send.sh) is a dry
run only ([output](verify/dry-run.txt)). Sending needs Dave's explicit word.

- [0000-cover-letter.patch](0000-cover-letter.patch)
- [0001-bridge-mst-skip-ports-without-MST-state.patch](0001-bridge-mst-skip-ports-without-MST-state.patch), +1 -1
- [0002-bridge-vlan-preserve-tunnelshow-output-with-s.patch](0002-bridge-vlan-preserve-tunnelshow-output-with-s.patch), +1 -1
- [tests/](tests/) is **not to send as it is**: its second patch also adds `show_vid.t`, the test for the dropped
  patch 3. Only `mst/show.t` (17 rows) and `vlan/tunnelshow_stats.t` (13 rows) were used here.

## Reworded (2026-12-27, late). Not sent

Dave passed on an outside review of the two-patch draft. Its points, and what was done:

| Point | Done |
|---|---|
| Cover is too apologetic: take out "either can be dropped" and "patch 2 is the weaker one" | Cover replaced with the reviewer's text; subject is now `bridge: fix two show commands` |
| Patch 1: lead with a port without MST state hiding the ports after it | Message now opens with MST on, `d0` in no VLAN, `d1` in VLAN 10: stock prints "Dump terminated", rc 255, no `d1`; patched shows `d1` ([stock](verify/2026-12-27-wording/mst-stock.txt), [patched](verify/2026-12-27-wording/mst-patched.txt)). Subject: `bridge: mst: skip ports without MST state` |
| Patch 1: Cc Tobias Waldekranz, author of `dae3e5de6eac` | Added to Cc on all three mails |
| Patch 2: `-s` is global in batch mode, so a batch cannot leave it off for `tunnelshow` | Reproduced here: `vlan show` then `vlan tunnelshow` under `bridge -s -batch -` prints the statistics twice on stock, and the statistics then `10 100` on patched ([script](verify/2026-12-27-wording/batch-demo.sh), [stock](verify/2026-12-27-wording/batch-stock.txt), [patched](verify/2026-12-27-wording/batch-patched.txt)). The reviewer's paragraph is in the message. Subject: `bridge: vlan: preserve tunnelshow output with -s` |
| Patch 2: take out the guess about whether anybody uses it; keep the JSON note | Done; the note now states what changes in text and `-j` and names `8652eeb3ab12` |
| Take the sanitizer words out of the notes | Done in both patches |

The code is byte for byte the same as before (`git diff` of the old and new branch tips is empty), so the row
logs in [verify/2026-12-27/](verify/2026-12-27/) still stand. [checkpatch](verify/2026-12-27-wording/checkpatch.txt)
0/0/0 on both; [dry run](verify/dry-run.txt) three mails, no server contacted. The earlier wording is in
[old-main-4/](old-main-4/).

This settles two findings of the rules check below: the notes no longer claim a sanitizer build, and patch 2
now has a reason a user cannot work around. It does not settle one thing, and it is Dave's call: this wording
drops the sentence that told Stephen patch 2 changes long-standing output and may be dropped. The note under
patch 2 still says what changes. If Stephen reads patch 2 as new behaviour (S1), he may ask for it on
iproute2-next.

## Critical review (2026-12-27)

**Stephen's rules check (2026-12-27).** Patch 1 fits S1-S8 (`bridge/mst.c` is the only print callback in
`bridge/` that ends a dump on a missing attribute). Two things do not fit:

- **Patch 2 and S1.** It changes what a working command prints, and the cover says so. By S1 that is closer
  to new behaviour (iproute2-next) than to a fix, yet the cover subject calls both "fixes" and both go to
  main. Choices: send patch 1 alone as `[PATCH iproute2]`; or send patch 2 separately to iproute2-next.
- **The test note.** Both patches say "built with ASan and UBSan" and do not say that UBSan reports
  misaligned reads in `bridge -s vlan show` on stock and patched. Say it, or drop the sanitizer words.

**Correction (2026-12-27, later the same day):** the builds of the first run today were **not instrumented**. I passed the sanitizer flags in `CFLAGS_EXTRA`, which the iproute2 Makefile does not read (the compile rule reads `EXTRA_CFLAGS`), so only the runtime was linked. `run-stock.txt` and `run-patched.txt` are from those plain clang builds. Both trees were rebuilt with [build-san.sh](verify/2026-12-27/build-san.sh), the objects checked for `__asan_report` symbols, and the same script run again: [stock](verify/2026-12-27/run-stock-asan.txt), [patched](verify/2026-12-27/run-patched-asan.txt). The row results are the same (10 and 9 rows fail on stock, 0 on patched). No ASan report. **UBSan does report on both builds**: misaligned reads of `struct bridge_vlan_xstats` when `bridge -s vlan show` prints the statistics (the netlink attribute is 4-byte aligned, the struct has 64-bit fields). It is in code these patches do not touch, and the `tunnelshow` rows do not reach it. Row 7 below is wrong where it says "no report".

Verdict: **patch 1 is ready for Dave to read. Patch 2 is correct but weak; it is kept as the last patch so it can be
dropped.** No defect found in either one-line change. The code is unchanged from 2026-12-11.

| # | Question | Answer |
|---|---|---|
| 1 | A bug a maintainer will accept? | **Patch 1: likely.** A default bridge (MST off) makes `bridge mst show` print "Dump terminated" and exit 255; the man page says it lists MST states. **Patch 2: not sure.** `-s` has replaced the tunnel output since tunnelshow was added (`8652eeb3ab12`, 2017); the man page gives `-s` only for `vlan show`. A maintainer may say "do not give -s". The notes say this and offer to drop it. |
| 2 | Tree and tag | `[PATCH iproute2]`, main: both are seen by a user typing a plain command (S1). No `Fixes:` tag (S3); patch 1 names `dae3e5de6eac` (v6.11.0) in the text. Dave can add the tag. |
| 3 | What else changes? | Patch 1: for a message with no `IFLA_AF_SPEC`, exit status 255 becomes 0 and "Dump terminated" is gone; the rest of the dump is now printed. Nothing else. Patch 2: `-s vlan tunnelshow` prints tunnels where it printed counters, in text and JSON (`"vlans"` array becomes `"tunnels"`); `-s -d vlan tunnelshow` the same. `-s vlan show` and `-s -d vlan show` do not change (run). A script that used `-s vlan tunnelshow` to read counters would break; said in the notes. |
| 4 | One thing? | Yes, one line each, in two files. **Patch 3 removed**, cover letter rewritten for two patches; tests offered, not attached (S8). |
| 5 | Does the code do what the message says? | Yes. Kernel `br_fill_ifinfo()` cancels an empty `IFLA_AF_SPEC` nest (read in net `38541e187605`), so such messages carry none; `print_vlan()` returns 0 for them and `print_msts()` returned -1. In `vlan_show()` the `-d` branch tests `subject == VLAN_SHOW_VLAN` first, so it is not affected; the tunnel path already prints the `tunnel-id` header and calls `print_vlan` with the subject. Message changes: patch 1 names the commit; patch 2 notes give the age and the JSON change. |
| 6 | Does the test fail for the right reason? | Yes, rerun on `dd6815bf`. `mst/show.t`: stock fails 10 of 17 (all with `rc 255` where `rc 0` is expected; the 7 that pass have MST state on every port, a missing device, or no port), patched 0. `tunnelshow_stats.t`: stock fails 9 of 13 (all `stats 0` where `tunnels N` is expected), patched 0. The mst test builds and deletes the bridge per row. |
| 7 | Could the run show a problem? | Both builds are ASan and UBSan (clang 21): no report in either log. 1 compiler warning on both builds, the same line (`ip/xfrm_state.c`). The commit-message commands were run as written and print what the messages show. Binaries differ. |
| 8 | Not covered | The same pattern was searched in `bridge/` only (no other dump callback returns -1 for a missing attribute). The JSON row of the tunnel test only checks that the `"tunnels"` key is there. Run in a user namespace on host kernel 7.3.5 only; x86-64 only; no QEMU run today. `bridge monitor` is not involved. |
| 9 | Still current? | Applies to main `dd6815bf` and next `f12e5bf3` (`git apply --cached`). No commit in either touches the two lines. checkpatch `--strict`: 0 errors, 0 warnings, 0 checks. Dry run: 3 mails, To netdev, Cc Stephen, David, Ido, Nikolay, bridge list. **Lore duplicate search not done** (lore refuses automated fetches). |

For Dave to decide:

- Send both, or patch 1 alone (then no cover letter is needed).
- `Fixes: dae3e5de6eac` on patch 1, or no tag (drafted with none).
- Cc Tobias Waldekranz (author of `bridge mst`) on patch 1: left off.

Logs: [run.sh](verify/2026-12-27/run.sh), [stock](verify/2026-12-27/run-stock.txt),
[patched](verify/2026-12-27/run-patched.txt), [checkpatch](verify/2026-12-27/checkpatch.txt).

## History (superseded by the section above)


**Retargeted 2026-12-15 to iproute2 main `ee771593` as `[PATCH iproute2]`** (Stephen: bug fixes go through iproute2, not -next). Code and commit messages unchanged; only the subject prefix, `index` lines and hunk offsets differ. Code and tests apply with plain `git am`. 33 rows fail on main, 0 with the bundle; build 35 warnings. checkpatch: the known remarks only. Dry run: `verify/dry-run.txt`, recipients unchanged. The iproute2-next files are in `old-next/`. **Not sent.**

Built 2026-12-13 from the queued drafts, for review. **Not sent.** The source drafts are unchanged and stay valid.

Revised 2026-12-13 after review: the four patches of the old bundle E are folded in at the end, and the A subjects use one `ip: <area>:` form. The first version is in [old-bundles-v1](../old-bundles-v1/).

- Cover: [0000-cover-letter.patch](old-main-3/0000-cover-letter.patch), "bridge: small fixes"
- Base: iproute2-next `69369c5c`. 3 code patches here, 2 test patches in [tests/](tests/), to send after the fixes land.
- To/Cc: netdev; David Ahern, Stephen Hemminger, Ido Schimmel, Nikolay Aleksandrov, bridge@lists.linux.dev.
- [send.sh](old-main-3/send.sh) and [tests/send.sh](tests/send.sh) only do a dry run ([output](old-main-3/verify/dry-run.txt)).

## Patches

| # | Subject | Size | Source draft |
|---|---|---|---|
| 1 | [bridge: mst: do not end the dump at a port with no MST state](old-main-3/0001-bridge-mst-do-not-end-the-dump-at-a-port-with-no-MST.patch) | +1 -1 | [26-bridge-mst-show](../26-bridge-mst-show/) patch 1 |
| 2 | [bridge: vlan: show the tunnels for tunnelshow with -s](old-main-3/0002-bridge-vlan-show-the-tunnels-for-tunnelshow-with-s.patch) | +1 -1 | [series-12-bridge-vid-filter](../series-12-bridge-vid-filter/) patch 2 |
| 3 | [bridge: check the VLAN ID given to the show filters](old-main-3/0003-bridge-check-the-VLAN-ID-given-to-the-show-filters.patch) | +12 -4 | [series-12-bridge-vid-filter](../series-12-bridge-vid-filter/) patch 1 |

## Checks

| Check | Result |
|---|---|
| `git am` of the files here on a fresh `69369c5c` | clean; same tree as the commits they were made from; the tests apply on top |
| Code against the source drafts | A, B, C and D stacked give the source drafts stacked, except the two afstats lines in A patch 3 |
| Build (`nix run path:.#build`), warnings | 35 (stock 35) |
| Tests, stock against patched | stock fails 33 of 58 rows (10 mst, 14 show_vid, 9 tunnelshow), patched 0 ([log](old-main-3/verify/testsuite-userns.txt)) |
| `checkpatch.pl --no-tree --strict` | nothing new ([output](old-main-3/verify/checkpatch.txt)); the test files get the usual execute-bit and MAINTAINERS remarks |
| No `Fixes:`, Assisted-by or Suggested-by line | checked |

## What differs from the source drafts

- The code and commit messages are the same as in the source drafts. Patch 3 is series 12 patch 1, after patch 2; they apply in this order with no change.
- Tests: the series 12 test patch is used unchanged.
- Below the `---` line, "the test in patch N" now says the test is to follow in a testsuite series.

## For Dave to look at

- Patch 3 refuses a VLAN ID that is accepted today and is last so it can be dropped alone.
- Patch 3 names William Gonzalez's earlier patch "[PATCH] bridge: tighten VLAN parsing" (2026-08-01) by subject and date only. **Add the lore link before sending**: lore refused automated fetches and Gmail has no copy. Consider Cc'ing him.
