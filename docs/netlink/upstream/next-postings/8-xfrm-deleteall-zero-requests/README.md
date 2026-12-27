# Posting 8: deleteall sends uninitialized bytes

**Closed 2026-12-27. Do not send.** Stephen Hemminger's `43326109` ("ip xfrm: do not send uninitialized stack in deleteall", on iproute2 main, in v7.4.0) adds the same two `memset()` lines. The rest of this file is the record of the draft.

Tier 1 row 8 in [summary.md](../../summary.md). Write-up:
[iproute2-xfrm-deleteall/](../../iproute2-xfrm-deleteall/). Drafted and
dry-run; effort XS.

## The bug

The deleteall paths build delete requests in an uninitialized stack buffer
and never clear the fixed header and body, so `nlmsg_pid` (never set) and the
struct padding are sent as stack contents. valgrind reports uninitialized bytes in `sendto()` for both policy
and state deleteall. Fix: zero each request before filling it in. +2 (one
`memset` per file).

Fix in hand: `0001-ip-xfrm-zero-deleteall-requests.patch` (copied from
[iproute2-xfrm-deleteall/](../../iproute2-xfrm-deleteall/), where
`dry-run.txt` and `tests/` hold the earlier runs).

## Status (2026-11-23, `origin/main` `87cb3f41`)

Patch: `0001-ip-xfrm-zero-deleteall-requests.patch`. +2 (`memset`). No `Fixes:`, because the request building dates from the 2004 import (`c7699875`). Needs 7 and 7b applied. Message now names `nlmsg_pid` as well as the padding; same diff.

- [x] Repro, valgrind on a plain build with 3 and the old combined 7 (same tree as 3+7+7b): state and policy deleteall
      each report "sendto(msg) points to uninitialised byte(s)". With 8: 0
      errors.
- [x] checkpatch clean apart from the known noise (`Assisted-by`, `--no-tree`
      Fixes ids).
- [ ] On the day: `git fetch`; if `origin/main` moved, re-apply, re-run
      `format-patch`, re-read the diff. Then `git send-email` the file here.

## Send order

Gated on postings 7 and 7b. Postings 9-13 are
also drafted; 9 and 10 still need captured reproductions.

**2026-11-24:** the `Assisted-by` trailer was removed from the patch (Stephen: the
kernel dropped the tag). Mentions of it above are history; checkpatch now shows
only the unknown-`Fixes:`-id message, where the patch has a `Fixes:` tag.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: a request built in an uninitialized stack buffer, with header fields or padding never written before it is sent.
Search: `git grep -n -E '=\s*\((struct nlmsghdr|void) \*\)\s*\(?[a-z_.>-]*(buf|b)\b' origin/main -- ':!include' ':!testsuite'` (18 hits read),
`git grep -n -E 'flushb|xb->' origin/main`.

| Site | Verdict | How checked |
|---|---|---|
| ip/xfrm_policy.c:773, ip/xfrm_state.c:1187 | SAME BUG, fixed by this posting | ran (valgrind, earlier) |
| ip/ipaddress.c:1576, ip/ipneigh.c:376, ip/iproute.c:811 | different semantics: the kernel's whole message is copied in, then three fields are overwritten | by reading |
| ip/tcp_metrics.c:245 | already guarded: `TCPM_REQUEST()` initializes the request | by reading |
| ip/rtmon.c:27 `write_stamp()` | already guarded: every header field and both payload words are set | by reading |
| ip/iproute.c:1105, 1173, 1520; ip/ipnexthop.c:1103 (`rta` built in a stack buffer) | padding bytes left unset by `rta_addattr_l()`: already covered by [the libnetlink padding posting](../../iproute2-rta-addattr-uninit-padding.md) (sent 2026-11-03) | cross-reference |

Result: none new. Base: applies on `origin/main` + posting 3 v2 (1/2, 2/2) + 7 + 7b. Patch file not changed.

## Status (2026-11-30)

Still needed: Stephen's deleteall overrun patch does not zero the requests. This draft is based on 7 and 7b, which his patch supersedes; regenerate it on `origin/main` once his patch lands, and re-test.

## Status (2026-12-02, `origin/main` `d7e038f9`)

Regenerated on `main` now that Stephen's `21de35a1` and our `3e872bcd` are in. Same message, same +2; applies alone (no dependency left). The older sections above are history.

- [x] valgrind, plain builds, `unshare -rn`, 3 marked states and 3 policies with mark and `if_id`. Stock: "sendto(msg) points to uninitialised byte(s)" for state and for policy deleteall. Patched: no report; all deleted.
- [x] Regression under ASan/UBSan: 137, 138, 139, 600 states, 300 marked states, 200 policies: all deleted, no ASan report.
- [x] checkpatch: 0 errors, 0 warnings. `git am` of the file here on `d7e038f9`: OK.
- [ ] Before sending: fetch, re-check apply, dry run of recipients.

Ready, unsent.
