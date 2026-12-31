# next-postings: the queue

Twenty-two postings (1-20 plus 2b and 7b), one fix each, in [summary.md](../summary.md)'s Tier 1 order
(rows 1-13). Rows 14-16 (tipc #3, bridge B18-B20, bridge B8/B9/B23/B27, all
latent) and Tier 2/3 stay unplanned. All 14 are drafted as of 2026-11-23, each with a recorded
stock-vs-patched reproduction.

| # | Directory | Tier row | Fix | Effort | Gated on |
|---|---|---|---|---|---|
| 1 | [1-rt-names-id-bounds](1-rt-names-id-bounds/) | 1 | rt_names `id > size` → `>=` | XS | **landed 2026-11-27** `22f67c8b` |
| 2 | [2-lwtunnel-next-csid](2-lwtunnel-next-csid/) | 2 | seg6local next-csid argv over-read | XS | **landed 2026-12-01** `20955538` |
| 2b | [2b-lwtunnel-flavors-any-order](2b-lwtunnel-flavors-any-order/) | - | flavors `lblen`/`nflen` in either order (reviewer's suggestion) | XS | 2 applied |
| 3 | [3-xfrm-mark-payload](3-xfrm-mark-payload/) | 3 | xfrm deleteall mark payload | XS | **landed 2026-12-01** `3e872bcd` + Stephen's `65af2682` |
| 4 | [4-lwtunnel-xfrm-encap-break](4-lwtunnel-xfrm-encap-break/) | 4 | `encap xfrm` missing `else break` | XS | **landed 2026-12-01** `0cb93905` |
| 5 | [5-lwtunnel-hmac-key-id](5-lwtunnel-hmac-key-id/) | 5 | hmac `get_u32` unchecked | XS | **sent 2026-12-13** as 1/15 of the small-fixes series (in review; Reviewed-by Hangbin) |
| 6 | [6-lwtunnel-segs-too-long](6-lwtunnel-segs-too-long/) | 6 | segs `strlcpy` truncation | XS | - (applies alone) |
| 7 | [7-xfrm-deleteall-buffer-bounds](7-xfrm-deleteall-buffer-bounds/) | 7 | state deleteall request bounds | XS | superseded by Stephen's patch (2026-11-30); do not send |
| 7b | [7b-xfrm-deleteall-policy-bounds](7b-xfrm-deleteall-policy-bounds/) | 7 | policy deleteall request bounds | XS | superseded by Stephen's patch (2026-11-30); do not send |
| 8 | [8-xfrm-deleteall-zero-requests](8-xfrm-deleteall-zero-requests/) | 8 | zero delete requests | XS | closed 2026-12-27: Stephen's `43326109` on main is the same change; do not send |
| 9 | [9-tipc-link-get-broadcast-json](9-tipc-link-get-broadcast-json/) | 9 | `tipc -j link get broadcast` SIGSEGV | XS | reviewed 2026-12-27, ASan run 2026-12-29, unsent |
| 10 | [10-tipc-node-get-help-null](10-tipc-node-get-help-null/) | 10 | `tipc -h node get identity` SIGSEGV | XS | reviewed 2026-12-27, ASan run 2026-12-29, unsent |
| 11 | [11-nexthop-group-stats-overflow](11-nexthop-group-stats-overflow/) | 11 | `parse_nh_group_stats_rta` heap overflow | XS | - |
| 12 | [12-lwtunnel-print-rpl-srh](12-lwtunnel-print-rpl-srh/) | 12 | `print_rpl_srh` over-read | XS | - |
| 13 | [13-ip-maddr-name-overflow](13-ip-maddr-name-overflow/) | 13 | `ip maddr` `sscanf` overflow | XS | - |
| 14 | [14-tc-class-graph-use-after-free](14-tc-class-graph-use-after-free/) | 42 | `tc -g class show` use-after-free | XS | **landed 2026-12-08** in series 5 (`7a8b650408e8`) |
| 15 | [15-tc-class-graph-batch-double-free](15-tc-class-graph-batch-double-free/) | 43 | `tc -g -batch` double free | XS | **landed 2026-12-08** in series 5 (`a6af1156c9ae`) |
| 16 | [16-lib-read-prop-double-fclose](16-lib-read-prop-double-fclose/) | 44 | `read_prop` double `fclose` | XS | superseded by [29](29-read-prop-double-fclose/) (the same fix, re-drafted and verified 2026-12-14); do not send |
| 17 | [17-ip6tunnel-encaplimit-check](17-ip6tunnel-encaplimit-check/) | 45 | invalid `encaplimit` accepted | XS | - |
| 18 | [18-tc-ematch-last-word](18-tc-ematch-last-word/) | 50 | ematch as the last word is rejected | XS | applied to main 2026-12-21 as bundle B 1/9 (`84a2db24c326`); closed |
| 19 | [19-tc-filter-show-pref-range](19-tc-filter-show-pref-range/) | 47 | `filter show pref 70000` shows pref 4464 | XS | - |
| 20 | [20-tc-filter-handle-check](20-tc-filter-handle-check/) | 48 | basic/cgroup/matchall accept `handle foo` | XS | - |
| 30 | [30-bridge-vni-list-overflow](30-bridge-vni-list-overflow/) | B110 | a list of 91 vnis aborts `bridge`; 84-90 install the first 83 and report an error | S | reworked 2026-12-17 on main `fee3e27e` (return checks only), an RFC with no `Fixes:`, unsent, held behind Stephen's 07/17 |
| 31 | [31-genl-ctrl-ops-array](31-genl-ctrl-ops-array/) | new 2026-12-28 | `genl ctrl`: the operations table is one element short; only an ASan build shows it | XS | drafted 2026-12-28 for iproute2-next, not called a fix, unsent |
| 32 | [32-bridge-fdb-flush-help](32-bridge-fdb-flush-help/) | new 2026-12-29 (B117, from the held [fdb flush series](../kernel-postings/next-3/2-fdb-flush-safety/)) | the word `help` in three `bridge vlan` commands drops the option after it | XS | drafted 2026-12-29 for iproute2 main as an RFC; cut to 1 patch the same day (the fdb flush half is in Stephen's unapplied 2026-08-07 series), unsent |
| 33 | [33-tipc-usage-texts](33-tipc-usage-texts/) | new 2026-12-29 (tipc #14) | usage of `tipc link monitor` names commands that do not exist; other typos | XS | drafted 2026-12-29 for iproute2-next, not called a fix, unsent |
| 34 | [34-tipc-is-name-bound](34-tipc-is-name-bound/) | new 2026-12-29 | `tipc node get identity` without an identity reads one byte below an array; only an ASan build shows it | XS | drafted 2026-12-29 for iproute2-next, not called a fix, unsent |
| 22 | [22-bridge-fdb-flush-ifindex](22-bridge-fdb-flush-ifindex/) | B115 | `fdb flush brport` hits the wrong ports above ifindex 32767 | XS | **sent 2026-12-08** to iproute2-next |
| 23 | [23-xfrm-monitor-nokeys](23-xfrm-monitor-nokeys/) | X12 | `xfrm monitor nokeys` still prints SA keys | XS | critical review done 2026-12-27: one `[PATCH iproute2]` on main `dd6815bf`, test offered not attached; 10 of 16 rows fail on stock, 0 patched; unsent |
| s6 | [series-6-xfrm-reply-lengths](series-6-xfrm-reply-lengths/) | X1–X3 | the crafted-reply crash cluster: AEAD/auth-trunc `alloca`, ESN `bmp_len`, sec_ctx `ctx_len` | S | **sent 2026-12-08**; **merged 2026-12-11** `6dbff5fd` `872591e6` `6819f876` |
| s17 | [series-17-tc-ematch-lexer](series-17-tc-ematch-lexer/) | W123–W124, W127 (+F25) | lexer heap write past `strbuf`, quoted tokens sharing one buffer, the look-ahead undo loop; patch 3 duplicates bundle B 1/9 (sent), to be dropped | S | reworked 2026-12-17 on main `fee3e27e`: 2 patches, patch 3 dropped, an RFC, unsent; reworked 2026-12-28: one RFC patch for main and one cleanup for next, unsent |
| s18 | [series-18-tc-flower-parse](series-18-tc-flower-parse/) | W370, W372, W383–W387 | short/dotted MAC accepted with uninitialized tail, `/0`/`/65`+ undefined and wrong prefix masks, enc option buffers one byte short (seen with ASan only), `erspan_opts 1` aborts a fortified build, gtp `strlen(NULL)` segfault and dropped third field | S | messages rewritten 2026-12-17 on main `fee3e27e`, cover added, an RFC with no `Fixes:`, unsent |

"Gated on" means a code dependency, checked with `git apply --check` against
`87cb3f41` on 2026-11-23: 7 and 7b need 3, and 8 needs 7 and 7b. The other rows wait only for
the two-open-postings limit.

All postings go To netdev, Cc Stephen Hemminger and David Ahern; 9 and 10
also Cc Jon Maloy.

**Sent 2026-11-23:** postings 1, 2, 3 and 4. The user chose to go past the
two-open limit, since the fixes are small and likely to be reviewed as a
batch. Next unsent: 5 and 6; 7, 7b and 8 wait for 3 to be applied. Cc extras beyond Stephen and David: 2 Paolo
Lungaroni, 4 and 7b Eyal Birger, 11 Petr Machata, 9 and 10 Jon Maloy.

**2026-11-24:** Frank Dressler reviewed posting 2 on the list: the fix works,
but he prefers a `while (NEXT_ARG_OK())` loop, which also lets `lblen` and
`nflen` come in either order. We replied that day (plain text, threaded):
posting 2 stays as the minimal crash fix, the loop follows as a separate patch,
or a v2 if people prefer one patch. The loop patch, 2b, was sent the same day as a new
thread with a note that it applies on top of posting 2. `origin/main` is now `6bee11c2` (man page change only).

**Drafted 2026-11-24 (unsent):** postings 14-20, from the three new write-ups
(tc qdisc/class, tc filter, tunnel/tuntap). Each has a stock-vs-patched
reproduction and has no checkpatch findings beyond the out-of-tree
`Fixes:`-id diagnostic. 14, 15 and
18-20 also Cc Jamal Hadi Salim (tc). 14, 15 and 17-20 carry a paste-able example.
`origin/main` moved to `5d131225` (man page only); all queued patches still apply.

**Feedback 2026-11-24 (Stephen):** on posting 1, drop `Assisted-by`; on posting 3,
why the `(void *)` cast on `RTA_DATA()`. Decision: post nothing yet. Sent
postings stay as they are; 3 needs a v2 without the casts (draft
`3-xfrm-mark-payload/v2-0001-*.patch`, which makes posting 7 need regenerating).
A tag-only v2 of 1 is drafted as a contingency.

The user replied to Stephen on the posting 3 thread that evening: the cast dates
from `0c7d651b38d6` (2017), we keep fixes minimal, and would he prefer a v2 or a
follow-up removing the cast; LLM lines dropped going forward. **Waiting for his
answer before sending anything on 3.**

A second note followed at 19:07 PST ([text](3-xfrm-mark-payload/reply-2026-11-24-stephen-context.txt)): the Go port and nlmon captures as the source of the findings, "a few dozen more", an offer to share the pcaps, and a question: single patches a few at a time, or short series per area? **Two questions are now open with Stephen: v2 or follow-up for the cast, and singles or series.** Hold the queue until he answers.

**2026-11-27:** posting 1 was applied upstream as `22f67c8b` (Stephen removed the
`Assisted-by` line). Hangbin Liu replied on 2b ([text](2b-lwtunnel-flavors-any-order/review-2026-11-27-hangbin.txt)):
no need for the tag, and a patch that depends on an unapplied one should be posted
with it as a series. No new replies on 2, 3 or 4; Stephen's two questions are
still open. `origin/main` is `35033e47`. When sending resumes: 2 + 2b as one
series if a resend is needed; 3, 7, 7b and 8 as one xfrm series.

**Drafted 2026-11-27 (unsent): the six tc write-ups.** New layout, one folder
per finding under `tc-write/`, `tc-aqm/`, `tc-sched/`, `tc-monitor/`,
`tc-flower/` and `tc-action/` (189 folders: 110 with a patch, 79 with a README
giving the reason for none). [INDEX.md](INDEX.md) lists them all with size,
repro kind and output change. Each patch was written as if sent alone, applies
alone to `origin/main` `35033e47`, passes checkpatch and has no LLM line.
`tc-sched/tools/` holds the crafted-record generator and an LD_PRELOAD shim
used for the JSON checks. The suggested first sends and the series candidates
are in [summary.md](../summary.md). One kernel patch is in
[../kernel-postings/](../kernel-postings/1-cls-matchall-notify/).

**Sent 2026-11-27 (22:40 PST):** posting 3 v2 as a two-patch series
(`3-xfrm-mark-payload/v2-series/`): the fix, then the cast removal Stephen asked
about. **Held, ready and reviewed by mail to Dave only:** the tc five-patch
series (`series-1-tc-small-fixes/`) and the kernel pair
(`../kernel-postings/1-cls-matchall-notify/`, fix plus tdc test).

**Open ideas (undecided):** send the tipc fixes as one short series (9, 10 and
for iproute2-next 33 and 34; drafted 2026-12-29)
instead of singly. Postings 2, 4, 5, 7, 9 and 10 carry a paste-able example;
the others need ASan, valgrind or a crafted message to show anything.

**Drafted 2026-12-15 (unsent): series 17 and posting 30.** Series 17 is the P0
ematch fixes — three patches from the ematch write-up (W123, W124, W127) on
main `ee771593`, plus posting 18's F25 guard folded into patch 3. Posting 30
is B110 — `parse_vni_filter` writes 2 bytes past `req` once the vni list fills
the message (plain build: stack smashing; 84-90 vnis: empty nests and EINVAL).
Both target `[PATCH iproute2]` (fixes go through iproute2, not -next). Stock
and patched ASan runs, checkpatch, dry runs in the folders. Found by the goip
capture port; see each README for the corpus rows.

**State (2026-11-23):** each folder holds one draft `format-patch` file
(standalone subject, To/Cc, short message: symptom, cause, fix). Its README's
Status section records the evidence and outstanding checks. Start with
postings 1 and 2, then fill available slots in queue order; skip 9 and 10
while their reproductions are pending. The bridge findings are triaged in
summary.md (Tier 1 rows 15-16, Tier 2 rows 31-41) but have no postings here
yet.

Rules that bind the queue, from summary.md's "How to post":

- One fix per posting. Start with 1 and 2; send another when a slot opens.
  Code dependencies must be applied first (3 → 7 → 8).
- At most two postings open with Stephen at a time.
- Run the kernel's `scripts/checkpatch.pl --no-tree` on the patch before each
  send; fix anything beyond the known noise (unknown Fixes id).
- Rebase onto `origin/main` before each send (`87cb3f41` as of 2026-11-23) and
  re-read the patch; Stephen lands scanner-driven fixes quickly.
- No tests unless asked. Comments in code: none, or one short line.
- `Fixes:` from `git blame` on the root-cause line; leave it out if the bug
  predates git.
- Verify every claim in the message; if in doubt, leave it out. Keep it to
  symptom, one sentence of cause, then the fix; prefer the smallest guard.
- Plain text and `git send-email`. No `Assisted-by:` or other LLM line in any
  patch (Stephen, 2026-11-24: the kernel dropped the tag, `1e035297ffda`); the
  trailer was removed from every unsent draft that day. A new version goes in a new thread
  with `v2` in the subject.

**2026-11-28:** Stephen replied on 3 v2 2/2 ([text](3-xfrm-mark-payload/review-2026-11-28-stephen.txt)):
he widened the cast removal to the other places himself. Not pushed yet
(`origin/main` still `35033e47`); no reply on 1/2. Lesson: grep the whole tree
for the same pattern before sending. Sibling check of the held tc series
(stock build, `unshare -rn`): 1-4 have no unfixed siblings (red and gred
already reject `avpkt 0`, choke divides only in floating point, `get_rate()` and
`get_size64()` already have the overflow check). 5/5 has three:
`tc qdisc|class|filter show dev X help` print usage and then dump anyway
(`tc_qdisc.c:400`, `tc_class.c:437`, `tc_filter.c:692`). Widen 5/5 before sending.

**2026-11-28 (later): sibling check of every draft.** Roll-up:
[SIBLINGS.md](SIBLINGS.md). Series 1 is now four tc patches; a new
[series-2-lib-overflow](series-2-lib-overflow/) holds the two lib overflow
patches; the kernel series is three patches (matchall, cgroup, tests). Review
copies of all three were mailed to Dave only. 18 single drafts were widened
(INDEX.md rows updated). The earlier note above that says series-1 patches 1-4
were all clear was written before the search finished; the series README has
the result. Nothing was sent upstream.

**2026-11-28 (night): state of the three held series.** Each was reviewed four
times; nothing was sent upstream.

- [series-1-tc-small-fixes](series-1-tc-small-fixes/) (4): ready. Message
  wording tightened (cover: "the code dates from the initial 2004 import";
  netem 1/4).
- [series-2-lib-overflow](series-2-lib-overflow/) (3): ready. 2/2 also rejects
  NaN; 1/2 now checks the range before the conversion (the test after it fails
  on AArch64). 2026-11-29: `get_size64()` added as 2/3; the series is now
  three patches (rate, size, time).
- [kernel 1-cls-matchall-notify](../kernel-postings/1-cls-matchall-notify/)
  (3): ready. Cc gained the `Fixes:` authors. `tdc.py` in QEMU at the `net`
  tip: stock fails only the new tests `e3c7` and `b9d4`; patched passes all of
  `matchall.json` and `cgroup.json`. Not run: a successful hardware offload.

`origin/main` is still `35033e47`. Before any send: fetch, re-check apply, dry
run of the recipients.

**SENT 2026-11-29 15:21 PST** to netdev (Cc Stephen Hemminger, David Ahern, Jamal Hadi Salim): `[PATCH iproute2 0/4] tc: four small fixes`, cover Message-ID `20261129232116.3399352-1-…`, on `origin/main` `35033e47`. Awaiting review.
Still held: [series-2-lib-overflow](series-2-lib-overflow/) (3) and the kernel series (3).

**SENT 2026-11-29 16:42 PST** to netdev and linux-kselftest (Cc the TC, networking and kselftest maintainers and the `Fixes:` authors): `[PATCH net 0/3] net/sched: fix the add notification of matchall and cgroup`, cover Message-ID `20261130004241.4025907-1-…`, applied and checkpatch-clean on the `net` tip `fad0d57b12f6`. Willem de Bruijn (NETWORKING maintainer per `get_maintainer.pl` at that tip) was added to Cc just before sending. Awaiting review.
Still held: [series-2-lib-overflow](series-2-lib-overflow/) (3 patches), the only series left.

**2026-11-30:** `origin/main` is `3f4b36e5`. Applied: the tc series, all four (`59ea0e03` netem, `8685b44b` avpkt, `c4d6334c` actions, `3f4b36e5` usage), and Stephen's widened cast removal (`65af2682`, replaces 3 v2 2/2). Posting 3 v2 1/2 (mark payload) is not on `main` yet but is in Stephen's tree: he posted "[PATCH iproute2] ip xfrm: fix buffer overrun in deleteall" on top of it, fixing the state and policy bounds in one patch. That **supersedes our drafts 7 and 7b** (do not send them). We rebuilt his patch exactly and tested it under ASan/UBSan (137-600 states, marked states, policies with mark and `if_id`: all deleted, no ASan report); the user replied on his thread. Draft 8 (zero the requests) is still needed and must be regenerated on top of his patch once it lands. Still held: lib series 2 (3 patches).

**2026-12-02:** `origin/main` is `d7e038f9`. **Stephen rewrote `main`** (he added his Signed-off-by), so the 2026-11-30 hashes changed: tc series `59ea0e03`→`ed23de5b`, `8685b44b`→`afc6b131`, `c4d6334c`→`55c024f3`, `3f4b36e5`→`d7ea8edf` (same diffs). Newly applied 2026-12-01 (patchwork-bot mails): posting 2 `20955538`, posting 4 `0cb93905`, posting 2b `e7a9ce92` (all three identical to what we sent, by patch-id), posting 3 v2 1/2 `3e872bcd` (same change; the subject lost its last word, "deleteall"), and Stephen's deleteall overrun patch `21de35a1` (identical to what he mailed and we tested). His other additions: `65af2682` (cast removal) and `2785659e` "xfrm: report unknown object instead of usage". **Nothing of ours is left in review on iproute2.** Draft 8 was regenerated on `d7e038f9` and re-tested (valgrind: stock reports uninitialised bytes in `sendto()` for state and policy deleteall, patched reports none; ASan run of 137-600 states and 200 policies clean; checkpatch clean); it now applies alone. Lib series 2 (3 patches) still applies with `git am`; drafts 5, 6, 9-20 and the tc-* drafts still apply, except the five that landed as the tc series (AC06, W01, W21, W22, W58). Kernel series: no review replies yet (sent 2026-11-29). Nothing sent today.

**2026-12-02 (later):** lib series 2 reworked into **four** patches after going back over the review feedback: 1/4 says why the `(double)` cast is there; 2/4 now also covers `get_rate()` (same convert-then-test code); 3/4 has a shorter message; 4/4 is new (`ip route` `rtt`/`rttvar` wrap when scaled). Tested stock vs patched under the float-cast sanitizer (12 reports to 0), clang-clean, checkpatch clean, applies to `d7e038f9`. Review copy mailed to Dave only. Held, unsent. See [series-2-lib-overflow](series-2-lib-overflow/).

**2026-12-02 (evening):** an external review of lib series 2 was applied; it is now **five** patches: new 2/5 (`get_size()` no longer copies the size out when `get_size64()` fails), `get_time()` keeps truncating at `UINT_MAX + .5`, messages state the 2^64 / 2^63 rounding behind the `>=` tests, and the folder has asserting tests (`boundary-test.c`, `test-matrix.sh`) and a README that leads with the current state. Stock vs patched re-run, clang and checkpatch clean, applies to `d7e038f9`. Review copy (6 mails) sent to Dave only. Held, unsent. See [series-2-lib-overflow](series-2-lib-overflow/).

2026-12-02 (night): second pasted review of lib series 2 applied, messages only (no code change): 2/5 and 4/5 reworded, cover letter subject lost the `lib:` prefix and says how it was tested. `floor()` in `get_time()` was rejected: `lib/utils.c` is linked without `-lm`. Open with the user: Cc older `Fixes:` authors (Eric Dumazet, Odin Ugedal; not Dave Taht, who died in 2025). Review copy mailed to the user. Still held.

2026-12-02 (late night): third pasted review of lib series 2 applied (Jay Vosburgh on cover Cc, 4/5 says why not `floor()`, 2/5 cites the analyzer; Eric Dumazet and Odin Ugedal on Cc by the user; Dave Taht left off, deceased). No code change. New verification pass in `next-postings/series-2-lib-overflow/verify/`: static analysers stock vs patched (no new finding; Clang analyzer confirms 2/5), model comparison on 29094 inputs on x86-64 and arm64/qemu, MemorySanitizer, libFuzzer. A clang-query inventory of all 54 float-to-integer conversions found three new tc findings, undrafted: `tc/q_tbf.c:211` (`tbf ... latency 4000s`), `tc/q_red.c:174` and the same line in gred/choke/sfq (`probability 1` gives 2^32; `probability 2` accepted), `tc/q_hfsc.c:387` (`umax 4000mb dmax 1us`). Review copy mailed to the user. Still held.

2026-12-02 22:40 PST: **SENT 2026-12-02 22:40 PST** to netdev (Cc Stephen Hemminger, David Ahern, Jamal Hadi Salim, Eric Dumazet, Odin Ugedal, Jay Vosburgh) with the user's approval: `[PATCH iproute2 0/5] reject rates, sizes and times that overflow or are NaN`, cover Message-ID `20261203064014.2272012-1-…`, on `origin/main` `d7e038f9`. All six accepted (250). Still held: draft 8.

2026-12-02 (night): [float-to-int-followups/](float-to-int-followups/README.md): investigation of tracker rows 73-80 (tbf latency is new; red and hfsc were already W43, W40, W38, W39). Write-up and probe scripts only, no patches.

2026-12-03: three new postings drafted from the float-to-int follow-ups, all verified, none sent: [series-3-tc-range-checks/](series-3-tc-range-checks/README.md) (8 patches: tbf, red, hfsc; takes over W38, W39, W40, W43), [21-tc-red-idle-damping-shifts/](21-tc-red-idle-damping-shifts/README.md) (1), [series-4-float-min-max/](series-4-float-min-max/README.md) (2).

**2026-12-06:** the kernel matchall/cgroup series landed in net-next (`951a67a0612e`, `8dff40e7d68d`, `714c569c7d23`).

**2026-12-06:** [series 5](series-5-tc-class-graph/README.md) (postings 14 and 15) sent to netdev.

**2026-12-08:** the xfrm print-path sweep's crash cluster sent as [series 6](series-6-xfrm-reply-lengths/README.md) (X1–X3 of the [xfrm write-up](../iproute2-xfrm-print-paths.md)): `[PATCH iproute2 0/3] ip xfrm: check reply lengths before reading past them`, on `origin/main` `06b62d17` (the tree had moved past `d7e038f9`: a `sa_dir` rename and the `rth` shadowing fixes, none near the patched lines). Every check redone on the new base: the four crafted rows differ exactly as intended, the other 30 identical; ASan stock vs series (stack-overflow and two stack-buffer-overflows to clean); checkpatch 0/0; the `alloca`/`bmp_len`/`ctx_len` sibling greps clean. X12 (monitor `nokeys` ignores SA events) drafted as [posting 23](23-xfrm-monitor-nokeys/README.md), verified, held: posting 22 (v1 at the time) and this one made two open — at the cap; the "three open" first written here was a stale-readme miscount, series 5 had been applied that morning (see 2026-12-10 below).

**2026-12-10 (lore check):** [series 5 applied](series-5-tc-class-graph/README.md) 2026-12-08 — pw-bot `179675220714.…git-patchwork-notify@kernel.org` names both commits: `7a8b650408e8` (use-after-free), `a6af1156c9ae` (double free), on iproute2 main. [Series 6](series-6-xfrm-reply-lengths/README.md) and [posting 22 v3](22-bridge-fdb-flush-ifindex/README.md) are archived on lore with no replies yet (~40 h and ~23 h); iproute2-next has not moved from `06b62d17`, so both bases stay current and 23's draft needs no rebase.

**2026-12-10 (the month on lore, NNTP walk `org.kernel.vger.netdev` 2026-11-09..12-10):** 48 mails from this address, 17 threads, every one accounted for. Landed (10): the two libnetlink zero-padding patches (`c5b76cbbfefd` 11-09, `104413f986e9` 11-17), postings 1–4 (rows above; the seg6local lblen follow-up also landed as `e7a9ce92`), posting 3 v2 (`3e872bcd`, 2/2 widened by Stephen as `65af2682`), [series 1](series-1-tc-small-fixes/README.md) (silent, no pw-bot mail — the thread still shows no reply), the [kernel series](../kernel-postings/1-cls-matchall-notify/README.md) (Willem, net-next, 2026-12-06) and [series 5](series-5-tc-class-graph/README.md). In review, no replies yet (3): [series 2 v2](series-2-lib-overflow/README.md) (12-09), [series 6](series-6-xfrm-reply-lengths/README.md) (12-09) and [posting 22 v3](22-bridge-fdb-flush-ifindex/README.md) (12-09). Reviewed, revised: series 2 v1 (Stephen ×3, 12-08: "analyzer correctness… belongs in iproute2-next", `Fixes:` "not warranted" ×2), 22 v1 (Nikolay: xmas tree) and v2 (Stephen: fix `ll_idx_a2n`). Reviews this month: Stephen, Nikolay Aleksandrov, Hangbin Liu, Frank Dressler (seg6local reporter), Willem de Bruijn (applied), plus the sinfo bot on the kernel series (answered from lore: discovered porting tc to Go with nlmon captures). Rows 1–4 above updated to landed — the table was the last stale record of the month.

**2026-12-27 (state check, nothing sent):** bundle B is applied to iproute2 main (2026-12-21, all nine, identical by patch-id: `84a2db24c326`..`c9ea7060108c`); iproute2 7.4.0 was tagged 2026-12-22 (main `dd6815bf`, next `f12e5bf3`). [Posting 8](8-xfrm-deleteall-zero-requests/README.md) is closed: Stephen's `43326109` is the same change. [Bundle C](bundle-C-bridge-small-fixes/README.md) patch 3 is covered by Stephen's argument-check series in next (no `atoi()` left in `bridge/`), so C is patches 1 and 2. [Posting 30](30-bridge-vni-list-overflow/README.md) applies to main and not to next (`80a1553e` is in next; the bug is still there). [Posting 12](12-lwtunnel-print-rpl-srh/README.md) no longer applies to main. Every other unsent draft applies to both trees; the table is in [summary.md](../summary.md#state-on-2026-12-27-trees-mailbox-and-whether-each-draft-still-applies). Critical reviews of 23, bundle C and bundle D started the same day.

**2026-12-27 (bundle C critical review, nothing sent):** [bundle C](bundle-C-bridge-small-fixes/README.md) is now two patches on iproute2 main `dd6815bf`: `bridge mst show` on a bridge with MST off, and `bridge -s vlan tunnelshow`. Patch 3 is out (covered in iproute2-next). Stock fails 19 of 30 rows, patched 0, ASan and UBSan clean. Patch 2 is the weaker one and is last. The old three-patch files are in `old-main-3/`.

**2026-12-27 (bundle D critical review, nothing sent):** [bundle D](bundle-D-ip-json-show/README.md) is regenerated on iproute2 main `dd6815bf`, code unchanged. Stock fails 16 of 38 rows, patched 0, ASan and UBSan clean. The cover letter cited `e33f2e99a9b2`, an id from before main was rewritten; it is now `b8a425bf335b`. The 2026-12-15 files are in `old-main-1/`.

**2026-12-28 (bundle D tree search, nothing sent):** the open S6 point is answered. A 70-row run of one-entry `-j` commands of `ip`, `bridge`, `tc` and `genl`, and a reading of the 39 calls that fetch one object, found one more path that prints text: `ip tunnel show NAME` (and `-6`). It is patch 4 of [bundle D](bundle-D-ip-json-show/README.md), now `[PATCH iproute2 0/4]`; patches 1-3 are unchanged. Seen on the way and not drafted: an ASan-only stack overflow report in `genl ctrl list`, and JSON that does not parse from `genl ctrl policy` and `ip link afstats`.

**2026-12-28 (JSON held, nothing sent):** Dave: JSON output is only partly implemented in iproute2 and gets a dedicated work stream later, so [bundle D](bundle-D-ip-json-show/README.md) is held and the two unparseable outputs found by its search are notes only. The one bug from that search that is not about JSON is drafted as [31](31-genl-ctrl-ops-array/README.md).

**2026-12-27 (tipc 9 and 10, review half done, nothing sent):** code read and built on `dd6815bf`; both still apply. Not run: `tipc` makes the kernel load the `tipc` module when it starts, and that was not done on the host without Dave's word. Both drafts carry `Fixes:` tags that are to come out when they are regenerated.

**2026-12-27 (posting 28 critical review, nothing sent):** [28](28-ip-netkit-batch/README.md) is now one `[PATCH iproute2]` on main `dd6815bf`, code unchanged. Stock fails 10 of 18 rows, patched 0, ASan and UBSan clean. The iproute2-next files are in `old-next-2/`.

**2026-12-27 (tipc 9 and 10, review finished, nothing sent):** run in a microVM (`nix run .#microvm-x86_64-tipc-patch-check`, kernel 7.3.1, iproute2 v7.4.0), so the host did not load the `tipc` module. Stock segfaults on `tipc -j link get broadcast` (no bearer, and one bearer on a dummy device) and on `-h` for the six node subcommands; patched prints JSON or the parent help. 18 of 18 rows gave the predicted status; the BROADCAST mode control was skipped (the kernel refused it on a dummy bearer). Both patches regenerated on `dd6815bf` with the output in the message and no `Fixes:` tags; old files in each folder's `old-main-1/`; `send.sh` is dry-run only.

**2026-12-27 (posting 24, review done, nothing sent):** not ready. `get_u64()` refusing a minus sign breaks
`tools/testing/selftests/drivers/net/netdevsim/devlink.sh`, which passes `size ' -1'` to mean the maximum. The
draft's note said no such use was found. See [24](24-lib-unsigned-minus-sign/README.md).

**2026-12-27 (correction to today's reviews, and the RFC rechecks; nothing sent):** the builds called "ASan and
UBSan" in today's reviews of 23, bundle C, bundle D, 28 and the tipc half-review were not instrumented (the
flags were in `CFLAGS_EXTRA`; iproute2 reads `EXTRA_CFLAGS`). All were rebuilt and rerun; each README has a
"Correction" paragraph and the new logs. Row results are unchanged. New from the real run: UBSan reports
misaligned reads in `bridge -s vlan show` on both builds of bundle C (code the patches do not touch), and ASan
reports a stack-use-after-return write on stock for posting 28's second example. Series 17, series 18 and
posting 30 were rerun on main `dd6815bf`: all apply, stock fails and patched passes as their logs say, with
sanitizer reports on stock only. Posting 30's message quotes a stack-protector abort that did not happen (wrong: that build had no stack protector, see the last paragraph of this file) with
gcc 16.2; its README says what to change.

**2026-12-27 (posting 30 rebased on next, nothing sent):** [30](30-bridge-vni-list-overflow/README.md) is now one
`[RFC PATCH iproute2-next]` on `f12e5bf3`, on top of `80a1553e`; the message no longer promises an abort.

**2026-12-27 (check against Stephen's rules, and one more correction; nothing sent):** every draft reviewed
today was read against S1-S8 in [summary.md](../summary.md#stephens-rules); each README has a "Stephen's rules
check" paragraph.

| Draft | Result |
|---|---|
| [23](23-xfrm-monitor-nokeys/README.md), [bundle D](bundle-D-ip-json-show/README.md), [tipc 9](9-tipc-link-get-broadcast-json/README.md), [tipc 10](10-tipc-node-get-help-null/README.md) | fit; D: the tree search was done 2026-12-28 and found a fourth path (`ip tunnel show NAME`), now patch 4; D is held since 2026-12-28 (JSON) |
| [bundle C](bundle-C-bridge-small-fixes/README.md) | patch 1 fits; patch 2 changes working output, so "fix" and main are a stretch (S1); the notes leave out the UBSan reports |
| [28](28-ip-netkit-batch/README.md) | fits; the unsent test patch moved to `tests/` (S8) |
| [24](24-lib-unsigned-minus-sign/README.md) | fits the rules; not ready then (selftest); redrafted 2026-12-29 |
| [30](30-bridge-vni-list-overflow/README.md) | fits except the tree question (S1: main material, applies only on next) |
| [series 17](series-17-tc-ematch-lexer/README.md) | patch 1 is an absurd-input case in a main series (S2); the cover has a stale "on the list" sentence; no AI sentence. **Reworked 2026-12-28, not sent**: one RFC patch for main, the 512-byte patch as a cleanup for next, AI sentence added |
| [series 18](series-18-tc-flower-parse/README.md) | patch 1's pattern is at three more call sites in two files (S6); most of patch 3 shows only with ASan (S2); no AI sentence. **Reworked 2026-12-28**: vlan and macsec covered, the ASan-only checks moved to a next cleanup, AI sentence added; not sent |

Correction: posting 30's stack-protector abort **does** reproduce with gcc 16.2. The builds that showed no
abort earlier today had no stack protector (flags in `CFLAGS_EXTRA` again). The patch note and README are
corrected; the code is unchanged.

**2026-12-27 (bundle C reworded, nothing sent):** [bundle C](bundle-C-bridge-small-fixes/README.md) has new messages after an outside review Dave passed on: cover `bridge: fix two show commands`, patch 1 leads with the hidden port, patch 2 adds the batch-mode case (reproduced here), Tobias Waldekranz is in Cc, and the notes no longer mention sanitizers. The code is unchanged; checkpatch clean, dry run only. Old wording in `old-main-4/`.

**2026-12-29 (postings 24, 33, 34, tipc 9 and 10, nothing sent):** [24](24-lib-unsigned-minus-sign/README.md) is
redrafted as an RFC and waits for [kernel posting 8](../kernel-postings/8-netdevsim-devlink-size/README.md), which changes
the selftest line it would break. The tipc VM check has ASan+UBSan builds now (34 rows pass, one mode skipped because the
kernel refuses it on a dummy bearer); 9 and 10 have an AI sentence and no `Fixes:` sentence.
[33](33-tipc-usage-texts/README.md) and [34](34-tipc-is-name-bound/README.md) are new.
