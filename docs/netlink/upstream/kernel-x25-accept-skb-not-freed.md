# Kernel: x25_accept() does not free the skb when it has no socket (BN2)

**Status:** closed 2026-12-23 as **not a bug** (Dave's decision). The leaking exit cannot be reached. Kept as
a record in case borrIR reports `x25_accept()` again; the E0007 row is a true reading of the four lines but
the condition never holds. A cleanup is drafted: [kernel-postings/7-x25-accept-free-skb](kernel-postings/7-x25-accept-free-skb/). On 2026-12-24 Dave reopened it; it is unsent and held until net-next reopens.
Runtime check on 2026-12-22: the branch was never taken in 11 test
rows; it leaks one skb when forced by a debug patch. Still looks unreachable; cleanup only.

**Found:** 2026-12-22, by the borrIR scan of all of `net/` (the `borrir-net` target, 1,451 files, borrIR fork
branch `kernel-leak-shapes` at `0895840`). The row is `net/x25/af_x25.c:906` E0007, "owned allocation leaks at
function return (in x25_accept)".

**Code checked:** linux v7.4-rc4 (`b6a9fa34ce41`). The function is byte-identical in linux-next (20261221) and
in `netdev/net` (`c7e9456f5`, 2026-12-22). Lore was searched over NNTP on 2026-12-22; see
[Lore search](#lore-search-2026-12-22).

## Summary

`x25_accept()` takes an skb off the listening socket's receive queue, then leaves through `out2` if `skb->sk` is
NULL. That exit does not free the skb and does not call `sk_acceptq_removed()`. As far as I can see, nothing
queues an skb without a socket there, so this is a defensive check with an incomplete exit, not a leak that
happens.

## Code (v7.4-rc4, net/x25/af_x25.c)

- **The dequeue and the check.** `skb = skb_dequeue(&sk->sk_receive_queue); rc = -EINVAL; if (!skb->sk) goto
  out2;` (890-893). The check dates from the first git import (`1da177e4c3f4`).
- **The normal path frees.** `skb->sk = NULL; kfree_skb(skb); sk_acceptq_removed(sk);` (898-900).
- **`out2` only unlocks.** `release_sock(sk)` (902-903).

## Why it looks unreachable

- **Call requests set the socket.** `x25_rx_call_request()` sets `skb->sk = make` before
  `skb_queue_head(&sk->sk_receive_queue, skb)` (1042, 1078).
- **Data frames set it too.** `x25_queue_rx_frame()` calls `skb_set_owner_r(skbn, sk)` before queueing
  (net/x25/x25_in.c:77-78).
- **Out-of-band data too.** `sock_queue_rcv_skb()` (net/x25/x25_in.c:318) sets the owner.
- **`listen()` refuses a connected socket** since `f2b0b5210f67` (2023), so data queued on a connection cannot
  be met by `accept()`. Rows X04 and X05 below confirm it.
- **Those are the only writers** of `sk_receive_queue` in `net/x25` found by grep, and nothing in `net/x25`
  calls `skb_orphan()`. `x25_link.c` clears
  `skb->sk` (151, 176, 207) on frames it builds for transmit, not on receive-queue entries.

## Runtime check (2026-12-22)

Table-driven, in KVM guests on l2: a veth pair with `lapbether` on both ends (`lapb0`, `lapb1`), one X.25 route,
and a C program that is both caller and listener. Same four kernels as the BN1 note. The debug kernel counts
skbs dequeued in `x25_accept()` and how many had `skb->sk == NULL` ("null seen"), and has one knob that clears
`skb->sk` after the dequeue. Evidence: [kernel-x25-accept-skb-not-freed-verify/](kernel-x25-accept-skb-not-freed-verify/).

| id | kind | description | expected | result |
|---|---|---|---|---|
| X01 | positive | bind, listen, one caller, accept | accepted, null seen 0, no leak | pass on all four |
| X02 | positive | 100 call and accept cycles | 100 accepted, null seen 0, no leak | pass on all four |
| X03 | negative | accept on a socket that never listened | `EINVAL`, nothing dequeued | pass on all four |
| X04 | negative | listen on a connected socket | listen `EINVAL` | pass on all four |
| X05 | negative | peer clears a connection with data queued, then listen and accept | both `EINVAL`, null seen 0 | pass on all four |
| X06 | boundary | backlog 1, three callers | two accepted, third `ECONNREFUSED` | pass on all four |
| X07 | boundary | backlog 0, two callers | one accepted, second `ECONNREFUSED` | pass on all four |
| X08 | boundary | accept with a 200 ms timeout, empty queue | `EAGAIN`, nothing dequeued | pass on all four |
| X09 | corner | accept interrupted by a signal, then a call arrives | `EINTR`, then accepted | pass on all four |
| X10 | corner | listener closed with two calls pending | no leak | pass on all four |
| X11 | corner | 20 s: 8 callers, 2 acceptors, listener reopened every 0.5 s | null seen 0, no leak | pass on all four |
| X12 | forced | debug knob clears `skb->sk` before the check | accept `EINVAL`, null seen 1; leak on stock logic, none with the fix | pass (debug pair) |

Totals: debug 12/12, debug-fixed 12/12, stock 11/11 and fixed 11/11 with X12 skipped.

What this shows, and what it does not:

- **The branch was never taken by ordinary use.** "null seen" stayed 0 in X01 to X11 on both debug kernels.
- **X12 only shows what the exit does if it is taken:** kmemleak reports one skb (head and data), allocated in
  `x25_lapb_receive_frame()`. With `kfree_skb()` added the report is empty. It is not evidence that the branch
  can be reached.
- **X11 is a light stress.** Only 9 to 52 calls were accepted in the 20 seconds, because callers wait out a
  timeout when the listener closes under them. It is not a fuzzer.
- X08 uses a receive timeout because `x25_accept()` ignores `O_NONBLOCK`.

| Check | Result |
|---|---|
| Case tables, one clean run of all four kernels, 2026-12-22 | [stock](kernel-x25-accept-skb-not-freed-verify/table-stock.txt), [fixed](kernel-x25-accept-skb-not-freed-verify/table-fixed.txt), [debug](kernel-x25-accept-skb-not-freed-verify/table-debug.txt), [debug-fixed](kernel-x25-accept-skb-not-freed-verify/table-debug-fixed.txt); full serial logs beside them |
| Cases and runner | [x25test.c](kernel-x25-accept-skb-not-freed-verify/x25test.c) (the table is the `cases[]` array) |
| Patches (local only) | [debug knobs](kernel-x25-accept-skb-not-freed-verify/0001-debug-knobs.patch), [candidate cleanup](kernel-x25-accept-skb-not-freed-verify/0002-candidate-fix.patch), [cleanup on debug](kernel-x25-accept-skb-not-freed-verify/0003-candidate-fix-on-debug.patch) |
| borrIR rescan at fork PR #3 tip `34b4b7b` | the `net/x25/af_x25.c:906` E0007 row is still reported |
| linux-next 20261221 and `netdev/net` `c7e9456f5` | function byte-identical to the pin |
| lore search over NNTP, 2026-12-22 | no earlier report of the missing free; one 2024 patch on the same line was turned down; details in [Lore search](#lore-search-2026-12-22), [hit list](kernel-x25-accept-skb-not-freed-verify/lore-linux-x25-hits.tsv) |

## Lore search (2026-12-22)

Over NNTP, as for BN1 (scripts in the BN1 evidence folder).

- **Searched:** all of `linux-x25` (1,853 articles, 2002-04-11 to 2026-12-22), every mail fetched in full and
  grepped for `x25_accept`. 22 mails match. Also the newest
  399,943 `netdev` articles (2023-03-24 to 2026-12-23): the 536 with X.25, LAPB or mesh-path subjects were
  fetched and grepped. Only the 2026-11 security-label thread mentions `x25_accept`, and none mentions the mesh
  functions. Mails with unrelated subjects, older `netdev` and LKML were not searched.
- **The same line, 2024.** "[PATCH] x_25: Adding a null pointer dereference check to the x25_accept()
  function" (Mikhail Lobanov, 2024-03-13, found with SVACE) proposed `if (!skb || !skb->sk)`. Eric Dumazet
  replied the same day: "skb can not be NULL at this point, we hold the socket lock. Otherwise the bug would be
  in x25_wait_for_data()". It was not applied. Nobody in that thread raised the missing free.
- **The connect-then-listen fix, 2023.** "net/x25: Fix to not accept on connected socket" v1 to v3 (Hyunwoo
  Kim), applied as `f2b0b5210f67` and sent to stable.
- **Recent traffic on the list.** December 2026 has several tool-found X.25 and LAPB lifetime fixes, including
  "lapb: orphan skbs in lapb_data_request to prevent UAF" (2026-12-21) and "x25: call sock_orphan() in
  x25_release() for every socket state" (2026-12-22). Both are on the transmit and release paths, not on what
  is queued for `accept()`. If they land, the "nothing in `net/x25` orphans an skb" point above needs a
  re-read.
- **Nothing found** that reports the `!skb->sk` exit leaking, or that shows it being reached.

A maintainer has already turned down a tool-found patch on this exact line for being unreachable. A cleanup
here would likely get the same answer.

## Impact

None shown. If the branch were taken, one skb would leak per call (seen in X12) and `sk_ack_backlog` would stay
one too high (not measured).

## What I may have wrong

- A path outside `net/x25` that puts an skb on this queue (a socket filter or an LSM hook, for example) was not
  looked for.
- A data frame queued before `listen()` has `skb->sk == sk`, not NULL, so `x25_accept()` would graft the
  listener onto the new socket. That is a different question and was not examined.

## Candidate cleanup (drafted, not sent)

`kfree_skb(skb)` before `goto out2`. Dropping the check is the other option, and the draft asks which the
maintainers prefer. Given the reachability, this is a cleanup, not a fix, and may not be worth a posting on
its own. Dave asked for a draft on 2026-12-23; it is in [kernel-postings/7-x25-accept-free-skb](kernel-postings/7-x25-accept-free-skb/).
The tables were rerun that day on v7.4-rc4 with the same results (11 pass and 1 skipped on stock and fixed,
12/12 on debug and debug-fixed); the first run is in
[run-2026-12-22/](kernel-x25-accept-skb-not-freed-verify/run-2026-12-22/).
