# Posting 7b: policy deleteall can write past its buffer

Tier 1 row 7 in [summary.md](../../summary.md). Write-up:
[iproute2-xfrm-deleteall/](../../iproute2-xfrm-deleteall/). Drafted and
tested; effort XS. **Needs posting 3 (the mark payload fix) applied first.**

## The bug

`xfrm_policy_keep()` checks only the fixed part of each delete request against
the space left in the 8 KiB stack buffer. `XFRMA_MARK` and `XFRMA_IF_ID` are
added afterwards and can be written past its end. No visible failure; ASan
only. Fix: count both attributes in the check.

## Status (2026-11-23, `origin/main` `87cb3f41`)

Patch: `0001-ip-xfrm-keep-policy-deleteall-requests-inside-the-bu.patch`,
+7/-1, `ip/xfrm_policy.c` only. Split from the old combined posting 7; same
code. `Fixes:` `0c7d651b38d6` (mark) and `f33a871b8094` (if_id).

- [x] Repro, ASan builds with posting 3 applied, 300 policies with a mark and
      an if_id. Stock: stack-buffer-overflow, none deleted. Patched: all
      deleted, no report.
- [x] Applies with `git am` after posting 3, with or without 7.
- [ ] On the day: `git fetch`; if `origin/main` moved, re-apply, re-run
      `format-patch`, re-read the diff. Then `git send-email` the file here.

## Send order

Gated on posting 3. Independent of posting 7; posting 8 needs both.

**2026-11-24:** the `Assisted-by` trailer was removed from the patch (Stephen: the
kernel dropped the tag). Mentions of it above are history; checkpatch now shows
only the unknown-`Fixes:`-id message, where the patch has a `Fixes:` tag.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: a delete request is written into a fixed stack buffer after a check that does not cover the whole request.
Search: the same greps as [posting 7](../7-xfrm-deleteall-buffer-bounds/README.md) (`xb->|xfrm_buffer`, `flushb|flushe|flushp`, casts of a buffer to `struct nlmsghdr *`).

| Site | Verdict | How checked |
|---|---|---|
| ip/xfrm_policy.c:770 | SAME BUG, fixed by this posting | ran |
| ip/xfrm_state.c:1182 | SAME BUG, fixed by posting 7 | ran |
| ip/iproute.c:806-812 | SAME BUG, different fix (see posting 7) | ran (stock ASan) |
| ip/ipaddress.c:1571, ip/ipneigh.c:372 | same code, not reachable with current kernels | by reading |

Result: follow-up: ip/iproute.c:806-812, listed under posting 7. Not widened.
Base: applies with `git am` on `origin/main` + `3-xfrm-mark-payload/v2-series/v2-0001` + `v2-0002`. Patch file not changed.

## Superseded (2026-11-30)

Stephen posted "[PATCH iproute2] ip xfrm: fix buffer overrun in deleteall" (state and policy in one patch, on top of the mark-payload fix): whole request checked up front, remaining space passed to `addattr_l()`, return values checked. **Do not send this draft.** His patch, rebuilt exactly (blob ids `8c25cb98`, `e61d479e`), passed under ASan/UBSan: 137, 138, 139, 600 unmarked states, 300 marked states, 200 plain policies, 47 and 200 policies with mark and `if_id`; all deleted, no ASan report. The user replied on his thread.

**2026-12-02:** Stephen's patch is on `origin/main` as `21de35a1`. This draft is closed.
