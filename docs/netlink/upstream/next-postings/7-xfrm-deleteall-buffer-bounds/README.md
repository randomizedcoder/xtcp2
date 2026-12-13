# Posting 7: state deleteall can write past its buffer

Tier 1 row 7 in [summary.md](../../summary.md). Write-up:
[iproute2-xfrm-deleteall/](../../iproute2-xfrm-deleteall/). Drafted and
tested; effort XS. **Needs posting 3 (the mark payload fix) applied first.**

## The bug

`xfrm_state_keep()` only checks that the offset is not already past the
8 KiB stack buffer, so the last request of a round is written past its end.
With 138 unmarked SAs, `ip xfrm state deleteall` then fails with "State buffer
overflow" and deletes nothing. Fix: check the whole request before writing it
and leave one that does not fit for the next round. The check dates from 2004,
so no `Fixes:` tag.

The policy half of the old combined patch is now
[posting 7b](../7b-xfrm-deleteall-policy-bounds/).

## Status (2026-11-23, `origin/main` `87cb3f41`)

Patch: `0001-ip-xfrm-keep-state-deleteall-requests-inside-the-buf.patch`,
+8/-6, `ip/xfrm_state.c` only. Split from the +15/-7 combined patch; same code.

- [x] Repro, ASan builds with posting 3 applied. Stock: stack-buffer-overflow
      for state deleteall with 138 unmarked and with 300 marked SAs, none
      deleted. Patched: all deleted, no report. Plain stock build (earlier
      run): 138 unmarked SAs give "State buffer overflow", 137 work.
- [x] Applies with `git am` after posting 3, with or without 7b.
- [x] Message carries a paste-able example (loop adding 138 SAs, then
      deleteall), run on plain builds: stock prints "State buffer overflow",
      count stays 138; patched rc 0, count 0.
- [ ] On the day: `git fetch`; if `origin/main` moved, re-apply, re-run
      `format-patch`, re-read the diff. Then `git send-email` the file here.

## Send order

Gated on posting 3. Posting 7b is independent of this one; posting 8 needs
both.

**2026-11-24:** the `Assisted-by` trailer was removed from the patch (Stephen: the
kernel dropped the tag). Mentions of it above are history; checkpatch now shows
only the unknown-`Fixes:`-id message, where the patch has a `Fixes:` tag.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: a delete request is written into a fixed stack buffer after a check that does not cover the whole request.
Search: `git grep -n -E 'xb->|xfrm_buffer' origin/main`, `git grep -n -E 'flushb|flushe|flushp' origin/main`,
`git grep -n -E '=\s*\((struct nlmsghdr|void) \*\)\s*\(?[a-z_.>-]*(buf|b)\b' origin/main`.

| Site | Verdict | How checked |
|---|---|---|
| ip/xfrm_state.c:1182 | SAME BUG, fixed by this posting | ran |
| ip/xfrm_policy.c:770 | SAME BUG, fixed by posting 7b | ran |
| ip/iproute.c:806-812 `print_route()` flush path | SAME BUG, different fix: after `flush_update()` empties `flushb[4096-512]`, the message is copied without checking that it fits an empty buffer. A route with 225 nexthops (3648 bytes) that is not the first one in the round overflows the stack: `ip route flush root 198.51.0.0/16` | ran (stock ASan: stack-buffer-overflow WRITE of size 3648 in print_route, iproute.c:812) |
| ip/iproute.c:806, same route first in the round | fails instead: `Failed to send flush request: No data available`, nothing flushed | ran |
| ip/ipaddress.c:1571-1577, ip/ipneigh.c:372-377 | same code; RTM_NEWADDR / RTM_NEWNEIGH messages do not reach 3584 bytes with current kernels | by reading |
| ip/tcp_metrics.c:240-246 | already guarded: the request is built in a 128-byte local first | by reading |

Result: follow-up: ip/iproute.c:806-812 (and the same lines in ip/ipaddress.c, ip/ipneigh.c by reading). Not widened: different
function and a different fix (a message larger than the buffer has to be sent on its own or refused). Not in a drafted patch.

Base: this patch does not apply with plain `git am` on `origin/main` + `3-xfrm-mark-payload/v2-series/v2-0001` + `v2-0002`
(its last context line still has the `(void *)` cast that v2-0002 removes); `git am -3` applies it cleanly. Patch file not changed.

## Superseded (2026-11-30)

Stephen posted "[PATCH iproute2] ip xfrm: fix buffer overrun in deleteall" (state and policy in one patch, on top of the mark-payload fix): whole request checked up front, remaining space passed to `addattr_l()`, return values checked. **Do not send this draft.** His patch, rebuilt exactly (blob ids `8c25cb98`, `e61d479e`), passed under ASan/UBSan: 137, 138, 139, 600 unmarked states, 300 marked states, 200 plain policies, 47 and 200 policies with mark and `if_id`; all deleted, no ASan report. The user replied on his thread. The longer reply we drafted (not the one sent) is `reply-2026-11-30-stephen-deleteall-DRAFT.txt`.

**2026-12-02:** Stephen's patch is on `origin/main` as `21de35a1`. This draft is closed.
