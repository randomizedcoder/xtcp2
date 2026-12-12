# Posting 3: xfrm deleteall mark payload over-read

Tier 1 row 3 in [summary.md](../../summary.md). Write-up:
[iproute2-xfrm-deleteall/](../../iproute2-xfrm-deleteall/). Drafted and
dry-run; effort XS.

## The bug

`ip xfrm state|policy deleteall` copies `XFRMA_MARK` from the dump using
`rta_len` as the payload length. `rta_len` includes the attribute header, so
four bytes past the mark payload are copied into each delete request. Fix: use
`RTA_PAYLOAD()`. +2/-2 across `ip/xfrm_policy.c` and `ip/xfrm_state.c`.

Fix in hand: `0001-ip-xfrm-copy-only-the-mark-payload-in-deleteall.patch`
(copied from [iproute2-xfrm-deleteall/](../../iproute2-xfrm-deleteall/)), where
`dry-run.txt` holds the `git send-email` dry run and `tests/` the earlier runs.

## Remaining work before sending

- [x] Regenerated standalone on `87cb3f41` (2026-11-22): subject
      `[PATCH iproute2] ip xfrm: copy only the mark payload in deleteall`,
      To netdev, Cc Stephen Hemminger and David Ahern. The patch file here is
      the standalone patch.
- [x] Repro captured (2026-11-22, `unshare -rn`, strace of
      `ip xfrm policy deleteall` after adding a policy with `mark 7 mask 0xff`):
      stock sends `XFRMA_MARK` as `\x10\x00\x15\x00` + 12 bytes
      (nla_len 16, DELPOLICY nlmsg_len 96), patched as nla_len 12
      (nlmsg_len 92). DELSA: 76 vs 72. The kernel accepts both, so deleteall
      succeeds either way. Don't claim a visible failure.
- [x] checkpatch: only the `Assisted-by` and `--no-tree` Fixes-id noise.
      `git send-email --dry-run` OK.
- [x] **Sent 2026-11-23** with `git send-email` (SMTP 250), `origin/main` still
      `87cb3f41`. Awaiting review.

## Send order

Third of the 13 planned postings; send when a slot opens after postings 1
and 2. One fix per posting, and 7/8 need this one applied first:
(posting 7) and 0003 (posting 8) stay in
[iproute2-xfrm-deleteall/](../../iproute2-xfrm-deleteall/) and go out one at a
time, each after the previous is applied. At most two postings open with
Stephen at a time.

## Review (2026-11-24)

Stephen asked why `RTA_DATA()` is cast to `(void *)`. The cast is from
`0c7d651b38d6` (Thomas Egerer, 2017-10-30), the same commit as the bug, and
these are the only two such casts in the tree.

The user replied that day (text in
[reply-2026-11-24-stephen-cast.txt](reply-2026-11-24-stephen-cast.txt)): the
cast was already there, we keep fixes minimal but are happy to tidy, and asked
whether he prefers a v2 or a follow-up removing the cast. The reply also says
the LLM lines will be dropped from now on.

- [ ] **Waiting for Stephen's answer.** Do not send v2 until he says which.
- [x] v2 drafted (`v2-0001-*.patch`): casts and tag dropped; builds without
      warnings; `deleteall` with a mark works for state and policy.
- [ ] If he wants a follow-up instead: one patch on top of posting 3 removing
      the two casts. Not drafted.
- [ ] Either way posting 7 has the cast line as context and needs
      regenerating; re-check 7b and 8.

A second note followed at 19:07 PST ([text](reply-2026-11-24-stephen-context.txt)): the Go port and nlmon captures as the source of the findings, "a few dozen more", an offer to share the pcaps, and a question: single patches a few at a time, or short series per area? **Two questions are now open with Stephen: v2 or follow-up for the cast, and singles or series.** Hold the queue until he answers.

## v2 as a two-patch series (sent 2026-11-27)

