# Bundle A: ip small fixes

Built 2026-12-13 from the queued drafts, for review. **Not sent.** The source drafts are unchanged and stay valid.

- Cover: [0000-cover-letter.patch](0000-cover-letter.patch), "ip: small fixes"
- Base: iproute2-next `69369c5c`. 13 code patches here, 7 test patches in [tests/](tests/), to send after the fixes land.
- To/Cc: netdev; David Ahern, Stephen Hemminger.
- [send.sh](send.sh) and [tests/send.sh](tests/send.sh) only do a dry run ([output](verify/dry-run.txt)).

## Patches

| # | Subject | Size | Source draft |
|---|---|---|---|
| 1 | [seg6: reject an invalid hmac key id](0001-seg6-reject-an-invalid-hmac-key-id.patch) | +4 -2 | [5-lwtunnel-hmac-key-id](../../5-lwtunnel-hmac-key-id/) patch 1 |
| 2 | [ip: vti: keep the tunnel's device on change](0002-ip-vti-keep-the-tunnel-s-device-on-change.patch) | +2 -2 | [25-vti-link-ifindex](../../25-vti-link-ifindex/) patch 1 |
| 3 | [ip: link: return the afstats error](0003-ip-link-return-the-afstats-error.patch) | +2 -4 | [27-ip-link-afstats-exit](../../27-ip-link-afstats-exit/) patch 1 |
| 4 | [ip sr: refuse an hmac secret longer than 64 bytes](0004-ip-sr-refuse-an-hmac-secret-longer-than-64-bytes.patch) | +6 -0 | [series-7-ip-sr-hmac-secret](../../series-7-ip-sr-hmac-secret/) patch 1 |
| 5 | [ip sr: show all of a 64 byte hmac secret](0005-ip-sr-show-all-of-a-64-byte-hmac-secret.patch) | +5 -6 | [series-7-ip-sr-hmac-secret](../../series-7-ip-sr-hmac-secret/) patch 2 |
| 6 | [ip ila: do not send the request after a parse error](0006-ip-ila-do-not-send-the-request-after-a-parse-error.patch) | +4 -2 | [series-8-ila-fou-parse-error](../../series-8-ila-fou-parse-error/) patch 1 |
| 7 | [ip fou: do not send the request after a parse error](0007-ip-fou-do-not-send-the-request-after-a-parse-error.patch) | +4 -2 | [series-8-ila-fou-parse-error](../../series-8-ila-fou-parse-error/) patch 2 |
| 8 | [ip xfrm: match the whole GRE key in policy list and deleteall](0008-ip-xfrm-match-the-whole-GRE-key-in-policy-list-and-d.patch) | +1 -0 | [series-10-xfrm-gre-key-output-mark](../../series-10-xfrm-gre-key-output-mark/) patch 1 |
| 9 | [ip xfrm: send an output-mark of 0 when it has a mask](0009-ip-xfrm-send-an-output-mark-of-0-when-it-has-a-mask.patch) | +1 -1 | [series-10-xfrm-gre-key-output-mark](../../series-10-xfrm-gre-key-output-mark/) patch 2 |
| 10 | [ip l2tp: do not show the previous session's cookie](0010-ip-l2tp-do-not-show-the-previous-session-s-cookie.patch) | +6 -0 | [series-9-ip-l2tp](../../series-9-ip-l2tp/) patch 1 |
| 11 | [ip l2tp: stop when the tunnel cannot be added](0011-ip-l2tp-stop-when-the-tunnel-cannot-be-added.patch) | +2 -0 | [series-9-ip-l2tp](../../series-9-ip-l2tp/) patch 2 |
| 12 | [ip: macsec: show the replay window as unsigned](0012-ip-macsec-show-the-replay-window-as-unsigned.patch) | +4 -4 | [series-11-macsec-link-options](../../series-11-macsec-link-options/) patch 2 |
| 13 | [ip: macsec: accept a replay window of 4294967295](0013-ip-macsec-accept-a-replay-window-of-4294967295.patch) | +5 -3 | [series-11-macsec-link-options](../../series-11-macsec-link-options/) patch 3 |

## Checks

| Check | Result |
|---|---|
| `git am` of the files here on a fresh `69369c5c` | clean; same tree as the commits they were made from |
| Code against the source drafts | no change: all five bundles stacked give the same tree as the 16 source drafts stacked |
| Build (`nix run path:.#build`), warnings | 35 (stock 35) |
| Tests, stock against patched | stock fails 57 rows, patched 0. [userns log](verify/testsuite-userns.txt); sr, ila and fou need real root, so they ran in QEMU on kernel 7.4-rc5: stock fails 6, 8 and 7 rows, patched 0 ([log](verify/testsuite-qemu.txt)) |
| `checkpatch.pl --no-tree --strict` | nothing new ([output](verify/checkpatch.txt)); the test files get the usual execute-bit and MAINTAINERS remarks |
| No `Fixes:`, Assisted-by or Suggested-by line | checked |

## What differs from the source drafts

- The code diffs are the same. The commit messages are the same.
- Below the `---` line, "the test in patch N" now says the test is to follow in a testsuite series.
- Tests: `tests/0006` (l2tp) and `tests/0007` (macsec) are the series 9 and 11 test files without the 3 and 2 rows that need bundle E. No test for patch 1 (posting 5 has none).

## For Dave to look at

- Patches 1, 3, 4, 6 and 11 turn an exit status of 0 into an error; patch 7 changes 2 to 1. The cover letter says so. None was on the earlier decisions list, because in each the command had not done what was asked.
- Patch 1 is posting 5: the optional line naming Maks Mishin's 2024 thread is still not added ([5 README](../../5-lwtunnel-hmac-key-id/README.md)).
- checkpatch: patch 3 `argc-1, argv+1` spacing (matches the code around it); patch 10 reads the hex cookies as commit ids. Same as in the source drafts.
