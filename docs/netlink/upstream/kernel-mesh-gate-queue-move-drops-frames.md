# Kernel: mesh_path_move_to_queue() does not free the frames it could not move (BN1)

**Status:** RFC patch **sent 2026-12-23** to Johannes Berg and linux-wireless ([thread](https://lore.kernel.org/linux-wireless/20261223232907.2808990-1-dave.seddon.ca@gmail.com/)); record in [kernel-postings/6-mesh-gate-queue-requeue](kernel-postings/6-mesh-gate-queue-requeue/).
Reproduced on 2026-12-22 in a VM with fault injection (failslab on
an unmodified v7.4-rc4). Not seen without injection; see [Runtime check](#runtime-check-2026-12-22).

**Found:** 2026-12-22, reading mac80211 while triaging the borrIR scan of all of `net/` (the `borrir-net` target,
1,451 files, borrIR fork branch `kernel-leak-shapes` at `0895840`). borrIR did not find this: its one row in the
function (E0007 on the `skb_copy()` result at line 240) is a false positive, because that copy is queued on the
gate. The leak below is in the lines next to it.

**Code checked:** linux v7.4-rc4 (`b6a9fa34ce41`). The function is byte-identical in linux-next (20261221) and
in `netdev/net` (`c7e9456f5`, 2026-12-22). Lore was searched over NNTP on 2026-12-22; no earlier report of this
leak was found. See [Lore search](#lore-search-2026-12-22).

## Summary

With `copy == false`, `mesh_path_move_to_queue()` takes every frame off the failed path's queue onto a local
list, copies them one by one to the gate's queue and frees each original. If the loop stops early, the frames
still on the local list are neither freed nor put back: the function returns and the list head goes out of
scope. The `copy == true` case splices the remainder back, so it is not affected.

## Code (v7.4-rc4, net/mac80211/mesh_pathtbl.c)

- **The frames move to a local list.** `skb_queue_splice_init(&from_mpath->frame_queue, &failq)` (207). `failq`
  is a `struct sk_buff_head` on the stack (196).
- **The loop has two early exits.** The gate queue is full, `skb_queue_len(&gate_mpath->frame_queue) >=
  MESH_FRAME_QUEUE_LEN` (211-214), or `skb_copy(fskb, GFP_ATOMIC)` fails (217-219). Both `break`.
- **The move case returns without touching the rest.** `if (!copy) return;` (233-234). Only the copy case
  reaches `skb_queue_splice(&failq, &from_mpath->frame_queue)` (238).
- **The caller.** `mesh_path_send_to_gates()` calls it with `copy = false` for the first active gate and
  `copy = true` for the others (997-1001).

## How it could be reached

Both exits look narrow. Only the first was exercised without a kernel change.

- **Allocation failure.** `skb_copy()` under `GFP_ATOMIC` returns NULL. The `WARN_ON` fires, and the frames from
  that one onward are lost.
- **Gate queue not empty.** `MESH_FRAME_QUEUE_LEN` is 10 and `mesh_nexthop_resolve()` keeps a path's queue at 10
  or fewer (net/mac80211/mesh_hwmp.c:1188), so an empty gate queue takes all of them. An active gate's queue is
  normally empty, because activating a path sends what was pending. The exit needs frames already waiting on the
  gate when the move starts.

## Impact

A leak of at most 10 frames per failed path, each time one of the two exits is taken. No memory-safety problem
was seen.

## Runtime check (2026-12-22)

Table-driven, in KVM guests on l2: three `mac80211_hwsim` radios (sender A, gates G1 and G2), kmemleak, and
frames sent to an address nobody has so discovery fails. Harness: `nix/kernel/net-leak.nix` in the `xtcp2-nfs`
worktree (uncommitted). Evidence: [kernel-mesh-gate-queue-move-drops-frames-verify/](kernel-mesh-gate-queue-move-drops-frames-verify/).

Four kernels from the same pin and config: **stock** (unmodified), **fixed** (candidate fix only), **debug**
(test knobs, stock logic) and **debug-fixed**. The knobs pre-load the gate queue (`k` frames) and fail the i-th
`skb_copy()`; they exist because the boundary rows cannot be set up from user space. `n` is the number of
frames waiting on the failed path. "stranded" is the debug kernel's count of frames left on `failq` at the
return; "leak" is kmemleak reporting skbs allocated by that row's sender.

| id | kind | description | expected, stock logic | expected, fixed | result |
|---|---|---|---|---|---|
| M01 | negative | one gate, no injection, n=5 | stranded 0, no leak | same | pass on all four |
| M02 | positive | failslab fails the first `skb_copy()`, n=5, **no kernel change** | `WARN_ON`, stranded 5, leak | `WARN_ON`, stranded 0, no leak | pass on all four |
| M03 | positive | third copy fails, n=5 | stranded 3, leak | 0, no leak | pass (debug pair) |
| M04 | boundary | the only frame fails to copy, n=1 | stranded 1, leak | 0, no leak | pass (debug pair) |
| M05 | boundary | last frame of a full queue fails, n=10 | stranded 1, leak | 0, no leak | pass (debug pair) |
| M06 | boundary | gate reaches the limit exactly, k=5, n=5 | stranded 0, no leak | same | pass (debug pair) |
| M07 | boundary | one over the limit, k=6, n=5 | "mpath queue full!", stranded 1, leak | 0, no leak | pass (debug pair) |
| M08 | boundary | gate already full, k=10, n=10 | stranded 10, leak | 0, no leak | pass (debug pair) |
| M09 | corner | two gates, the copy to the second fails | frames spliced back, no leak | same | pass (debug pair) |
| M10 | corner | gates known but none active | not called, `-EHOSTUNREACH`, no leak | same | pass on all four |
| M11 | corner | no gate known | not called, frames flushed, no leak | same | pass on all four |
| M12 | corner | 15 frames sent, the path keeps 10, no injection | stranded 0, no leak | same | pass on all four |
| M13 | natural | traffic only, no injection: one active gate, four senders on four CPUs, 200 failing destinations, 25 minutes | unknown | n/a | **not hit**: 0 stranded in 16,705 moves (debug) and 0 kmemleak reports in about 17,000 moves (stock) |

**Rerun on 2026-12-23 with the requeue fix.** The fix changed from freeing the remainder to putting it back on
the failed path (see [Candidate fix](#candidate-fix-sent-as-an-rfc-2026-12-23)). The table gained a `qlen` column (frames
on the failed path in `iw mpath dump`) and a last row T01 (mesh leave, then kmemleak). On the fixed kernels the
leak rows now end with the frames on the path: qlen 5, 3, 1, 1, 1 and 10 for M02, M03, M04, M05, M07 and M08,
nothing stranded, no kmemleak report, and none after the leave. Run on v7.4-rc4 and on wireless-next
`73726e7bf8e6`: debug 13/13, debug-fixed 13/13, stock 6/6 with 7 skipped, fixed 6/6 with 7 skipped, on both
trees. M13 was not rerun. The "fixed" column in the table above describes the first (freeing) fix; that run
is kept in [run-2026-12-22/](kernel-mesh-gate-queue-move-drops-frames-verify/run-2026-12-22/).

Totals of the first run: debug 12/12, debug-fixed 12/12, stock 5/5 with 7 skipped, fixed 5/5 with 7 skipped. The skipped rows
need the knobs.

What this shows, and what it does not:

- **M02 is the one result on an unmodified kernel.** failslab (stack filter on `mesh_path_send_to_gates`, one
  failure) gives `WARNING: net/mac80211/mesh_pathtbl.c:218` from the timer softirq, and kmemleak then reports
  the sender's skbs. With the candidate fix the warning stays and the report is empty.
- **M13 did not reach the leak.** One 25-minute run per kernel, every move with 10 frames waiting, none
  stranded. That is "not hit in about 17,000 moves on a four-CPU hwsim VM", not proof it cannot happen. In 38
  of the debug kernel's moves the gate queue was shorter than 10 right after the move
  ([histogram](kernel-mesh-gate-queue-move-drops-frames-verify/natural-debug-exit-histogram.txt)), so another
  CPU does touch the gate queue at the same time, but only draining it in what was seen. A first attempt at
  this test stalled after one move and was thrown away.
- **The queue-full rows (M07, M08) are mechanical only.** The gate queue was filled by a debug knob. Nothing
  here shows an active gate holding frames on its own.
- **The table differs between stock and fixed on exactly the six leak rows** (M02, M03, M04, M05, M07, M08).
- The plan's "discovery fails with an empty queue" row could not be built from user space, so M12 is a
  different row.
- kmemleak missed some leaks at first: a stale copy of the list head on the interrupt stack kept the frames
  reachable. The runner now sends unrelated traffic from every CPU before each scan and counts by sender pid.

| Check | Result |
|---|---|
| Case tables, rerun 2026-12-23 on wireless-next `73726e7bf8e6` | [stock](kernel-mesh-gate-queue-move-drops-frames-verify/table-wireless-next-stock.txt), [fixed](kernel-mesh-gate-queue-move-drops-frames-verify/table-wireless-next-fixed.txt), [debug](kernel-mesh-gate-queue-move-drops-frames-verify/table-wireless-next-debug.txt), [debug-fixed](kernel-mesh-gate-queue-move-drops-frames-verify/table-wireless-next-debug-fixed.txt) |
| Case tables, v7.4-rc4, rerun 2026-12-23 (first run in `run-2026-12-22/`) | [stock](kernel-mesh-gate-queue-move-drops-frames-verify/table-stock.txt), [fixed](kernel-mesh-gate-queue-move-drops-frames-verify/table-fixed.txt), [debug](kernel-mesh-gate-queue-move-drops-frames-verify/table-debug.txt), [debug-fixed](kernel-mesh-gate-queue-move-drops-frames-verify/table-debug-fixed.txt); full serial logs beside them |
| Traffic-only run (M13), 25 minutes per kernel | [debug](kernel-mesh-gate-queue-move-drops-frames-verify/natural-debug.txt), [stock](kernel-mesh-gate-queue-move-drops-frames-verify/natural-stock.txt), [mesh-natural.sh](kernel-mesh-gate-queue-move-drops-frames-verify/mesh-natural.sh) |
| Cases and runner | [mesh-cases.tsv](kernel-mesh-gate-queue-move-drops-frames-verify/mesh-cases.tsv), [mesh-run.sh](kernel-mesh-gate-queue-move-drops-frames-verify/mesh-run.sh), [rawsend.c](kernel-mesh-gate-queue-move-drops-frames-verify/rawsend.c) |
| Patches (local only) | [debug knobs](kernel-mesh-gate-queue-move-drops-frames-verify/0001-debug-knobs.patch), [candidate fix](kernel-mesh-gate-queue-move-drops-frames-verify/0002-candidate-fix.patch), [fix on debug](kernel-mesh-gate-queue-move-drops-frames-verify/0003-candidate-fix-on-debug.patch). `checkpatch --strict` on the fix: only the missing sign-off |
| borrIR rescan at fork PR #3 tip `34b4b7b` | 1,451 files, 0 failed; review queue 200 rows (was 207). [Seven rows gone, none new](kernel-mesh-gate-queue-move-drops-frames-verify/borrir-queue-diff.txt); the line 240 row is still reported |
| linux-next 20261221 and `netdev/net` `c7e9456f5` | function byte-identical to the pin |
| lore search over NNTP, 2026-12-22 | no earlier report found; details in [Lore search](#lore-search-2026-12-22), [hit list](kernel-mesh-gate-queue-move-drops-frames-verify/lore-linux-wireless-hits.tsv) |

## Lore search (2026-12-22)

Web search on lore refuses scripted access, so this went over NNTP (`nntp.lore.kernel.org`), which only offers
subject, sender and date for filtering. Scripts: [lore-walk.py](kernel-mesh-gate-queue-move-drops-frames-verify/lore-walk.py), [lore-fetch.py](kernel-mesh-gate-queue-move-drops-frames-verify/lore-fetch.py).

- **Searched:** all of `linux-wireless` (296,250 articles, 2007-01-31 to 2026-12-23). 3,729 subjects mention
  `mesh` or `mpath`; the 291 of those that also mention a path, gate, queue or leak were fetched in full and
  grepped for `mesh_path_move_to_queue`, `failq` and `mesh_path_send_to_gates`. 32 mails match.
- **Also searched:** the newest 399,943 `netdev` articles (2023-03-24 to 2026-12-23) for mesh-path subjects;
  no mail there mentions these functions.
- **Not searched:** mails whose subject says nothing about mesh, older `netdev`, and LKML. A report inside
  an unrelated thread would be missed.
- **Found, history only.** The 2011 "mesh gate implementation" series; John Linville's 2011-08-24 "refactor skb
  copy to failq in mesh_path_move_to_queue" (a compiler-warning cleanup); the 2012 "clean up
  mpath_move_to_queue()" v1 and v2, which drew no replies on the list.
- **Found, same loop, different problem.** "[PATCH] mac80211: mesh: Fix missing bounds checks in
  prepare_for_gate()" (Amir Mohammad Jahangirzad, 2026-08-22, `<20260822165117.34396-1-a.jahangirzad@gmail.com>`)
  frees the copy when `prepare_for_gate()` fails. It does not touch the early exits, and it is not in the trees
  checked. Any posting here would have to check where it stands first.
- **Found, unrelated.** "Fix ack frame idr leak when mesh has no route" (2022) changes
  `mesh_path_discard_frame()`, and the 2016 `mesh_path_timer` crash fix.
- **Nothing found** that reports frames left on `failq`, or the queue-full or failed-copy exit losing frames.

## What I may have wrong

- Whether an active gate can hold queued frames at all when `mesh_path_send_to_gates()` runs. A second read
  found only races (two path timers on different CPUs moving to the same gate, or a timer against a gate being
  activated). The traffic-only run did not settle it. If it cannot happen, only allocation failure remains, and
  a `GFP_ATOMIC` failure of a small skb copy is rare.
- hwsim is not real hardware, and the VM has four CPUs. Timing on a real mesh may differ either way.
- The history, now read from the diff: before `4bd4c2dd8e73` ("mac80211: clean up mpath_move_to_queue()",
  2012) the move case put the original frames on the gate queue, with no copy and no early exit. That commit
  made the move case copy each frame and added both `break`s, so it looks like the one that introduced the
  stranding. Nobody else has confirmed that reading.

## Candidate fix (sent as an RFC 2026-12-23)

Remove the `if (!copy) return;` so the remainder is spliced back onto `from_mpath->frame_queue`, as the copy
case does. The first candidate was `__skb_queue_purge(&failq)`; it was dropped because `kfree_skb()` skips
`mesh_path_discard_frame()` and the TX-status handling. Not reviewed by anyone else. The draft and its checks
are in [kernel-postings/6-mesh-gate-queue-requeue](kernel-postings/6-mesh-gate-queue-requeue/). It also
records the August 2026 patch by Amir Mohammad Jahangirzad in the same loop, which frees the copy when
`prepare_for_gate()` fails and leaves the early exits as they are.
