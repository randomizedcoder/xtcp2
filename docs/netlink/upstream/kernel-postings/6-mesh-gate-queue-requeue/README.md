# Kernel posting 6 — mesh frames left behind on a gate move (BN1)

**Sent 2026-12-23 15:29 PST** To Johannes Berg, Cc linux-wireless, Amir Mohammad Jahangirzad and Farid Zakaria
([thread](https://lore.kernel.org/linux-wireless/20261223232907.2808990-1-dave.seddon.ca@gmail.com/), [send log](verify/send-log.txt)). Dave approved the send after a
[review copy](verify/review-copy-log.txt) to his own address only. One [patch](0001-wifi-mac80211-mesh-keep-frames-that-could-not-be-mov.patch)
for wireless-next. [send.sh](send.sh) only does a dry run; do not resend. It goes over
the two-open-postings convention (the NFS patch and two netdev RFCs are open);
Dave accepted that because linux-wireless is a different team.

**Subject** `[RFC PATCH wireless-next] wifi: mac80211: mesh: keep frames that could not be moved to a gate`

The [BN1 note](../../kernel-mesh-gate-queue-move-drops-frames.md) has the
finding. `mesh_path_move_to_queue()` in move mode returns after an early
`break` and leaves the rest of its on-stack list neither freed nor queued.
The patch removes the `if (!copy) return;` so the remainder goes back on the
failed path, as the copy case already does, and updates the two kdoc comments.

## Recipients

To Johannes Berg (the only person from `scripts/get_maintainer.pl
--no-keywords`). Cc `linux-wireless@vger.kernel.org`, Amir Mohammad Jahangirzad (author
of the August patch in the same loop) and Farid Zakaria (author of borrIR).
Thomas Pedersen wrote `4bd4c2dd8e73` in 2012; I found no current address for
him, so he is not on Cc.

## Decisions on 2026-12-23

- **Requeue, not free.** The first candidate freed the remainder with
  `__skb_queue_purge()`. That calls `kfree_skb()` and skips
  `mesh_path_discard_frame()` and the TX-status handling. Putting the frames
  back matches the copy case and the no-active-gate case, and
  `mesh_path_flush_pending()` discards them when the path is freed. The mail
  asks Johannes whether he would rather drop them.
- **RFC with a `Fixes:` tag, no stable Cc** (changed after the second review
  on 2026-12-23). The open point is keep or drop, and the mail leads with
  that one question under `---`. The tag stays because the commit it names
  was checked from its diff. The leak was seen in a running, unmodified
  kernel, but only with failslab; the changelog says so.
- **Second review, applied:** the before/after test result and the selftest
  statement moved into the changelog; "three hwsim radios" (the first draft
  said two); `mesh_path_send_to_gates()` kdoc updated; notes shortened;
  Johannes moved to To.
- **Second review, not applied:** an early return on `skb_queue_empty(&failq)`
  after a complete move. It saves one lock on a slow path and would be new
  code the tables have not run. The tested code is unchanged; only comments
  differ from the kernels in the tables.
- **borrIR is named with its URL** in the changelog, with what it reported
  (the `skb_copy()` in the loop) and what came from reading the code.
- **The August patch is described under `---`** with its lore link: what it
  fixes, what it leaves, and that the two apply in either order.
- One disclosure sentence under `---`, no Assisted-by trailer.

## Checks

Based on wireless-next `73726e7bf8e6` (2026-12-20, v7.4-rc7). The mail is
exported from local branch `bn1-requeue` (`dbc09fd55b89`); the notes after
`---` are added by hand. `mesh_path_move_to_queue()` is the same in v7.4-rc4,
wireless and wireless-next.

| Check | Result |
|---|---|
| `git am` on wireless-next `73726e7bf8e6`, 2026-12-23 | Applies; same tree as `bn1-requeue`. |
| `scripts/checkpatch.pl --no-tree --strict` | [0 errors, 0 warnings, 0 checks](verify/checkpatch.txt) |
| [send.sh](send.sh) | [Dry run passed](verify/dry-run.txt): one mail, To Johannes, three Cc. Contacts no server. |
| Unmodified wireless-next, failslab on the first `skb_copy()` (row M02) | [WARN at `mesh_pathtbl.c:218`, kmemleak reports 5 objects from the sender](verify/table-wireless-next-stock.txt). 6 pass, 7 skipped (need the debug kernel). |
| Patched wireless-next, same row | [WARN, no kmemleak report, 5 frames on the path; none after mesh leave (T01)](verify/table-wireless-next-fixed.txt) |
| Debug kernel on wireless-next (fail the n-th copy, prefill the gate queue) | [13/13 unpatched](verify/table-wireless-next-debug.txt): 3, 1, 1, 1 and 10 frames stranded in M03, M04, M05, M07, M08. [13/13 patched](verify/table-wireless-next-debug-fixed.txt): 0 stranded, the same counts on the path. |
| Same four kernels on v7.4-rc4 (`b6a9fa34ce41`) | [stock](verify/table-v7.4-rc4-stock.txt), [fixed](verify/table-v7.4-rc4-fixed.txt), [debug](verify/table-v7.4-rc4-debug.txt), [debug-fixed](verify/table-v7.4-rc4-debug-fixed.txt): same results. |
| Traffic only, no injection (earlier run, v7.4-rc4) | Not hit in about 17,000 moves on four CPUs. See the [note](../../kernel-mesh-gate-queue-move-drops-frames.md). |
| August patch vs this one | `git apply --check` passes in both orders on wireless-next. |
| lore (NNTP, 2026-12-23) | No other patch for the early exits. Amir's patch has no reply on linux-wireless and is not in wireless or wireless-next. |

The cases are in [mesh-cases.tsv](verify/mesh-cases.tsv) and the runner is
[mesh-run.sh](verify/mesh-run.sh). `qlen` is the frame count on the failed
path from `iw mpath dump`.

## References

- [Amir Mohammad Jahangirzad, 2026-08-22, "mac80211: mesh: Fix missing bounds checks in prepare_for_gate()"](https://lore.kernel.org/linux-wireless/20260822165117.34396-1-a.jahangirzad@gmail.com/)
- `4bd4c2dd8e73` ("mac80211: clean up mpath_move_to_queue()"), which added the early exits
- [borrIR](https://github.com/fzakaria/borrir)
