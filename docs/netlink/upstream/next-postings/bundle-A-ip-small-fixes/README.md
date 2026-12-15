# Bundle A: ip small fixes

**APPLIED 2026-12-15 by Stephen to iproute2 main (not -next), all 15 unchanged** (`13e5c15b`..`d62a4da4`; Hangbin's Reviewed-by on 1 and 2). Stephen 2026-12-15: bug fixes go through iproute2, -next is for new stuff. The tests in `tests/` apply to main `ee771593`; send them as `[PATCH iproute2]`. **Done 2026-12-15:** `tests/` regenerated on main as `[PATCH iproute2 0/7]`; the cover now says the fixes are applied. 41 userns rows fail before `13e5c15b`, 0 on main (sr, ila, fou skipped: need root). Old files in `tests/old-next/`. Not sent. **Skipped (Dave, 2026-12-15): A was applied and nobody asked for tests; keep them in case someone does.**

**SENT 2026-12-13 15:05 PST** to netdev, Cc David Ahern, Stephen Hemminger. Cover Message-ID `20261213230529.2107201-1-…`. Log: `verify/sent.txt`. The cover has a short personal intro asking whether larger batches work for them. The test series in `tests/` is **not sent**; it waits for the fixes to land.

Built 2026-12-13 from the queued drafts, for review. **Not sent.** The source drafts are unchanged and stay valid.

Revised 2026-12-13 after review: the four patches of the old bundle E are folded in at the end, and the A subjects use one `ip: <area>:` form. The first version is in [old-bundles-v1](../old-bundles-v1/).

- Cover: [0000-cover-letter.patch](0000-cover-letter.patch), "ip: small fixes"
- Base: iproute2-next `69369c5c`. 15 code patches here, 7 test patches in [tests/](tests/), to send after the fixes land.
- To/Cc: netdev; David Ahern, Stephen Hemminger.
- [send.sh](send.sh) and [tests/send.sh](tests/send.sh) only do a dry run ([output](verify/dry-run.txt)).

## Patches

| # | Subject | Size | Source draft |
|---|---|---|---|
| 1 | [ip: seg6: reject an invalid hmac key id](0001-ip-seg6-reject-an-invalid-hmac-key-id.patch) | +4 -2 | [5-lwtunnel-hmac-key-id](../5-lwtunnel-hmac-key-id/) patch 1 |
| 2 | [ip: vti: keep the tunnel's device on change](0002-ip-vti-keep-the-tunnel-s-device-on-change.patch) | +2 -2 | [25-vti-link-ifindex](../25-vti-link-ifindex/) patch 1 |
| 3 | [ip: link: return the afstats error](0003-ip-link-return-the-afstats-error.patch) | +4 -6 | [27-ip-link-afstats-exit](../27-ip-link-afstats-exit/) patch 1 |
| 4 | [ip: sr: refuse an hmac secret longer than 64 bytes](0004-ip-sr-refuse-an-hmac-secret-longer-than-64-bytes.patch) | +6 -0 | [series-7-ip-sr-hmac-secret](../series-7-ip-sr-hmac-secret/) patch 1 |
| 5 | [ip: sr: show all of a 64 byte hmac secret](0005-ip-sr-show-all-of-a-64-byte-hmac-secret.patch) | +5 -6 | [series-7-ip-sr-hmac-secret](../series-7-ip-sr-hmac-secret/) patch 2 |
| 6 | [ip: ila: do not send the request after a parse error](0006-ip-ila-do-not-send-the-request-after-a-parse-error.patch) | +4 -2 | [series-8-ila-fou-parse-error](../series-8-ila-fou-parse-error/) patch 1 |
| 7 | [ip: fou: do not send the request after a parse error](0007-ip-fou-do-not-send-the-request-after-a-parse-error.patch) | +4 -2 | [series-8-ila-fou-parse-error](../series-8-ila-fou-parse-error/) patch 2 |
| 8 | [ip: xfrm: match the whole GRE key in policy list and deleteall](0008-ip-xfrm-match-the-whole-GRE-key-in-policy-list-and-d.patch) | +1 -0 | [series-10-xfrm-gre-key-output-mark](../series-10-xfrm-gre-key-output-mark/) patch 1 |
| 9 | [ip: xfrm: send an output-mark of 0 when it has a mask](0009-ip-xfrm-send-an-output-mark-of-0-when-it-has-a-mask.patch) | +1 -1 | [series-10-xfrm-gre-key-output-mark](../series-10-xfrm-gre-key-output-mark/) patch 2 |
| 10 | [ip: l2tp: do not show the previous session's cookie](0010-ip-l2tp-do-not-show-the-previous-session-s-cookie.patch) | +6 -0 | [series-9-ip-l2tp](../series-9-ip-l2tp/) patch 1 |
| 11 | [ip: l2tp: stop when the tunnel cannot be added](0011-ip-l2tp-stop-when-the-tunnel-cannot-be-added.patch) | +2 -0 | [series-9-ip-l2tp](../series-9-ip-l2tp/) patch 2 |
| 12 | [ip: macsec: show the replay window as unsigned](0012-ip-macsec-show-the-replay-window-as-unsigned.patch) | +4 -4 | [series-11-macsec-link-options](../series-11-macsec-link-options/) patch 2 |
| 13 | [ip: macsec: accept a replay window of 4294967295](0013-ip-macsec-accept-a-replay-window-of-4294967295.patch) | +5 -3 | [series-11-macsec-link-options](../series-11-macsec-link-options/) patch 3 |
| 14 | [ip: l2tp: refuse a session_id with del tunnel](0014-ip-l2tp-refuse-a-session_id-with-del-tunnel.patch) | +8 -4 | [series-9-ip-l2tp](../series-9-ip-l2tp/) patch 3 |
| 15 | [ip: macsec: refuse an address with no port](0015-ip-macsec-refuse-an-address-with-no-port.patch) | +5 -0 | [series-11-macsec-link-options](../series-11-macsec-link-options/) patch 1 |

## Checks

| Check | Result |
|---|---|
| `git am` of the files here on a fresh `69369c5c` | clean; same tree as the commits they were made from; the tests apply on top |
| Code against the source drafts | A, B, C and D stacked give the source drafts stacked, except the two afstats lines in A patch 3 |
| Build (`nix run path:.#build`), warnings | 35 (stock 35) |
| Tests, stock against patched | stock fails 62 rows, patched 0. In a network namespace: 41 ([log](verify/testsuite-userns.txt)). sr, ila and fou need real root and ran in QEMU on kernel 7.4-rc5: 6, 8 and 7 ([log](verify/testsuite-qemu.txt)) |
| `checkpatch.pl --no-tree --strict` | nothing new ([output](verify/checkpatch.txt)); the test files get the usual execute-bit and MAINTAINERS remarks |
| No `Fixes:`, Assisted-by or Suggested-by line | checked |

## What differs from the source drafts

- Patch 3 (afstats) also changes the two dump error paths of `iplink_afstats()` from `return 1` (exit 255) to `return -1` (exit 1), as `ip link xstats` does. Its commit message says so; the note below the line no longer mentions 255. The rest of the code is the same as in the source drafts.
- Subjects: `seg6:` → `ip: seg6:`, and `ip sr:`, `ip ila:`, `ip fou:`, `ip xfrm:`, `ip l2tp:` → `ip: <area>:`. Commit message bodies are unchanged except patch 3.
- Tests: the series 9 and 11 test patches are used unchanged, as patches 14 and 15 are here. No test for patch 1 (posting 5 has none).
- Below the `---` line, "the test in patch N" now says the test is to follow in a testsuite series.

## For Dave to look at

- Patches 1, 3, 4, 6 and 11 turn an exit status of 0 into an error; patch 7 changes 2 to 1. Patches 14 and 15 refuse commands that exit 0 today and are last so they can be dropped alone. The cover letter says both.
- Patch 1 is posting 5: the optional line naming Maks Mishin's 2024 thread is still not added ([5 README](../5-lwtunnel-hmac-key-id/README.md)).
- checkpatch: patch 3 `argc-1, argv+1` spacing (the code around it); patch 10 reads the hex cookies as commit ids. Same as in the source drafts.