Stephen has not answered "v2 or follow-up", so offer both in one series:
[`v2-series/`](v2-series/), `[PATCH iproute2 v2 0/2] ip xfrm: deleteall mark
payload, and drop the cast`. 1/2 is the v1 code change (message reworded to
lead with the fix, no `Assisted-by`); 2/2 removes the two `(void *)` casts
(`RTA_DATA()` is already `void *`). To netdev; Cc Stephen, David.

- [x] Built on `origin/main` `35033e47`. `deleteall` with a marked policy and
      state (`unshare -rn`, strace): DELPOLICY 96 → 92 bytes, DELSA 76 → 72;
      both are deleted on stock and patched.
- [x] checkpatch clean on both; `git send-email --dry-run` OK.
- [x] Review copy mailed to Dave only.
- [x] **Sent 2026-11-27 22:40 PST** with `git send-email` (SMTP 250 for all
      three), new thread, to netdev, Stephen and David. Awaiting review.
- [ ] The single-patch `v2-0001-*.patch` in this folder is superseded by the
      series. Postings 7, 7b and 8 need regenerating on top of it.

## Sibling check (2026-11-28, origin/main 35033e47)

Checked for `v2-series/v2-0001` (patch 2, the cast removal, was not searched).

Pattern: `->rta_len` (the whole attribute, header included) passed where the payload length was meant.
Search: `git grep -n -E '(->|\.)rta_len' origin/main -- ':!include/uapi'` (58 hits, all read),
`git grep -n -E 'mnl_attr_get_len|nla_len|NLA_HDRLEN|attr_len' origin/main -- ':!include/uapi'` (no hit),
`git grep -n -E 'nlmsg_len' origin/main -- ':!include/uapi'` (each `len = n->nlmsg_len` checked by script for a following `len -= NLMSG_LENGTH(...)`),
`git grep -n -E '(addattr_l|addraw_l|rta_addattr_l|memcpy|memcmp|hexstring_n2a)\(.*RTA_DATA\(' origin/main` (lengths read).

| Site | Verdict | How checked |
|---|---|---|
| ip/xfrm_policy.c:786, ip/xfrm_state.c:1206 | SAME BUG, fixed by this posting | ran (strace, earlier) |
| ip/ipnexthop.c:1111, ip/iproute.c:1528, ip/ipntable.c:299 | already guarded: `rta_len` only compared, `RTA_PAYLOAD()` is what is copied | by reading |
| ip/iproute.c:1076-1123 (`rtnh_len += rta->rta_len - old_len`) | different semantics: growth of a nested attribute | by reading |
| ip/iproute.c:2299 (`rtattr_cmp`) | different semantics: compares the two lengths, then `RTA_PAYLOAD()` bytes | by reading |
| ip/ipstats.c:145 | already guarded: subtracts `RTA_LENGTH(0)` | by reading |
| lib/libnetlink.c:1456-1531 | different semantics: nest bookkeeping | by reading |
| misc/ss.c:3545, 3834-3835 | different semantics: the whole attribute is appended to the request | by reading |
| tc/f_flower.c:3016 | different semantics: printed in an error message | by reading |
| lib/libnetlink.c:1338, misc/arpd.c:461 (`nlmsg_len`) | already guarded: `l = len - sizeof(*h)` | by reading |
| all other `nlmsg_len` uses | whole-message sends/copies, or header subtracted | script + by reading |

Result: none. The two sites in the posting are the only ones in the tree. Sent posting: patch files not changed.

## Status (2026-11-30)

v2 2/2 landed as Stephen's widened `65af2682`. v2 1/2 is not on `main` yet, but Stephen's "ip xfrm: fix buffer overrun in deleteall" is based on `main` plus this fix (blob ids match), so it is queued in his tree.

## Applied (2026-12-01)

On `origin/main` as `3e872bcd` (patchwork-bot mail 2026-12-01; checked against `d7e038f9` on 2026-12-02). The landed subject reads "ip xfrm: copy only the mark payload in" (last word lost); the change is ours. 2/2 landed as Stephen's `65af2682`. Done.
