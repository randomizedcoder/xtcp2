# The email log: every thread sent upstream

The status board for everything mailed to netdev and its lists from this address — one row per thread, one line per plain reply. Checked against lore on **2026-12-10**; rows from 12-13 on added from the mailbox and send logs **2026-12-15** (the method is recorded in [How this is checked](#how-this-is-checked)). The posting folders under [next-postings](next-postings/) and [kernel-postings](kernel-postings/) stay the source of truth for content and verification; this board answers "what happened to it on the list". Dates and times are PST, the local records' convention; a Message-ID timestamp is UTC. The queue rules and the held drafts live in the [posting queue](next-postings/README.md).

## Open now (2026-12-15)

| sent | thread | waiting |
|---|---|---|
| 12-13 14:20 | [net-next — tcp_diag: reuse scratch arrays across hash buckets](https://lore.kernel.org/netdev/20261213222031.2060107-1-dave.seddon.ca@gmail.com/) | first review, no reply (checked 2026-12-18); the all-netns RFC waits on it |
| 12-15 12:05 | [bundle B — tc: small fixes (9)](https://lore.kernel.org/netdev/20261215200559.1930298-1-dave.seddon.ca@gmail.com/) | `Reviewed-by` from Mohsin Bashir on 3/9, 4/9, 5/9 and 6/9 (12-15 19:35 PST, no comments); nothing from Stephen or David yet, not applied (mailbox checked 2026-12-18) |

## The log

Ascending by send date. "landed" commits are named by the patchwork-bot mail and confirmed in the tree; series 1 landed with no bot mail at all (found in `origin/main` directly).

| sent | thread | status | review | local record |
|---|---|---|---|---|
| 11-09 08:41 | [libnetlink: zero padding in rta_addattr_l() v2](https://lore.kernel.org/netdev/20261109164116.2637408-1-dave.seddon.ca@gmail.com/) | **landed 11-09** `c5b76cbbfefd` (Stephen) | none; pw-bot same day | pre-queue (no folder) |
| 11-09 15:23 | [libnetlink: zero padding in addattr_l()](https://lore.kernel.org/netdev/20261109232354.3061365-1-dave.seddon.ca@gmail.com/) | **landed 11-17** `104413f986e9` (Stephen) | none | pre-queue (no folder) |
| 11-23 21:55 | [posting 1 — rt_names: do not write past the end of the name tables](https://lore.kernel.org/netdev/20261124055549.3390238-1-dave.seddon.ca@gmail.com/) | **landed 11-27** `22f67c8b` | Stephen 11-24: iproute2 follows kernel conventions, the maintainers dropped Assisted-by | [1-rt-names-id-bounds](next-postings/1-rt-names-id-bounds/) |
| 11-23 21:55 | [posting 2 — seg6local: fix crash when next-csid ends the command](https://lore.kernel.org/netdev/20261124055551.3390282-1-dave.seddon.ca@gmail.com/) | **landed 12-01** `20955538` | Frank Dressler 11-24 (the reporter): good find, but prefers the `NEXT_ARG_OK()` loop pattern; answered in-thread | [2-lwtunnel-next-csid](next-postings/2-lwtunnel-next-csid/) |
| 11-23 22:01 | [posting 3 v1 — ip xfrm: copy only the mark payload in deleteall](https://lore.kernel.org/netdev/20261124060139.3393511-1-dave.seddon.ca@gmail.com/) | revised as v2 (11-27) | Stephen 11-24; two in-thread answers same night | [3-xfrm-mark-payload](next-postings/3-xfrm-mark-payload/) |
| 11-23 22:01 | [posting 4 — iproute_lwtunnel: stop encap xfrm parsing at an unknown word](https://lore.kernel.org/netdev/20261124060141.3393569-1-dave.seddon.ca@gmail.com/) | **landed 12-01** `0cb93905` | none; pw-bot 12-01 | [4-lwtunnel-xfrm-encap-break](next-postings/4-lwtunnel-xfrm-encap-break/) |
| 11-24 14:52 | [seg6local: accept lblen and nflen in either order](https://lore.kernel.org/netdev/20261124225227.3795875-1-dave.seddon.ca@gmail.com/) | **landed 12-01** `e7a9ce92` | Hangbin Liu 11-27: drop the Assisted-by, post dependent patches as one series | [2b-lwtunnel-flavors-any-order](next-postings/2b-lwtunnel-flavors-any-order/) |
| 11-27 22:40 | [posting 3 v2 — ip xfrm: deleteall mark payload, and drop the cast](https://lore.kernel.org/netdev/20261128064008.2028008-1-dave.seddon.ca@gmail.com/) | **landed 12-01**: 1/2 `3e872bcd`; 2/2 as Stephen's widened `65af2682` ("a couple of other places") | Stephen on 2/2, 11-28 | [3-xfrm-mark-payload](next-postings/3-xfrm-mark-payload/) |
| 11-29 15:21 | [series 1 — tc: four small fixes](https://lore.kernel.org/netdev/20261129232116.3399352-1-dave.seddon.ca@gmail.com/) | **landed 11-30**, silent — no review, no pw-bot mail; Stephen rewrote `main`: `ed23de5b` `afc6b131` `55c024f3` `d7ea8edf` | none | [series-1-tc-small-fixes](next-postings/series-1-tc-small-fixes/) |
| 11-29 16:42 | [kernel 1 — net/sched: fix the add notification of matchall and cgroup](https://lore.kernel.org/netdev/20261130004241.4025907-1-dave.seddon.ca@gmail.com/) | **landed 12-06 in net-next** (Willem): `951a67a0612e` `8dff40e7d68d` `714c569c7d23`; no v2 needed | sinfo bot asked how found; answered in-thread 11-29 | [1-cls-matchall-notify](kernel-postings/1-cls-matchall-notify/) |
| 12-02 22:40 | [series 2 v1 — reject rates, sizes and times that overflow or are NaN](https://lore.kernel.org/netdev/20261203064014.2272012-1-dave.seddon.ca@gmail.com/) | revised as v2 (12-08) | Stephen ×3, 12-08: "analyzer correctness … belongs in iproute2-next"; `Fixes:` "not warranted" (2/5), "a stretch" (3/5) | [series-2-lib-overflow](next-postings/series-2-lib-overflow/) |
| 12-06 21:15 | [series 5 — tc: fix two memory errors in class show -g](https://lore.kernel.org/netdev/20261207051503.1679950-1-dave.seddon.ca@gmail.com/) | **landed 12-08**: `7a8b650408e8` `a6af1156c9ae` (Stephen) | none; pw-bot 12-08 | [series-5-tc-class-graph](next-postings/series-5-tc-class-graph/) |
| 12-08 17:00 | [series 2 v2 — same, for iproute2-next, every `Fixes:` dropped](https://lore.kernel.org/netdev/20261209010009.629310-1-dave.seddon.ca@gmail.com/) | **dropped 12-12** (Dave's reply: Andrii's merged series covers the same cases; drop v1 and v2) | David Ahern 12-11: "these no longer apply to iproute2-next. please rebase" | [series-2-lib-overflow](next-postings/series-2-lib-overflow/) |
| 12-08 17:00 | [posting 22 v1 — bridge: fdb: do not truncate the brport ifindex on flush](https://lore.kernel.org/netdev/20261209010023.629652-1-dave.seddon.ca@gmail.com/) | revised as v2 (12-09 10:29) | Nikolay Aleksandrov 12-09: keep the reverse xmas-tree ordering | [22-bridge-fdb-flush-ifindex](next-postings/22-bridge-fdb-flush-ifindex/) |
| 12-08 19:37 | [series 6 — ip xfrm: check reply lengths before reading past them (X1–X3)](https://lore.kernel.org/netdev/20261209033739.2472028-1-dave.seddon.ca@gmail.com/) | **landed in iproute2-next** (12-12, David Ahern) | pw-bot | [series-6-xfrm-reply-lengths](next-postings/series-6-xfrm-reply-lengths/) |
| 12-09 10:29 | [posting 22 v2 — declaration order only](https://lore.kernel.org/netdev/20261209182919.3045778-1-dave.seddon.ca@gmail.com/) | revised as v3 (12-09 16:42) | Stephen 12-09: "maybe better to fix `ll_idx_n2a` to validate the result" | [22-bridge-fdb-flush-ifindex](next-postings/22-bridge-fdb-flush-ifindex/) |
| 12-09 16:42 | [posting 22 v3 — ll_map strict ifN parsing + the fdb fix](https://lore.kernel.org/netdev/20261210004230.600248-1-dave.seddon.ca@gmail.com/) | **landed in iproute2-next** (12-12, David Ahern) | — | [22-bridge-fdb-flush-ifindex](next-postings/22-bridge-fdb-flush-ifindex/) |
| 12-13 14:20 | [net-next — tcp_diag: reuse scratch arrays across hash buckets](https://lore.kernel.org/netdev/20261213222031.2060107-1-dave.seddon.ca@gmail.com/) | in review | none yet (12-18) | `kernel/inet-diag-all-netns/array-reuse-posting/` |
| 12-13 15:05 | [bundle A — ip: small fixes (15), sent as iproute2-next](https://lore.kernel.org/netdev/20261213230529.2107201-1-dave.seddon.ca@gmail.com/) | **landed 12-15**, all fifteen, on iproute2 `main` (sent as -next): `13e5c15b3bb6` … `d62a4da42249` (Stephen); pw-bot 12-15 | Hangbin 12-13: `Reviewed-by` on 1/15 and 2/15; `Fixes:` suggestions on 1-3/15. Stephen 12-14: bug fixes tend to go through the iproute2 tree; on 02/15, `Fixes:` tags not needed (no maintenance releases) but kept if present; Stephen 12-15: applied to main | [bundle-A-ip-small-fixes](next-postings/bundle-A-ip-small-fixes/) |
| 12-15 12:05 | [bundle B — tc: small fixes (9)](https://lore.kernel.org/netdev/20261215200559.1930298-1-dave.seddon.ca@gmail.com/) | in review: `Reviewed-by` from Mohsin Bashir on 3/9, 4/9, 5/9 and 6/9 (12-15 19:35 PST, no comments); nothing from Stephen or David yet, not applied (mailbox checked 2026-12-18) | — | [bundle-B-tc-small-fixes](next-postings/bundle-B-tc-small-fixes/) |

## Plain replies (no thread of their own)

- 2026-11-24 07:57 — [answer to Frank Dressler](https://lore.kernel.org/netdev/20261124155724.2327086-1-dave.seddon.ca@gmail.com/) on the seg6local pattern
- 2026-11-24 18:15 and 19:07 — [two](https://lore.kernel.org/netdev/CANypexRfRG1b8eXG+g9bnuzkaqV=8kPmnNO2uVT3+fB_UxCfNg@mail.gmail.com/) [answers](https://lore.kernel.org/netdev/CANypexRDsCpTadRiW2f-cPyZ2G1N0x8ubS59-_9VfBSe8zj+LA@mail.gmail.com/) to Stephen on posting 3 v1
- 2026-11-29 17:01 — [answer to the sinfo bot](https://lore.kernel.org/netdev/CANypexTwG28H6r9MLZ1r-HKEAHCR=ebDyfkwfRaNSfyQTLa8hA@mail.gmail.com/) on the kernel series: found porting tc to Go, comparing nlmon captures against the port
- 2026-11-30 15:51 — [reply on Stephen's "ip xfrm: fix buffer overrun in deleteall"](https://lore.kernel.org/netdev/CANypexRtHUFQaVhO_9J+cvfQeY8tps+vHbsYNHsGCXLUXBi78Q@mail.gmail.com/)
- 2026-12-11 17:52 — [drop-reply to David Ahern on series 2](https://lore.kernel.org/netdev/20261212015216.1492915-1-dave.seddon.ca@gmail.com/) (Andrii's merged series `b52a59c6`, `f337ebd5`, `c22bc359` covers the same cases; drop v1 and v2)

## Held, not on lore

The drafts and their gates are the [posting queue](next-postings/README.md)'s table; nothing there goes out without approval. As of 2026-12-16 (order and review state: the [send queue](summary.md#send-queue-2026-12-16-kernel-first-the-one-list-to-use)): postings 6, 8, 23, 24, 29 and [30](next-postings/30-bridge-vni-list-overflow/), [series 17](next-postings/series-17-tc-ematch-lexer/) and [18](next-postings/series-18-tc-flower-parse/), [kernel 4](kernel-postings/4-vxlan-fdb-updates/), the questions q1 and q3, [series 3](next-postings/series-3-tc-range-checks/), series 4, the testsuite patches of [27](next-postings/27-ip-link-afstats-exit/) and series 7-11, and [kernel 2](kernel-postings/2-l2tp-duplicate-session/) and [3](kernel-postings/3-ntable-queue-len-bound/) plus the [K25 work](kernel-postings/next-3/3-bridge-partial-apply/) are drafted and unsent (the l2tp, vxlan and K25 drafts were rewritten as RFCs on 2026-12-17, still unsent); 7 and 7b were superseded by Stephen's own patch, 16 by 29, and 5, 25, 27 and the series 7-11 fix patches went out in Dave's hand-sent 15-patch series (2026-12-13, in review).

## How this is checked

Lore's web search, `t.mbox.gz` and the patchwork API sit behind the bot-wall for curl; the `/raw` endpoint and the per-thread `t.atom` feed pass with a browser User-Agent, and NNTP has no wall at all:

1. Walk `org.kernel.vger.netdev` over NNTP (`XOVER` from the newest article down, filter `From:` for this address) — every mail, with subject, date and Message-ID.
2. `https://lore.kernel.org/netdev/<msgid>/t.atom` per thread — the entries are the whole thread: replies, and the patchwork-bot mail that names the landed commits.
3. Confirm landings in the trees (`iproute2` `origin/main`, `-next`, `net-next`) — series 1 landed with no bot mail, and Stephen rewrites `main` when applying (the queue's first four commits were rehashed once already).

Lore last checked 2026-12-15 (mailbox note); rows from 12-12 on also reconciled with the send logs and summary.md 2026-12-15. The "Open now" section above goes stale fastest.
