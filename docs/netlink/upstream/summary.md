# Upstream netlink bug summary

Consolidated 2026-12-07. Upstream-state claims use each report's pinned source and its recorded HEAD check; the
newest bridge and netshaper reports were checked through 2026-12-06. The older posting state was checked against
iproute2 `origin/main` `35033e47`, ethtool `origin/master` `bae2dbd`, and the recorded sent mail. This update is an
inventory and prioritisation pass, not a fresh network fetch.

**Inventory (2026-12-07):** 40 primary top-level Markdown finding reports, one companion detail note
([P1-P14](iproute2-print-json-p1-p14.md)), the [xfrm deleteall dossier](iproute2-xfrm-deleteall/), and the
per-finding draft directories under [next-postings](next-postings/). The old "about 387 findings in 24 write-ups"
total is retired: it predated bridge B58-B127/K10-K69 and the tc write audits through W410, and mixed findings,
duplicates, dropped leads, kernel observations and patch folders. The complete coverage table below is now the
source of truth. Numbered families currently reach B127, W410, Q89, AC71, FL23, MO16 (plus MO10a), T25, P14,
N7 and X2. A number is not automatically an open bug: the reports explicitly mark landed/fixed, merged,
duplicate, dropped and informational entries.

**Added 2026-12-10:** 13 reports from the 2026-12-09 workbench breadth waves (W1-W7): nine iproute2 notes (RS, MS,
MR/MU, RA/RT/RN/RK, IL/SR/IO, L2, MV, TM, X23-X29), four kernel notes (RT5, MU2, IL4, L2-6), and additions to
the fou (FO4-FO6) and mptcp (MP8-MP9) notes. All are in the coverage table and ranked in
[New findings 2026-12-09](#new-findings-2026-12-09-ranked-2026-12-10). None is P0. Nothing sent.

Everything unsent stays unsent until the user says so.

## Stephen's rules

What Stephen Hemminger has asked for in his replies, newest first within a topic. Where two disagree, the newer one
wins and the older one is marked. The "how to post" list below adds rules of our own (two open at a time,
checkpatch, plain text) that are not his.

| # | Rule | Said | Thread |
|---|---|---|---|
| S1 | **Bug fixes go to the `iproute2` tree, new features to `iproute2-next`.** "I tend to pull bug fixes through iproute2 tree and leave iproute2-next for new stuff." He then applied all fifteen `[PATCH iproute2-next]` fixes to `main`. So a fix a user can see is `[PATCH iproute2]`. | 2026-12-14 | [15-patch cover](https://lore.kernel.org/netdev/20261213230529.2107201-1-dave.seddon.ca@gmail.com/) |
| S2 | **Analyzer-only correctness, no-behaviour-change cleanups and absurd inputs (NaN, 2^64) are not fixes.** "Belongs in iproute2-next" ("real users won't care"); no "fix" in the subject. S1 narrows this: what goes to -next is the non-user-visible work, not bug fixes. | 2026-12-08 | [series 2](https://lore.kernel.org/netdev/20261203064014.2272012-1-dave.seddon.ca@gmail.com/) |
| S3 | **`Fixes:` tags are optional.** "Since iproute2 does not do maintenance releases for older versions, I have not bothered with Fixes: tags. If present I do keep them as useful additions." So a tag a reviewer suggests (Hangbin did on 1-3/15) can go in a v2 or be left out; neither blocks the patch. It replaces S3a. | 2026-12-14 | [02/15 vti](https://lore.kernel.org/netdev/20261214181903.46749564@phoenix.local/) |
| S3a | *(older)* On analyzer-only patches, `Fixes:` was "not warranted" (series 2 2/5) and "a stretch" (3/5). Still true for S2 work: leave the tag off. | 2026-12-08 | series 2 |
| S4 | **When a tag is given, take it from `git blame` on the root-cause line, not a caller.** His AI review rejected `6ef87f9c` on rta_addattr_l. If the bug predates git (`aba5acdf`, 2004), leave it out. | 2026-11 | rta_addattr_l |
| S5 | **Fix the shared helper, not the caller.** On posting 22's INT_MAX check: "Maybe better to fix ll_idx_n2a to validate the result" (the parser is `ll_idx_a2n()`). v3 did. | 2026-12-09 | [22 v2](https://lore.kernel.org/netdev/20261209182919.3045778-1-dave.seddon.ca@gmail.com/) |
| S6 | **Fix every site of the same pattern in one patch.** He widened our 3 v2 2/2 cast removal to "a couple of other places" himself (`65af2682`). Grep the tree before sending. | 2026-11-28 | [3 v2](https://lore.kernel.org/netdev/20261128064008.2028008-1-dave.seddon.ca@gmail.com/) |
| S7 | **No `Assisted-by:` or other LLM trailer.** iproute2 follows the kernel, which dropped the tag (`1e035297ffda`). He removed it himself when applying posting 1. | 2026-11-24 | [posting 1](https://lore.kernel.org/netdev/20261124055549.3390238-1-dave.seddon.ca@gmail.com/) |
| S8 | **No tests unless asked; code comments none or one short line.** On the bond test's comment: "AI generated. Wordy, awkward phrasing and unnecessary". | 2026-10 | bond partner state |

How he works, observed rather than said:

- He applies in batches, 1-8 days after a posting, sometimes with no review mail (series 1) and sometimes with
  only the patchwork bot's.
- He rewrites `main` when applying, so commit ids in a draft can change; confirm landings on the tree, not from mail.
- A batch of independent small fixes was taken whole: the fifteen-patch `ip: small fixes` series (2026-12-13) was
  applied to `main` two days later, every patch, `Fixes:` tags or not.

## Landed

| Date | Commit | Patch | Write-up |
|---|---|---|---|
| 2026-10-19 | `0067cbc8` | iplink_bond_slave: read ad_partner_oper_port_state as u16 | [bond](iproute2-bond-partner-state-width.md) |
| 2026-10-19 | `075f1b6f` | testsuite: fix test_on_not on multi-line output | same |
| 2026-10-19 | `4f49441d` | testsuite: add bond slave LACP port state test | same |
| 2026-11-09 | `1c154a5b` | libnetlink: zero padding in rta_addattr_l() (v2) | [padding](iproute2-rta-addattr-uninit-padding.md) |
| 2026-11-09 | `cf4eec51` | libnetlink: zero padding in addattr_l() | same |
| 2026-11-27 | `22f67c8b` | rt_names: do not write past the end of the name tables ([posting 1](next-postings/1-rt-names-id-bounds/); applied four days after sending, with the `Assisted-by` line removed by Stephen) | [rt_names](iproute2-rt-names-table-load.md) R1 |
| 2026-11-30 | `65af2682` | remove unnecessary cast of RTA_DATA() (Stephen's own patch, widening our 3 v2 2/2) | [xfrm deleteall](iproute2-xfrm-deleteall/) |
| 2026-11-30 | `ed23de5b` | tc: netem: mark TCA_NETEM_CORR present for duplicate ([series 1](next-postings/series-1-tc-small-fixes/) 1/4) | tc write-ups |
| 2026-11-30 | `afc6b131` | tc: reject avpkt 0 (series 1 2/4) | same |
| 2026-11-30 | `55c024f3` | tc: actions: fail list and flush of an unknown action kind (series 1 3/4) | same |
| 2026-11-30 | `d7ea8edf` | tc: return after usage() for help (series 1 4/4) | same |
| 2026-12-01 | `20955538` | seg6local: fix crash when next-csid ends the command ([posting 2](next-postings/2-lwtunnel-next-csid/)) | [lwtunnel](iproute2-lwtunnel-encap-parsing.md) #1 |
| 2026-12-01 | `e7a9ce92` | seg6local: accept lblen and nflen in either order ([posting 2b](next-postings/2b-lwtunnel-flavors-any-order/), Frank Dressler's suggestion) | same |
| 2026-12-01 | `0cb93905` | iproute_lwtunnel: stop encap xfrm parsing at an unknown word ([posting 4](next-postings/4-lwtunnel-xfrm-encap-break/)) | same, #2 |
| 2026-12-01 | `3e872bcd` | ip xfrm: copy only the mark payload in [deleteall] ([posting 3](next-postings/3-xfrm-mark-payload/) v2 1/2) | [xfrm deleteall](iproute2-xfrm-deleteall/) |
| 2026-12-01 | `21de35a1` | ip xfrm: fix buffer overrun in deleteall (Stephen's own patch; replaces our drafts 7 and 7b; we tested it) | same |
| 2026-12-06 | net-next `951a67a0612e` | net/sched: cls_matchall: return the new filter from mall_change() ([kernel 1](kernel-postings/1-cls-matchall-notify/) 1/3) | [tc monitor](iproute2-tc-monitor.md) K23 |
| 2026-12-06 | net-next `8dff40e7d68d` | net/sched: cls_cgroup: return the new filter from cls_cgroup_change() (kernel 1 2/3) | same |
| 2026-12-06 | net-next `714c569c7d23` | selftests: tc-testing: check the echoed matchall and cgroup add (kernel 1 3/3) | same |
| 2026-12-08 | `7a8b6504` | tc: fix use-after-free in class show -g ([series 5](next-postings/series-5-tc-class-graph/README.md) 1/2) | [tc qdisc/class](iproute2-tc-qdisc-class.md) Q36 |
| 2026-12-08 | `a6af1156` | tc: fix double free in class show -g in batch mode (series 5 2/2) | same, Q34 |
| 2026-12-12 | next `b9a0b9ad` | ll_map: parse "ifN" interface indices strictly ([22](next-postings/22-bridge-fdb-flush-ifindex/) v3 1/2) | bridge B115 |
| 2026-12-12 | next `db816e06` | bridge: fdb: do not truncate the brport ifindex on flush (22 v3 2/2) | same |
| 2026-12-15 | `13e5c15b3bb6` | ip: seg6: reject an invalid hmac key id ([15-patch series](https://lore.kernel.org/netdev/20261213230529.2107201-1-dave.seddon.ca@gmail.com/) 1/15, [5](next-postings/5-lwtunnel-hmac-key-id/); sent as iproute2-next, applied to `main`) | [lwtunnel](iproute2-lwtunnel-encap-parsing.md) |
| 2026-12-15 | `50915d9e3207` | ip: vti: keep the tunnel's device on change (2/15, [25](next-postings/25-vti-link-ifindex/)) | same series |
| 2026-12-15 | `7032bea78b0a` | ip: link: return the afstats error (3/15, [27](next-postings/27-ip-link-afstats-exit/)) | same series |
| 2026-12-15 | `b36567018d4f`, `642bf31b2189` | ip: sr: refuse an hmac secret longer than 64 bytes; show all of a 64 byte hmac secret (4-5/15, [series 7](next-postings/series-7-ip-sr-hmac-secret/)) | same series |
| 2026-12-15 | `282a6080b97a`, `d5ca8968c7c4` | ip: ila, ip: fou: do not send the request after a parse error (6-7/15, [series 8](next-postings/series-8-ila-fou-parse-error/)) | same series |
| 2026-12-15 | `da20f2ae2872`, `d17ffb3721f8` | ip: xfrm: match the whole GRE key in policy list and deleteall; send an output-mark of 0 when it has a mask (8-9/15, [series 10](next-postings/series-10-xfrm-gre-key-output-mark/)) | same series |
| 2026-12-15 | `616d151f8cc1`, `105da51f5967`, `f88fec52abff` | ip: l2tp: do not show the previous session's cookie; stop when the tunnel cannot be added; refuse a session_id with del tunnel (10, 11, 14/15, [series 9](next-postings/series-9-ip-l2tp/)) | same series |
| 2026-12-15 | `ba90f53ad4eb`, `6a02486783ff`, `d62a4da42249` | ip: macsec: show the replay window as unsigned; accept a replay window of 4294967295; refuse an address with no port (12, 13, 15/15, [series 11](next-postings/series-11-macsec-link-options/)) | same series |
| 2026-12-21 | `84a2db24c326` | tc: ematch: accept a match that ends the command line ([9-patch series](https://lore.kernel.org/netdev/20261215200559.1930298-1-dave.seddon.ca@gmail.com/) 1/9, [18](next-postings/18-tc-ematch-last-word/); main at `dd6815bf`, all nine identical to what was sent by patch-id) | [bundle B](next-postings/bundle-B-tc-small-fixes/) |
| 2026-12-21 | `c8026c3b997d`, `399d1edce3d6` | tc: filter: do not ask for a parent in get on a block; tc: flower: print the whole pfcp seid in JSON (2-3/9, [series 16](next-postings/series-16-tc-filter-block-get-pfcp/)) | same series |
| 2026-12-21 | `aeb73314b7ac`, `4c61a243ba0a` | tc: actions: stop after a failed get or delete; tc: police: say why rate with avrate is refused (4-5/9, [series 15](next-postings/series-15-tc-action-errors/)) | same series |
| 2026-12-21 | `d486d9e9ba2e`, `a13b752dd668` | tc: tbf: compute the burst time from the 64-bit rate; tc: red: send max_P 0xffffffff for a probability of 1 (6-7/9, [series 3](next-postings/series-3-tc-range-checks/)) | same series |
| 2026-12-21 | `b0aff46a9305`, `c9ea7060108c` | tc: filter: refuse a pref above 65535 in show; tc: refuse a handle that is not a number for basic, cgroup and matchall (8-9/9, [series 14](next-postings/series-14-tc-filter-pref-handle/)) | same series |

## Fixed by someone else

| Finding | Fixed by | Notes |
|---|---|---|
| lwtunnel #9: route/nexthop installed without its encap, rc 0 | Fang Jiabao, `50385794` + `83f5aa56` (2026-11-09) | Fixes the `addraw_l` half. Our draft also checked `lwt_parse_encap`'s return; that's still unchecked but has little effect now. **Drop our standalone patch.** |
| tunnel T19: `ip tunnel show gre*` on an ip6gre device, 24-byte stack overflow | `614e7481` "iptunnel: use worst case buffer for tunnel ioctls" (2026-10-20) | On `main`, after v7.3.0. What is left is wrong output (an ip6gre tunnel decoded as IPv4), Tier 2. |
| mptcp #1: `ip -j mptcp limits show` prints text | Matthieu Baerts, `b8a425bf` on main today (was `e33f2e99` before main was rewritten; 2026-11-09) | It landed before our write-up. Mark it fixed in [mptcp](iproute2-mptcp-show-paths.md). |
| xfrm deleteall requests sent with uninitialised bytes ([posting 8](next-postings/8-xfrm-deleteall-zero-requests/)) | Stephen Hemminger, `43326109` "ip xfrm: do not send uninitialized stack in deleteall" (on main, in v7.4.0) | The same two `memset()` lines as our draft. Posting 8 closed 2026-12-27; do not send. |

## In review

Mailbox last checked 2026-12-27 (bundle B applied 2026-12-21; see [State on 2026-12-27](#state-on-2026-12-27-trees-mailbox-and-whether-each-draft-still-applies)). The rest of this paragraph is the 2026-12-15 note. **Bundle A (`ip: small fixes`, 15 patches) was applied by Stephen to the iproute2
main tree, not iproute2-next** (all 15 on 2026-12-15, code identical to what was sent, checked by patch-id; Hangbin's
Reviewed-by kept on patches 1 and 2). Stephen 2026-12-15 on the cover: "I tend to pull bug fixes through iproute2 tree
and leave iproute2-next for new stuff." On Hangbin's suggested `Fixes:` tags (patches 1, 2, 3): "since iproute2 does
not do maintenance releases for older versions, I have not bothered with Fixes: tags. If present I do keep them as
useful additions." So: **bug-fix bundles go to `[PATCH iproute2]` on main**; `Fixes:` tags optional. Stephen did not
object to the 15-patch batch size. David has not replied on batching.
Posting 22 v3 was applied to iproute2-next by David Ahern 2026-12-12. Series 2 closed. Series 6 applied. Ethtool v2:
no new mail. The kernel patch `tcp_diag: reuse scratch arrays across hash buckets` (sent 2026-12-13): no reply yet.

| Posting | State | Next step |
|---|---|---|
| iproute2 `[PATCH iproute2 0/5]` reject rates, sizes and times that overflow or are NaN (2026-12-02 22:40 PST, [series 2](next-postings/series-2-lib-overflow/)) | Sent to netdev, Cc Stephen, David, Jamal, Eric Dumazet, Odin Ugedal, Jay Vosburgh. Cover Message-ID `20261203064014.2272012-1-…`. | Stephen 2026-12-08: belongs in **iproute2-next** ("real users won't care"); `Fixes:` "not warranted" on 2/5 and "a stretch" on 3/5. Not on `main` or `iproute2-next` (checked 2026-12-08); all five apply to next `06b62d17`. **v2 SENT 2026-12-08 17:00 PST** as `[PATCH iproute2-next v2 0/5]`, Cc Stephen, David, Jamal; cover Message-ID `20261209010009.629310-1-…`. Series 3, series 4 and posting 21 need the same triage first. **Closed 2026-12-12**: superseded by Andrii Tereshchenko's merged series; David acknowledged the drop. |
| iproute2-next `[PATCH iproute2-next v3 0/2]` bridge: fdb: do not truncate the brport ifindex on flush (v1 2026-12-08 17:00 PST, v2 2026-12-09 10:29 PST, v3 2026-12-09 16:42 PST, [22](next-postings/22-bridge-fdb-flush-ifindex/), B115) | Sent to netdev, Cc David, Stephen, Ido Schimmel, Nikolay Aleksandrov, `bridge@lists.linux.dev`. Message-ID `20261209010023.629652-1-…`. Sent to next with no `Fixes:` tag by Dave's choice (conservative after Stephen's reply). | Nikolay 2026-12-09: keep reverse xmas tree order. **v2 SENT 2026-12-09 10:29 PST** (declarations moved, thanks to Nikolay in the changelog; Message-ID `20261209182919.3045778-1-…`). Stephen 2026-12-09 12:04 PST, on the INT_MAX check: "Maybe better to fix ll_idx_n2a to validate the result" (the `ifN` parser is `ll_idx_a2n()` in `lib/ll_map.c`). **v3 SENT 2026-12-09 16:42 PST** (cover Message-ID `20261210004230.600248-1-…`, no `Suggested-by`), wait for review: 0/2 with a new patch 1 that parses `ifN` strictly in `ll_idx_a2n()` (also stops `if5x` meaning index 5), patch 2 is v2 without the INT_MAX test; review copies mailed to Dave. If asked for a tag: `bb9e453c1406`. **Applied to iproute2-next 2026-12-12** (`b9a0b9ad`, `db816e06`). Closed. |
| iproute2 `[PATCH iproute2 0/3]` ip xfrm: check reply lengths before reading past them (2026-12-08 19:37 PST, [series 6](next-postings/series-6-xfrm-reply-lengths/), X1-X3) | Sent to netdev, Cc Stephen, David. Cover Message-ID `20261209033739.2472028-1-…`. | **Applied to iproute2-next by David Ahern 2026-12-11** (`6dbff5fdf6c1`, `872591e6a53c`, `6819f8761136`). Closed. |
| net-next `[PATCH net-next]` [tcp_diag: reuse scratch arrays across hash buckets](https://lore.kernel.org/netdev/20261213222031.2060107-1-dave.seddon.ca@gmail.com/) (2026-12-13 14:20 PST, `kernel/inet-diag-all-netns/array-reuse-posting/`, not yet in the repo) | Sent to netdev, To Eric Dumazet, Neal Cardwell, Kuniyuki Iwashima; Cc David S. Miller, Jakub Kicinski, Paolo Abeni, Willem de Bruijn, Simon Horman. Message-ID `20261213222031.2060107-1-…`. Base net-next `a53bed0517b2`. One patch, with Signed-off-by; no `Fixes:` tag (a speed-up, not a bug). Checked before sending: applies on the tip, `tcp_diag.o` builds with `W=1` and `CONFIG_INIT_STACK_ALL_ZERO=y`, checkpatch `--strict` clean. | Wait for review; check lore and patchwork. The all-namespaces RFC (`kernel/inet-diag-all-netns/net-next-bounded/`) carries the same change as its patch 1: once this lands, rebase its patches 2-7 on the merged commit and regenerate as six patches. |
| iproute2-next `[PATCH iproute2-next 00/15]` ip: small fixes (2026-12-13 15:05 PST, [bundle A](next-postings/bundle-A-ip-small-fixes/)) | Sent to netdev, Cc David Ahern, Stephen Hemminger. Cover Message-ID `20261213230529.2107201-1-…`. Hangbin Liu 2026-12-14: Reviewed-by on 1 and 2, suggested `Fixes:` tags for 1, 2, 3. **Applied by Stephen to iproute2 main 2026-12-15, all 15, unchanged** (`13e5c15b`..`d62a4da4`). Stephen: fixes go through iproute2, -next is for new stuff. | Closed. B, C and D were rebased onto main; B is sent. |
| iproute2 `[PATCH iproute2 0/9]` [tc: small fixes](https://lore.kernel.org/netdev/20261215200559.1930298-1-dave.seddon.ca@gmail.com/) (2026-12-15, [bundle B](next-postings/bundle-B-tc-small-fixes/)) | Sent to netdev, Cc David Ahern, Stephen Hemminger, Jamal Hadi Salim. Cover Message-ID `20261215200559.1930298-1-…`. `Reviewed-by` from Mohsin Bashir on 3, 4, 5 and 6. **Applied by Stephen to iproute2 main 2026-12-21, all 9, unchanged** (`84a2db24c326`..`c9ea7060108c`, patchwork-bot mail the same day). | Closed. Its 1/9 is the ematch last-word fix, so series 17 must not carry it again. |
| wireless-next `[RFC PATCH wireless-next]` [wifi: mac80211: mesh: keep frames that could not be moved to a gate](https://lore.kernel.org/linux-wireless/20261223232907.2808990-1-dave.seddon.ca@gmail.com/) (2026-12-23 15:29 PST, [kernel 6](kernel-postings/6-mesh-gate-queue-requeue/), BN1) | Sent To Johannes Berg, Cc linux-wireless, Amir Mohammad Jahangirzad, Farid Zakaria. Message-ID `20261223232907.2808990-1-…`. No reply yet. | Wait. The open question is keep the frames or drop them with `mesh_path_discard_frame()`. No ping over the holidays. |
| ethtool v2 0/2 "require a value for hds-thresh and the TDR parameters" (2026-11-02) | Andrew Lunn gave Reviewed-by on 2/2. No word from Michal Kubecek in 34 days. Not applied: `master` is still `bae2dbd` (checked 2026-12-06). | Send a one-line plain-text ping on the v2 thread. Postings 2-4 wait until it's applied. |

## Complete report coverage and highest urgency

This table includes every primary report in this directory. `P0` means fix/investigate first, `P1` high,
`P2` normal, `P3` presentation/documentation, and `closed` landed, fixed, dropped or duplicate. The urgency is
the highest item in the report; lower-risk findings in the same report stay in the lower tiers described below.
Kernel K entries that merely document normal wire behaviour are evidence, not bugs.

| Report | Finding coverage | Highest open urgency | State / leading item |
|---|---|---|---|
| [bond partner state width](iproute2-bond-partner-state-width.md) | 1 | closed | landed |
| [ethtool missing values/coalesce names](ethtool-missing-value-and-coalesce-names.md) | 2 | P1 | missing required values; v2 in review; names draft held |
| [attribute padding](iproute2-rta-addattr-uninit-padding.md) | 2 | closed | landed |
| [lwtunnel parsing](iproute2-lwtunnel-encap-parsing.md) | #1-#9 plus follow-ups | P1 | silent wrong route/encap and crashes; #1/#2 landed, #9 fixed elsewhere |
| [xfrm deleteall](iproute2-xfrm-deleteall/) | 3 | P1 | mark over-read landed; zeroed requests remain drafted; bounds fix superseded |
| [print/JSON P1-P14](iproute2-print-json-bugs.md) ([detail](iproute2-print-json-p1-p14.md)) | P1-P14 | P1 | P6 stack overflow; P14 wrong-width reason; remainder mainly P2/P3 |
| [rt_names](iproute2-rt-names-table-load.md) | R1-R2 | P2 | R1 landed; R2 inconsistent lazy lookup remains |
| [nexthop/RPL reads](iproute2-nexthop-rpl-readback-overreads.md) | 2 | P1 | crafted-message heap overflow/over-read; both drafted |
| [devlink print widths](iproute2-devlink-print-widths.md) | 2 | P2 | u64 truncation |
| [vdpa paths](iproute2-vdpa-vstats-and-print-paths.md) | 8 | P2 | wrong queue type/index; #3 duplicates P9 |
| [fou paths](iproute2-ipfou-print-path.md) | 3 plus FO4-FO6 | P2 | missing option plus length/format faults; FO6 sends the request after a parse error (kernel refuses it; same class as IL3) |
| [mptcp paths](iproute2-mptcp-show-paths.md) | 7 plus MP8-MP9 | P2 | wrong dispatch/width; #1 fixed elsewhere; MP8 `change nofullmesh` also clears backup — MP8/MP9 asked as [q3](kernel-postings/q3-mptcp-change-flags/) (2026-12-16, unsent) |
| [tipc paths](iproute2-tipc-print-paths.md) | 16 plus `is_name()` ([posting 34](next-postings/34-tipc-is-name-bound/)) | P1 | crashes, unbounded attr index and wrong results |
| [tunnel/tuntap](iproute2-tunnel-tuntap.md) | T1-T25 | P1 | double close, uninitialised byte and wrong tunnel selection; T19 overflow fixed elsewhere |
| [bridge print](iproute2-bridge-print-paths.md) | B1-B57, K1-K9 | P1 | B18-B20/B51 crashes; unchecked reads; remainder P2/P3 |
| [bridge monitor](iproute2-bridge-monitor.md) | B58-B76, K10-K17 | P2 | misses events, ignores selectors/JSON and leaks batch state; B71 dropped |
| [bridge writes](iproute2-bridge-write.md) | B77-B127, K18-K69 | **P0** | B110 stack overwrite, drafted ([posting 30](next-postings/30-bridge-vni-list-overflow/), 2026-12-15); B115 in review ([22](next-postings/22-bridge-fdb-flush-ifindex/), v3 sent 2026-12-09), B116-B117 held for the fail-closed follow-up series; many silent wrong writes |
| [kernel bridge partial apply](kernel-bridge-setport-partial-apply.md) | K25/K31/K34/K36/K40/K42/K47/K54/K55/K61 | P2 | refused operations already changed state |
| [kernel learning_sync ignored](kernel-bridge-learning-sync-ignored.md) | K27 | P1 | ACKed no-op |
| [kernel VLAN delete extack](kernel-bridge-dellink-drops-extack.md) | K29 | P3 | diagnostic lost |
| [kernel missing VLAN delete ACK](kernel-bridge-vlan-del-missing-acked.md) | K30 | P1 | nonexistent delete reports success |
| [kernel VLAN interval overflow](kernel-bridge-vlan-interval-readback-overflow.md) | K44 | P1 | stores/saturates and reads back a different value |
| [kernel VNI bounds/loop](kernel-vxlan-vnifilter-vni-unbounded.md) | K45/K52 | closed | fixed independently by net-next `4d00df6019f8` |
| [kernel unreachable src_vni FDB](kernel-vxlan-fdb-src-vni-unreachable.md) | K69 | P2 | hidden, unusable and duplicable entry; drafted ([kernel 4](kernel-postings/4-vxlan-fdb-updates/) RFC sent 2026-12-21; closed 2026-12-25, maintainer prefers no change) |
| [kernel FDB bulk flush](kernel-fdb-bulk-flush-deletes-local.md) | K60 | closed | filterless all-entry flush is intentional and documented |
| [kernel VXLAN delete no-match success](kernel-vxlan-fdb-delete-nomatch-success.md) | K62 | P1 | ACKed no-op |
| [kernel VXLAN update existing](kernel-vxlan-fdb-update-existing.md) | K63 | P2 | ACKed no-op and refused replace partly applies; append-unicast and nexthop-replace drafted ([kernel 4](kernel-postings/4-vxlan-fdb-updates/) patches 1-2, 2026-12-16, unsent); the half-apply is in flight upstream (bsdhenrymartin v5, alishmery18 5/8) |
| [tc qdisc/class show](iproute2-tc-qdisc-class.md) | Q1-Q36 | P1 | graph use-after-free/double-free; crafted reads; series 5 applied to `main` 2026-12-08 (`7a8b650408e8`, `a6af1156c9ae`) |
| [tc filter/chain show](iproute2-tc-filter.md) | F1-F26, L1-L47, Q29, K1-K4 | P1 | unchecked reads and wrong/sticky selectors; some duplicates |
| [tc flower show](iproute2-tc-flower.md) | FL1-FL23, K1-K5 | P1 | FL11/FL12 memory writes, NULL/uninitialised reads |
| [tc action show](iproute2-tc-action.md) | AC1-AC71, K1-K18 | P1 | AC55 stack write and unchecked/null reads; AC13 duplicate, AC34 invalid |
| [kernel action hw stats](kernel-act-get-skips-hw-stats.md) | action K18 | P1 | `get` skips the hardware refresh |
| [tc monitor](iproute2-tc-monitor.md) | MO1-MO16 plus MO10a/K23 | P2 | 16 KiB receive truncation and stale state; K23 landed |
| [tc sched show](iproute2-tc-sched.md) | Q37-Q65 | P1 | Q53 stack write and Q54 unchecked arrays; remainder P2/P3 |
| [tc AQM show](iproute2-tc-aqm.md) | Q66-Q89 | P1 | Q68 OOB write, Q71 loop, Q67/Q78 NULL reads |
| [tc qdisc/class writes](iproute2-tc-write.md) | W1-W63, K44-K48 | P1 | hangs, SIGFPE, OOB array access and silent wrong installs; W7 dropped |
| [tc filter writes](iproute2-tc-filter-write.md) | W64-W122, K49-K55 | P1 | uninitialised request bytes, sticky/wrong selectors and silent truncation |
| [tc ematch writes](iproute2-tc-ematch-write.md) | W123-W155, K56-K62 | **P0** | heap overwrite/use-after-free, infinite loop and invalid free; W123/W124/W127 drafted ([series 17](next-postings/series-17-tc-ematch-lexer/), 2026-12-15); W152-W154 moot (the ipt ematch was removed, `b80dcc4c`) |
| [tc action writes](iproute2-tc-action-write.md) | W156-W320, K63-K89 | P1 | W189 leaks process environment; wrong actions/values and uninitialised data |
| [tc flower writes](iproute2-tc-flower-write.md) | W321-W410, K90-K112 | **P0** | W383-W386 overflows/aborts; W370 leaks stack; silent wrong filters; W370/W372/W383-W387 drafted ([series 18](next-postings/series-18-tc-flower-parse/), 2026-12-16) |
| [netshaper and xfrm leads](iproute2-netshaper-print-and-write.md) | N1-N7, X1-X2 | P2 | N6 silently drops/leaks leaves; N4 type decision made; X1-X2 found by the [xfrm sweep](iproute2-xfrm-print-paths.md) (its X11, X10) |
| [xfrm print paths](iproute2-xfrm-print-paths.md) | X1-X22 | P1 | X1 crafted crash (alloca before any check), X2/X3/X5/X6/X7 over-reads, X12 nokeys leaks keys live, X13/X14 the iptfs age invisible, X21 ends a `-batch`; a 34-row crafted corpus checked into the repo; **X1-X3 sent 2026-12-08** ([series 6](next-postings/series-6-xfrm-reply-lengths/)), X12 drafted ([posting 23](next-postings/23-xfrm-monitor-nokeys/)) |
| [xfrm state/policy objects](iproute2-xfrm-objects.md) | X23-X29 | P2 | X23 `seq` sent byte-swapped; X24 `output-mark 0 mask M` loses the mask; X27 GRE key filter compares 16 bits; X28 dropped |
| [ila, sr, ioam](iproute2-ila-seg6-ioam6.md) | IL1-IL4, SR1-SR3, IO1-IO2 | P1 | SR1 a 256-character HMAC secret deletes the key, longer ones store a different secret; IL3 a parse error is printed and the request sent; SR1 and IL3 fixed in bundle A (landed 2026-12-15) |
| [l2tp](iproute2-l2tp.md) | L2-1 to L2-7 | P1 | L2-2 a cookie is shown on the next session; L2-3 `del tunnel ... session_id` deletes the session; L2-7 lead; L2-4 dropped; L2-2 and L2-3 fixed in bundle A (landed 2026-12-15) |
| [macsec](iproute2-macsec.md) | MS1-MS6 | P2 | MS2 `address` without `port` dropped; MS3 `replay off window N` drops the window; MS1 u8 read as u32 (lead); MS2 and the replay window fixed in bundle A (landed 2026-12-15) |
| [mroute, mrule](iproute2-mroute-mrule.md) | MR1-MR6, MU1-MU3 | P2 | MR2 crafted `rtnh_len` 0 loops (lead); MU1 `from`/`to` always refused as `???`; rest format/consistency |
| [addrlabel, ntable, netconf, token](iproute2-rtnl-config-objects.md) | RA1-RA5, RT1/RT5, RN1-RN3, RK1-RK5 | P2 | RK2 token high bits dropped; RK3/RA1 `del` ignores the value; RN1 `-j` prints text; RN2 dropped |
| [netns nsid](iproute2-netns-nsid.md) | RS1-RS6 | P2 | RS3 lead: strcpy of a 255-character name into `name[NAME_MAX]` (needs ASan); RS1 error names `(null)` |
| [vrf](iproute2-vrf.md) | MV1-MV4 | P3 | MV1 `-j vrf show NAME` prints text; MV4 exit 255 |
| [tcp_metrics](iproute2-tcp-metrics.md) | TM1-TM5 | P3 | TM1 `-j` single address prints text; TM3 milliseconds printed as usec/1e6 (lead) |
| [kernel l2tp duplicate session](kernel-l2tp-duplicate-session-in-tunnel.md) | L2-6 | P1 | same session id accepted twice in one UDP tunnel; the second is hidden from the dump |
| [kernel neigh queue length](kernel-neigh-queue-len-unbounded.md) | RT5 | P2 | `NDTPA_QUEUE_LEN` wraps the byte limit; the sysctl clamps, netlink does not |
| [kernel ILA empty add](kernel-ila-add-requires-nothing.md) | IL4 | P2 | an add with no attributes stores an all-zero mapping |
| [kernel ipmr rule selectors](kernel-ipmr-rule-selectors-ignored.md) | MU2 | P2 | tos/source/destination accepted and dropped |
| [kernel mesh gate queue move](kernel-mesh-gate-queue-move-drops-frames.md) | BN1 | P3 | frames left on the local list are not freed when the move stops early; reproduced with failslab in a VM (2026-12-22), not seen without injection; narrow; [RFC sent to linux-wireless 2026-12-23](kernel-postings/6-mesh-gate-queue-requeue/) |
| [kernel x25 accept](kernel-x25-accept-skb-not-freed.md) | BN2 | P3 | skb not freed on the `!skb->sk` exit; the branch looks unreachable and was never taken in the VM table (2026-12-22); **not a bug** (2026-12-23); [cleanup draft](kernel-postings/7-x25-accept-free-skb/) reopened 2026-12-24, unsent, held until net-next reopens after 2027-01-04 |

## Current urgency ranking (2026-12-08)

Rank is by likely operational damage first, then reachability, then ease of producing a reviewable fix. It is a
fix queue, not a claim that local CLI memory bugs are remotely exploitable.

Execution of the first three workstreams is recorded in [kernel-postings/next-3](kernel-postings/next-3/).
K45/K52 was already fixed in net-next; the B115-B117 iproute2 series is locally ready; K60 closed after history
review; and the K25 patch/test was **reworked for net-next on 2026-12-16 and is verified, held** (no `Fixes:` tag; the 12-08 draft had a broken policy bound and is withdrawn; the other K25-family siblings stay undrafted). Nothing in that directory has been sent.

1. **P0 — destructive or non-atomic state:** B115-B117; the K25 partial-apply family; K63 and K69 (the three kernel items were lowered to P2 on 2026-12-16; see the send queue). These can
   delete more FDB state than requested, report failure after changing state, report success without doing the
   requested update, or create an unreachable duplicate entry. K63 (except the half-apply) and K69 are drafted
   as [kernel posting 4](kernel-postings/4-vxlan-fdb-updates/) (2026-12-16, unsent); the K63 half-apply is in
   flight upstream (bsdhenrymartin v5, alishmery18 5/8). The B115-B117 fixes are locally ready but remain
   open until reviewed and applied.
2. **P0 — memory corruption/hangs:** B110; W123-W124, W127 and W152; W383-W386; Q53/Q68, AC55 and FL11/FL12;
   W13 and Q71. Start with the directly reproducible parser bugs, then the crafted-reply printer bugs.
   (B110 is drafted as [posting 30](next-postings/30-bridge-vni-list-overflow/) and W123/W124/W127 as
   [series 17](next-postings/series-17-tc-ematch-lexer/) on 2026-12-15, and W383-W387 together with W370 and
   W372 as [series 18](next-postings/series-18-tc-flower-parse/) on 2026-12-16; W152 is moot: the ipt ematch was
   removed from next.)
3. **P1 — information disclosure and wrong packet/control-plane behaviour:** W189, W294 and W370; K62/K30/K27/K44;
   W136/W147/W179/W323/W342/W380-W382; bridge B77-B81/B86-B87/B91-B98/B102/B105-B108/B111/B114/B118;
   [xfrm](iproute2-xfrm-print-paths.md) X12 (nokeys leaks keys on SA events, live) and X20 (a mark filter silently
   dropped); and the remaining silent-install rows in the older Tier 1 table.
4. **P1 — crashes, over-reads and false success:** the remaining Tier 1 rows; the P6, nexthop/RPL, tipc, tunnel,
   bridge-print, tc show/read and tc write-path memory/exit-status groups in the coverage table.
5. **P2 — wrong values, refused valid input and monitor/batch state:** the older Tier 2 rows, B1-B17/B21-B50,
   B58-B76, the non-memory W/Q/AC/FL functional rows, N1/N3/N5-N7, and the validated [xfrm](iproute2-xfrm-print-paths.md)
   X-cluster: X13/X14 (iptfs invisible, live) at the top, the crafted over-read rows X1-X7 behind them,
   X8-X10/X15/X17-X19/X22 with the presentation queue, and X21 (a `-batch` line ends the run) beside the batch
   state rows.
6. **P3 — JSON/text/spacing/help/man-page defects:** all remaining C5/C6/C7/C10 presentation findings, N2/N4,
   and K29. Batch these by file only after the behavioural and safety queue.
7. **Closed/not actionable:** landed or externally fixed rows (including K45/K52), explicit duplicates/merges/
   drops, refuted leads, and K entries whose report classifies them as normal kernel behavior (including K60).
   Do not post these.

This ordering covers every report: explicit IDs above take their stated priority; every unlisted open functional
finding inherits P2, every unlisted presentation-only finding inherits P3, and report-marked closed/informational
entries stay out of the queue.

### New findings 2026-12-09, ranked (2026-12-10)

The 2026-12-09 workbench notes, ranked the same way (damage, then how likely a real user meets it, then how small
the fix is). None is P0: nothing here corrupts memory on a real kernel's replies or changes state it was not asked
to. They sit below the existing P0 rows and beside the P1/P2 rows above. Sites rechecked 2026-12-10 on
iproute2-next `06b62d17` and linux v7.4-rc4: all still present. No lore search for duplicates yet.

| Rank | Finding | What a user sees | Fix size | Urgency |
|---|---|---|---|---|
| 1 | SR1 (+SR2) `ip sr hmac set` | A 256-character secret deletes the key, rc 0. Longer ones send `len % 256` as the length, so 300 characters store the first 44, rc 0. SR2: a valid 64-byte secret is shown as 63 with a warning. | refuse a secret above 64 (`SEG6_HMAC_SECRET_LEN`); widen the show buffer | P1 |
| 2 | L2-6 (kernel) l2tp | A second `add session` with the same id in one UDP tunnel is acked, makes a second device, and is hidden from the dump. | one check in `l2tp_session_collision_add()` | P1 |
| 3 | IL3 (+FO6, kernel IL4) ila, fou | A typo in `ip ila add` prints an error, then installs a `0:0:0:0` mapping, rc 0. fou sends too, but the kernel refuses it. | check the parser's return (4 call sites) | P1 |
| 4 | L2-2, L2-3, L2-7 `ip l2tp` | `show session` prints the previous session's cookie on a session with none (also in JSON). `del tunnel tunnel_id 1 session_id 2` deletes the session. L2-7 (confirmed 2026-12-11): `add tunnel session` exits 0 after the tunnel create fails. | small, one each | P1 (L2-2), P2 |
| 5 | MP8 `ip mptcp endpoint change` | `nofullmesh` also clears backup, and `nobackup` clears fullmesh. | needs a read-modify-write or a kernel mask; question drafted ([q3](kernel-postings/q3-mptcp-change-flags/), 2026-12-16, unsent) | P2 |
| 6 | X23, X24, X27 xfrm | `seq 1` is stored as 16777216; `output-mark 0 mask M` loses the mask; `list proto gre key K` matches on 16 bits. | small each; X23 changes what old scripts send | P2; X24, X27 **drafted 2026-12-11**, [series 10](next-postings/series-10-xfrm-gre-key-output-mark/) |
| 7 | MS2, MS3 macsec | `address` without `port` is dropped; `replay off window N` drops the window; window 2^32-1 can't be set. | small | P2; MS2, MS3, MS4 **drafted 2026-12-11**, [series 11](next-postings/series-11-macsec-link-options/) |
| 8 | RT5, MU2, IL4 (kernel) | Queue length wraps (root only); mrule `tos` accepted and dropped; empty ILA add stored. | RT5 a policy maximum; MU2/IL4 refuse with extack (behaviour change) | P2 |
| 9 | RK2, RK3, RA1 | Token high 64 bits dropped; `del` ignores the value given. | small | P2 |
| 10 | Leads to settle before ranking higher: RS3, MS1, MR2/MR3, TM3 | RS3 would be a 1-byte stack overflow with a 255-character netns name (confirm with ASan; if real it moves to P1). MS1 matters on big-endian only. MR2/MR3 need a crafted reply. | - | lead |
| 11 | RN1, MV1, TM1 | `-j` with a single object prints text. | open/close the JSON array, one per file | P2/P3 |
| 12 | RS1, X29, MS4, MS6, IL1, IL2 | `argument "(null)"`; `seq 0x` before a decimal; window printed `%d`; columns run together; `locator0match`. | one line each | P3 |
| 13 | Trailing or repeated words ignored: RA4, RN3, RK1, MS5, SR3, IO1, X26, MP9, RS4 | `junk` accepted, rc 0. | one class; a tree-wide cleanup, not per-object patches | P3 |
| - | Do not send: exit-code notes (RS5, RA3, MV4, TM4), JSON key names (MR4, TM2: renaming breaks consumers), MR1/MR5/MR6, MU1/MU3, IO2, RT1, MV2/MV3, TM5, FO4/FO5, and the dropped rows (L2-4, RN2, X28). | - | - | note |

### State on 2026-12-27: trees, mailbox, and whether each draft still applies

Checked 2026-12-27. **Nothing was sent.** Where this section and an older one disagree, this one is right.

- **Bundle B is applied**: all nine, to iproute2 main on 2026-12-21, code identical to what was sent (patch-id);
  see [Landed](#landed). No thread is open with Stephen or David, so both slots are free.
- **iproute2 7.4.0 was tagged 2026-12-22.** Main is `dd6815bf`, iproute2-next is `f12e5bf3`; next has not been
  merged into main since. Stephen rewrote main again for the release, so the bundle A commit ids in older notes
  changed (`13e5c15b3bb6` is now `c61cbd2cbd0e`, and so on); the diffs are the same.
- **Stephen's 17-patch argument-check series is in iproute2-next** (`02a7b820`..`2f3e9bbf`). No `atoi()` is left in
  `bridge/` there, which covers bundle C patch 3. Its `80a1553e` ("bridge: vni: validate VNI arguments") is what
  posting 30 was held for; the `addattr` returns in `parse_vni_filter()` are still unchecked after it.
- **Stephen's `43326109`** ("ip xfrm: do not send uninitialized stack in deleteall") adds the same two `memset()`
  lines as [posting 8](next-postings/8-xfrm-deleteall-zero-requests/). Posting 8 is closed.
- **Crashes that need a crafted netlink message are now being fixed on main with `Fixes:` tags**, by Stephen:
  `fea9b027` (seg6 HMAC TLV), `34ca163c` (ematch match index), `6ee42480` (flower non-prefix mask), each "Found by
  the Anthropic OSS scanner". On 2026-12-08 we parked this class (I11: 11, 12, 6) as "real users won't care". That
  is worth asking Dave about again. It also raises the chance that a draft of ours is fixed first by someone
  else: check the tree again before each send.
- **Mailbox** (read 2026-12-27): no reply to the all-namespaces RFC (2026-12-22), the mesh RFC (2026-12-23) or the
  NFS patch (2026-12-22). net-next is closed until 2027-01-04; no pings before the week after.
- **Not checked:** lore for duplicates (it refuses automated requests), the ethtool tree, builds and tests. The
  table below is an apply check only.

Apply check: `git apply --cached`, each draft's patches in order, on an index read from the tip. No build, no test.

| Draft | Patches | iproute2 main `dd6815bf` | iproute2-next `f12e5bf3` | Note |
|---|---|---|---|---|
| [23](next-postings/23-xfrm-monitor-nokeys/) xfrm monitor nokeys | 2 | ok | ok | reviewed 2026-12-27, now one patch on `dd6815bf` |
| [bundle C](next-postings/bundle-C-bridge-small-fixes/) | 3 | ok | fails at 3/3 | 3/3 is covered in next; rebuilt 2026-12-27 as two patches, both apply to main and next |
| [bundle D](next-postings/bundle-D-ip-json-show/) | 4 | ok | ok | **held 2026-12-28** (JSON waits for a dedicated work stream); reviewed 2026-12-27; tree search 2026-12-28 added patch 4 (`ip tunnel show NAME`); on `dd6815bf` |
| [9](next-postings/9-tipc-link-get-broadcast-json/), [10](next-postings/10-tipc-node-get-help-null/) tipc | 1, 1 | ok | ok | reviewed 2026-12-27, regenerated on `dd6815bf`; notes changed and checked again 2026-12-29 |
| [33](next-postings/33-tipc-usage-texts/), [34](next-postings/34-tipc-is-name-bound/) tipc | 1, 1 | ok | ok | new 2026-12-29, for next |
| [series 17](next-postings/series-17-tc-ematch-lexer/) ematch lexer | 1 + 1 | ok | ok | reworked 2026-12-28 (one RFC patch for main, one cleanup for next; each applies on both); the old two applied to both on 2026-12-27 |
| [series 18](next-postings/series-18-tc-flower-parse/) flower parse | 6 + 1 | ok | patch 3 (macsec) no, the rest ok | reworked 2026-12-28; the old four applied to both on 2026-12-27 |
| [30](next-postings/30-bridge-vni-list-overflow/) bridge vni list | 1 | ok | fails | rebased on next 2026-12-27: the patch in the folder is now `[RFC PATCH iproute2-next]` and applies to next, not to main; the main draft is in `old-main-1/` |
| [28](next-postings/28-ip-netkit-batch/) netkit batch | 2 | ok | ok | reviewed 2026-12-27, now one patch on `dd6815bf` |
| [24](next-postings/24-lib-unsigned-minus-sign/) minus sign | 1 | ok | ok | redrafted 2026-12-29 as an RFC; kernel 8 goes first |
| [11](next-postings/11-nexthop-group-stats-overflow/), [6](next-postings/6-lwtunnel-segs-too-long/) | 1, 1 | ok | ok | |
| [12](next-postings/12-lwtunnel-print-rpl-srh/) rpl srh | 1 | fails | ok | `fea9b027` changed the seg6 HMAC half; the rpl half is unchanged; needs a rework |
| [8](next-postings/8-xfrm-deleteall-zero-requests/) | 1 | fails | ok | closed: already on main |
| [13](next-postings/13-ip-maddr-name-overflow/), [21](next-postings/21-tc-red-idle-damping-shifts/), [series 4](next-postings/series-4-float-min-max/), [29](next-postings/29-read-prop-double-fclose/) | 1, 1, 2, 1 | ok | ok | held or low priority |
| [fdb flush](kernel-postings/next-3/2-fdb-flush-safety/) (B116, B117) | 3 | ok | fails at 1/3 | held; 1/3 is posting 22, which is in next |
| bundle C tests, bundle D tests | 2, 1 | ok | ok | |

| Kernel draft | Patches | net `38541e187605` | net-next `52ea7895c537` |
|---|---|---|---|
| [kernel 2](kernel-postings/2-l2tp-duplicate-session/) l2tp duplicate session | 2 | ok | ok |
| [K25](kernel-postings/next-3/3-bridge-partial-apply/) bridge port policy bounds | 1 | ok | ok |
| [kernel 7](kernel-postings/7-x25-accept-free-skb/) x25 | 1 | ok | ok |
| [kernel 8](kernel-postings/8-netdevsim-devlink-size/) netdevsim selftest | 1 | - | ok on net-next `52ea7895c537` (new 2026-12-29) |
| [kernel 4](kernel-postings/4-vxlan-fdb-updates/) vxlan nexthop replace (K3b) | 1 | ok | ok |
| [kernel 3](kernel-postings/3-ntable-queue-len-bound/) ntable (parked) | 2 | ok | ok |

Order proposed to Dave on 2026-12-27 for iproute2, each after its critical review: 23, bundle C (patches 1 and 2),
bundle D, then 9 and 10, then the RFCs (series 17, series 18, 30). Kernel: nothing before 2027-01-04; then the
l2tp RFC and the mptcp question (q3). Critical reviews started 2026-12-27; each result is in the draft's README.

### Duplicate search, 2026-12-29

Has someone already posted what the unsent drafts do? **Nothing was sent.** One duplicate, one related item, and no
match for the rest in what could be read.

| Draft | Result |
|---|---|
| [posting 32](next-postings/32-bridge-fdb-flush-help/) patch 1 (`fdb flush` `help`) | **duplicate** of Stephen's [5/7](https://ratatoskr.run/netdev/2026/08/17383989), "cleanup help and exit codes" (2026-08-07, not applied): dropped. The `bridge vlan` patch is not covered and is kept |
| [K3b](kernel-postings/4-vxlan-fdb-updates/) vxlan nexthop replace | **related, not a duplicate**: Henry Martin's append patch with Ido Schimmel's answer, and Ali Firas's state/flags patch; neither landed. Notes in its README |
| [K2](kernel-postings/2-l2tp-duplicate-session/) l2tp | no match; an older commit to know, `0d0d9a388a85` (2020), added to its README |
| K1/K25, K4, K5a, K5b, K6 (kernel 8), kernel 7; postings 9, 10, 23, 24, 28, 30, 31, 33, 34, bundles C and D, series 17, series 18 | no match found |

Where I looked, and what that misses:

| Source | Covers |
|---|---|
| git trees (net, net-next, iproute2 main and next, fetched that day) | landed commits on the files the drafts touch |
| spinics netdev index | 63,270 subject lines, 2026-08-10 to 2026-12-11 |
| ratatoskr month pages | the bridge list (Nov-Dec 2026) and mptcp list (Oct-Dec 2026) |
| web search | about one query per topic, any date |
| mail-archive.com | its search index ends about April 2021 |
| Gmail | only a small part of netdev |

- **Main gap:** netdev and iproute2 patches posted after 2026-12-11 and not applied yet.
- **Thin:** about spring 2021 to early August 2026 (git history and web search only).
- Subject lines only, so a fix inside a series with another title can be missed. tipc-discussion was not searched.
- lore and patchwork refuse automated requests and were not used. **A quick lore search in a browser is still needed
  before each send.**

### Send queue (2026-12-16), kernel first: the one list to use

**JSON is held (Dave, 2026-12-28).** iproute2 JSON output is only partly implemented; it gets one dedicated work
stream later and no patches one at a time. [Bundle D](next-postings/bundle-D-ip-json-show/) (I7) is out of this
queue, and the two outputs found that do not parse (`ip -j link afstats`, `genl -j ctrl policy`) are notes only.
Small bugs that are not about JSON still go ahead: the one found by the bundle D search is
[posting 31](next-postings/31-genl-ctrl-ops-array/) (`genl ctrl`, a table one element short; iproute2-next, not
called a fix, not sent).

This replaces the 2026-12-13 queue below. Kernel fixes come ahead of iproute2 fixes (Dave, 2026-12-16). **Nothing
here is sent without Dave's approval, and nothing is sent before its critical review is done.**

#### Critical review before any send

The 2026-12-16 review of K25 found a broken policy bound, three changed errnos, the wrong tree and a selftest that
read back one flag, all in a draft marked "verified". Every draft below gets the same review, in queue order, one
at a time. The "Review" column says where each stands. A review answers these, and its result goes in the
draft's README under "Critical review (date)":

1. **Is it a bug a maintainer will accept as one?** Look for documented or long-standing behaviour (K25: rtnetlink
   never promised a failed request changes nothing). If not, it is next-tree work with no `Fixes:` tag, or a
   question.
2. **Tree and tag.** `net` and `iproute2` main only for what a real user sees (S1); otherwise `-next`, no tag.
3. **What else does the patch change?** List every errno, message, exit status and accepted input that differs,
   and say each one in the message, or take it out.
4. **Is the patch one thing?** Split what a reviewer would ask to split; drop what the fix does not need.
5. **Does the code do what the message says?** Read it against the tree it targets, including the macros and
   helpers it uses (K25: `NLA_POLICY_RANGE` holds `s16`).
6. **Does the test fail for the right reason?** Stock must fail the cases and patched pass them, with state
   reset between cases; read back everything the request could change.
7. **Was the run able to show a problem?** Compiler warnings kept, dmesg read (no `quiet` without a dmesg dump),
   ASan or the plain build as the bug needs.
8. **What is not covered?** Say it in the cover letter before a reviewer does.
9. **Still current?** Rebase on today's tip, search lore for a duplicate, rerun get_maintainer.

#### Kernel

The two-at-a-time limit with Stephen does not apply here. `net-next` closes for the merge window and over the
end-of-year break; check before sending.

| # | Item | Tree | Pri | State | Review |
|---|---|---|---|---|---|
| K1 | [K25 bridge port settings](kernel-postings/next-3/3-bridge-partial-apply/): a refused request has already changed the flags | net-next, RFC, no `Fixes:` | P2 (was P0: only an invalid request triggers it) | 1 patch (+11/-5, three policy bounds) on `52ea7895c537` (rebased 2026-12-28, diff unchanged); demo 12/18 stock, 18/18 patched | **RFC draft 2026-12-17**, first small step; not sent |
| K2 | [kernel 2](kernel-postings/2-l2tp-duplicate-session/) l2tp duplicate session (L2-6): since v6.11 a UDP tunnel accepts one session ID twice | net, RFC, no `Fixes:` or stable (`d18d3f0a24fc` named in the text) | P2 | 2 patches on `a786e9f71866` (rebased 2026-12-28, line numbers only); demo 6/10 stock, 10/10 patched; selftest 9/16 stock, 16/16 patched | **RFC draft 2026-12-17**, same fix, smaller claims; not sent |
| K3a | [kernel 4](kernel-postings/4-vxlan-fdb-updates/) vxlan source VNI (K69): since v6.16 a non-external device cannot look up or individually delete an entry added with a `src_vni` different from its own VNI | net-next, RFC, no `Fixes:` or stable (`1f763fa808e9` named in the text; Dave 2026-12-18: not called a fix; 2026-12-20: net-next, the cover asks if net is wanted) | P2 | 2 patches on net-next `73726e7bf8e6`; forwarding test 3/7 stock, 7/7 patched in QEMU; the ConnectX-4 Lx run was on net `3a45af2378af` | **RFC sent 2026-12-21**: asks store the device VNI or reject; moved to net-next and retested there (FRR 10/10 on both kernels; existing selftests pass on both, new `test_src_vni` fails on stock and passes with patch 1); threads read, no duplicate found; **[sent to netdev 2026-12-21](https://lore.kernel.org/netdev/20261221222554.1077961-1-dave.seddon.ca@gmail.com/)** while net-next was closed until 2027-01-04 (RFCs allowed); **answered 2026-12-25** by Ido Schimmel: do nothing unless someone is actually affected (see [kernel 4](kernel-postings/4-vxlan-fdb-updates/README.md#reply-of-2026-12-25)); **closed 2026-12-25** (Dave: do nothing; no reply sent, no v2 unless a real user turns up) |
| K3b | [kernel 4](kernel-postings/4-vxlan-fdb-updates/) vxlan replace of a nexthop entry with a remote (K63) | net-next, no `Fixes:` | P2 (was P0) | 1 patch on `52ea7895c537` (rebased 2026-12-28, diff unchanged); a question, not queued; two related unlanded series noted 2026-12-29 | **done 2026-12-16**, retargeted |
| - | K63 append on a unicast vxlan entry | - | - | held: 13-year-old behaviour, ask first | **done 2026-12-16**, held |
| K4 | [kernel 3](kernel-postings/3-ntable-queue-len-bound/) ntable queue length (RT5): a large `queue` is acked and stored truncated | net-next, no `Fixes:` | P2 | 2 patches on `52ea7895c537` (rebased 2026-12-28, line numbers only); stock 3/6 fail, patched 6/6 | **done 2026-12-16**, reworked: `NDTPA_QUEUE_LEN` only |
| K6 | [kernel 8](kernel-postings/8-netdevsim-devlink-size/) netdevsim selftest: write the maximum size as a number, not `-1` | net-next, no `Fixes:` | P3 | 1 patch (+1/-1) on `52ea7895c537`; `resource_test` run in a VM | **draft 2026-12-29**, needed before I10; not sent |
| K5a | [q3](kernel-postings/q3-mptcp-change-flags/) mptcp `endpoint change ... nofullmesh` also clears backup (MP8) | question, to mptcp@lists.linux.dev | P2 | rewritten: one question, offers either fix | **done 2026-12-16**, ready as a question |
| K5b | [q1](kernel-postings/q1-ipmr-rule-selectors/) ipmr rule selectors (MU2) | question, netdev | P3 | rewritten, Cc filled in (David Ahern, Ido Schimmel) | **done 2026-12-16**, ready as a question, low priority |
| - | [q2](kernel-postings/q2-ila-empty-add/) ila empty add (IL4) | - | - | dropped: the `ip` path is fixed (`282a6080`), nobody maintains ILA | **done 2026-12-16**, dropped |
| - | Not drafted: K30, K62, K27, K44 (P1); the K25 siblings K31, K34, K36, K40, K42, K47, K54, K55, K61 | - | - | question 1 answered 2026-12-29 for the four P1 items (each write-up has a "Question 1" section): [K30](kernel-bridge-vlan-del-missing-acked.md) closed, chosen in `e19b42a1a066` ("opportunistic vlan delete"); [K27](kernel-bridge-learning-sync-ignored.md) closed, a switch-driver flag (`efacacdaf7cb`), a bridge(8) sentence possible; [K62](kernel-vxlan-fdb-delete-nomatch-success.md) parked, 13 years old and Ido's K3a answer applies; [K44](kernel-bridge-vlan-interval-readback-overflow.md) parked, no crash, reached through I10. None drafted. The K25 siblings, same day ([results](kernel-bridge-setport-partial-apply.md#question-1-2026-12-29-the-k25-siblings)): K31, K54, K61 closed (the ack says which half was done, `77162022ab26`); K36, K42 wait for the K25 answer; K34, K40, K47, K55 parked | done 2026-12-29 (desk review only) |
| - | Landed: [`tcp_diag: reuse scratch arrays across hash buckets`](https://lore.kernel.org/netdev/20261213222031.2060107-1-dave.seddon.ca@gmail.com/) (net-next, sent 2026-12-13) | net-next | - | applied 2026-12-18 as `7294d37c32bd` (Willem; patchwork-bot mail and net-next `73726e7bf8e6` checked 2026-12-21). The all-namespaces RFC that waited on it is drafted as six patches on `73726e7bf8e6` in [kernel-postings/5-inet-diag-all-netns](kernel-postings/5-inet-diag-all-netns/), rebuilt and tested 2026-12-21, and [sent to netdev 2026-12-22](https://lore.kernel.org/netdev/20261222200147.131735-1-dave.seddon.ca@gmail.com/) as `[RFC PATCH net-next 0/6]`. |

K3a is the first kernel send: a regression a user hits with plain commands.

#### iproute2

No thread is open with Stephen or David (bundle B was applied 2026-12-21), so both slots are free. Fixes a user can see go to `[PATCH iproute2]` on
main (S1); new behaviour goes to iproute2-next.

| # | Item | Tree | Pri | State | Review |
|---|---|---|---|---|---|
| I1 | [30](next-postings/30-bridge-vni-list-overflow/) bridge vni list (B110): a list of 91 vnis aborts `bridge`; 84-90 install the first 83 and report an error | main, RFC, no `Fixes:` | P1 (was P0: found with a tool, no user report) | 1 patch (+13/-7) on `fee3e27e`: return checks only, the 1024 bound kept; demo 2/7 on main, 7/7 patched. On main 84-90 vnis are refused and 83 are installed | **done 2026-12-17**, reworked, then lowered to an RFC; held for Stephen's 07/17, which is in iproute2-next since 2026-12-21 as `80a1553e`; the draft applies to main and not to next (2026-12-27), so rebase on next or wait for the merge; **rechecked 2026-12-27 on `dd6815bf`**: ASan still reports the stack write, patched clean; (a later note that the "stack smashing" abort did not reproduce was wrong: that build had no stack protector; with one, gcc 16.2 aborts for 91 and 200 vnis on stock and not on patched); **rebased on next `f12e5bf3` the same day** (+12/-5, 7 of 7, checkpatch clean); tree is Dave's call |
| I2 | [series 17](next-postings/series-17-tc-ematch-lexer/) tc ematch lexer (W123, W124): two quoted strings install other bytes than typed; a 513-byte quoted string is written past its buffer | main, RFC, no `Fixes:` | P1 (was P0: the heap write needs a 513-byte quoted string) | 2 patches on `fee3e27e`, patch 3 dropped (same diff as bundle B 1/9); demo 3/6 on main, 6/6 patched | **done 2026-12-17**, messages and cover rewritten, then lowered to an RFC; not sent; **rechecked 2026-12-27 on `dd6815bf`**: applies; demo 3 of 6 on main, 6 of 6 patched; ASan reports on main, none patched; rules check 2026-12-27: patch 1 is an absurd-input case in a main series (S2), stale "on the list" sentence in the cover, no AI sentence; **reworked 2026-12-28, not sent**: split into `[RFC PATCH iproute2]` (quoted strings, demo 5 of 10 wrong on main, 10 of 10 patched, three builds) and `[PATCH iproute2-next]` (the 512-byte buffer; a 1025-byte quoted string aborts a plain build, 3 of 10 abort before, 0 after), AI sentence added, cover dropped; code unchanged |
| I3 | [series 18](next-postings/series-18-tc-flower-parse/) tc flower parse (W370, W372, W383-W387) | main, RFC, no `Fixes:` | P1 (was P0: the visible cases are aborts on bad input and a wrong filter with exit 0) | 4 patches on `fee3e27e`, code unchanged; demo 7/20 on main, 20/20 patched | **done 2026-12-17**, messages and cover rewritten, then lowered to an RFC; not sent; rebase after bundle B 3/9; **rechecked 2026-12-27 on `dd6815bf`**: applies; demo 7 of 20 on main, 20 of 20 patched; ASan and UBSan reports on main, none patched; rules check 2026-12-27: patch 1's pattern is also in `tc/m_vlan.c` and `ip/ipmacsec.c` (S6, not run), most of patch 3 shows only with ASan (S2), no AI sentence; **reworked 2026-12-28**: six patches on `dd6815bf` (vlan and macsec short addresses added after a VM run showed both install the short address with exit 0; old patch 3 split) plus one cleanup for iproute2-next (the 4096-character checks); 16 of 28 rows fail on main, 0 patched; AI sentence added; not sent |
| I4 | [23](next-postings/23-xfrm-monitor-nokeys/) xfrm monitor `nokeys` still prints keys (X12) | main | P1 | one patch on `dd6815bf` (+6/-2), test offered below the `---`; 10 of 16 rows fail on main, 0 patched | **done 2026-12-27**: no code defect; moved to main, test patch taken out, message fixed; not sent; rules check 2026-12-27: fits S1-S8 |
| I5 | [9](next-postings/9-tipc-link-get-broadcast-json/), [10](next-postings/10-tipc-node-get-help-null/) tipc: plain commands end in SIGSEGV | main | P1 | drafted; run in a microVM 2026-12-27 | **reviewed 2026-12-27**: stock segfaults on 9 of 9 bug rows, patched 0; regenerated on `dd6815bf`, no `Fixes:`; ready for Dave to read; rules check 2026-12-27: fits S1-S8; 2026-12-29: ASan run in the VM reports on the 9 bug rows of stock and none of patched, AI sentence added. New for next, both small: [33](next-postings/33-tipc-usage-texts/) usage texts and [34](next-postings/34-tipc-is-name-bound/) a one-byte read only ASan shows |
| I6 | [bundle C](next-postings/bundle-C-bridge-small-fixes/) bridge show fixes (mst show, tunnelshow -s) | main | P2 | two patches on `dd6815bf` (+1/-1 each), tests offered in the cover; 19 of 30 rows fail on main, 0 patched | **done 2026-12-27**: no code defect; patch 3 taken out (covered in next); patch 2 (tunnelshow -s) is weak, behaviour as old as the command, kept last; not sent; rules check 2026-12-27: patch 1 fits; patch 2 as a fix for main is a stretch (S1); notes leave out the UBSan reports seen on both builds; **reworded 2026-12-27 (late)** after an outside review Dave passed on: cover `bridge: fix two show commands`, patch 2 justified by batch mode (reproduced), Tobias Waldekranz in Cc, sanitizer words out; code unchanged; not sent |
| I7 | [bundle D](next-postings/bundle-D-ip-json-show/) ip JSON show | main | **held** | **held 2026-12-28 (Dave): JSON waits for a dedicated work stream.** four patches on `dd6815bf` (patch 4, `ip tunnel show NAME`, added by the tree search of 2026-12-28; patches 1-3 unchanged), tests offered in the cover; 22 of 50 rows fail on main, 0 patched | **done 2026-12-27**: no code defect; cover cited a commit id no longer in main (`e33f2e99a9b2`, now `b8a425bf335b`), fixed; cover asks array of one or plain object; not sent; rules check 2026-12-27: fits; tree search for a fourth show-one path still to do (S6) |
| I8 | [28](next-postings/28-ip-netkit-batch/) netkit batch | main | - | one patch on `dd6815bf` (+2/-2), test offered below the `---`; 10 of 18 rows fail on main, 0 patched | **done 2026-12-27**: no code defect; moved to main, cover and test patch taken out of the send; bpf list in Cc is Dave's call; not sent; ASan on stock reports a stack-use-after-return write in the second example, not in the message; rules check 2026-12-27: fits, test patch moved to `tests/` |
| I9 | [B116, B117 bridge fdb flush selectors](kernel-postings/next-3/2-fdb-flush-safety/) (the kernel side, K60, is closed: intended) | main, RFC | P1 (was P0: no user report) | **2026-12-29:** B115 landed (posting 22); B116 covered by Stephen's `eef522c8` in next (`get_vlan_id()` in `fdb_flush()`), dropped; B117 dropped, Stephen posted the same change on 2026-08-07 (not applied); the same `help` skip in `bridge/vlan.c` (S6) stays as [posting 32](next-postings/32-bridge-fdb-flush-help/): 1 patch on `dd6815bf`, also applies to next; rebase to `usage(true)` if his series lands first | **done 2026-12-29**, not sent |
| I10 | [24](next-postings/24-lib-unsigned-minus-sign/) get_u* minus sign | iproute2-next, RFC | - | redrafted 2026-12-29 (Dave: a correctness issue, improve the selftest); goes after [kernel 8](kernel-postings/8-netdevsim-devlink-size/), which changes the selftest line that passes `-1` | reviewed 2026-12-29: `resource_test` fails only with the current selftest and the patched devlink; asks if `-1` should stay for 64-bit options; not sent |
| I11 | Crashes that need a crafted kernel reply: [11](next-postings/11-nexthop-group-stats-overflow/), [12](next-postings/12-lwtunnel-print-rpl-srh/), [8](next-postings/8-xfrm-deleteall-zero-requests/), [6](next-postings/6-lwtunnel-segs-too-long/) | iproute2-next | - | wait (decided 2026-12-08: "real users won't care"); 2026-12-27: 8 is closed (`43326109` on main is the same change), 12 no longer applies to main, and Stephen now fixes this class on main himself, so asked again; **Dave 2026-12-29: keep waiting**; rechecked 2026-12-29 on `dd6815bf`: 11 and 6 still apply with `git am`, 12 still does not (it applies to next) | not done |
| - | Held or closed: [13](next-postings/13-ip-maddr-name-overflow/) held; [17](next-postings/17-ip6tunnel-encaplimit-check/) covered by Tereshchenko's series; [21](next-postings/21-tc-red-idle-damping-shifts/) and series 4 low priority | - | - | - | - |
| - | Landed: [bundle B](next-postings/bundle-B-tc-small-fixes/) [`tc: small fixes`](https://lore.kernel.org/netdev/20261215200559.1930298-1-dave.seddon.ca@gmail.com/) (sent 2026-12-15) | main | - | applied 2026-12-21, all 9, unchanged (`84a2db24c326`..`c9ea7060108c`) | - |

Seen on 2026-12-16 while reviewing the kernel rows, to check first in the iproute2 reviews:

- iproute2 main is now `fee3e27e` ("ip xfrm: do not send uninitialized stack in deleteall"): compare with posting
  8 (I11) before anything else is done with it.
- Stephen posted `[PATCH iproute2-next 00/17]` on 2026-12-16 with bridge fdb and mdb argument checks ("bridge:
  fdb: validate VLAN ID arguments", ...): compare with bundle C (I6) and B116/B117 (I9) for overlap. Its 07/17
  ("bridge: vni: validate VNI arguments") changes `parse_vni_filter()`, so I1 is held behind it (Dave,
  2026-12-17). The series could not be read from here: lore and patchwork refuse automated requests.

All the draft PRs (#452, #453, #455, #458, #459, #461-#465) merged into `main` on 2026-12-16. The "Drafted"
sections further down record each draft as first written; where one disagrees with the tables above, the tables
are right.

**Still planning (Dave, 2026-12-16): nothing is being sent yet.** **2026-12-17:** the three kernel drafts were rewritten as RFCs with smaller claims (Dave: keep the old vxlan and l2tp fixes; the bridge policy bounds as a first small step). Each asks one question, has a "What I may have wrong" list, no `Fixes:` and no stable tag, and was run on stock and patched kernels built with KASAN and lockdep; the 2026-12-16 drafts are in each folder's `old-v1/`. Still open: the lore duplicate search (needs a browser) and Dave's read of the three drafts. Rework attempts for the vxlan source VNI and l2tp rows were tried on 2026-12-16 and not adopted: neither new fix is smaller than its draft ([vxlan](kernel-postings/4-vxlan-fdb-updates/rework/README.md), [l2tp](kernel-postings/2-l2tp-duplicate-session/rework/README.md)); both now have a demo table run before and after the commit named. The bridge port rework is smaller than its draft (+11/-5 against +139/-11) and covers three settings only ([bridge](kernel-postings/next-3/3-bridge-partial-apply/rework/README.md)); the vxlan nexthop replace is now a [question file](kernel-postings/4-vxlan-fdb-updates/net-next/question.txt); the ntable draft is parked. No kernel row is P0. Open work, in order: (1) for each kernel row, the likely maintainer objections and whether a simpler or more general fix exists; (2) critical review of I1, then I2, I3 (done 2026-12-17; the three were then lowered to RFCs with no `Fixes:` tag, a "What I may have wrong" list and one question each, and no iproute2 row is P0);
(3) the K25 siblings and the undrafted P1 kernel findings: question 1 answered 2026-12-29, none drafted (see the "Not drafted" row).

### Send queue (2026-12-13), superseded by the 2026-12-16 queue above

Every draft below was checked on 2026-12-13 against iproute2-next `69369c5c` (net `d18d88d15a68` for kernel 2):
`git am` clean, build with no new warnings, checkpatch as before, and a `send.sh` dry run, which contacts no server.
Each folder's README has a "Send-ready check (2026-12-13)" section. **Nothing sent, no review copies mailed.**
[Series 17](next-postings/series-17-tc-ematch-lexer/) (added 2026-12-15, replacing 18) was checked the same way
but against main `ee771593`, its target tree.
To send one, after Dave approves: run the command in its `send.sh` by hand without `--dry-run`. Two open with
Stephen and David at a time; both slots are free now.

Decisions still open for Dave, before the drafts they touch:

- Series 9 patch 3, series 11 patch 1, series 12 patch 1, series 14 patch 2: each refuses a command that exits 0
  today. Each drops out cleanly.
- 23: next with no tag (as drafted) or main with `Fixes: a6af9f2e6195` (it shows keys to a user who asked to hide
  them).
- 28: the bpf list is now in Cc as MAINTAINERS asks; remove it if you prefer.
- 5: optionally name Maks Mishin's 2024 patch below `---` (same fix for seg6local; Stephen asked for both sites,
  which ours does).
- 13: hold (no visible symptom).
- The reply to Andrii's cover (`review-tereshchenko-v2/reply-cover.eml`): his series is merged, so a Tested-by
  is late. Suggest dropping the reply.

| # | Draft | Patches | Extra Cc beyond netdev, David, Stephen | Open decision |
|---|---|---|---|---|
| 1 | [5](next-postings/5-lwtunnel-hmac-key-id/) seg6 hmac key id | 1 | - | Mishin line |
| 2 | [series 17](next-postings/series-17-tc-ematch-lexer/) tc ematch lexer fixes (replaces [18](next-postings/18-tc-ematch-last-word/), merged into its patch 3) | 3 | Jamal | - |
| 3 | [30](next-postings/30-bridge-vni-list-overflow/) bridge vni list overflow (B110) | 1 | Roopa, Nikolay | - |
| 4 | [series 18](next-postings/series-18-tc-flower-parse/) tc flower parse fixes (W370/W372/W383-W387) | 4 | Jamal | - |
| 5 | [26](next-postings/26-bridge-mst-show/) bridge mst show | 2 | Ido, Nikolay, bridge list | - |
| 6 | [25](next-postings/25-vti-link-ifindex/) vti link ifindex | 2 | - | - |
| 7 | [23](next-postings/23-xfrm-monitor-nokeys/) xfrm monitor nokeys | 2 | - | tree and tag |
| 8 | [series 7](next-postings/series-7-ip-sr-hmac-secret/) ip sr hmac secret | 3 | - | - |
| 9 | [series 8](next-postings/series-8-ila-fou-parse-error/) ila/fou parse error | 3 | - | - |
| 10 | [28](next-postings/28-ip-netkit-batch/) netkit batch | 2 | Daniel, Nikolay, bpf list | bpf list |
| 11 | [27](next-postings/27-ip-link-afstats-exit/) afstats exit | 2 | - | - |
| 12 | [series 10](next-postings/series-10-xfrm-gre-key-output-mark/) xfrm GRE key, output-mark | 3 | - | - |
| 13 | [series 9](next-postings/series-9-ip-l2tp/) ip l2tp | 4 | - | patch 3 |
| 14 | [series 13](next-postings/series-13-ip-json-single-object/) JSON single object | 4 | - | - |
| 15 | [series 16](next-postings/series-16-tc-filter-block-get-pfcp/) tc block get, pfcp | 3 | Jamal | - |
| 16 | [series 15](next-postings/series-15-tc-action-errors/) tc action errors | 3 | Jamal | - |
| 17 | [series 3](next-postings/series-3-tc-range-checks/) tbf burst, red probability | 2 | Jamal | - |
| 18 | [series 14](next-postings/series-14-tc-filter-pref-handle/) tc filter pref, handle | 3 | Jamal | patch 2 |
| 19 | [24](next-postings/24-lib-unsigned-minus-sign/) get_u* minus sign | 1 | - | after 5 and [kernel 8](kernel-postings/8-netdevsim-devlink-size/) |
| 20 | [series 12](next-postings/series-12-bridge-vid-filter/) bridge vid filter | 3 | Ido, Nikolay, bridge list | patch 1 |
| 21 | [series 11](next-postings/series-11-macsec-link-options/) macsec | 4 | - | patch 1 |
| - | [13](next-postings/13-ip-maddr-name-overflow/) maddr name | 1 | - | hold |
| - | [kernel 2](kernel-postings/2-l2tp-duplicate-session/) l2tp duplicate session, `[RFC PATCH net]` | 2 | net maintainers, James Chapman, Guillaume Nault; selftest also Shuah, kselftest | any time; other maintainers |
| - | [kernel 4](kernel-postings/4-vxlan-fdb-updates/) vxlan source VNI, `[RFC PATCH net-next]`, sent 2026-12-21, closed 2026-12-25 | 2 | net maintainers, Andrew Lunn; selftest also Shuah, kselftest | - |

Patch counts exclude the cover letter; the last patch of each multi-patch draft except series 3 is the optional
testsuite patch.
The sections below are kept as history; this table replaces their send-order lists.

### Bundles (2026-12-13, revised). A applied to iproute2 main 2026-12-15; B sent to iproute2 main 2026-12-15 (cover <20261215200559.1930298-1-dave.seddon.ca@gmail.com>); C, D not sent

**2026-12-15: Stephen takes bug fixes through iproute2 main, not -next. Done the same day:** B, C, D (code and tests)
and A's tests regenerated on iproute2 main `ee771593` as `[PATCH iproute2]`. Code and messages unchanged (only subject
prefix, `index` lines, hunk offsets). All 28 patches apply together with plain `git am`. Tests on main: A 41 fail before
`13e5c15b`, 0 on main; B 53 to 0; C 33 to 0; D 16 to 0. Builds: B 32 warnings, C and D 35 (stock 35). Dry runs OK,
recipients unchanged. The iproute2-next files are in each folder's `old-next/`. Posting 24 also applies to main and
builds (35); it stays iproute2-next (new behaviour). **Nothing sent.**
A's tests: skipped (Dave, 2026-12-15; A applied, nobody asked). B's cover now offers its tests instead of promising
them. B sent 2026-12-15; **C is next.**

### Drafted 2026-12-15: series 17 (the ematch P0 fixes)

**Changed 2026-12-16:** bundle B 1/9 (sent 2026-12-15) is the same change as patch 3 here, so patch 3 is to be
dropped and series 17 becomes two patches (queue row I2).

The three parser bugs from the [ematch write-up](iproute2-tc-ematch-write.md)'s P0 row: W123 (a quoted run past
strbuf's 512 bytes writes past the heap block; ASan WRITE of 513 into 40, and after an escape a malloc abort),
W124 (every quoted token points into the one shared strbuf, so `nbyte("abc" ...) or nbyte("xy" ...)` sends `xyc`),
and W127 (a first word of 8191+ bytes is refused without being consumed and the undo hands it back, looping for
ever: ~2M `match argument too long.` lines in 5 s). Patch 3 is posting 18's guard with the nothing-consumed case
added, so [18](next-postings/18-tc-ematch-last-word/) is superseded and drops out of the queue. Target
`[PATCH iproute2]` on main `ee771593` (fixes go through iproute2, not -next — this also retargets 18). Cc Jamal.
Found by the goip capture port; corpus rows ec-102/103/104, ng-100, ec-105/106/126/144, ng-098/099/101 and
ng-096/097. Verified 2026-12-15: stock and patched ASan tc's, five cases ([verify/](next-postings/series-17-tc-ematch-lexer/verify/)),
checkpatch `--strict` (one deliberate `== NULL` CHECK), `send.sh` dry run. **Unsent.**

### Drafted 2026-12-15: posting 30 (the bridge vni list overflow)

B110 from the [bridge write-up](iproute2-bridge-write.md)'s P0 row: `parse_vni_filter()` appends one
`VXLAN_VNIFILTER_ENTRY` nest per vni, bounds the children by a literal 1024 against the 1048-byte `req`, and ignores
the `addattr` returns — 84-90 vnis go out with empty nests (kernel EINVAL, K47), and at 91 the failed nest returns
one past `req` and `addattr_nest_end` writes 2 bytes past the stack buffer (plain build: `*** stack smashing
detected ***`; ASan: WRITE of size 2 in `addattr_nest_end`; the parse runs before the device lookup, so a
nonexistent device crashes too). Fix: check the returns, bound the children by `reqsize` (lists of 84-88 single
vnis now install instead of erroring), fail with a message. Target `[PATCH iproute2]` on main `ee771593`,
`Fixes: 45cd32f9f7d5` (2022). Cc Roopa, Nikolay. Verified: stock vs fixed ASan runs (four cases, the write is in
`addattr_nest_end` so `lib/` must be instrumented), checkpatch clean, dry run. **Unsent.** The same
`addattr_nest`-returns-the-tail hazard is recorded in tc's `parse_tree` (W151, ng-095 replays exactly — truncation
and EINVAL, no crash demonstrated there); the libnetlink-wide fix stays out of scope.

### Drafted 2026-12-16: series 18 (the flower parse fixes)

The four parser bugs from the [flower write-up](iproute2-tc-flower-write.md)'s P0 rows: W370 (`flower_parse_eth_addr`
ignores `ll_addr_a2n`'s length, so `dst_mac aa` sends `aa` plus five uninitialized stack bytes and `dst_mac 1.2.3.4`
four bytes plus two — `src_mac`/`arp_sha`/`arp_tha` and the `dst`/`src` aliases share the parser), W372 (`/49`-`/64`
build a mask that was not asked for; `/0` and `/65` shift outside the operand's width, x86 turning `/0` into a 32-bit
mask and `/65` into 1 bit), W383-W386 (every enc option parser lets exactly `FLOWER_OPTS_MAX` bytes through before a
`strcpy` that writes one more — the 4096-char geneve option aborts a fortified build, rc 134; the geneve padded mask
checks `strlen` while writing an 8-byte prefix plus the tail from the last `:`; erspan's no-mask `memcpy` runs with a
length taken from a `:` that may be missing, `erspan_opts 1` rc 134, and unbounded, the 5000-char option rc 134) and
W387 (`flower_parse_gtp_opt`'s token can be NULL after a one-field option: `strlen(NULL)`, SIGSEGV rc 139, and
`gtp_opts 1:2:3` silently drops the third field). Fixes: `30eb304ecd1d` (W370), `c2078f8dc48c` (W372), the four parser
commits `93c8d5f72f8c`/`4e578c78fedf`/`28add1373825`/`976dca372e4c` (W383-W386) and `28add1373825` (W387). Target
`[PATCH iproute2]` on main `ee771593`. Cc Jamal. Found by the goip capture port; corpus rows ec-066-069, ec-057-060,
ng-072-074, ec-161/162, ng-070/071, ng-075/076 and ec-165. Verified 2026-12-16: stock and patched ASan tc's, seventeen
cases ([verify/](next-postings/series-18-tc-flower-parse/verify/)) — the 4091-byte geneve and 4095-byte vxlan options
keep stock's kernel answers (ERANGE rc 2 and rc 0), and small valid options still parse. checkpatch `--strict` clean,
`send.sh` dry run. **Unsent.**

### Drafted 2026-12-16: kernel posting 4 (the vxlan fdb update refusals)

**Superseded 2026-12-16** by the critical review: the four-patch draft described here is in `old-v0/`. The
current drafts are queue rows K3a (`net-next` RFC, sent 2026-12-21, 2 patches, the K69 regression) and K3b (`net-next`, 1 patch); the
unicast append is held.

A four-patch `[PATCH net]` series on the net tip `b6a9fa34ce41` (v7.4-rc4), covering three of the four P0 kernel
findings' parts: K63's append-on-unicast (acked, the new remote dropped; `Fixes: 6681712d67ee` 2013), K63's
replace-of-a-nexthop-entry-with-a-remote (acked no-op, the entry keeps its `nhid`; `Fixes: 1274e1cc4226` 2020)
and K69's src_vni on a non-external device (the insert and the lookup key disagree, so the entry is undeletable,
duplicable and hidden by the dump; `Fixes: 3ad7a4b141eb` 2017) — each refused with an extack before anything is
written, plus a `test_vxlan_fdb_update.sh` selftest. The K63 half-apply (a refused replace has already written
state and flags) was drafted too but is **dropped from the branch**: the lore walk found it in flight twice —
bsdhenrymartin's pending v5 of "vxlan: reject adding a remote to a nexthop fdb entry" (2026-10-28) carries the
same rejection move, and 5/8 of alishmery18's vnifilter memcg series (2026-11-14, not applied) fixes the same
bug; neither is in v7.4-rc4 nor the net-next tip `a53bed0517b2`. Nothing in the walk covers the three parts we
kept. Verified with QEMU builds of both trees (stock: the three refusal tests fail exactly as the workbench
rows recorded; patched: 6/6 pass with the extacks), checkpatch `--strict` clean, get_maintainer, lore walk.
**Unsent.** Folder: [kernel-postings/4-vxlan-fdb-updates/](kernel-postings/4-vxlan-fdb-updates/); worktree
`/tmp/jw/kvx` (`vxlan-fdb-fixes`, `6c8a1d77ac30`).

### Drafted 2026-12-16: q3 (the mptcp set-flags question)

**Rewritten 2026-12-16** in the critical review as one question (MP8 only); see queue row K5a and the folder.

MP8 as a question-first item, per the P2 row's "ask the MPTCP maintainers first": `ip mptcp endpoint change id 1
nofullmesh` clears backup as well, because iproute2 maps the `no*` words to no flag (since `2dbc6c90`, 2022) and
sends `FLAGS 0`, while the kernel's set-flags applies the whole `BACKUP|FULLMESH` mask from the request
(`entry->flags = (entry->flags & ~mask) | (local->flags & mask)`) — the uapi has no way to clear one flag alone,
and iproute2 does no read-modify-write. The question asks which side should own the fix. Notably, the kernel
selftests' own `pm_nl_ctl` maps the `no*` words the same way (token accepted, no flag set) and only ever clears
a lone flag, so the both-flags case is untested there. MP9 rides along: `endpoint flush junk` flushes
(`mptcp_addr_flush` ignores its arguments) and an empty `limits set` is acked as a no-op (the kernel rewrites the
current values when neither attribute is present) — should the empty set be refused? Both sides re-read on net
`b6a9fa34ce41`, net-next `a53bed0517b2` and iproute2 main `ee771593`; the mptcp lore walk finds no discussion of
the semantics; the 2026-12-09 workbench rows stand. Cc from the tree's MAINTAINERS (Matthieu Baerts, Mat
Martineau, Geliang Tang, mptcp list) — Dave to confirm. **Unsent.** Folder:
[kernel-postings/q3-mptcp-change-flags/](kernel-postings/q3-mptcp-change-flags/).

The send queue above has 19 postings. To cut the number of threads, the small patches were also grouped by reviewer
into four series. The queue above stays valid until Dave picks one of the two ways.

| Bundle | Folder | Code patches | From | Extra Cc | Tests (stock fails, patched fails) |
|---|---|---|---|---|---|
| A | [bundle-A-ip-small-fixes](next-postings/bundle-A-ip-small-fixes/) | 15 | 5; 25; 27; series 7 (1, 2); series 8 (1, 2); series 10 (1, 2); series 9 (1, 2); series 11 (2, 3); then series 9 (3), series 11 (1) | none | 62, 0 |
| B (sent 2026-12-15) | [bundle-B-tc-small-fixes](next-postings/bundle-B-tc-small-fixes/) | 9 | 18; series 16 (1, 2); series 15 (1, 2); series 3 (1, 2); series 14 (1); then series 14 (2) | Jamal | 53, 0 |
| C | [bundle-C-bridge-small-fixes](next-postings/bundle-C-bridge-small-fixes/) | 3 | 26; series 12 (2); then series 12 (1) | Ido, Nikolay, bridge list | 33, 0 |
| D | [bundle-D-ip-json-show](next-postings/bundle-D-ip-json-show/) | 4 | series 13 (1, 2, 3); patch 4 new 2026-12-28 | **held 2026-12-28** | 22 of 50, 0 |

- Revised after review the same day: the first version's bundle E (the four patches that refuse input accepted
  today) is folded into the end of A, B and C, so each can be dropped alone and no reviewer gets another area's
  patches. A patch 3 now also makes the afstats dump errors exit 1 (was 255). A subjects use `ip: <area>:`. D's
  cover gives `e33f2e99a9b2`. First version: [old-bundles-v1](next-postings/old-bundles-v1/), do not send.
- Code: the four bundles stacked give the source drafts stacked, except those two afstats lines.
- Count: 30 code patches in the bundles, plus 23, 24 and 28 standalone and 13 on hold, make the 34 in the queue.
- Each bundle folder has `tests/`, a second series to send after the fixes land. They are the source test patches
  (unchanged for series 9, 11, 12, 14); each applies on the plain tip.
- Every folder has a dry-run-only `send.sh`, `verify/` logs and a README with the patch-to-draft mapping.
- Before sending C: add the lore link for William Gonzalez's "bridge: tighten VLAN parsing" (2026-08-01) to the
  note in patch 3.
- Suggested order if the bundles are used: A and B first (different reviewers), then C and D. 23, 24, 28 and
  kernel 2 go as in the queue above.

### State on 2026-12-11

iproute2-next moved from `06b62d17` to `4ee530ba` (35 commits). Not yet checked against the mailbox or lore replies.

- **Series 6 (xfrm reply lengths) is merged** (`6dbff5fd`, `872591e6`, `6819f876`, branch `check-reply-len`). One
  slot with Stephen is open again.
- Andrii Tereshchenko's series is merged (lib time/rate/size checks, `ip: fix the encaplimit check`, tc tbf, sfb,
  percent, hfsc, classid). **Posting 17 is closed**: its change is already in the tree (`0098eb33`). **Series 3**:
  patches 1, 6 and 7 no longer apply (tbf limit, hfsc); the other five apply. It needs a rebase and a recheck of
  what is left to fix (**done 2026-12-11**: now 2 patches, see the second batch below). Series 2 v2 overlaps the merged lib checks and needs the same recheck.
- Stephen removed the ipt ematch and the libxtables dependency, and added `83bb5632` (NULL terminate the argv for
  `parse_eopt_argv`). Posting 18 (ematch last word) still applies; reread it against `83bb5632` before sending.
- Postings 5 and 24, series 7 and series 8 still apply on `4ee530ba` (`git am` checked for 7 and 8).
- **[Series 9](next-postings/series-9-ip-l2tp/) drafted and tested, not sent, no review copy mailed**:
  `[PATCH iproute2-next 0/4] ip l2tp: show, add and del corrections` (L2-2 cookie, L2-7 add after a failed tunnel
  add, L2-3 `del tunnel ... session_id`, then an optional testsuite patch). Stock: 12 of 30 rows fail; patched: 0.
  Patch 3 (L2-3) changes a command that exits 0 today; Dave to decide whether it stays.
- Kernel 2 (L2-6): the merged `a75facf4bb3e` (l2tp_session_get() checks the tunnel, 2026-11-04) is a different bug
  and is already in the base the patch was tested on. No overlap.

### Mailbox 2026-12-11 (evening)

- **Series 6 (xfrm)**: David Ahern "applied to iproute2-next", patchwork confirmation received. Closed.
- **Series 2 (lib overflow)**: David Ahern replied on the v1 cover, 2026-12-11: "these no longer apply to
  iproute2-next. please rebase." Checked: `git am` of v2 fails at 1/5 on `4ee530ba`, because Andrii's merged
  commits (`b52a59c6`, `f337ebd5`, `c22bc359`) rewrote the same code. Our 35-row test matrix gives the expected
  result on plain `4ee530ba` ([log](next-postings/series-2-lib-overflow/test-next-4ee530ba.txt)), and the
  `get_size()` copy-out of 2/5 is gone too. **Nothing is left to rebase.** Next step: a short reply asking David to
  drop the series. **Sent 2026-12-11 17:52 PST** with Dave's approval ([text](next-postings/series-2-lib-overflow/reply-to-david-draft.txt)),
  To David, Cc netdev and Stephen, SMTP 250, Message-ID `20261212015216.1492915-1-…`. Series 2 is closed unless David
  disagrees.
- **Posting 22 v3 (bridge fdb)**: no reply since it was sent 2026-12-09. It still applies on `4ee530ba`.
- Stephen sent our `tc: fix double free in class show -g in batch mode` to netdev by mistake on 2026-12-11 and
  withdrew it 14 minutes later ("NVM. Bad git send-email from wrong place in tree"). Nothing to do; it is already in
  main as `a6af1156`.
- Ethtool v2, Andrii's v2 cover: no new mail to us.
- So with Stephen and David only posting 22 v3 is open. Two slots are free.
- Correction to the note above: series 2 v2 does not "need a recheck", it is superseded (see above).

### Drafted 2026-12-11 (second batch)

Four more drafts built ahead, all on iproute2-next `4ee530ba`, no `Fixes:` tag. **None sent, no review copies
mailed.** Each has a README with the checks and the decisions left for Dave.

| Draft | Subject | Stock / patched | For Dave |
|---|---|---|---|
| [25](next-postings/25-vti-link-ifindex/) | `[PATCH iproute2-next 0/2] ip: vti: keep the tunnel's device on change` (u8 read of `IFLA_VTI_LINK`; +2/-2, then an optional test) | 8 of 22 rows fail / 0 | none; the cleanest of the four |
| [series 10](next-postings/series-10-xfrm-gre-key-output-mark/) | `[PATCH iproute2-next 0/3] ip xfrm: GRE key filter and output-mark 0` (X27, X24, then an optional test) | 11 of 29 / 0 | X27 is worse than recorded: `policy deleteall proto gre key K` also deletes policies whose key shares the low 16 bits |
| [series 11](next-postings/series-11-macsec-link-options/) | `[PATCH iproute2-next 0/4] ip: macsec: address, port and replay window` (MS2, MS4, MS3, then an optional test) | 5 of 25 / 0 | patch 1 refuses a command that exits 0 today; patches 2-3 (window of 2^31 and up) are weak |
| [series 3](next-postings/series-3-tc-range-checks/) rebased | `[PATCH iproute2-next 0/2] tc: tbf burst above 4 GiB, red probability 1` (rows 80, 74) | probe: 12 of 28 rows change, sanitizer reports 7 / 0 | cut from 8 patches: 1, 6, 7 covered by Andrii's merged series; 3, 5, 8 held as not real-user cases (kept in `old-v0/`) |

Suggested order once Dave approves sends (two open with Stephen at a time): 5 and 18 as before, then 25, series 7,
series 8, series 10, series 9, series 3 (2/2 first if only one), posting 24, series 11 last. Kernel 2 goes to
other maintainers and can go at any time.

### Mailbox 2026-12-15 (found on lore)

Checked over NNTP during the RT5 duplicate search; the mailbox had moved since 2026-12-11. Everything below is
Dave's own hand-sent mail, recorded here because the queue is the state of record — nothing was sent from the
posting folders.

- **[The 15-patch small-fixes series](https://lore.kernel.org/netdev/20261213230529.2107201-1-dave.seddon.ca@gmail.com/)**,
  sent 2026-12-13 15:05 PST, `[PATCH iproute2-next 00/15] ip: small fixes`, To netdev, Cc David Ahern:
  "Fifteen small corrections to ip… No patch depends on another, so any of them can be dropped. I will send the
  testsuite tests for these as a separate series. With them, 62 rows fail before these patches and none after."
  It carries the fix patches of [5](next-postings/5-lwtunnel-hmac-key-id/) (1/15),
  [25](next-postings/25-vti-link-ifindex/) (2/15), [27](next-postings/27-ip-link-afstats-exit/) (3/15),
  [series 7](next-postings/series-7-ip-sr-hmac-secret/) (4-5/15),
  [series 8](next-postings/series-8-ila-fou-parse-error/) (6-7/15),
  [series 10](next-postings/series-10-xfrm-gre-key-output-mark/) (8-9/15),
  [series 9](next-postings/series-9-ip-l2tp/) (10, 11, 14/15) and
  [series 11](next-postings/series-11-macsec-link-options/) (12, 13, 15/15) — eleven of the drafted fixes; the
  testsuite patches wait for the promised follow-up series. **Reviews so far:** Hangbin Liu 2026-12-13 19:06–19:20 PST —
  `Reviewed-by` on 1/15 and 2/15, `Fixes:` suggestions on 1/15 (`e8493916a8ed`, `8db158b9caac`), 2/15
  (`735793390700`, `2f7fbec2eb0e`) and 3/15 ("Maybe" `837552b445f5`). Stephen 2026-12-14 18:17 PST on the cover:
  "I tend to pull bug fixes through iproute2 tree and leave iproute2-next for new stuff." Stephen 2026-12-14
  18:19 PST on 02/15, answering Hangbin's `Fixes:` suggestion: iproute2 has no maintenance releases, so he has
  "not bothered with Fixes: tags. If present I do keep them as useful additions." **Applied 2026-12-15**, all
  fifteen, to iproute2 `main` by Stephen (patchwork bot 17:00 UTC; on the GitHub mirror's `main` as
  `13e5c15b3bb6`…`d62a4da42249`, checked 2026-12-15). No re-send needed; the Landed table lists the commits, and
  both replies are rules S1 and S3 in [Stephen's rules](#stephens-rules).
- **[tcp_diag: reuse scratch arrays across hash buckets](https://lore.kernel.org/netdev/20261213222031.2060107-1-dave.seddon.ca@gmail.com/)**,
  `[PATCH net-next]`, sent 2026-12-13 14:20 PST (corrected 2026-12-15: this note first named it "net: stop exposing device
  base address"; Gmail's sent copy of that Message-ID is the tcp_diag patch). In review, no replies.
- **Posting 22 v3**: applied to iproute2-next 2026-12-12 by David Ahern (see Landed).
- State now (updated 2026-12-15): the 15-patch series is applied and 22 v3 landed, so the open threads are the
  tcp_diag patch and bundle B (sent 2026-12-15). With the two-at-a-time rule, nothing new goes out until they close — but that has always been Dave's
  call, and the 15-patch series already took the second batch with it.
- Held and unsent, unchanged: [18](next-postings/18-tc-ematch-last-word/), [23](next-postings/23-xfrm-monitor-nokeys/),
  [24](next-postings/24-lib-unsigned-minus-sign/), [29](next-postings/29-read-prop-double-fclose/),
  [series 3](next-postings/series-3-tc-range-checks/), and the testsuite patches of 27 and series 7-11.
- **Later (2026-12-15):** Stephen applied all 15 to iproute2 main; bundle B sent as `[PATCH iproute2]`; 22 v3
  applied to iproute2-next 2026-12-12. See the
  "In review" note and the bundles section.

### Drafted 2026-12-11 (third batch, "next 10")

Ten more built on iproute2-next `4ee530ba`, no `Fixes:` tag, each with a README, `verify/` logs and an optional
testsuite patch last. **None sent, no review copies mailed.** Counts are failing test rows, the same in a user
namespace and as root in QEMU (kernel 7.4-rc5, rebuilt with bridge, tc, vrf, netkit, mptcp, pfcp).

| Draft | Subject | Stock / patched | For Dave |
|---|---|---|---|
| [26](next-postings/26-bridge-mst-show/) (B10, row 31) | `[PATCH iproute2-next 0/2] bridge: mst: show on a bridge with MST off` (+1/-1) | 10 of 17 / 0 | none; every changed case exits 255 today |
| [series 12](next-postings/series-12-bridge-vid-filter/) (B5, B22, rows 33, 38) | `[PATCH iproute2-next 0/3] bridge: show filter VLAN ID and tunnelshow -s` | 23 of 41 / 0 | patch 1 refuses `vid abc`, `5x`, `-1`, 4096 and up (exit 0 today); William Gonzalez's 2026-08-01 "tighten VLAN parsing" covered this and was refused on form; add/del `atoi` paths not touched |
| [27](next-postings/27-ip-link-afstats-exit/) (P4, row 22) | `[PATCH iproute2-next 0/2] ip: link: return the afstats error` (+2/-4) | 5 of 13 / 0 | none |
| [28](next-postings/28-ip-netkit-batch/) (sibling item 6) | `[PATCH iproute2-next 0/2] ip: netkit: more than one device in a batch file` (+2/-2) | 10 of 18 / 0 | worse than recorded: after a line with `peer`, a later line's policy or scrub is set on the peer, rc 0; MAINTAINERS lists the bpf list for netkit, draft Ccs netdev, Daniel, Nikolay only |
| [series 13](next-postings/series-13-ip-json-single-object/) (MV1, TM1, RN1) | `[PATCH iproute2-next 0/4] ip: print JSON for show of one vrf, tcp_metrics or netconf entry` | 16 of 38 / 0 | text under `-j` becomes JSON; no keys renamed; tcp_metrics test needs `nc` |
| [series 14](next-postings/series-14-tc-filter-pref-handle/) (L40, F5, rows 47, 48; replaces 19 and 20) | `[PATCH iproute2-next 0/3] tc: filter: pref above 65535 in show, handle not a number` | 26 of 53 / 0 | patch 2 refuses `handle 1junk`, `foo`, empty, 2^32 and up, and `-1` (0xffffffff today); patch 1 is safe alone |
| [series 15](next-postings/series-15-tc-action-errors/) (AC8, AC33, row 65) | `[PATCH iproute2-next 0/3] tc: actions: two error message corrections` | 11 of 19 / 0 | no exit status changes; patch 2 is message-only and weaker; AC9 left out |
| [23](next-postings/23-xfrm-monitor-nokeys/) refreshed (X12) | `[PATCH iproute2-next 0/2] ip xfrm: monitor: hide keys with nokeys` (+6/-2) | 10 of 16 / 0 | leaks keys to a real user, so `Fixes: a6af9f2e6195` and main are defensible; drafted for next with no tag; optional Cc Benedict Wong, Steffen Klassert |
| [series 16](next-postings/series-16-tc-filter-block-get-pfcp/) (FL22, FL2, row 66) | `[PATCH iproute2-next 0/3] tc: get on a block, and the pfcp seid in JSON` | 16 of 29 / 0 | patch 2 also changes the default mask in JSON to the 64-bit value; new side finding, not patched: `pfcp_opts 1:` installs seid ffffffffffffffff, rc 0 |
| [13](next-postings/13-ip-maddr-name-overflow/) refreshed (P6) | `[PATCH iproute2-next] ip: maddr: bound the device name read from /proc/net/igmp` (+1/-1) | 0 of 15 / 0 | **recommend hold**: nothing visible (the stray NUL lands on a zero byte, sanitizers silent, the reader only runs on kernels before v7.3); Yuyang Huang has a pending v2 on the same file |

Dropped while choosing: mptcp `limits junk` (row 25) is already refused on `4ee530ba`; `limits show` with set
arguments (row 24) is left as weak. Suggested order within this batch: 26, 23, 28, 27, series 13, series 16,
series 15, series 14 (1/3 alone if wanted), series 12; 13 held.

### Send order, reconsidered (2026-12-10)

Three postings are open with Stephen (series 2 v2, 22 v3, series 6), one over the two-at-a-time rule. Nothing new
goes to iproute2 until one of them closes. Each send still needs Dave's approval.

1. Unchanged: [5](next-postings/5-lwtunnel-hmac-key-id/) seg6 hmac and [18](next-postings/18-tc-ematch-last-word/)
   tc ematch go first when a slot opens. Both are verified and reviewed.
2. New, **drafted and tested 2026-12-10, not sent, no review copies mailed yet**:
   [series 7](next-postings/series-7-ip-sr-hmac-secret/) `ip sr` hmac secret length (SR1, SR2; 2 fixes plus an optional testsuite patch 3/3; probe
   stock 6 of 12 fail, patched 0) and [series 8](next-postings/series-8-ila-fou-parse-error/) ila/fou stop after a
   parse error (IL3, FO6; 2 fixes plus an optional testsuite patch 3/3; stock 14 of 20 fail, patched 0). Both iproute2-next, no `Fixes:` tag. **L2-2** is
   now [series 9](next-postings/series-9-ip-l2tp/) (2026-12-11).
3. Then the old item 3: xfrm X12 `monitor nokeys`, vti link u8, posting 24. The vti link u8 is now [posting 25](next-postings/25-vti-link-ifindex/) (drafted 2026-12-11).
4. Kernel, separate maintainers, so it does not add to Stephen's queue: **L2-6** is **drafted and tested
   2026-12-10, not sent** ([kernel 2](kernel-postings/2-l2tp-duplicate-session/), `[PATCH net 0/2]`: fix with
   `Fixes: d18d3f0a24fc`, then an optional selftest patch, 18 cases, 9 fail before and 0 after; existing `l2tp.sh` passes 16 of 16 before and after); **RT5** is **drafted and tested 2026-12-14, not sent**
   ([kernel 3](kernel-postings/3-ntable-queue-len-bound/): the policy maximum and a selftest on net-next
   `933099928a74`; stock fails the wrap case, patched 3/3). MU2 and IL4 change accepted
   input and start as questions, not patches — **question drafts ready 2026-12-15, held**
   ([q1](kernel-postings/q1-ipmr-rule-selectors/), [q2](kernel-postings/q2-ila-empty-add/); both verified on the current
   net/net-next tips, no duplicate on lore; the `Cc:` lines are MAINTAINERS placeholders for Dave). The K25 work is reworked for net-next and verified (see above).
5. Before any draft: lore search for a duplicate, `git blame` for the tag decision, and the usual verify pass.

### Send order (2026-12-08)

Small fixes a user would notice, two open at a time; crafted-message crashes wait. Each send needs the user's approval.

1. Series 2 v2 (iproute2-next) and [22](next-postings/22-bridge-fdb-flush-ifindex/) (B115, also iproute2-next, no Fixes tag): **both sent 2026-12-08**, in review. Mailbox checked 2026-12-09: series 2 v2 has no reply; 22 got one review comment from Nikolay (declaration order) and **v2 was sent 2026-12-09 10:29 PST**; Stephen asked for the range check in the `ifN` parser and **v3 (0/2) was sent 2026-12-09 16:42 PST**. Series 6 (xfrm, sent 2026-12-08 19:37 PST) has no reply.
2. [18](next-postings/18-tc-ematch-last-word/) tc ematch and [5](next-postings/5-lwtunnel-hmac-key-id/) seg6 hmac: **ready 2026-12-08, not sent**; both rebased to iproute2-next, no `Fixes:` tag, review copies mailed to Dave. Hold until series 2 v2 or 22 gets an answer (two open at a time). Posting 5 keeps `hmac 0` valid (it means no HMAC by design; Dave, 2026-12-08) and only refuses values that do not parse. Possible follow-up, not drafted: an ip-route(8) line saying key id 0 means no HMAC.
3. xfrm X12 `monitor nokeys` (not drafted), vti link read as u8 (not drafted), [24](next-postings/24-lib-unsigned-minus-sign/) `get_u*()` minus sign (drafted; after posting 5). Posting 17 (encaplimit) is **held**: same diff as Andrii Tereshchenko's 4/9 of 2026-12-04, see action items.

### Action items

- **Overlap with another contributor's series (found 2026-12-08):** Andrii Tereshchenko posted
  `[PATCH iproute2-next v2 0/9] refuse out-of-range parsed values` on 2026-12-04 (lore
  `3c88d843-f74b-4982-88c6-2bcf648348e6@mid.andrii.net`), base `06b62d17`, no replies yet, not applied.
  It overlaps our unsent queue: 4/9 is the same diff as **posting 17** (encaplimit); 5/9 covers **series 3 1/8**
  (tbf limit); 8/9 covers **series 3 6/8 and 7/8** (hfsc zero rate, 32-bit umax multiply). Not covered: series 3
  2/8-5/8 and 8/8, posting 21, series 4. To do: do not send posting 17; hold series 3 until that series is
  applied or dropped, then rebase what is left.
  Tested 2026-12-08: his series applied to next fixes every case our posting 17 and series 3 1/8, 6/8, 7/8
  probes cover ([results](next-postings/review-tereshchenko-v2/)). Option: reply with `Tested-by` on his 4/9, 5/9
  and 8/9; needs Dave's approval, not sent.
  2026-12-09: a friendly prose reply to his cover letter is drafted
  ([reply-cover.eml](next-postings/review-tereshchenko-v2/reply-cover.eml)): thanks, 4/9, 5/9 and 8/9 tested and
  look correct, the other six not tested, we drop our copies. Review copy mailed to Dave; **not sent**.
- **FDB flush fail-open follow-up (review, 2026-12-09):** after posting 22 v3, a separate series for the other
  ways `bridge fdb flush` can flush more than asked: an invalid or wrapped VLAN value drops the selector (B116);
  `help permanent` swallows `permanent` and sends the request (B117); `vni 0`, `src_vni 0`, `port 0` and `nhid 0`
  flush every matching VXLAN entry because the kernel reads 0 as "no filter" (K60 was closed as intended kernel
  behaviour, so this would be an iproute2 refusal or a new kernel discussion). Wanted: tests that show every
  refused command leaves all entries in place. B116/B117 are drafted in
  [kernel-postings/next-3](kernel-postings/next-3/2-fdb-flush-safety/); not sent. Keep v3 as it is.
- **`get_u*()` accept a minus sign (found 2026-12-08, with posting 5; B105):** drafted as
  [posting 24](next-postings/24-lib-unsigned-minus-sign/), iproute2-next, no `Fixes:` tag; review copy mailed to
  Dave 2026-12-08, not sent. The five helpers refuse a `-`. Table test: stock fails 8 of 43 rows (64-bit) and 10
  (32-bit), patched 0. Real case: bridge `mcast_membership_interval -1` sends 2^64-1. No duplicate on lore. A
  behaviour change in every caller; send after posting 5.
- **byacc and ematch (found 2026-12-08):** tc built with `YACC=byacc` refuses any ematch followed by another word
  (`classid`, `action`) with `Parse error: syntax error`, stock and patched. Not written up; see posting 18 README.
- **Bounce on posting 22 (2026-12-08):** Dave saw a bounce after the FDB send; the address is not recorded and the notice
  was not found in the mailbox. We used `bridge@lists.linux.dev` (kernel `MAINTAINERS`); iproute2's `MAINTAINERS` still
  lists `bridge@lists.linux-foundation.org`. To do: confirm which address bounced, then reply on the thread
  (Message-ID `20261209010023.629652-1-…`) and, if the iproute2 entry is stale, offer a one-line `MAINTAINERS` patch.
  A draft note is in the 2026-12-08 session; not sent.

## Detailed iproute2 queue (legacy row numbers)

Severity is better than discovery order. Discovery order is an accident of the goip port.
Maintainers triage on impact, and crashes or memory-safety fixes are the easiest to accept
without trusting our assessment. Within a tier, send the patches that are already drafted
first, and keep one maintainer's queue moving at a time.

Effort: **XS** = a small draft patch exists in [next-postings/](next-postings/) and applies to `main`,
with a recorded stock-vs-patched reproduction; all need final pre-send checks. **S** = 1-5 lines, but the patch, the `Fixes:` blame and one repro
still need writing. **M** = needs a design or compatibility decision. **L** = feature-sized.

### Tier 1: crash, memory safety, or a silently wrong install (rc 0)

| # | Finding | Effect | Size | Effort | To / Cc |
|---|---|---|---|---|---|
| 1 | rt_names R1: `id > size` → `>=` | writes one slot past a 256-entry global table | +1/-1 | XS ([1](next-postings/1-rt-names-id-bounds/)) | Stephen, David |
| 2 | lwt #1: seg6local `flavors next-csid` at end of argv | SIGSEGV (`strcmp(NULL)`) | +2/-2 | XS ([2](next-postings/2-lwtunnel-next-csid/)) | Stephen, David |
| 3 | xfrm deleteall 1/3: copy only the mark payload | reads 4 bytes past `XFRMA_MARK` | +2/-2 | XS ([3](next-postings/3-xfrm-mark-payload/)) | Stephen, David |
| 4 | lwt #2: `encap xfrm` loop missing `else break` | `table 100 metric 7` silently dropped, route lands in main | +2 | XS ([4](next-postings/4-lwtunnel-xfrm-encap-break/)) | Stephen, David |
| 5 | lwt #3: `hmac` `get_u32` unchecked | HMAC protection silently omitted | +4/-2 | XS ([5](next-postings/5-lwtunnel-hmac-key-id/); sent 2026-12-13 as 1/15 of the small-fixes series, applied to main 2026-12-15) | Stephen, David |
| 6 | lwt #4: `strlcpy` into `segbuf` unchecked | last segment silently truncated | +6/-3 | XS ([6](next-postings/6-lwtunnel-segs-too-long/)) | Stephen, David |
| 7 | xfrm deleteall 2/3: bound the request by the buffer (state, then policy) | buffer overrun with many SAs/policies | +8/-6, +7/-1 | **superseded 2026-11-30** by Stephen's "ip xfrm: fix buffer overrun in deleteall" ([7](next-postings/7-xfrm-deleteall-buffer-bounds/), [7b](next-postings/7b-xfrm-deleteall-policy-bounds/)) | Stephen, David |
| 8 | xfrm deleteall 3/3: zero requests | sends uninitialised bytes | +2 | XS ([8](next-postings/8-xfrm-deleteall-zero-requests/), regenerated and re-tested on `d7e038f9` 2026-12-02; applies alone; ready, unsent) | Stephen, David |
| 9 | tipc #1: `-j link get broadcast` | SIGSEGV on a default node | +1/-1 | XS ([9](next-postings/9-tipc-link-get-broadcast-json/)) | + Jon Maloy |
| 10 | tipc #2: `tipc -h node get identity` | SIGSEGV (NULL help) | +6/-6 | XS ([10](next-postings/10-tipc-node-get-help-null/)) | + Jon Maloy |
| 11 | nexthop: `parse_nh_group_stats_rta` | heap overflow from an untrusted `ip monitor file` | +4/-1 | XS ([11](next-postings/11-nexthop-group-stats-overflow/)) | Stephen, David |
| 12 | lwt: `print_rpl_srh` | over-read from an untrusted `ip monitor file` | +5 | XS ([12](next-postings/12-lwtunnel-print-rpl-srh/)) | Stephen, David |
| 13 | P6: `ip maddr` `sscanf` into `m.name` | 1-byte stack overflow on a 15-char name | +1/-1 | XS ([13](next-postings/13-ip-maddr-name-overflow/)) | Stephen, David |
| 14 | tipc #3: `parse_attrs` unbounded `tb[type]` | stack write when the kernel is newer than the binary | ~2 | S | + Jon Maloy; **fixed by Stephen 2026-12-22, `4f2fe018`** |
| 15 | bridge B18-B20: NULL reads in the vlan option printers | SIGSEGV on a reply missing one attribute (latent) | 1-2 each | S | + Ido, Nikolay |
| 16 | bridge B8, B9, B23, B27: attributes cast or copied with no length check | over-read past a short attribute (latent) | ~2 each | S | + Ido, Nikolay |
| 42 | tc Q36: `tc -g class show` follows `right_node` into freed children | heap use-after-free on any nested class tree; stray `\|` in the graph | +1 | XS ([14](next-postings/14-tc-class-graph-use-after-free/); now [series 5](next-postings/series-5-tc-class-graph/README.md), sent 2026-12-06) | + Jamal |
| 43 | tc Q34: `-g` nodes freed but left on the static list | double free, abort (rc 134) on the second `class show` in a batch | +1 | XS ([15](next-postings/15-tc-class-graph-batch-double-free/); now [series 5](next-postings/series-5-tc-class-graph/README.md), sent 2026-12-06) | + Jamal |
| 44 | tuntap T23: `read_prop` closes its file twice | double `fclose`, glibc abort, on a non-numeric sysfs value | +1/-1 | XS ([16](next-postings/16-lib-read-prop-double-fclose/); now [29](next-postings/29-read-prop-double-fclose/), re-drafted and verified 2026-12-14) | Stephen, David |
| 45 | tunnel T20: `get_u8(...) < -1` never fires for `encaplimit` | tunnel created with an uninitialized byte as its limit, rc 0 | +2/-2 | XS ([17](next-postings/17-ip6tunnel-encaplimit-check/)) | Stephen, David |
| 46 | tc Q8, Q16, Q27, Q35, L5, F12, F2, L28: attributes cast, copied or indexed with no length check | over-read (F2: one slot past a `malloc`; Q16: stack bytes printed) from a crafted dump or `tc monitor file` (latent) | ~2 each | S | + Jamal |
| 57 | tc W22: netem `duplicate P C` never marks `TCA_NETEM_CORR` present | the correlation is silently not sent, rc 0 | +1 | XS ([W22](next-postings/tc-write/W22-netem-duplicate-correlation/)) | + Jamal |
| 58 | tc W1: `help` in `qdisc add` / `class add` prints usage and carries on | the qdisc or class is installed anyway, rc 0 | +2 | XS ([W01](next-postings/tc-write/W01-help-still-installs/)) | + Jamal |
| 59 | tc W21: sfq `avpkt 0` | SIGFPE (rc 136) | +1/-1 | XS ([W21](next-postings/tc-write/W21-sfq-avpkt-zero-sigfpe/)) | + Jamal |
| 60 | tc W13: `stab tsize 1` with mtu >= 2^31 | tc never returns | +4/-2 | S ([W13](next-postings/tc-write/W13-stab-tsize-1-never-ends/)) | + Jamal |
| 61 | tc W11: `get_rate64()` has no overflow test | `tbf rate nan` installs `rate 0bit`; `inf` reads as 0 | +3 | XS ([W11](next-postings/tc-write/W11-get-rate64-overflow/)) | + Jamal |
| 62 | tc Q53, Q68, AC55, FL11, FL12: printers write past a fixed array (mqprio rates, gred `infos[]`, ct label `out[]`, flower enc_opts and ct_label) | stack or heap write, shown under ASan; needs a crafted message or `tc monitor file` (the kernel does not send it) | +4 to +6 each | XS-S ([Q53](next-postings/tc-sched/Q53-mqprio-rate-array-overflow/), [Q68](next-postings/tc-aqm/Q68-gred-vq-dp-out-of-bounds/), [AC55](next-postings/tc-action/AC55-ct-label-stack-overflow/), [FL11](next-postings/tc-flower/FL11-enc-opts-mask-unchecked/), [FL12](next-postings/tc-flower/FL12-ct-label-mask-unchecked/)) | + Jamal |
| 63 | tc Q67, Q71, Q78, Q47, AC5, AC11, AC20, AC45, AC46, AC47, AC54, FL10, FL14: NULL reads, an endless loop (Q71), a JSON-writer abort (Q47) | SIGSEGV, hang or abort on a crafted message (latent) | 1-10 each | XS-S (see [index](next-postings/INDEX.md)) | + Jamal |
| 64 | tc Q54, Q69, Q77, AC17, AC21, AC40, AC63, FL13: attribute payloads read with no length check | stale or stack bytes printed from a crafted message (latent); iproute2 seldom checks these, so they may be declined | 1-20 each | S (see [index](next-postings/INDEX.md)) | + Jamal |

Rows 42-46 were added 2026-11-24 from the three new write-ups. They are numbered after Tier 2
so the earlier row numbers, which the posting READMEs cite, stay put.

### Tier 2: wrong values, errors reported as success, refused valid input

The first three are the same class as the accepted bond fix: a u16 read as a u8.

| # | Finding | Effect | Effort | Cc |
|---|---|---|---|---|
| 17 | mptcp #3: family read as u8 | big-endian: endpoints print as AF_UNSPEC | S (1 line) | Matthieu, mptcp@ |
| 18 | vdpa #2: `QUEUE_INDEX` read as u16 | wrong index ≥ 2¹⁶ | S (1 line) | Parav |
| 19 | P14: protodown reason read as u8 (+ wrong table check) | wrong reason | S (~4) | Stephen, David |
| 20 | devlink #1: u64 resource fields via `print_uint` | truncated to 32 bits | S (3) | Jiri |
| 21 | vdpa #1: queue type derived from absent `MAX_VQP` | rx/ctrl mislabelled on every 1-QP device | S-M | Parav |
| 22 | P4: `ip link afstats` exits 0 on error | scripts see success | **drafted 2026-12-11, [27](next-postings/27-ip-link-afstats-exit/)** | Stephen, David |
| 23 | tipc #9: callback errors print "Success", rc 0 | scripts see success | **closed 2026-12-29**: fixed by Stephen, `e8f157f2` (v7.4.0), exits non-zero with `EPROTO` | + Jon Maloy |
| 24 | mptcp #2: `limits show` accepts set args | a mistyped set silently becomes a read | S | Matthieu |
| 25 | mptcp #4: `limits <junk>` falls into monitor | runs the monitor | **closed 2026-12-11**: refused on `4ee530ba` | Matthieu |
| 26 | lwt follow-ups 5-8 (get_addr64 uninit, hdrlen u8 wrap, seg6 mode required, end-of-argv step-back) | uninit bytes / bare EINVAL / valid command refused | XS ([followup/](iproute2-lwtunnel/followup/)) | Stephen, David |
| 27 | R2: rt_dsfield loaded only on a miss | same DSCP printed as `0` and as `default` | S-M | Stephen, David |
| 28 | P13: rdma driver stats narrowed to int | wrong JSON numbers | S (3) | Leon |
| 29 | tipc #6: `1 << i` for i ≥ 31 | wrong up/down for members ≥ 31, UB | S (1); parked 2026-12-29: needs a monitor domain above 31 members, roughly 1000 nodes | + Jon Maloy |
| 30 | tipc #4, #5, #13: unchecked attrs, scope index, divide by zero | latent NULL deref / OOB / SIGFPE | S each; wait, like I11: needs a crafted kernel reply | + Jon Maloy |
| 31 | bridge B10: `mst show` stops at the first port without `IFLA_AF_SPEC` | with MST off (the default) the whole dump aborts, rc 255 | **drafted 2026-12-11, [26](next-postings/26-bridge-mst-show/)** | Ido, Nikolay |
| 32 | bridge B1: a port named `master` cannot be filtered | `dev master master br0` is rc 0 and empty; other orders rc 255 | S (~2) | Ido, Nikolay |
| 33 | bridge B5: `vid` parsed with `atoi` | `vid abc` = no filter; `vid 0 vid 5` escapes duparg | **drafted 2026-12-11, [series 12](next-postings/series-12-bridge-vid-filter/) 1/3** | Ido, Nikolay |
| 34 | bridge B24: `dev if999` taken as ifindex 999 | header only, rc 0 | S-M (shared `lib/ll_map.c`) | Stephen, David |
| 35 | bridge B16: unexpected messages reported and skipped | rc 0 | S (~2) | Ido, Nikolay |
| 36 | bridge B4: `mst show` exits 255 where siblings exit 1 | same failure, different status per object | S (1) | Ido, Nikolay |
| 37 | bridge B2: unknown words in the show commands ignored | a mistyped filter shows everything, rc 0 | S (~4) | Ido, Nikolay |
| 38 | bridge B22: `-s vlan tunnelshow` prints VLAN statistics | the stats table, not tunnels | **drafted 2026-12-11, [series 12](next-postings/series-12-bridge-vid-filter/) 2/3** | Ido, Nikolay |
| 39 | bridge B7: `master` filter passes a link with no `IFLA_MASTER` | lists a device not in the bridge (latent, self mode) | S (~2) | Ido, Nikolay |
| 40 | bridge B12: `mtu` printed through `print_int` | MTU > INT_MAX negative in JSON (latent) | S (1) | Ido, Nikolay |
| 41 | bridge B15: tunnel info without an ID prints tunnel 0 | wrong id (latent) | S (~2) | Ido, Nikolay |
| 47 | **drafted, posting 19; rebased 2026-12-11 as [series 14](next-postings/series-14-tc-filter-pref-handle/).** tc L40: `filter show pref 70000` has no range check | asks for pref 4464 | S (~2) | Jamal |
| 48 | **F5 drafted, posting 20; rebased 2026-12-11 as [series 14](next-postings/series-14-tc-filter-pref-handle/); F6 not drafted.** tc F5, F6: filter handles parsed with no end check | `1junk` is 1, `foo` is 0, `800.0:1zz` is `800::1` | S each | Jamal |
| 49 | tc Q29, Q30, Q29f, Q31: statics never reset across batch lines | a filter from one line applies to the next; `-nm` names not loaded | S-M | Jamal |
| 50 | **drafted, posting 18.** tc F25: `parse_ematch` undoes the look-ahead unconditionally | an ematch that ends the command is read twice: `What is "cmp(...)"?` | S | Jamal |
| 51 | tc Q7, Q11, F10, F11, Q14, Q15, F24: u32/u64 values through narrower prints | negative or truncated numbers | S each | Jamal |
| 52 | tc Q9: `print_bool(ecn)` tests the pointer | netem prints `ecn` when the attribute is 0 | S (1) | Jamal |
| 53 | tunnel T12: `mode ip6ip6` lists vti6 devices and the reverse | wrong tunnels listed | S | Stephen, David |
| 54 | tunnel T2: a printed tunnel with no stats under `-s` ends the dump | "Dump terminated", rc 1 | S | Stephen, David |
| 55 | tunnel T19 remainder, T5, T6, T10: name-prefix and `mode` heuristics pick the path | an ip6gre tunnel printed as IPv4; `key` and `mode` filters refused or ignored | M | Stephen, David |
| 56 | tunnel T25, T13, T8: `tos 0x10/junk`, `tuntap show` arguments, a 16th isatap router | input or data silently dropped | S each | Stephen, David |
| 65 | **drafted.** tc AC6, AC8, AC9, AC33, AC38: `bad action` exits 0; a failed get adds `Command "action" is unknown`; a bare get exits 0; police rate+avrate fails silently; a get past MAX_MSG is sent truncated, rc 0 | errors reported as success, or wrongly | XS-S | Jamal |
| 66 | **drafted.** tc FL22, FL2, FL1: block `get` demands a parent it then overwrites; pfcp seid cut to 32 bits in JSON; gtp_opts missing from JSON | valid input refused; wrong or missing JSON value | XS-S | Jamal |
| 67 | **drafted.** tc Q55, Q59, Q62, Q70, Q73, Q75, AC60: signed/unsigned and width slips (taprio txtime-delay and base-time, etf delta, gred bytes above 4 GiB, sfb rehash wrap, cake blue_timer, gate) | wrong numbers | XS-S | Jamal |
| 68 | **drafted.** tc W10, W18: `get_time()` wraps above 4294 s (`target 5000s` installs 705s); htb `debug zz` accepted | wrong value installed; both fixes reject input accepted today | S | Jamal |
| 69 | **drafted.** MO5: `rtnl_listen()` 16 KiB buffer | `tc monitor` (and `ip monitor`) exit on a larger event: "Truncated message", rc 2 | S (+9/-21, changes every monitor's receive path) | Stephen, David |
| 70 | **drafted.** MO10 + MO10a: tc monitor never refreshes link names; `ll_map` keeps the old name on a rename | `tc monitor` and `ip monitor` print the old device name | S each; MO10 needs MO10a | Stephen, David |
| 71 | **drafted.** MO16, MO13, MO2, MO3, W14, W25, W3: batch `monitor file` on a missing file exits; message typos; orphan timestamps; silent stab and netem `.dist` failures | wrong exit or missing/odd messages | XS-S | Jamal |
| 72 | **not drafted, needs a decision.** FL3 (`classid 1:ffe0` reads back as `hw_tc 0`), MO4 (`-j monitor` prints text), MO6/MO7 (`added`/`replaced` words), W2 (`handle` with ingress), AC2/AC36 (`total acts`), AC7 (list skips a word), FL21 | each has a README with the options; several fixes would break tdc selftest patterns | M | Jamal |
| 73 | tc `q_tbf.c:211`: latency scaled to a u32 limit with no range check (float-to-int inventory; investigated 2026-12-02, [follow-ups](next-postings/float-to-int-followups/README.md)) | `tbf rate 100gbit burst 10k latency 1s` installs `limit 3910075648b`, shown `lat 313ms`, rc 0 (plain build); wraps once rate x latency reaches 4 GiB (34.4 Gbit/s for 1 s) | **closed 2026-12-11**: covered by Andrii Tereshchenko's merged tbf change (old [series 3](next-postings/series-3-tc-range-checks/README.md) 1/8 dropped) | + Jamal |
| 74 | tc `probability` in red, gred, choke, sfq: **duplicate of W43** (already drafted, saturates at 1). Gap found 2026-12-02: with `min == max`, red (run) and gred (reading) pass a negative or NaN probability to the conversion ([follow-ups](next-postings/float-to-int-followups/README.md)) | stock: `red ... probability 1` installs 0.624995, `1.25` installs 0.25; with W43: 1. Gap: `red ... min 30k max 30k ... probability -0.25` installs 0.75, also with W43 | **rebased 2026-12-11, [series 3](next-postings/series-3-tc-range-checks/README.md) 2/2 (W43)**, not sent; the gap patch (old 5/8) is held | + Jamal |
| 75 | tc `q_hfsc.c:387` and `:396`: **duplicates of W40, W38, W39** (already drafted). Confirmed 2026-12-02 that the three together clear every hfsc case tried ([follow-ups](next-postings/float-to-int-followups/README.md)) | stock: `hfsc sc rate 0bit` SIGFPE; `umax 10kb dmax 100ms rate 1mbit` installs `d 86.8ms` (should be 18.1ms); `umax 5000b dmax 1us` installs `m1 5640Mbit` | old [series 3](next-postings/series-3-tc-range-checks/README.md) 6/8, 7/8 **closed 2026-12-11** (covered by Andrii's merged hfsc change); 8/8 held | + Jamal |
| 76 | ip `iplink_can.c` `sample-point` (3 sites): `get_float()` result times 1000 cast with no range check | run on `vcan` 2026-12-02: sanitizer reports for `5e6`, `-1`, `nan`, `1e30`; the kernel refuses out-of-range values, `nan` converts to an in-range value; effect on a real CAN device not seen ([follow-ups](next-postings/float-to-int-followups/README.md)) | **drafted 2026-12-03, [series 4](next-postings/series-4-float-min-max/README.md) 2/2**, not sent | Stephen, David, CAN maintainers |
| 77 | remaining float-to-int sites: **triaged 2026-12-02, no bug**: htb/tbf size prints, `tc_core.c` (4), netem, sfb, dualpi2; `misc/arpd.c` and `tc/emp_ematch.l` hold no floating point ([follow-ups](next-postings/float-to-int-followups/README.md), "Closed") | none | closed | |
| 78 | tc `q_tbf.c:332`: text `lat` goes through `sprint_time(__u32)`, JSON through `print_u64` ([follow-ups](next-postings/float-to-int-followups/README.md)) | `tbf rate 1kbit burst 10k limit 1mb` prints `lat 4.01e+03s`; JSON has 8306688000 us (8307 s) | old [series 3](next-postings/series-3-tc-range-checks/README.md) 3/8, **held 2026-12-11** (not a real-user case) | + Jamal |
| 79 | tc `tc_red.c:82`, `:90`: `1<<clog` and `i<<clog` are int shifts with clog up to 31 ([follow-ups](next-postings/float-to-int-followups/README.md)) | `red limit 100k min 10k max 30k avpkt 1000 burst 20 bandwidth 1kbit`: sanitizer reports both, and a negative double stored in a `__u8`; needs about 1 kbit or less | **drafted 2026-12-03, [21](next-postings/21-tc-red-idle-damping-shifts/README.md)**, not sent | + Jamal |
| 80 | tc `q_tbf.c:220`: burst ticks computed from the 32-bit rate, which is clamped at 34.4 Gbit/s and above (htb uses `rate64`) ([follow-ups](next-postings/float-to-int-followups/README.md)) | `tbf rate 100gbit burst 5gb limit 10k` shows `burst 15625000800b`; only for a burst of 4 GiB or more | **rebased 2026-12-11, [series 3](next-postings/series-3-tc-range-checks/README.md) 1/2**, iproute2-next, no `Fixes:`, not sent | + Jamal |
| 81 | lib `get_float_min_max()` lets NaN through (`res < min \|\| res > max` is false for NaN); only other caller is `tc/q_dualpi2.c:128` (found 2026-12-03 while drafting row 76) | `tc qdisc add dev lo root dualpi2 alpha nan`: undefined conversion, kernel answers `integer out of range` instead of tc's `Illegal "alpha"` | **drafted 2026-12-03, [series 4](next-postings/series-4-float-min-max/README.md) 1/2**, not sent | Stephen, David, Chia-Yu Chang |
| 82 | tc `q_sfb.c:153`, `:157`: `rehash_interval * 1000` and `warmup_time * 1000` are u32 milliseconds multiplied before `sprint_time()` (found 2026-12-03 by the sibling search for row 78) | `tc qdisc add dev lo root sfb rehash 5000000` shows `rehash 705s` | **duplicate of Q73 (row 67)**, closed 2026-12-06: [existing draft](next-postings/tc-aqm/Q73-sfb-rehash-db-wrap/README.md) fixes all four lines and applies to d7e038f9; not sent | + Jamal |

### Tier 3: JSON keys, formats, cosmetics (batch per tool, lowest priority)

- **Duplicate or empty keys:** P1 ioam `""` keys, P2 tc route `"name"` ×2, P3 fq `"throttled"` ×2. S each (M for P2, which renames a key).
- **Keys with stray spaces:** P7 fq, P8 CAN XL, P9/vdpa #3. S, one patch per tool.
- **Other print bugs:** P5 bpf headroom keyword, P11 ioam unclosed `[`, vdpa #5, #7, mptcp #7, devlink #2 (latent). S each.
- **P10:** 43 `print_*` width mismatches. Don't send as one patch. Fold each one in when touching that file.
- **Hardening and features:** P12 geneve options stride, vdpa #4 (help text), #6 (MIN_VQ_SIZE not shown), #8 (sprintf), fou #1 (add `remcsum-nopartial`, M), fou #2-3, mptcp #5-6.
- **tipc JSON:** #7 and #15 are S-M. #8 (`-j` across bearer/media/node/socket) is L: a conversion, not a fix. Ask Jon Maloy first. #10-12 are S. #14 (typos) is [posting 33](next-postings/33-tipc-usage-texts/) since 2026-12-29. JSON is held.
- **bridge:** B13 (`"state"`/`"hwmode"` string or number under one key), B25 (`"vid"` key under `-s`, `"vlan"` elsewhere), B26 (`"flags": []` on compressed ranges), B21 (`vlan global` rejects prefixes), B3 (typos "Dump ternminated", "Cannon send"), B6 (headers printed before the dump), B11 (message without `\n`). S each.
- **tc JSON and text (new 2026-11-24):** bare `fprintf` inside `-j` (Q12, Q22, Q28, L1, L46, F1); duplicate or path-dependent keys (Q3-Q5, Q17-Q21, L2, L3, F18, F19); `-p` u32 output (L4, F4, F13); exit codes and message text (Q24-Q26, F7-F9, F15, F16, F22, F23, L41, L47, F14, F20, F21, L22, Q13, Q33). One patch per file; ask Jamal before the JSON key changes.
- **tunnel/tuntap JSON and text (new 2026-11-24):** T1, T7, T9 (JSON), T3, T4, T11, T14, T24 (messages), T15-T17, T22 (`tuntap show -d`). S each.
- **Kernel:** tc-filter K1-K4, tc-qdisc K1, tunnel K1-K2 are notes only.
- **Kernel:** tipc #16 puts `TIPC_NLA_PROP_PRIO` twice; bridge K1 (the bridge names itself as its own master), K2 (`tunnel_info` on an absent VLAN: bare EINVAL). Send to net-next, Cc the tool's maintainers.

- **tc, drafted 2026-11-27 (format and JSON):** error-message fixes W15, W19, W20, W23; `-o` newlines AC26, AC39, AC42, AC61, Q48, Q79; missing JSON keys Q37, Q38, AC14, AC22, AC59; spacing and prefixes Q40, Q66, AC31, AC51, AC65, AC68, MO9; usage MO1, Q63; blank lines Q42, Q50, Q58, Q86. About 45 findings have no patch because the change is taste or would break readers (JSON key names and types, double spaces that tdc matches). See the [index](next-postings/INDEX.md).

### Suggested first sends (2026-11-27)

**Series 1 built (2026-11-27, unsent):** W22, W21, AC6, W11 and W1 as
[`next-postings/series-1-tc-small-fixes/`](next-postings/series-1-tc-small-fixes/)
(`[PATCH iproute2 0/5] tc: five small fixes`), messages rewritten to lead with
the code change. The kernel matchall patch was regenerated on the `net` tip the
same way. Review copies of both went to Dave only; nothing went to netdev.

**Sent 2026-11-27:** posting 3 v2, a two-patch series (fix + removal of the
`(void *)` cast Stephen asked about). Series 1 and the kernel pair (now fix +
tdc selftest) are held until the user says to send.

**State 2026-11-28 (late):** three series held and ready, each reviewed three
times and by mail to Dave only: `next-postings/series-1-tc-small-fixes/` (4),
`next-postings/series-2-lib-overflow/` (2, now also rejects NaN),
`kernel-postings/1-cls-matchall-notify/` (3). The kernel series was run through
`tdc.py` in QEMU at the `net` tip `28a371228d4e`: stock fails only the two new
tests (`e3c7`, `b9d4`), patched passes all of `matchall.json` (26) and
`cgroup.json` (57). Not run: a successful hardware offload. `origin/main` is
still `35033e47`; both iproute2 series apply. No new replies on the list.

**2026-11-28 (night), fourth review:** lib 1/2 tested after the conversion (as
`get_rate()` does), which on AArch64 lets `2^64` through as `UINT64_MAX`. It
now checks `isnan(bps) || bps >= (double)ULLONG_MAX` before converting; run on
x86 stock vs patched and with `-fsanitize=float-cast-overflow`. Open decision:
`get_size64()` has the same test-after-conversion (AArch64 only, shown in a
harness, not through tc); add it as 3/3 or leave as a follow-up. All three
series still held.

**2026-11-29:** decided: `get_size64()` added. Series 2 is now three patches
(rate, size, time), `[PATCH iproute2 0/3] lib: reject rates, sizes and times
that overflow or are NaN`. Held.

**SENT 2026-11-29 15:21 PST** to netdev (Cc Stephen Hemminger, David Ahern, Jamal Hadi Salim): `[PATCH iproute2 0/4] tc: four small fixes`, cover Message-ID `20261129232116.3399352-1-…`, on `origin/main` `35033e47`. Awaiting review. Still held and ready: lib series 2 (3 patches)
and the kernel matchall/cgroup series (3 patches). Open with Stephen: 2, 2b, 4,
3 v2, and now this series.

Small, obvious, with a command anyone can run, and no change to normal output. In order:

1. [W22](next-postings/tc-write/W22-netem-duplicate-correlation/) netem duplicate correlation never sent (+1).
2. [W21](next-postings/tc-write/W21-sfq-avpkt-zero-sigfpe/) sfq `avpkt 0` SIGFPE (+1/-1).
3. [W01](next-postings/tc-write/W01-help-still-installs/) `help` still installs (+2).
4. [AC06](next-postings/tc-action/AC06-bad-action-exits-0/) `bad action` exits 0 (+2).
5. [W11](next-postings/tc-write/W11-get-rate64-overflow/) `rate nan` accepted (+3).
6. [FL22](next-postings/tc-flower/FL22-block-get-wants-parent/) block `get` refused (+1/-1); [FL02](next-postings/tc-flower/FL02-pfcp-seid-truncated-in-json/) pfcp seid truncated in JSON (+1/-1).
7. [Q55](next-postings/tc-sched/Q55-taprio-txtime-delay-signed/) and [Q59](next-postings/tc-sched/Q59-taprio-s64-times-unsigned-json/) taprio signedness (+2/-2, +7/-7).
8. [AC08](next-postings/tc-action/AC08-failed-get-unknown-command/), [AC33](next-postings/tc-action/AC33-police-rate-avrate-no-message/), [AC51](next-postings/tc-action/AC51-ife-type-upper-case-prefix/) (a regression: `0XED3E`).
9. The four one-line message fixes W15, W19, W20, W23, as one short series.

Second wave, crashes on crafted input with ASan evidence (reviewers must take the trigger on trust, or use the
record generators): Q53, Q68, Q71, Q67, AC55, AC5 + AC11, AC20, AC45, AC47, AC54, FL13, Q47.

Leave for last, or ask first: anything marked *discuss* in the index, MO5 (touches every monitor) and the
length-check patches in row 64.

### Sibling check (2026-11-28)

Stephen replied on 3 v2 2/2 that he "widened it" to the other casts in the
tree. Every drafted patch (about 135) was then checked against `origin/main`
`35033e47` for the same bug at other sites; roll-up and all follow-ups in
[next-postings/SIBLINGS.md](next-postings/SIBLINGS.md). Rule from now on: grep
the tree for the pattern before any send (also in "How to post").

- **Held series, regenerated, review copies mailed to Dave only:**
  [series 1](next-postings/series-1-tc-small-fixes/) is now 4 tc patches (the
  `help` fix also covers the three `show` paths);
  [series 2](next-postings/series-2-lib-overflow/) is new, 2 lib patches
  (`get_rate64` plus `get_time`, `get_time64`, `get_time_rtt`);
  the [kernel series](kernel-postings/1-cls-matchall-notify/) is now 3 patches
  (`cls_cgroup` has the matchall bug too; QEMU-confirmed).
- **Widened drafts (18):** MO01, W03, W10, W15, Q74, FL10, AC04, AC08, AC10,
  AC21, AC37, AC70, Q40, Q42, Q55, Q62, posting 12, and FL22 (message only).
- **Sent postings:** 2 and 3 v2 1/2 have no siblings; 2b and 4 have follow-ups
  only. Nothing to resend.
- **New findings worth a draft first** (Tier 1 shape, none drafted):
  1. `ip route flush` stack overflow with a ~225-nexthop route (`ip/iproute.c:806`; ASan WRITE of 3648; sibling of 7/7b).
  2. `ip link change ... type vti` rebinds the tunnel to the wrong device when the link ifindex is above 255 (`ip/link_vti.c:104`, `link_vti6.c:106`; ran).
  3. `ip/ipioam6.c:92, 122` and `ip/ipseg6.c:71`: reply payload copied into fixed stack arrays unbounded (by reading; two agents reported it).
  4. `ip/iproute_lwtunnel.c:617-678`: geneve/vxlan/erspan option reads (P12); SEGV on crafted input (ran).
  5. tc acts on a truncated device name (`dev dummy0123456789xyz` configures `dummy0123456789`, rc 0; 10 sites).
  6. `ip/iplink_netkit.c:51`: second netkit line in an `ip -batch` file fails.
- **Overlaps created by widening** (each patch still applies alone): W20 is
  inside W15; Q41 and Q42 after Q40; Q76 after Q74; AC04/AC21/AC37 with their
  neighbours; posting 7 needs regenerating on Stephen's cast patch.

### Series candidates (per Hangbin Liu's advice: dependent patches go together)

| Series | Patches | Why together |
|---|---|---|
| seg6local | posting 2, 2b | 2b applies on top of 2 |
| xfrm deleteall | postings 3, 7, 7b, 8 | 7 and 7b need 3; 8 needs both |
| tipc | postings 9, 10 (main); 33, 34 (next) | same tool, Jon Maloy |
| gred print | Q67, Q68, Q69, Q70, Q71, Q72, Q88 | one function; each applies alone, together they need rebasing (Q69 + Q70: 8-byte check) |
| mqprio print | Q53, Q54 (mqprio half), Q65, Q49, Q48 | same mode/shaper lines |
| cake print | Q75 + Q76; Q77 + Q79; Q78; Q82 | shared `if`/`else` blocks |
| ets print | Q47 **or** Q64 | Q64 rewrites the walk and supersedes Q47 |
| tc actions core | AC3, AC4, AC5, AC11 | textual conflicts in `print_action()` / flush |
| action PARMS checks | AC17, AC21 (conflicts with AC27) | same pattern across kinds |
| pedit / gate `-o` | AC39 + AC42; AC59 + AC61 | same function |
| flower enc_opts | FL11, then FL10 | FL10 is unsafe without FL11 |
| tc monitor | MO10a, then MO10; MO2, MO12 | MO10 needs MO10a; MO2/MO10/MO12 all edit the top of `accept_tcmsg()` |

### Kernel (2026-11-27)

No kernel note is a memory-safety bug. All are wrong or inconsistent netlink output, or validation, on tc,
bridge and tipc paths that need `CAP_NET_ADMIN`; the one doubtful case (sched K27, `multiq_tune` writes into the
request attribute) checks the length first. **No report to security@kernel.org is needed**; these are ordinary
netdev patches. Ranked:

| # | Note | What | State |
|---|---|---|---|
| 1 | monitor K23: `mall_change()` returns `head` (always NULL) in `*arg` | every matchall add is announced with handle 0 and no options, since 2017 | **landed** in net-next 2026-12-06, `951a67a0612e`: [kernel-postings/1-cls-matchall-notify](kernel-postings/1-cls-matchall-notify/) |
| 2 | [K18](kernel-act-get-skips-hw-stats.md): an action get skips the hw-stats refresh | `TCA_ACT_USED_HW_STATS` (and offloaded counters) depend on an earlier dump | two possible fixes; cannot test offload here. Ask Jamal first |
| 3 | action K8: a get of more than 32 actions | answered with 32, no error or extack | not drafted |
| 4 | filter K2: `cls_cgroup_get()` always returns NULL | a cgroup filter can never be got (ENOENT) | not drafted |
| 5 | tipc #16: `TIPC_NLA_PROP_PRIO` put twice in `__tipc_nl_add_link` | duplicate attribute, perhaps meant as MTU | not drafted; ask Jon Maloy |
| 6 | filter K4 (em_meta stores 8 bytes, tc reads 4), sched K31 (EINVAL where EOPNOTSUPP fits), action K13 (ftp helper family dumped as 0), bridge K2/K3 | wrong value or errno | notes |
| - | the rest (flower K1-K5, action K1-K7, K9-K17, monitor K19-K22, sched K24-K30, aqm K32-K43, write K44-K45, bridge K1, K4-K9, tunnel K1-K2) | behaviour tc depends on, not bugs | notes only |

### What each drafted fix from 2026-11-24 changes

All seven are unsent, apply to `origin/main` `5d131225`, and pass `checkpatch.pl --no-tree` apart
from the out-of-tree `Fixes:`-id diagnostic (the `Assisted-by` trailer was removed on 2026-11-24).

| Posting | Subject | Change | Evidence (stock → patched) | Follow-ups it leaves |
|---|---|---|---|---|
| [14](next-postings/14-tc-class-graph-use-after-free/) | tc: fix use-after-free in class show -g | `graph_cls_show()` clears the parent's `right_node` after its children are printed and freed. +1 | ASan heap-use-after-free in `graph_indent` on an htb 1:1 → 1:2 → 1:3 tree → clean, no stray `\|` | none |
| [15](next-postings/15-tc-class-graph-batch-double-free/) | tc: fix double free on a second class show -g in a batch | `hlist_del()` each node before `free()`. +1 | two-line `tc -g -batch`: glibc abort, rc 134 → both graphs, rc 0; clean under ASan with 14 | classes whose parent is absent stay on `cls_list` between lines |
| [16](next-postings/16-lib-read-prop-double-fclose/) | lib: fix double fclose in read_prop | the early `fclose()` moves to the success path, so each path closes once. +1/-1 | `ip tuntap show` with a non-numeric sysfs `owner` (bind mount): double free, rc 134 → two error lines | T24: missing newline, stale `errno`. **Superseded 2026-12-14 by [29](next-postings/29-read-prop-double-fclose/)** |
| [17](next-postings/17-ip6tunnel-encaplimit-check/) | ip6tunnel: reject an invalid encaplimit | `get_u8(...) < -1` → `get_u8(...)` in `ip6tunnel.c` and `link_ip6tnl.c`. +2/-2 | `ip link add ... type ip6tnl ... encaplimit 300`: rc 0, limit 254 from the stack → `invalid ELIM`, rc 255 | none |
| [18](next-postings/18-tc-ematch-last-word/) | tc: ematch: fix parse error when the match ends the command | `parse_ematch()` undoes the parser's look-ahead only when the parser stopped on a token (`ematch_char > 0`). +5/-2 | `basic match 'cmp(u8 at 0 eq 1)'` as the last words: `What is "cmp(u8 at 0 eq 1)"?`, rc 1 → filter added; a trailing `classid`, `action` or unknown word behaves as before | not built with byacc |
| [19](next-postings/19-tc-filter-show-pref-range/) | tc: filter: reject a pref above 65535 in show | `tc_filter_list()` gets the `prio > 0xFFFF` test that add, del and get have. +1/-1 | `filter show ... pref 70000`: lists pref 4464, rc 0 → `invalid preference`, rc 255 | Q29f: the `filter_*` statics that stick across batch lines |
| [20](next-postings/20-tc-filter-handle-check/) | tc: reject an invalid handle for basic, cgroup and matchall | `strtol()` with a `LONG_MIN`/`LONG_MAX` test → `get_u32()`, as the other classifiers do. +3/-13 | `handle foo`, `1junk`, `4294967297`: filter added with handle 0x1 → `Illegal handle`, rc 1; `0x10` still works | F6: u32's `get_u32_handle`; a negative handle is now rejected |

### ethtool (separate tree, Michal Kubecek)

1. Ping v2 (above).
2. net-next selftest accepting the plural names ([2-selftest](ethtool/2-selftest/)). XS. It must land before 3.
3. coalesce names ([3-coalesce-names](ethtool/3-coalesce-names/)). XS.
4. Tests ([4-tests](ethtool/4-tests/)): send only if asked.

## How to post

Stephen's own rules, with their dates and threads, are in [Stephen's rules](#stephens-rules); where this list and
that table disagree, the table is newer.

- **Call it a fix only if a user can see the bug (2026-12-08, Stephen on series 2).** "fix" in the subject, a `Fixes:` tag
  and the `iproute2` tree need a symptom a real user would hit with a normal build. Analyzer- or sanitizer-only findings,
  no-behaviour-change cleanups and absurd inputs (NaN, 2^64) go to `iproute2-next` with no `Fixes:` tag.

- **Before any send, search the whole tree for the same pattern** and fix every site in that patch, or say why not (Stephen had to widen 3 v2 2/2, 2026-11-28).

**2026-11-24, Stephen's feedback:** no `Assisted-by:` or other LLM line in any patch (the kernel
dropped the tag in `1e035297ffda`); removed from all unsent drafts. Posting 3 needs a v2 that drops
the `(void *)` casts. Nothing is to be posted until the user says so.
The user replied on the posting 3 thread (2026-11-24 evening) asking whether Stephen prefers a v2 or a
follow-up that removes the cast, and saying the LLM lines will be dropped. Waiting for his answer.
A second note followed at 19:07 PST ([text](next-postings/3-xfrm-mark-payload/reply-2026-11-24-stephen-context.txt)): the Go port and nlmon captures as the source of the findings, "a few dozen more", an offer to share the pcaps, and a question: single patches a few at a time, or short series per area? **Two questions are now open with Stephen: v2 or follow-up for the cast, and singles or series.** Hold the queue until he answers.


**2026-11-27:** posting 1 was applied (`22f67c8b`). Hangbin Liu (on 2b): post a patch together with the unapplied
patch it depends on, as a series. So when sending resumes: 2 + 2b go as one series if resent, and the xfrm
chain 3 → 7/7b → 8 goes as one series. Stephen has not yet answered the two open questions. Nothing new from
Michal Kubecek on ethtool v2.

These rules come from the replies so far.

- **One fix per posting.** Show the bug, the command and the diff, and let the maintainer judge
  severity. Start with postings 1 and 2, then send another when a slot opens. Apply code
  dependencies first (3 → 7 → 8). Keep detailed test evidence locally; below `---`, include
  only the shortest useful result.
- **At most two postings open with Stephen at a time.** He applied each of ours within 1-8
  days, and he does it in batches.
- **No tests unless asked.** Stephen called the bond test's comment "AI generated. Wordy,
  awkward phrasing and unnecessary". Comments in code: none, or one short line.
- **Check the `Fixes:` tag with `git blame` on the root-cause line, not on a caller.**
  Stephen's AI review rejected `6ef87f9c` for rta_addattr_l. If the bug predates git
  (`aba5acdf`, 2004), leave the tag out.
- **Verify every claim below the `---`.** The same review caught a wrong "addattr_l has the
  same gap" note. If in doubt, leave it out.
- **Always Cc the maintainers** (David Ahern isn't subscribed to netdev), plus the
  sub-tool maintainer from `MAINTAINERS` (tipc Jon Maloy, vdpa Parav Pandit, devlink Jiri
  Pirko, mptcp Matthieu Baerts + mptcp@lists.linux.dev, rdma Leon Romanovsky, tc Jamal Hadi Salim, bridge Ido Schimmel + Nikolay Aleksandrov + bridge@lists.linux.dev).
- **Replies must be plain text.** netdev rejected the Gmail HTML reply on the rta_addattr_l
  thread. Send patches with `git send-email`, not Gmail MCP drafts.
- **A new version goes in a new thread**, with `v2` in the subject. No
  `Assisted-by:` or other LLM line (see the 2026-11-24 note above).
- **Run `scripts/checkpatch.pl --no-tree` (kernel tree) on every patch before sending.** Only
  the unknown-`Fixes:`-id message is expected.
- **Rebase onto `origin/main` before sending, and read the patch.** Stephen is landing
  scanner-driven fixes quickly (ss, libnetlink, lib/utils), so a bug may be fixed between drafting
  and sending.

## Static analysis and verification (NixOS, `flake.nix`)

Rule since 2026-12-02: before a series is called ready, run the analysers on stock and on patched and compare.
The host is NixOS, so no tool is installed by hand: one-off tools come from `nix shell nixpkgs#<pkg> -c <cmd>`,
and the repeatable analysis is in [`flake.nix`](flake.nix) in this folder, with nixpkgs pinned in `flake.lock`
(`2786a2a7`, the host revision: clang 21.1.8, gcc 16.2.0, cppcheck 2.22.0), so a re-run uses the same tool versions.

The flake is untracked, so use the `path:` form (a plain `.#` only sees files known to git). From this folder:

```sh
T=/path/to/iproute2-worktree                      # one for origin/main, one with the patches
nix run path:.#build -- $T                        # gcc build under bear: compile_commands.json, va-gcc.log
nix run path:.#static -- $T out-stock [FILE...]   # default files: lib/utils.c lib/utils_math.c ip/iproute.c
nix run path:.#static -- $T-patched out-patched [FILE...]
nix run path:.#compare -- out-stock out-patched   # per tool: fixed / new; rc 1 if the patch adds a finding
nix run path:.#float-to-int -- $T                 # every float-to-integer conversion, file:line
nix develop path:.                                # shell with all the tools
```

| App | Tools |
|---|---|
| `static` | clang-tidy (`bugprone-*`, `cert-*`, `clang-analyzer-*`), cppcheck, `gcc -fanalyzer`, clang conversion/uninitialized/dangling warnings with `-fexperimental-lifetime-safety`, Clang static analyzer with alpha conversion and bounds checkers |
| `float-to-int` | clang-query over the compile database |

Checked 2026-12-02: on the series-2 trees the flake gives output identical to the recorded run
(clang-tidy 86 → 84, cppcheck 6 → 6, gcc 5 → 5, clang 388 → 386, 0 new; 54 float-to-int sites), and `build`
works on a fresh `origin/main` worktree.

Limits: findings are compared with line numbers removed, so the same message moving within a file does not count.
`static` passes iproute2's top-level include paths and defines, not each directory's own flags. Not in the flake yet
(scripts with this machine's paths in `next-postings/series-2-lib-overflow/verify/`): the model comparison,
MemorySanitizer, the arm64/qemu run and libFuzzer.

## Caveat: line numbers in the 2026-11-11+ write-ups

Those docs cite `a3c19931` as "the local checkout". That commit is the tip of **our**
`lwt-encap-fixes` branch, not upstream, so `ip/iproute_lwtunnel.c` line numbers there include our
nine lwtunnel patches. Re-derive line numbers on `origin/main` when drafting.
The bridge write-up (2026-11-22) cites `87cb3f41`, upstream, so its line numbers
are upstream's.

As of today: lwt 0001-0004 and xfrm deleteall 0001-0003 (in order) apply cleanly to `87cb3f41`.
Every finding listed as unsent above is still present on `main`.

**SENT 2026-11-29 16:42 PST** to netdev and linux-kselftest (Cc the TC, networking and kselftest maintainers and the `Fixes:` authors): `[PATCH net 0/3] net/sched: fix the add notification of matchall and cgroup`, cover Message-ID `20261130004241.4025907-1-…`, applied and checkpatch-clean on the `net` tip `fad0d57b12f6`. Willem de Bruijn (NETWORKING maintainer per `get_maintainer.pl` at that tip) was added to Cc just before sending. Awaiting review.
Still held and ready: lib series 2 (3 patches) only.

**2026-11-30:** `origin/main` is `3f4b36e5`. Applied: the tc series, all four (`59ea0e03` netem, `8685b44b` avpkt, `c4d6334c` actions, `3f4b36e5` usage), and Stephen's widened cast removal (`65af2682`, replaces 3 v2 2/2). Posting 3 v2 1/2 (mark payload) is not on `main` yet but is in Stephen's tree: he posted "[PATCH iproute2] ip xfrm: fix buffer overrun in deleteall" on top of it, fixing the state and policy bounds in one patch. That **supersedes our drafts 7 and 7b** (do not send them). We rebuilt his patch exactly and tested it under ASan/UBSan (137-600 states, marked states, policies with mark and `if_id`: all deleted, no ASan report); the user replied on his thread. Draft 8 (zero the requests) is still needed and must be regenerated on top of his patch once it lands. Still held: lib series 2 (3 patches).

**2026-12-02:** `origin/main` is `d7e038f9`. **Stephen rewrote `main`** (he added his Signed-off-by), so the 2026-11-30 hashes changed: tc series `59ea0e03`→`ed23de5b`, `8685b44b`→`afc6b131`, `c4d6334c`→`55c024f3`, `3f4b36e5`→`d7ea8edf` (same diffs). Newly applied 2026-12-01 (patchwork-bot mails): posting 2 `20955538`, posting 4 `0cb93905`, posting 2b `e7a9ce92` (all three identical to what we sent, by patch-id), posting 3 v2 1/2 `3e872bcd` (same change; the subject lost its last word, "deleteall"), and Stephen's deleteall overrun patch `21de35a1` (identical to what he mailed and we tested). His other additions: `65af2682` (cast removal) and `2785659e` "xfrm: report unknown object instead of usage". **Nothing of ours is left in review on iproute2.** Draft 8 was regenerated on `d7e038f9` and re-tested (valgrind: stock reports uninitialised bytes in `sendto()` for state and policy deleteall, patched reports none; ASan run of 137-600 states and 200 policies clean; checkpatch clean); it now applies alone. Lib series 2 (3 patches) still applies with `git am`; drafts 5, 6, 9-20 and the tc-* drafts still apply, except the five that landed as the tc series (AC06, W01, W21, W22, W58). Kernel series: no review replies yet (sent 2026-11-29). Nothing sent today.

**2026-12-02 (later):** lib series 2 reworked into **four** patches after going back over the review feedback: 1/4 says why the `(double)` cast is there; 2/4 now also covers `get_rate()` (same convert-then-test code); 3/4 has a shorter message; 4/4 is new (`ip route` `rtt`/`rttvar` wrap when scaled). Tested stock vs patched under the float-cast sanitizer (12 reports to 0), clang-clean, checkpatch clean, applies to `d7e038f9`. Review copy mailed to Dave only. Held, unsent. See [series-2-lib-overflow](next-postings/series-2-lib-overflow/).

**2026-12-02 (evening):** an external review of lib series 2 was applied; it is now **five** patches: new 2/5 (`get_size()` no longer copies the size out when `get_size64()` fails), `get_time()` keeps truncating at `UINT_MAX + .5`, messages state the 2^64 / 2^63 rounding behind the `>=` tests, and the folder has asserting tests (`boundary-test.c`, `test-matrix.sh`) and a README that leads with the current state. Stock vs patched re-run, clang and checkpatch clean, applies to `d7e038f9`. Review copy (6 mails) sent to Dave only. Held, unsent. See [series-2-lib-overflow](next-postings/series-2-lib-overflow/).

2026-12-02 (night): second pasted review of lib series 2 applied, messages only (no code change): 2/5 and 4/5 reworded, cover letter subject lost the `lib:` prefix and says how it was tested. `floor()` in `get_time()` was rejected: `lib/utils.c` is linked without `-lm`. Open with the user: Cc older `Fixes:` authors (Eric Dumazet, Odin Ugedal; not Dave Taht, who died in 2025). Review copy mailed to the user. Still held.

2026-12-02 (late night): third pasted review of lib series 2 applied (Jay Vosburgh on cover Cc, 4/5 says why not `floor()`, 2/5 cites the analyzer; Eric Dumazet and Odin Ugedal on Cc by the user; Dave Taht left off, deceased). No code change. New verification pass in `next-postings/series-2-lib-overflow/verify/`: static analysers stock vs patched (no new finding; Clang analyzer confirms 2/5), model comparison on 29094 inputs on x86-64 and arm64/qemu, MemorySanitizer, libFuzzer. A clang-query inventory of all 54 float-to-integer conversions found three new tc findings, undrafted: `tc/q_tbf.c:211` (`tbf ... latency 4000s`), `tc/q_red.c:174` and the same line in gred/choke/sfq (`probability 1` gives 2^32; `probability 2` accepted), `tc/q_hfsc.c:387` (`umax 4000mb dmax 1us`). Review copy mailed to the user. Still held.

2026-12-02 22:40 PST: **SENT 2026-12-02 22:40 PST** to netdev (Cc Stephen Hemminger, David Ahern, Jamal Hadi Salim, Eric Dumazet, Odin Ugedal, Jay Vosburgh) with the user's approval: `[PATCH iproute2 0/5] reject rates, sizes and times that overflow or are NaN`, cover Message-ID `20261203064014.2272012-1-…`, on `origin/main` `d7e038f9`. All six accepted (250). Still held: draft 8.

2026-12-02 (night): rows 73-77 investigated (sanitizer and plain builds, stock and with W38/W39/W40/W43 applied). Rows 74 and 75 turned out to be already drafted in `tc-write/`; row 73 is new; rows 78-80 added; row 77 closed. Write-up and probe scripts: [next-postings/float-to-int-followups/README.md](next-postings/float-to-int-followups/README.md). Nothing drafted or sent.

2026-12-03: follow-up rows drafted and verified, nothing sent: series 3 (8 patches, rows 73, 74, 75, 78, 80), posting 21 (row 79), series 4 (2 patches, rows 76, 81). Rows 81 and 82 are new. The flake `static` app no longer runs the clang analyzer checker `security.insecureAPI.DeprecatedOrUnsafeBufferHandling` (it flags every `fprintf`), so its `clang` counts are lower than the ones recorded for lib series 2.

2026-12-06: the kernel matchall/cgroup series was **applied to net-next** by Willem de Bruijn (`951a67a0612e`, `8dff40e7d68d`, `714c569c7d23`; same diffs as sent, by patch-id). We posted it for `net`; it went to net-next, so it is due in the next merge window. No list review before it was applied. iproute2 `origin/main` is still `d7e038f9`; lib series 2 has no reply. Postings 5, 6, 8-17 (not 7, 7b) and 21 were checked and still apply. Nothing sent.

2026-12-06 (later): postings 14 and 15 rebuilt as [series 5](next-postings/series-5-tc-class-graph/README.md) (2 patches), re-tested on `d7e038f9`. Not sent.

2026-12-06 21:15 PST: **SENT 2026-12-06 21:15 PST** to netdev (Cc Stephen Hemminger, David Ahern, Jamal Hadi Salim, Willem de Bruijn) with the user's approval: `[PATCH iproute2 0/2] tc: fix two memory errors in class show -g`, cover Message-ID `20261207051503.1679950-1-…`, on `origin/main` `d7e038f9`. All three accepted (250). Still held: draft 8, series 3, series 4, posting 21. The ethtool v2 ping is drafted, not sent.


**Sent and landed:** every posting's thread, lore link, landed commits and review outcome is on the
[email log](email-log.md), checked against lore 2026-12-10.