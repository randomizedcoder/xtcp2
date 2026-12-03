# iproute2 tc action writes: parsers that hand unknown words to the next action, a copy that sends the environment, and "0 means unset"

**Status (2026-11-30, increment 22, tasks 22C, 22W, 22B and 22L; extended 2026-12-02, increment 24):**

- **Not submitted to netdev.** These are drafts for the user's review, recorded here only, like the other write-ups in
  this directory. No patch, no PR, no sign-off.
- **Increment 24** extends W170, W171, W172, W185 (the batches section), W189, W191, W195, W206, W227, W232, W245, W246, W248,
  W250, W251, W256, W257, W259, W261, W262, W265, W279, W280, W281, W285–W287, W290, W291, W293, W297, W307, W320
  and K69, each marked "Extended in increment 24", from the flower write-up
  [iproute2-tc-flower-write.md](iproute2-tc-flower-write.md).
- **Scope:**
  - The write paths of `tc/m_action.c`: tc_action_modify, tc_action_gd(RTM_DELACTION), tc_act_list_or_flush(RTM_DELACTION)
    and do_action's dispatch.
  - The parse side of the twelve kinds increment 12 reads: `tc/m_police.c` (with the filter side's parse_police),
    `m_mirred.c`, `m_skbedit.c`, `m_vlan.c`, `m_csum.c`, `m_nat.c`, `m_simple.c`, `m_connmark.c`, `m_ctinfo.c`,
    `m_sample.c`, `m_skbmod.c` and `m_mpls.c`.
  - The helpers they reach: `tc/tc_util.c` (parse_action_control and its slash form, get_size_and_cell), `tc/tc_core.c`
    (tc_calc_rtable, tc_calc_xmittime), `lib/utils.c` (get_addr, get_prefix), `lib/ll_addr.c` (ll_addr_a2n).
- **Numbering:** leads continue [iproute2-tc-ematch-write.md](iproute2-tc-ematch-write.md) at **W156**, and kernel
  notes continue at **K63**. W187 and W188 were kept free for leads found while capturing. W187 is new; W188 turned
  out to be AC33 of [iproute2-tc-action.md](iproute2-tc-action.md) and is dropped as a duplicate, keeping its number.
- **Source:**
  - Line numbers are iproute2 **v7.2.0**, the version the corpus was captured with. Kernel behaviour is from the
    corpus (kernel 7.3.1) and linux **v7.4-rc4**.
  - **HEAD check (22B, 2026-11-30):** iproute2's GitHub mirror at 7f88aa3c8bab (2026-11-30), with
    `gh api "repos/iproute2/iproute2/commits?path=<file>&since=2026-08-18"`. Every commit found was checked with
    `gh api …/compare/v7.2.0...<sha>` (all are ahead of v7.2.0).
    - **No commit after v7.2.0:** the twelve m_*.c, tc_util.c, tc_core.c, tc.c, q_tbf.c and utils_math.c. Every
      lead in those files is open at HEAD.
    - **tc/m_action.c, 55c024f3475a (2026-11-30, after v7.3.0) "tc: actions: fail list and flush of an unknown action
      kind":** found by 23B's re-check at 3f4b36e5b10a as c4d6334c55aa. The mirror's main was rewritten after that:
      24B's re-check (d7e038f99479, 2026-12-02) finds the same change as 55c024f3475a, and c4d6334c55aa has diverged
      from main. It sets ret to -1 on tc_act_list_or_flush's two `bad action`
      paths, which fixes W182: at HEAD, `flush action nosuch` exits non-zero. No other lead in m_action.c changes.
    - **lib/ll_addr.c, 5faf18f672c1 (2026-08-23) "lib: fix warning from ll_addr_a2n":** this fixes part of W172. At
      HEAD, eight groups and trailing garbage (`00:11:zz`, `00:11:`) are refused, and the error names the whole
      argument because arg is no longer cut. A short MAC (`aa`) is still zero-filled, and a dotted quad still taken as
      bytes. See W172.
    - **lib/utils.c:** fde561a2a135 and e11870d5b941 free getcmdline's buffers on its error paths (a missing
      continuation line, realloc failure). The normal path is unchanged, so W189's line buffer is what it was.
      552d9842b1f4 bounds resolve_address's hostname cache, which nat's get_addr doesn't reach. No lead changes.
    - **Kernel:** torvalds/linux at fe6ff8d5d675 (2026-11-29) has no commit after v7.4-rc4 (2026-11-22) in any
      net/sched/act_*.c these notes cite, so K63–K76 stand at HEAD.
- **How they were found:**
  - The plan's bug-class sweep ([bug-classes.md](bug-classes.md)) over the files above listed W156–W186 and W189–W215.
  - 22C wrote a capture row for each one and ran them on the workbench.
  - 22W ported the parsers. gotc's replay of all 363 rows matches tc's requests byte for byte, which confirms the
    leads whose evidence is in the request bytes ("request bytes (22W)" below).
  - 22L ran tc 7.2.0 and the gotc_write build side by side on the workbench (kernel 7.3.1) for all 363 rows and
    tcfwrite's ec-111–ec-113. tc's stdout, stderr and rc equal the corpus on every row, so each kernel answer behind
    K63–K76 recurred. gotc's requests equal tc's apart from W189's masked bytes, d1's ifindex (the capture
    namespace's nlmon0 shifts it by one) and increment 23's six refusals by name. No new lead and no new K note.
- **Corpus:** `pkg/xtcpnl/testdata/7_3_1/ws/tcactwrite/` (363 rows), kernel 7.3.1, tc 7.2.0. "ec-N" and "ng-N" below
  are its rows.
  - Two batches on one boot agree on every row's rc, stdout, stderr and readback, and on all 295 requests byte for byte
    (seq and pid zeroed).
  - Every expected rc was first checked on the host's tc 7.2.0 under `unshare -rn`. That checks the parse side only:
    on the host a standalone action needs CAP_NET_ADMIN in the initial user namespace, so every request is refused
    with EPERM.
- **What changed from the sweep after the trial batch:**
  - New, W187. W188 was new to the sweep but is AC33, found live in increment 12; it is dropped as a duplicate.
  - Corrected: W169's goto, W203 and W207 are refused by the kernel; W166's NaN and `police index N` with no rate are
    accepted; W167's burst wraps rather than clamps.
  - Corrected kernel answers: `ctinfo index 1` (neither dscp nor cpmark) is accepted; label 3 is EINVAL, not ERANGE;
    `skip_sw` alone is refused.
  - Increment 23's six kinds are accepted by tc and the kernel alike, so their rows are positive and gotc refuses them
    by name in 22W.
- **What gotc does** (22W):
  - It reproduces every lead as tc does, including W166's NaN and ≥ 2^64 rates. The plan was to refuse those as a UB
    cast. But x86's cvttsd2si result is fixed (NaN is 2^63, 2^64 or more is 0), and ec-109 shows tc sending it. So
    gotc copies the cast (`cDoubleToU64`), as it already did for the qdisc rates.
  - For W189's bytes past argv or the line buffer (the environment, or the heap after a continued line), gotc sends
    zeros, and the replay masks those bytes.
  - It refuses increment 23's six kinds by name (until 23W, which ports them: see the Increment 23 part).
  - The tdc oracle: 332 `tc actions` writes match tc and 184 are refused by kind, with no mismatch. The tdc filter
    writes that match rose from 245 to 276.

## Contents

- [Summary](#summary)
- [m_action.c: W176–W183, W186, W187](#m_actionc-w176w183-w186-w187)
- [police: W156, W157, W163–W170, W184, W188](#police-w156-w157-w163w170-w184-w188)
- [mirred: W158–W162](#mirred-w158w162)
- [skbedit, vlan, csum: W171–W175](#skbedit-vlan-csum-w171w175)
- [nat and simple: W189–W195, W213](#nat-and-simple-w189w195-w213)
- [connmark, ctinfo, sample: W208–W212, W214, W215](#connmark-ctinfo-sample-w208w212-w214-w215)
- [skbmod and mpls: W196–W207](#skbmod-and-mpls-w196w207)
- [Batches: W185, W201](#batches-w185-w201)
- [K63–K76. Kernel notes](#k63k76-kernel-notes)
- [Bug-class candidates](#bug-class-candidates)
- [Increment 23: pedit, tunnel_key, ife, ct, gate, bpf and the bpf filter (W216–W320, K77–K89)](#increment-23-pedit-tunnel_key-ife-ct-gate-bpf-and-the-bpf-filter-w216w320-k77k89)

## Summary

"Confirmed" means the capture shows the outcome: stderr, rc, the readback or the request. "Request bytes (22W)" means
the bytes that show the lead are in tc's captured request, and gotc's replay sends the same bytes (internal/gotc's
aw_test.go names the row). The gotc column is what 22W's port does; "copies it" means the same request bytes, stdout,
stderr and rc as tc. Every lead is open at iproute2 HEAD apart from W172's partial fix (see the status block).

| lead | where (v7.2.0) | what | pinned by | status | gotc |
|---|---|---|---|---|---|
| W156 | m_police.c:177-186 | the message is inverted: `police rate 1mbit` prints `'burst' requires 'rate'.`; pps prints `'pkts_burst' requires 'pkts_rate'.` | ng-001, ng-002 | confirmed | copies it |
| W157 | m_police.c:117-127 | jump and trap aren't police controls: `… burst 10k trap` is police (reclassify) then a gact trap | ec-106 | confirmed (readback reclassify); request bytes (22W) | copies it |
| W158 | m_mirred.c:224-226 | only mirror reads a control: `redirect dev d1 pipe` is mirred (stolen), then a gact pipe | ec-117 | confirmed (readback stolen); request bytes (22W) | copies it |
| W159 | m_mirred.c:128-207 | an unknown word is skipped: `egress bogus egress redirect dev d1` is accepted | ec-118 | confirmed | copies it |
| W160 | m_mirred.c:181 | `blockid 0` prints `invalid block IDbad action parsing` (no newline) | ng-022 | confirmed | copies it |
| W161 | m_mirred.c:142,172,194,210 | the dev/blockid exclusion is dead: `dev d1 blockid 5` reads blockid as the next kind (`Bad action type blockid` and gact's usage) | ng-028 | confirmed | copies it |
| W162 | m_mirred.c:197,216-218 | `dev if3junk` redirects to an existing device (ifindex 3); a missing device prints four lines, rc 255 | ec-119, ng-021 | confirmed | copies it |
| W163 | m_police.c:207,223 | `mpu 65536` goes into a u16; without a rate, mpu and overhead are dropped silently | ec-098, ec-099 | request bytes (22W) | copies it |
| W164 | tc_core.c:157-161 | mtu 255, or `burst 10k/1`, gives cell_log 0, and the kernel's rtab refusal is ENOMEM (K63) | ng-007, ng-008 | confirmed | copies it |
| W165 | tc_core.c:164 | `(i+1)<<cell_log` is int UB from cell_log 24: `mtu 4294967295` is accepted, and rtab[255] wraps on x86 | ec-100 | request bytes (22W) | copies it |
| W166 | m_police.c:101-113; utils_math.c:73-102 | a rate that rounds to 0 is absent (`rate 7bit` reads back rate 0, burst 0); `rate 0 rate 1mbit` passes duparg; `rate nan` is a UB cast, accepted with burst 590295810358b | ec-101, ec-108, ec-109 | confirmed | copies x86's cast |
| W167 | m_police.c:249-253; tc_core.c | the pps burst goes through tc_calc_xmittime's u32: `pkts_rate 1 pkts_burst 1000` reads back `pkts_burst 274` (a wrap, not the clamp the sweep guessed) | ec-102 | confirmed; request bytes (22W) | copies it |
| W168 | m_police.c:128-133; tc_util.c:486-511 | `conform-exceed drop pass`: the one-word form takes only `drop`, as exceed; `pass` is then police's own `pass` | ec-103 | confirmed (readback `action pass`) | copies it |
| W169 | tc_util.c:537-547 | `conform-exceed goto/pass` is goto chain 0, refused by the kernel (K67); `pass/goto` likewise; `foo/pass` returns -1 with no message; the slash form takes no jump | ng-006, ng-011, ng-012, ng-020 | confirmed | copies it |
| W170 | the twelve kinds, m_action.c:188 | prefix collisions: `p` is peakrate, `o` is ok, mirred `i` is ingress, vlan `p` is pop, csum `i u` is iph and udp, skbedit `p` is priority, `hw_stats d` is delayed | ec-104, ec-105, ec-120, ec-136, ec-149, ec-162, ec-228 | confirmed | copies it |
| W171 | m_vlan.c:119 | `id` is base 0 with no 0..4094 check: `id 010` is 8; `id 4095` is ERANGE with no extack (K68) | ec-146, ng-034 | confirmed | copies it |
| W172 | m_vlan.c:143,151; ll_addr.c:46-84 | `dst_mac aa` is aa:00:…; `src_mac 1.2.3.4` is 01:02:03:04:00:00; eight groups are cut to six; the error is cut at the first `:` | ec-147, ec-148, ng-038 | confirmed; partly fixed at HEAD (5faf18f672c1) | copies v7.2.0 |
| W173 | m_csum.c:97-103,128 | `csum index 5` sends flags 0 (readback `?empty`), past the empty-list check | ec-160, ec-161 | confirmed | copies it |
| W174 | m_skbedit.c:75,80-101 | priority is hex (`10` is :10, i.e. 0x10) and wraps (`100000001` is :1); `mark 5/0xff mark 6` is 6/0xff; mark is base 0 (`010` is 8) | ec-132–ec-135 | confirmed | copies it |
| W175 | m_mirred.c:228, m_skbedit.c:135, m_vlan.c:166, m_csum.c:126 | control then index, in that order: `mark 1 index 5 pipe` is skbedit, then a gact pipe | ec-121, ec-137, ec-150, ec-163 | request bytes (22W) | copies it |
| W176 | m_action.c:235-238,918-922 | `actions add action drop flowid 1:1`: the add is ACKed, then `Command "flowid" is unknown`, rc 255 | ng-084 | confirmed | copies it |
| W177 | m_action.c:241-260,344 | `actions add action get …` sends an empty TAB, which the kernel accepts, then a get | ec-236 | confirmed; request bytes (22W) | copies it |
| W178 | m_action.c:678-679 | `delete action gact index 0` sends no INDEX: `Invalid TC action index value` (K70), then W187 | ng-085 | confirmed | copies it |
| W179 | m_action.c:629-682 | a delete has no 32-action bound: 33 deletes are sent, the kernel deletes 32 and silently keeps the 33rd (K8), rc 0 | ec-231 | confirmed (readback: index 33 is left); request bytes (22W) | copies it |
| W180 | m_action.c:805-830 | `flush … since N` sends TIME_DELTA, rc 0 | ec-237 | request bytes (22W) | copies it |
| W181 | m_action.c:901-913 | `actions flush foo gact` flushes gact: the word after flush is skipped unread | ec-238 | confirmed | copies it |
| W182 | m_action.c:792-798,855-857 | `flush action nosuch` prints `bad action nosuch`, rc 0 | ec-239 | confirmed; fixed at HEAD (55c024f3475a) | copies it |
| W183 | m_action.c:321-337 | `skip_sw skip_hw` are both sent: EINVAL, no extack (K69) | ng-077 | confirmed | copies it |
| W184 | m_police.c:85-110; tc_util.c:264-275 | `burst 10x` prints `argument "10x" is wrong: buffer`; `burst 10k/x` prints `"10k"` | ng-009, ng-010 | confirmed | copies it |
| W185 | m_police.c and four other invarg/duparg paths | exit(-1) ends a `-force` batch: line 2 never runs, rc 255 | ng-092 (ng-094 is the -1 return that carries on, rc 1) | confirmed | copies it |
| W186 | m_action.c:874 | `tc actions` alone prints nothing, rc 0 | ec-241 | confirmed | copies it |
| **W187** | m_action.c:697-699,715,886-889,925-926 | **new:** tc_action_gd returns 1 when the kernel refuses and leaves argv where it was; do_action stops only on `ret < 0`, so it reads `action` as a command: `Command "action" is unknown, try "tc actions help".` after the kernel's error | ng-085, ng-086 | confirmed | copies it |
| W188 | m_police.c:167-168 | `rate … avrate` returns -1 with no message of its own: only `bad action parsing` and parse_action's lines | ng-004 | dropped: a duplicate of AC33 (confirmed again by ng-004) | copies it |
| W189 | m_simple.c:150 | the 32 bytes of DEF_DATA are copied from argv whatever sdata's length: `sdata hi index 7` sends `hi\0index\07\0SHELL=/run/current-sy`, the **process environment**; in a batch, the line buffer's leftover from line 1 | ec-178, ec-179, ec-269 | confirmed (request bytes) | copies argv and the line buffer; zeros past them, masked in the replay |
| W190 | m_simple.c:80,119-134 | the usage says `[sdata] [index] [CONTROL]`, but `sdata x index 5 drop` is two actions | ec-179 | request bytes (22W) | copies it |
| W191 | m_simple.c:104, m_nat.c:90, m_skbmod.c:64-73, m_mpls.c:92 | a bare kind prints `Command line is not complete`, not the kind's explain | ng-047, ng-048, ng-061 | confirmed | copies it |
| W192 | m_nat.c:93-95 | the error names the direction word: `Illegal nat construct (ingress)` | ng-044 | confirmed | copies it |
| W193 | m_nat.c:48,88-100 | a repeated `nat` keeps the first direction with the second addresses: `egress A B nat ingress C D` reads back `egress C D` | ec-169 | confirmed | copies it |
| W194 | m_nat.c:26-27,62-65 | NEW's prefix length is dropped: `1.2.3.4/16` reads back `1.2.3.4` | ec-170 | confirmed | copies it |
| W195 | lib/utils.c:177-195,490-520,688-720 | legacy base-0 IPv4: `010.0.0.1` is 8.0.0.1, `10.1` is 10.1.0.0, `/0x10` and `/255.255.0.0` are /16 | ec-171–ec-173 | confirmed | copies it |
| W196 | m_skbmod.c:85-101 | `sscanf %hhx` MACs: `…:01:junk` and `0x02:1aa:…` are accepted | ec-202, ec-203 | confirmed; request bytes (22W) | copies it |
| W197 | m_skbmod.c:66-74 | `set dmac X swap mac` sends both; the kernel's SWAPMAC drops the dmac (K73); `skbmod mac` alone is swap mac (W210's loop) | ec-204, ec-205 | confirmed | copies it |
| W198 | m_skbmod.c:147 | `set etype 0` sends the flag with no ETYPE: EINVAL, no extack | ng-062 | confirmed | copies it |
| W199 | m_skbmod.c:79,93,107 | every set writes debug text to stderr (`dst MAC address <…>`, `skbmod etype 0x0`) | ec-202–ec-204, ng-062 | confirmed | copies it |
| W200 | m_skbmod.c:127 | skbmod's index is base 0 (`010` is 8); the other kinds' are base 10 | ec-206 | request bytes (22W) | copies it |
| W201 | m_skbmod.c, m_sample.c, m_mpls.c | exit(-1) on the parse path ends a `-force` batch: `mpls push` without a label | ng-093 | confirmed | copies it |
| W202 | m_mpls.c:26-37 | the usage omits dec_ttl and index, and shows push's label as optional | ng-076 (mpls help) | reading | copies it |
| W203 | m_mpls.c:178-179 | only push requires a label: `mac_push` without one is sent, and the kernel refuses it (`Label is required for MPLS push`, K74) | ng-071 | confirmed | copies it |
| W204 | m_mpls.c:182-199 | 0 means unset: `pop protocol 0` prints `argument "protocol" is required`; `push label 5 protocol 0` sends no PROTO (readback mpls_uc) | ng-069, ec-215 | confirmed | copies it |
| W205 | m_mpls.c:94,162-163 | no action word: `mpls pipe` and `mpls ind 5` (strcmp) print `Command line is not complete` | ng-066, ng-067 | confirmed | copies it |
| W206 | m_mpls.c:98-140 | `p` is pop, `t` is tc: `push label 5 t 64` prints `tc field is 3 bits max` | ec-216, ng-068 | confirmed | copies it |
| W207 | m_mpls.c:123 | label 3 passes tc's check; the kernel refuses it as `MPLS label out of range` (EINVAL, K74) | ng-070 | confirmed | copies it |
| W208 | m_ctinfo.c:75-78 | a junk statemask is left unconsumed and read as the next kind: `Bad action type 0x1junk` | ng-056 | confirmed | copies it |
| W209 | m_ctinfo.c:143-151 | `cpmark 0` sends no CPMARK: the readback is `ctinfo zone 0`, as with no mode | ec-189 | confirmed | copies it |
| W210 | m_ctinfo.c:51, m_connmark.c:45, m_skbmod.c:63 | the kind-word loop eats any word: `ctinfo c dscp …`, `connmark co zone 5` | ec-191, ec-192 | confirmed | copies it |
| W211 | m_sample.c:17-20,48-49 | `sample` alone prints `argument "sample count" is required` | ng-057 | confirmed | copies it |
| W212 | m_sample.c:107-115 | `index` skips the rate and group checks: `sample rate 5 index 3` is refused by the kernel (`sample rate and group are required`, K75) | ng-058 | confirmed | copies it |
| W213 | m_simple.c:122-139 | `simple index 5` with no sdata: EINVAL, no extack (K72) | ng-049 | confirmed | copies it |
| W214 | m_connmark.c:38 | the struct's tail padding is zeroed by `= {}` | ec-180–ec-183 | request bytes (22W) | copies it |
| W215 | tc_util.c:391-418 | `connmark goto chain x` prints `Illegal "chain index"` twice, then gact's usage, rc 255 | ng-054 | confirmed | copies it |

## m_action.c: W176–W183, W186, W187

- **W176**
  - **Trigger:** `tc actions add action drop flowid 1:1`.
  - **Outcome:** tc_action_modify sends the add, which is ACKed (the pcap holds the ACK). Back in do_action's loop,
    `flowid` isn't a command, so tc prints `Command "flowid" is unknown, try "tc actions help".` and exits 255 with
    the action installed.
  - **gotc:** copies it.
- **W177:** `actions add action get action gact index 1`. parse_action stops at `get`, so the add carries an empty
  TCA_ACT_TAB, which the kernel accepts. do_action then runs `get action gact index 1`, which prints the action:
  rc 0.
- **W178**
  - **Trigger:** `actions delete action gact index 0`.
  - **Outcome:** tc_action_gd adds INDEX only when it isn't 0 (m_action.c:678-679). The kernel answers
    `Error: Invalid TC action index value.` (act_api.c:1770-1774), then W187 follows.
  - **AC34's correction:** the delete reaches the kernel and is refused there; tc doesn't refuse it.
- **W179:** 33 `action gact index N` pairs in one delete are all sent, rc 0. The kernel deletes only the first 32:
  ec-231's readback still lists gact index 33. tca_action_gd parses the tab with TCA_ACT_MAX_PRIO
  (act_api.c:2081-2082) and its loop stops at order 32 (act_api.c:2094), so order 33 is dropped with no error or
  extack. That is K8 (a get of 33 answers 32) on the delete side, recorded as K8's extension in
  [iproute2-tc-action.md](iproute2-tc-action.md). tc says nothing either, so the user is told every delete worked.
  The add side's 33 is the kernel's `Only 32 actions supported per filter` (K71, ng-083).
  - **Correction (22B):** this entry said the kernel deleted all 33 until the readback was checked.
- **W180:** `since 1000` on a flush is sent as TCA_ROOT_TIME_DELTA, rc 0. gotc's request matches (ec-237).
- **W181:** tc_act_list_or_flush is called with argv advanced by two (m_action.c:911-912), so `flush foo gact` flushes
  gact.
- **W182:** `flush action nosuch` prints `bad action nosuch` and returns 0, so the rc is 0.
  - **At HEAD** (55c024f3475a, first seen as c4d6334c55aa before main was rewritten; 2026-11-30, after v7.3.0): both `bad action` paths set ret to -1, so `ls` and `flush`
    of an unknown kind now fail. gotc copies v7.2.0, the version the corpus was captured with.
- **W183:** `skip_sw skip_hw` are both sent; act_api.c:171-176's validity check fails with EINVAL and no extack (K69).
  - **Extended in increment 23:** cls_bpf: `skip_hw skip_sw` is EINVAL with no extack, and skip_sw on dummy is EOPNOTSUPP (W320, tcact2write ng-150, ng-151). See [increment 23](#increment-23-pedit-tunnel_key-ife-ct-gate-bpf-and-the-bpf-filter-w216w320-k77k89).
- **W186:** `tc actions` with no verb runs no loop iteration: nothing is printed, rc 0. `actions add help` prints only
  `Illegal "action"` (ng-089).
- **W187** (new)
  - **Where:** tc_action_gd (m_action.c:598-719).
  - **Mechanism:**
    - When rtnl_talk fails it prints `We have an error talking to the kernel` and returns **1** (m_action.c:697-699).
    - argc and argv are written back only on success (m_action.c:715-716).
    - do_action leaves its loop only on `ret < 0` (m_action.c:925-926). So it carries on with argv one word past
      `delete`, where `action` is now taken as a command.
  - **Outcome:** after the kernel's own error, tc prints `Command "action" is unknown, try "tc actions help".`, rc 255.
    The rc is right, but the last line blames the user's words.
  - **Scope:** a failed `get` takes the same path.
  - **Pinned by:** ng-085 and ng-086. **gotc:** copies it.

## police: W156, W157, W163–W170, W184, W188

- **W156:** the check is right, but the message names the arguments the wrong way round: `police rate 1mbit` prints
  `'burst' requires 'rate'.`, and `pkts_rate 10` prints `'pkts_burst' requires 'pkts_rate'.`.
- **W157 and W168**
  - **W157:** police's control is parse_action_control_slash's one-word form, which takes no jump or trap. `trap`
    ends police (readback `action reclassify`) and starts a gact action.
  - **W168:** the one-word form reads one word, as exceed: `conform-exceed drop pass` is exceed drop, and `pass` is
    then police's own control word (readback `action pass`).
- **W163:** the request's rate spec carries mpu 0 for `mpu 65536`, the u16 truncation; gotc sends the same (ec-098).
  The kernel doesn't print mpu at 0.
- **W164:** `mtu 255` and `burst 10k/1` both give cell_log 0. The kernel's qdisc_get_rtab refuses the table, and
  tcf_police_init reports it as -ENOMEM (K63).
- **W165:** `mtu 4294967295` is accepted (readback `mtu 4Gb`). cell_log is 24, and rtab[255] is 0 in tc's request:
  `256<<24` is int overflow, which x86 wraps. gotc copies the wrap (ec-100; a mutant without it is killed).
- **W166:**
  - `rate 7bit` rounds to 0, so no rtab is sent: readback rate 0bit, burst 0b.
  - `rate 0 rate 1mbit` gets past duparg because duparg tests rate64 != 0.
  - `rate nan`: get_rate64's double-to-u64 cast is UB. On x86 it gives 2^63, which the u32 field truncates to 0, so
    rate is 0 while the burst computed from the 64-bit rate reads back as 590295810358b.
  - gotc copies the x86 cast: NaN is 2^63, and 2^64 or more is 0 (ec-109). The plan said to refuse these, but the
    result is fixed on x86, so there was no reason to.
  - **Extended in increment 23:** W297: gate's times go through the same strtod-to-__s64 cast: inf, nan and 1e30 are sent as 0x8000000000000000 and accepted (tcact2write ec-204–ec-206). gotc refuses them by name, as it does here. See [increment 23](#increment-23-pedit-tunnel_key-ife-ct-gate-bpf-and-the-bpf-filter-w216w320-k77k89).
- **W167:** `ppsburst64 = tc_calc_xmittime(pps64, ppsburst64)` (m_police.c:251). tc_calc_xmittime returns an unsigned
  tick count, so 1000 packets at 1 pps overflows it, and the kernel reads back `pkts_burst 274`.
- **W169:** goto in the slash form is goto chain 0.
  - **Conform side:** `goto/pass` sends tcf_action GOTO_CHAIN, which a standalone action can't hold:
    `can't goto NULL proto/chain` (act_api.c:84-90).
  - **Exceed side:** `pass/goto` sends RESULT GOTO_CHAIN: `goto chain not allowed on fallback` (act_police.c:136-141).
  - **Other forms:** `foo/pass` returns -1 with no message of its own. `jump 1/pass` is `Invalid "jump count" (1/pass)`.
- **W170:** `p 2mbit` is peakrate, and `o` is `ok` (readback `action pass`).
  - **Extended in increment 23:** the six increment-23 kinds collide the same way: pedit's `r` is retain, a bare `p` is pedit, `a` is at and `u` u32 (W225–W227, W237); tunnel_key's `s`, `d`, `t`, `c`, `n` and `e` (W255); ife's `d`, `e`, `t`, `s`, `a` and `u` (W270); ct's `c`, `co`, `h` and `helpe` (W292); gate's `c`, `p` and `h` (W302); bpf's mode words and the bpf filter's `s` and `f` (W314, W318). See [increment 23](#increment-23-pedit-tunnel_key-ife-ct-gate-bpf-and-the-bpf-filter-w216w320-k77k89).
  - **Extended in increment 24:** flower's keyword chain captures common prefixes the same way: `i`, `ip` and `ip_` are ip_flags (W321, tcflowerwrite ng-001), `skip` is skip_hw (W322, ec-098), `t` is tcp_flags (W323, ec-116), `a` is arp_tip (W324, ng-002), `d` and `dst` are dst_mac (W325, ec-069), and `c`, `co`, `ct`, `v`, `e` and `g` win too (W326, ec-099–ec-103, ec-117). Inside `mpls lse`, `t` is tc (W400, ng-078). See [increment 24](iproute2-tc-flower-write.md#lead-entries).
- **W184:** get_size_and_cell writes a NUL over the `/` before invarg prints, so `burst 10k/x` names `"10k"`.
  - The slash is put back only once CELL parses as an integer. A CELL that isn't a power of 2 (`10k/3`), or a SIZE past
    u32, prints the whole word.
  - **Extended in 22W to tbf:** q_tbf.c's `burst` and `mtu` go through the same helper, so its explain1 prints the cut
    word too. Before 22W, gotc's tbf printed the whole word; `sizeCellShown` now serves both, pinned by
    TestSizeCellShown.
- **W188** (dropped: a duplicate of AC33)
  - **Why dropped:** [iproute2-tc-action.md](iproute2-tc-action.md)'s AC33 is this lead, found live in increment 12
    (V014). The sweep missed it because AC33 was recorded against the read increment. The number is kept; AC33 has
    the write-side evidence below as an extension.
  - **Where:** m_police.c:167-168.
  - **Trigger:** `police rate 1mbit burst 10k avrate 1mbit index 1`.
  - **Outcome:** `if (rate64 && avrate) return -1;` prints nothing, so the user sees only `bad action parsing`,
    `parse_action: bad value (9:police)!` and `Illegal "action"`, rc 255.
  - **Pinned by:** ng-004. **gotc:** copies it.
  - **Related:** avrate alone reaches the kernel and is refused, because tc actions add never sends an estimator
    (K64, ng-005).

## mirred: W158–W162

- **W158:** redirect's arm never reads a control word, so `redirect dev d1 pipe` is mirred (stolen) followed by a
  gact pipe action. W175 is the index-then-control variant.
- **W159:** unknown words between keywords are skipped by NEXT_ARG.
- **W160:** the missing newline in `invalid block ID` runs it into `bad action parsing`.
- **W161:** once `dev` is seen, mirred stops reading, so `blockid 5` is the next action's kind. tc prints
  `Bad action type blockid` and gact's full usage, rc 255.
  - **Extended in increment 23:** W288 is the reverse case: ct reads `index` only inside its loop, so `ct commit pipe index 5` sends `index` as the next kind, which the kernel refuses (tcact2write ng-091). See [increment 23](#increment-23-pedit-tunnel_key-ife-ct-gate-bpf-and-the-bpf-filter-w216w320-k77k89).
- **W162:** ll_name_to_index falls back to `if%u` parsing, so `if3junk` is ifindex 3, which here is d0 (readback
  `Redirect to device d0`). A missing device prints `Cannot find device "nosuch"`, `bad action parsing`,
  `parse_action: bad value (7:mirred)!` and `Illegal "action"`.

## skbedit, vlan, csum: W171–W175

- **W171:** `id 010` is 8 (readback `push id 8`). `id 4095` reaches the kernel: ERANGE with no extack (K68).
  - **Extended in increment 23:** pedit's offmask is base 16 with no `0x` and at and shift base 0 (W217); its offset is signed base 0 (W235); gate's interval, priority, flags, ipv and maxoctets are base 0 (W296). See [increment 23](#increment-23-pedit-tunnel_key-ife-ct-gate-bpf-and-the-bpf-filter-w216w320-k77k89).
  - **Extended in increment 24:** flower's bases are as mixed: spi, tcp_flags, the geneve, gtp and pfcp fields and the tos mask are hex; ct_zone, ct_mark, masked ports, vxlan and erspan are base 0; the rest base 10. The usage's NOTE names only CLASSID and IP-PROTO as hex (W357, tcflowerwrite ng-031). See [increment 24](iproute2-tc-flower-write.md#lead-entries).
- **W172:** ll_addr_a2n zero-fills a short MAC, takes a dotted quad as bytes, and stops at six groups.
  `zz:00:…` prints `"zz" is invalid lladdr.` then `argument "zz" is wrong: dst_mac is invalid`: both are cut at the
  first `:`.
  - **At HEAD** (5faf18f672c1, 2026-08-23, after v7.2.0): ll_addr_a2n parses with strtoul and no longer writes to
    arg. Eight groups and trailing garbage are refused, and both messages name the whole argument. A short MAC is still
    zero-filled and a dotted quad still taken as bytes, so ec-147 and ec-148 would still pass at HEAD, and ng-038's
    stderr would change.
  - **gotc:** `llAddrA2N` copies v7.2.0, the version the corpus was captured with.
  - **Extended in increment 23:** pedit's `eth src/dst` goes through ll_addr_a2n too, but pedit wants exactly six groups, so a short MAC and a dotted quad fail with no message (W232, tcact2write ng-019, ng-020). At HEAD (5faf18f672c1) trailing junk and seven groups are refused with a message and the colons are no longer written. See [increment 23](#increment-23-pedit-tunnel_key-ife-ct-gate-bpf-and-the-bpf-filter-w216w320-k77k89).
  - **Extended in increment 24:** flower takes ll_addr_a2n's length unchecked: `dst_mac aa` sends `aa` and five uninitialised stack bytes, which differed between two runs, and `dst_mac 1.2.3.4` four bytes and two stack bytes (W370, tcflowerwrite ec-066–ec-068). Still present at HEAD; gotc refuses it by name. See [increment 24](iproute2-tc-flower-write.md#lead-entries).
- **W173:** with `index` first, csum's loop never sees an UPDATE word. The kernel stores flags 0, and tc prints them
  as `csum (?empty)`.
- **W174:**
  - `priority 10` is read as hex (`:10`), and `100000001` wraps to `:1`.
  - A second `mark` replaces the value but keeps the first mask (`6/0xff`).
  - `mark 010` is base 0, so 8.
- **W175:** each kind reads its control before `index`. A control after `index` is the next action, a gact. tc's
  request holds two actions, and gotc's matches it (ec-121, ec-137, ec-150, ec-163).
  - **Extended in increment 23:** pedit (W243), tunnel_key (W264), ct (W288, reversed), gate (W303) and bpf (W312, where `index` ends the loop) have the same order problem. See [increment 23](#increment-23-pedit-tunnel_key-ife-ct-gate-bpf-and-the-bpf-filter-w216w320-k77k89).

## nat and simple: W189–W195, W213

- **W189**
  - **Where:** m_simple.c:150, `addattr_l(n, MAX_MSG, TCA_DEF_DATA, simpdata, SIMP_MAX_DATA)`.
  - **Mechanism:** simpdata points at the argv word, and 32 bytes are copied whatever its length.
  - **Outcome:**
    - `sdata hi index 7` sends `hi\0index\07\0` and then the first bytes of the **environment**:
      `SHELL=/run/current-sy` (ec-178). `sdata x index 5 drop` likewise (ec-179).
    - In a batch, argv points into the line buffer, so line 2's `sdata hi` sends the rest of line 1's longer text
      (`\0LLLLLLLL\0index\01\0coo`, ec-269).
    - The kernel stores DEF_DATA only up to the first NUL (readback `Simple <hi>`, K72), so nothing persists. But the
      bytes reach the kernel, and anyone listening on nlmon.
  - **Determinism:** the two batches agree byte for byte, because the guest's environment is the same each run.
  - **The batch line buffer** (22W): getline reuses one buffer, and makeargs (tc.c) cuts the line in place.
    - The line and its NUL are written over the old content, so a shorter line 2 is followed by line 1's tail.
    - makeargs writes a NUL at the first separator after each word. A second space stays a space, and a `#` comment's
      `#` becomes a NUL with the comment text left after it.
    - A continued line (`\` at the end) is joined in a heap buffer, so what follows is heap: gotc sends zeros there.
  - **Other parsers' NULs** (22R, PR #375 review): several parsers write a NUL into their argv word and never put it
    back, so a later, shorter batch line's sdata copies the NUL, not the original byte:
    - ll_addr_a2n's colons (ll_addr.c:65; vlan's `dst_mac` and `src_mac`), each written before its group is read;
    - skbedit's `mark A/B` slash (m_skbedit.c:86);
    - get_size64_and_cell's slash (tc_util.c:265), only when the size or the cell fails to parse, which is put back
      otherwise (police's invarg ends the batch, so this is seen after tbf and htb);
    - flow_parse_keys' commas (f_flow.c:70), up to the comma after an unknown key;
    - fw's `handle A/B` slash (f_fw.c:43).
    Checked against host tc 7.2.0 under strace in an unprivileged netns: every byte gotc knows matches
    (TestGotcBatchArgvNuls). get_prefix_1 and the `/` of a control word put the byte back. flower (whose writes gotc
    doesn't port yet), ct and gate (increment 23) do the same.
  - **In a filter:** `filter add … matchall action simple sdata hi` is the end of argv, then the environment (ec-250).
  - **tdc:** the tdc simple rows send the tdc runner's environment. Their replay masks it, as for the corpus.
  - **gotc:** sends what tc reads from argv or the line buffer (TestArgMem), zeros past them, and the replay masks those
    bytes.
  - **Extended in increment 23:** the same persistence for argv NULs: pedit's MAC colons (W232), tunnel_key's strtok_r (W265) and ct's `/` for mark and label (W291) each show up in a later line's `simple sdata` (tcact2write ec-255, ec-256, ec-257). See [increment 23](#increment-23-pedit-tunnel_key-ife-ct-gate-bpf-and-the-bpf-filter-w216w320-k77k89).
  - **Extended in increment 24:** flower leaves NULs in argv that persist in a batch line: the port `-`; the `/` of ct_zone, ct_mark, ct_label, masked ports, vxlan, erspan, gtp, pfcp and the flags; geneve's `,`; the MAC `:`. Line 2's simple sdata shows each (W406, tcflowerwrite ec-171–ec-174). See [increment 24](iproute2-tc-flower-write.md#lead-entries).
- **W190:** simple reads `index` and then stops; `drop` after it is a gact action.
- **W191:** a bare kind word hits NEXT_ARG first, so the user sees `Command line is not complete. Try option "help"`
  rather than the kind's explain text.
  - **Extended in increment 23:** tunnel_key (W254), ife (W269), ct's `nat` (W277), gate's sched-entry (W300) and bpf (W313) print `Command line is not complete` for a bare word too. See [increment 23](#increment-23-pedit-tunnel_key-ife-ct-gate-bpf-and-the-bpf-filter-w216w320-k77k89).
  - **Extended in increment 24:** flower's mpls messages lack context the same way: `mpls lse depth` at the end of the line is `Command line is not complete`, rc 255, and a bad field is `Illegal "tc"` with no mention of mpls (W401, tcflowerwrite ng-079; W400, ng-078). See [increment 24](iproute2-tc-flower-write.md#lead-entries).
- **W192:** `nat ingress 10.0.0.0/33 1.1.1.1` prints `Illegal nat construct (ingress)` then nat's usage.
- **W193:** parse_nat_args ORs the egress flag into sel.flags and overwrites the addresses, so the second `nat`'s
  addresses are kept under the first's direction: readback `egress 11.0.0.0/8 3.0.0.0`.
- **W194:** NEW is read with get_addr, which drops `/16` silently.
  - **Extended in increment 23:** pedit's `ip src` drops the prefix length the same way (W233); `ip6 src` drops `/64` (W234). See [increment 23](#increment-23-pedit-tunnel_key-ife-ct-gate-bpf-and-the-bpf-filter-w216w320-k77k89).
- **W195:** get_addr_ipv4's inet_aton accepts `010` (octal) and `10.1`. get_prefix accepts `/0x10` and a dotted
  netmask.
  - **Extended in increment 23:** pedit's `ip src` takes legacy IPv4 and any/all/default as 0.0.0.0 (W233). See [increment 23](#increment-23-pedit-tunnel_key-ife-ct-gate-bpf-and-the-bpf-filter-w216w320-k77k89).
  - **Extended in increment 24:** flower's addresses go through get_prefix: `dst_ip 010.0.0.1` is 8.0.0.1 and `dst_ip 10.1` is 10.1.0.0 (W363, tcflowerwrite ec-136, ec-137). See [increment 24](iproute2-tc-flower-write.md#lead-entries).
- **W213:** with no sdata no DEF_DATA is sent, and act_simple.c:127-133 refuses with EINVAL, no extack.

## connmark, ctinfo, sample: W208–W212, W214, W215

- **W208:** the statemask's get_u32 fails, so the word is left for parse_action, which reads it as a kind.
  - **Extended in increment 23:** pedit: an unknown word after a key is the next action kind (W245, tcact2write ng-034). See [increment 23](#increment-23-pedit-tunnel_key-ife-ct-gate-bpf-and-the-bpf-filter-w216w320-k77k89).
- **W209:** cpmark 0 is "unset", so no CPMARK is sent. The kernel accepts a ctinfo with no mode at all (K76).
- **W210:** the loop that skips the kind word matches any word, so a stray word after the kind is eaten.
  - **Extended in increment 23:** ife's kind-word loop eats `i` and `if` the same way (W269). See [increment 23](#increment-23-pedit-tunnel_key-ife-ct-gate-bpf-and-the-bpf-filter-w216w320-k77k89).
- **W211 and W212**
  - **W211:** the missing-count message is the first check.
  - **W212:** `index` short-circuits the checks, and the kernel refuses with extack
    `sample rate and group are required` (act_sample.c:83-87).
  - **Related:** `rate 0` is `invalid sample rate` (act_sample.c:94-97, ng-060).
- **W214:** tc's TcConnmark has its 2 bytes of tail padding zeroed, and gotc's encoder zeroes them too (ec-180–ec-183).
  - **Extended in increment 23:** tc_ife's two bytes of tail padding are zeroed by `= { 0 }` (W275); every ife row's bytes pin them. See [increment 23](#increment-23-pedit-tunnel_key-ife-ct-gate-bpf-and-the-bpf-filter-w216w320-k77k89).
- **W215:** parse_action_control reports the bad chain index, then connmark's own fallback reports it again. gact's
  usage follows, rc 255.
  - **Extended in increment 23:** pedit's (W244) and gate's (W303) `goto chain x` are reported twice the same way (tcact2write ng-033, ng-114). See [increment 23](#increment-23-pedit-tunnel_key-ife-ct-gate-bpf-and-the-bpf-filter-w216w320-k77k89).

## skbmod and mpls: W196–W207

- **W196:** `sscanf("%hhx:%hhx:…")` takes the first six fields and ignores what follows.
  - **A bare `0x`** (22R, PR #375 review): glibc's `%x` takes `0x` as a prefix and can't give the `x` back, so a group
    that is `0x` with no hex digit after it is no conversion. `skbmod set dmac 0x:2:3:4:5:6` is refused with
    `Invalid dst mac address`, rc 255, and vlan's `dst_mac 0x:…` (ll_addr_a2n's `%x`) with `"0x" is invalid lladdr.`
    `00x:` is 0, the second 0 being a digit. Checked against glibc 2.44 and host tc 7.2.0. gotc had read `0x` as 0
    and sent the request; it now refuses as tc does (TestScanfMac, TestLlAddrA2N).
  - **Extended in increment 23:** ife's dst and src MACs use the same `%hhx` parse, so trailing junk is accepted (tcact2write ec-147, ec-148); bpf's instruction fields wrap through `%hu %hhu %hhu %u` (W309). See [increment 23](#increment-23-pedit-tunnel_key-ife-ct-gate-bpf-and-the-bpf-filter-w216w320-k77k89).
- **W197:**
  - act_skbmod.c:152-155 replaces the whole flag set with SWAPMAC, so the dmac in `set dmac X swap mac` is dropped
    (readback `swap mac`).
  - `skbmod mac` alone is swap mac, because the kind loop eats words (W210).
- **W198 and W199**
  - **W198:** etype 0 sends the flag with no ETYPE attribute; the kernel refuses with EINVAL, no extack.
  - **W199:** the debug lines are printed on success too.
    - **Extended in increment 23:** ife writes the same kind of stderr chatter (`IFE type 0x%04X` and the allow and
      use lines), in decode too, where the values are dropped (W273, tcact2write ec-146). See [increment 23](#increment-23-pedit-tunnel_key-ife-ct-gate-bpf-and-the-bpf-filter-w216w320-k77k89).
- **W200:** skbmod reads its index with `get_u32(&p.index, *argv, 0)` (m_skbmod.c:127), base 0, where the other
  eleven kinds pass base 10: `skbmod swap mac index 010` creates index 8 (ec-206). gotc copies it, and a mutant that
  reads it in base 10 is killed by that row.
  - **Extended in increment 23:** pedit's index (W247), tunnel_key's id, dst_port and index (W256) and gate's index are base 10; ife's mark, prio, tcindex, type and index are base 0 (W272). See [increment 23](#increment-23-pedit-tunnel_key-ife-ct-gate-bpf-and-the-bpf-filter-w216w320-k77k89).
- **W201:** mpls's missarg is exit(-1), so the rest of a `-force` batch never runs (ng-093). Compare nat's -1 return in
  ng-094, which carries on, rc 1.
  - **Extended in increment 23:** ife's mode check and usage (W268) exit(-1) and end a `-force` batch (tcact2write ng-158); pedit's help and NEXT_ARG sites do too (W246). See [increment 23](#increment-23-pedit-tunnel_key-ife-ct-gate-bpf-and-the-bpf-filter-w216w320-k77k89).
- **W202:** `mpls help` (ng-076, rc 255) prints usage() from m_mpls.c:26-37. It lists pop, push, mac_push and modify,
  but not dec_ttl, which the parser takes (m_mpls.c:114), nor `index`. It shows push's label in brackets, though
  push without a label is a missarg exit (m_mpls.c:179; W201, ng-093). This is from reading the text against the
  parser: the row pins the text, not a wrong outcome. gotc prints the same usage.
- **W203 and W207:** the kernel refuses both, each with an extack (K74). `mac_push` with no label passes tc's check.
- **W204:**
  - `pop protocol 0` is tc's own refusal.
  - `push label 5 protocol 0` sends no PROTO, and the kernel defaults to mpls_uc.
  - **Extended in increment 23:** ife's `use mark 0` sends nothing (W271); gate's priority -1 and zero flags or times are not sent, so replace can't reset them (W299). See [increment 23](#increment-23-pedit-tunnel_key-ife-ct-gate-bpf-and-the-bpf-filter-w216w320-k77k89).
- **W205 and W206:** `ind` is compared with strcmp, so it isn't `index`, and the action word is never found. `t` is
  matches()' prefix of `tc`.
  - **Extended in increment 24:** flower's `mpls lse` has the same prefixes: `t` is tc, `l` label, `d` depth and `b` bos, so `t 64` is `Illegal "tc"` (W400, tcflowerwrite ng-078). See [increment 24](iproute2-tc-flower-write.md#lead-entries).

## Batches: W185, W201

- **The rows:** ng-092 (police's invarg), ng-093 (mpls's missarg) and ng-094 (nat's -1 return), each under `-force`.
- **Outcome:** the first two end tc on line 1 (rc 255, line 2 never runs). The third prints `Command failed b.txt:1`
  and runs line 2 (rc 1).
- **Extended in increment 23:** pedit's NEXT_ARG and help sites (W246), ife's usage (W268, tcact2write ng-158), ct's
  `nat src foo` usage (W278), gate's invarg and help (W301) and get_addr's exit(1) (W250, tcact2write ng-159) end
  a `-force` batch the same way; ct's -1 return carries on. See
  [increment 23](#increment-23-pedit-tunnel_key-ife-ct-gate-bpf-and-the-bpf-filter-w216w320-k77k89).
- **Extended in increment 24:** flower's exits end a `-force` batch the same way: get_prefix's exit(1) (W403, tcflowerwrite ng-085) and invarg's exit(-1) (W375, ng-086), while a -1 return carries on to line 2 (ng-087); `mpls lse`'s missarg `"depth" is required` (W399, ng-077) exits too. See [increment 24](iproute2-tc-flower-write.md#lead-entries).

## K63–K76. Kernel notes

Each note is cited to linux v7.4-rc4 and observed on 7.3.1.

| note | where | what | pinned by |
|---|---|---|---|
| K63 | act_police.c:100-112 | a rate table qdisc_get_rtab refuses (cell_log 0) is reported as -ENOMEM, `Cannot allocate memory` | ng-007, ng-008 |
| K64 | act_police.c:114-127 | AVRATE on a create with no estimator is EINVAL with no extack; m_action.c has no estimator keyword, so a standalone police can never have avrate | ng-005 |
| K65 | act_police.c | a police with no rate, burst or pps is created: `police index 3` is rate 0bit, burst 0b, mtu 4Gb, action reclassify; `rate 7bit` likewise | ec-107, ec-108 |
| K66 | act_api.c:269-273; act_police.c:411-436 | every software-only police whose conform or exceed is reclassify (the default) gets `Warning: act_api: Failed to setup tc actions for offload.`: the offload translation is tried with no device to offload to, and the generic message overwrites act_police.c:424's specific `Offload not supported when conform/exceed action is "reclassify"` | every police row with the default action (ec-001 …) |
| K67 | act_api.c:84-90; act_police.c:136-141 | a standalone action can't goto a chain (`can't goto NULL proto/chain`); police's RESULT can't either (`goto chain not allowed on fallback`) | ng-006, ng-012 |
| K68 | act_vlan.c:165-172 | a push vid ≥ 4095 is ERANGE with no extack | ng-034 |
| K69 | act_api.c:171-176,1452-1458; 280-281,1582-1584 | SKIP_SW with SKIP_HW is EINVAL with no extack; SKIP_SW alone on a standalone action is EINVAL with no extack when nothing took it into hardware. *Extended in increment 24:* flower's `skip_sw skip_hw` and skip_sw alone on a dummy (K107; tcflowerwrite ng-025, ng-026). | ng-077, ng-078 |
| K70 | act_api.c:1770-1774 | a delete or get with no INDEX is `Invalid TC action index value` (EINVAL); a missing index is `TC action with specified index not found` (ENOENT) | ng-085, ng-086 |
| K71 | act_api.c:1516-1519 | 33 actions in a standalone add are refused as `Only 32 actions supported per filter`: the message says filter for a request with no filter | ng-083 |
| K72 | act_simple.c:127-133 | no DEF_DATA is EINVAL with no extack; DEF_DATA is kept only up to its first NUL, so W189's trailing bytes are dropped | ng-049, ec-178 |
| K73 | act_skbedit.c:215-220; act_skbmod.c:146-155 | skbedit with no flags, and skbmod with none (or etype 0), are EINVAL with no extack; skbmod's SWAPMAC or ECN replaces the whole flag set | ng-030, ng-064, ng-062, ec-204 |
| K74 | act_mpls.c:130-145,241-245 | label 3 (MPLS_LABEL_IMPLNULL) is `MPLS label out of range`; mac_push without a label is `Label is required for MPLS push`; both EINVAL | ng-070, ng-071 |
| K75 | act_sample.c:83-97 | rate and group are required (`sample rate and group are required`), and rate 0 is `invalid sample rate` | ng-058, ng-060 |
| K76 | act_ctinfo.c:171-186 | only TCA_CTINFO_ACT is required: a ctinfo with neither dscp nor cpmark is created and does nothing | ec-190, ec-189 |

22B's HEAD check: none of the act_*.c files these notes cite has a commit after v7.4-rc4 at torvalds/linux
fe6ff8d5d675 (2026-11-29), so every note stands. K8 of [iproute2-tc-action.md](iproute2-tc-action.md) also covers the
delete side (W179). The m_action.c claim in K64 was checked at v7.2.0: no `estimator` or TCA_RATE appears in it.

## Bug-class candidates

These are for the user's review. [bug-classes.md](bug-classes.md) is unchanged.

- **A fixed-length copy from a variable-length source** (W189): `addattr_l(…, ptr, FIXED)` where ptr is a user string.
  Here it sends the process environment to the kernel.
- **"0 means unset" sentinels that swallow a legal 0** (W163, W166, W204, W209): a value the user typed is dropped, or
  turned into a missing-argument error.
- **A parser that hands an unrecognised word to the next action as its kind** (W158, W161, W173, W175, W190, W208):
  the user's typo becomes a gact action, or a `Bad action type` with gact's usage.
- **A positive error return that the caller's `< 0` test misses** (W187): the loop carries on over words it has
  already used.

## Increment 23: pedit, tunnel_key, ife, ct, gate, bpf and the bpf filter (W216–W320, K77–K89)

**Status (2026-12-01, increment 23: 23C captures, 23W gotc, 23B write-up, 23L live diff):**

- **Not submitted to netdev.** Drafts for the user's review, recorded only here, like the rest of this directory.
- **Scope:** the parse side of `tc/m_pedit.c` with `p_ip.c`, `p_ip6.c`, `p_icmp.c`, `p_tcp.c`, `p_udp.c` and
  `p_eth.c`; `m_tunnel_key.c`; `m_ife.c`; `m_ct.c`; `m_gate.c`; `m_bpf.c`; `f_bpf.c`; and `lib/bpf_legacy.c`'s cBPF
  parser (bpf_parse_string, bpf_ops_parse, bpf_do_parse, bpf_load_common). eBPF (object-file, object-pinned, pinned,
  fd) reaches bpf(2) or the ELF loader and is out of scope.
- **Numbering:** leads continue at **W216**; kernel notes at **K77**. The sweep listed W216–W320; capturing found no
  lead outside them.
- **Source:** iproute2 **v7.2.0** line numbers, read with `git show`; kernel behaviour from the corpus (kernel 7.3.1)
  and linux **v7.4-rc4**.
- **Corpus:** `pkg/xtcpnl/testdata/7_3_1/ws/tcact2write/` (418 rows: 258 writes, 160 refusals), kernel 7.3.1, tc
  7.2.0. "ec-N" and "ng-N" in this part are its rows.
  - Two batches on one boot agree on every row's rc, stdout, stderr and readback, and on all 336 requests byte for byte
    (seq and pid zeroed).
- **What the trial batches changed:**
  - **Corrected:** W220 (key 129 is followed by the generic message), W267 (accepted while a meta module is loaded),
    W288 and W303 (the kernel refuses the stray `index` kind; tc sends it), W295 (`1.5` is consumed), W307 (the edges
    are 2039 and 2042).
  - **Kernel answers corrected:** W251 and W281 are ERANGE; W259's short DATA is ERANGE; W283's unknown helper is
    EINVAL and its long name ERANGE; W320's skip_sw is ENOTSUP (EOPNOTSUPP).
  - **Accepted, refused by name in gotc:** W280's 63-byte range and W297's UB time casts are sent and accepted.
  - **W294 has no corpus row.** Its value is uninitialised stack memory that differed in every run (see its entry), so
    no two batches could agree. 23W pins gotc's refusal by name with a unit test.
  - **Determinism:** a fresh `ife decode` with no meta module loaded is EINVAL (K79), so the first trial's outcome
    depended on whether an encode row had loaded act_meta_* first. The rows now load the three meta modules up front.
- **HEAD check (23B, 2026-11-30):** iproute2's GitHub mirror at 3f4b36e5b10a (2026-11-30), with
  `gh api …/compare/v7.2.0...main` (92 commits, v7.3.0 among them) over every file this part cites.
  - **No commit after v7.2.0:** m_pedit.c, m_pedit.h, the six p_*.c, m_tunnel_key.c, m_ife.c, m_ct.c, m_gate.c,
    m_bpf.c, f_bpf.c, lib/bpf_legacy.c and utils_math.c. Every lead in those files is open at HEAD.
  - **lib/ll_addr.c, 5faf18f672c1 (2026-08-23, in v7.3.0):** ll_addr_a2n now parses with strtoul and leaves arg
    alone, which changes W232 at HEAD. Trailing junk after the sixth group (ec-098) and seven groups (ng-021) are
    refused with `"…" is invalid lladdr.` naming the whole argument (ng-022's message is no longer cut at the `:`),
    and no colon is written, so ec-255's second line would carry no NULs. A short MAC (`aa`, ng-019) and a dotted
    quad (ng-020) still return 1 and 4, and pedit still fails them with no message. W172 is the same change.
  - **lib/libnetlink.c:** the receive path (sender checks, `NLMSG_OK` walking, the remnant check) and the opening
    seq changed; addattr_l, addraw_l and addattr_nest did not, so W248, W293 and W307 stand at HEAD. 24B's re-check
    (d7e038f99479) finds cf4eec518462, which zeroes addattr_l's alignment padding; its bound check is unchanged, so
    they still stand.
  - **lib/utils.c:** getcmdline's error paths and resolve_address's cache (see increment 22's check); get_addr,
    get_integer, get_u32 and get_size are unchanged, so W250, W279 and W295 stand.
  - **tc/m_action.c:** 55c024f3475a (c4d6334c55aa before main was rewritten) fixes increment 22's W182 (see its
    entry); no increment-23 lead changes.
  - **Kernel:** torvalds/linux at 19cc08c1a6a6 (2026-11-30) has no commit after v7.4-rc4 (2026-11-22) in
    act_pedit.c, act_tunnel_key.c, act_ife.c, net/ife/ife.c, act_ct.c, act_gate.c, act_bpf.c, cls_bpf.c, act_api.c,
    act_meta_mark.c or tc_pedit.h, so K77–K89 stand at HEAD.
- **gotc (23W):** every parser is ported. The 418 rows replay byte for byte (stdout, stderr, rc and every request,
  seq aside) in TestGotcCorpus, apart from 12 rows gotc refuses by name: the eight eBPF rows (ng-139–ng-144, ng-153,
  ng-154), W280's 63-byte nat range (ec-168) and W297's inf, nan and 1e30 times (ec-204–ec-206). W294 is refused by
  name in a unit test. tcactwrite ec-217–ec-222 and tcfwrite ec-117 are sent byte for byte, and of the tdc writes
  only flower's two filter rows stay refused. gotc found no lead beyond W216–W320 and no kernel note beyond K89.
- **Live diff (23L):** tc 7.2.0 and the gotc_write build ran side by side on the workbench (kernel 7.3.1) for all 418
  rows, tcactwrite ec-217–ec-222 and tcfwrite ec-117. tc's stdout, stderr and rc equal the corpus on every row, so
  each kernel answer behind K77–K89 recurred on a second boot, and W280's and W297's sends gave the same bytes again.
  gotc's requests equal tc's on every row but the 12 it refuses by name (eBPF, W280, W297). Where they differ in
  stderr, it is only the kernel's reply, which a dry run never hears: for example gate's `Warning: Attribute isn't
  type 'entry'.` after W293's broken entries. No lead was added or changed.

| lead | where (v7.2.0) | what | pinned by | status | gotc |
|---|---|---|---|---|---|
| W216 | m_pedit.c:489-511 | the man page's `at A offmask M shift S` is refused: the parser is positional (`at A M S`), so `offmask` fails get_u32 and the error names the offset, `Bad pedit construct (12)` | ec-089, ng-002 | confirmed | copies (23W) |
| W217 | m_pedit.c:500 | offmask is get_u32 base 16 with no `0x` (`10` is 0x10); at and shift are base 0 | ec-090 | confirmed (request bytes held by the 23W replay) | copies (23W) |
| W218 | m_pedit.c:430-436,513-517,664 | the word in `Bad pedit construct (X)` is wherever parse_munge left argv: the offset for a parse failure, the next word after a pack failure, `(null)` at the end of the line, the kind for a layered failure | ng-003, ng-004 | confirmed | copies (23W) |
| W219 | m_pedit.c:547 | every layered failure first prints `bad pedit parsing` | ng-005 | confirmed | copies (23W) |
| W220 | m_pedit.c:122-123 | key 129 fails in pack_key with no message of its own; only the generic `Bad pedit construct (index)` follows (the kernel takes 255). *Corrected:* the sweep said silent | ec-088, ng-006 | confirmed, corrected | copies (23W) |
| W221 | m_pedit.c:173-175,203-205 | `pack_key8 bad value (val 100 mask 0` has no closing parenthesis; pack_key16's message has no values | ng-007, ng-008 | confirmed | copies (23W) |
| W222 | m_pedit.c:394-397 | `retain is not supported for fields longer the 32 bits` (sic), also for `eth dst preserve` and an ip6 retain | ng-009, ng-010 | confirmed | copies (23W) |
| W223 | m_pedit.c:351-352,400-406 | `invert` on eth or ip6 fields sets 0xff… (mask 0) instead of inverting: pack_mac and pack_ipv6 zero the mask | ec-091, ec-092 | confirmed (request bytes held by the 23W replay) | copies (23W) |
| W224 | m_pedit.c:376-392 | `preserve` sets retain 0, and a following `retain M` overrides it; `set V retain M` masks V silently | ec-093, ec-094 | confirmed (request bytes held by the 23W replay) | copies (23W) |
| W225 | m_pedit.c:386 | `r` after a command is retain: `ip ttl set 5 r` ends in NEXT_ARG, rc 255 | ng-011 | confirmed | copies (23W) |
| W226 | m_pedit.c:636 | a bare `p` after a key is `pedit`, not pass: NEXT_ARG, rc 255 | ng-012 | confirmed | copies (23W) |
| W227 | m_pedit.c:466-489 | `a` is `at`; `u` is u32 and `u1` u16 (matches() against u32 first) | ec-095, ec-096, ec-097 | confirmed | copies (23W) |
| W228 | m_pedit.c:33-41 | the usage contradicts the parser: `munge [ex]` (ex goes before munge), retain listed as a CMD, eth missing, icmp listed | ng-013 | confirmed | copies (23W) |
| W229 | m_pedit.c:141-145,438-440 | `Munge parameters not supported` is dead code; `only 'set' command is supported` also covers decrement, while invert, clear and preserve pass without ex | ng-014, ng-015 | confirmed | copies (23W) |
| W230 | m_pedit.c:59-66,73-114 | an unknown kind prints `Unknown action  hence option "bar" is unparsable` (two spaces; it names the next word), then bad pedit parsing and `Bad pedit construct (foo)`; at the end of the line, NEXT_ARG | ng-016, ng-017 | confirmed | copies (23W) |
| W231 | m_pedit.c:535-538 | a kind of 16 or more bytes leaves `k[16]` unterminated and reads past it into the dlopen name; the output is the unknown-kind output, naming the whole word | ng-018 | confirmed (output deterministic) | copies (23W): no kind of 16 bytes or more exists, so gotc gives the unknown-kind output tc gives |
| W232 | ll_addr.c via m_pedit.c:318 | eth MACs: exactly six groups; trailing junk after the sixth is accepted; a dotted quad or a short MAC is refused; the colon NULs persist in a batch line (line 2's simple shows `th\0dst\0set\002\000…`) | ec-098, ec-255, ng-019, ng-020, ng-021, ng-022 | confirmed; partly fixed at HEAD (5faf18f672c1) | copies (23W) |
| W233 | m_pedit.c:298-301 | `ip src` drops a prefix length (`10.0.0.1/8`), takes legacy IPv4 (`010.1` is 8.1.0.0) and any/all/default as 0.0.0.0 | ec-099, ec-100, ec-101 | confirmed (request bytes held by the 23W replay) | copies (23W) |
| W234 | m_pedit.c:308-311 | `ip6 src any` sets :: (bytelen 0, val stays zero); `/64` is dropped | ec-102, ec-103 | confirmed (request bytes held by the 23W replay) | copies (23W) |
| W235 | m_pedit.c:456 | the offset is get_integer, base 0 and signed: `-4` passes the alignment check and is sent as 0xfffffffc; the kernel accepts it | ec-104 | confirmed | copies (23W) |
| W236 | p_ip.c:139-143 | `icmp_code` edits the type byte: offset 20, the same as icmp_type | ec-105 | confirmed (request bytes held by the 23W replay) | copies (23W) |
| W237 | p_ip.c:51,76 | `d` is dsfield and `p` precedence (both offset 1, the tos byte) | ec-106, ec-107 | confirmed | copies (23W) |
| W238 | p_ip6.c:51 | flow_lbl's retain is 0x7ffff (19 bits), so bit 19 of the 20-bit label can't be set | ec-108 | confirmed (request bytes held by the 23W replay) | copies (23W) |
| W239 | p_icmp.c:25 | `icmp` always fails (its parser returns -1), though the usage and man page list it | ng-023 | confirmed | copies (23W) |
| W240 | p_ip6/tcp/udp/eth.c:31; p_ip.c:115-119 | without `ex`, ip6, tcp, udp and eth fail with only `bad pedit parsing`; with `ex`, `ip sport`, `ip dport` and icmp_* fail the same way | ng-024, ng-025, ng-026, ng-027, ng-028, ng-029 | confirmed | copies (23W) |
| W241 | m_pedit.c:640-646 | `ok>1` counts `pedit` words too: `pedit pedit ex munge` prints `'ex' must be before first 'munge'` | ng-030 | confirmed | copies (23W) |
| W242 | m_pedit.c:633-681 | `pedit pipe` sends nkeys 0 (with ex, an empty KEYS_EX): the kernel refuses a create (`Pedit requires keys to be passed`) but binds an existing index (K86) | ec-235, ng-031, ng-032 | confirmed | copies (23W) |
| W243 | m_pedit.c:681-693 | index after control: `… set 1 index 5 pipe` leaves `pipe` for m_action.c, which adds a second (gact) action | ec-109 | confirmed (request bytes held by the 23W replay) | copies (23W) |
| W244 | m_pedit.c:681 | `goto chain x` is reported twice (`Illegal "chain index"`), then gact's usage | ng-033 | confirmed | copies (23W) |
| W245 | m_pedit.c:670-672 | an unknown word after a key becomes the next action kind: `Bad action type foo` and gact's usage | ng-034 | confirmed | copies (23W) |
| W246 | m_pedit.c:52,653; NEXT_ARG sites | `help` and every NEXT_ARG site exit(-1); a bare `ip src` returns -1 (argc < 2) | ng-035, ng-036 | confirmed | copies (23W) |
| W247 | m_pedit.c:686 | index is base 10: `index 0x5` prints `Pedit: Illegal "index"` | ng-037 | confirmed | copies (23W) |
| W248 | m_pedit.c:697-705 | addattr results are ignored: three 128-key ex actions pass 16384, `addattr_l ERROR` is printed and the rest is sent; the kernel refuses with `Not enough extended keys to parse` | ec-238, ng-157 | confirmed | copies (23W) |
| W249 | m_pedit.c:153-165 | an ex `add` on ip6 or eth sends independent 32- and 16-bit ADD keys, with no carry between them | ec-110, ec-111 | confirmed (request bytes held by the 23W replay) | copies (23W) |
| W250 | m_tunnel_key.c:45,357-370; utils.c:738 | `src_ip bogus` is get_addr's `Error: any valid address is expected rather than "bogus".` and exit(1), which also ends a `-force` batch; `Illegal "src_ip"` can't be reached | ng-045, ng-159 | confirmed | copies (23W) |
| W251 | m_tunnel_key.c:49-50; utils.c:578 | `src_ip any` (or default) is AF_UNSPEC with bytelen 0: a 0-byte IPV6_SRC, ERANGE with `Failed to parse nested tunnel key attributes` (K81) | ng-046 | confirmed | copies (23W) |
| W252 | m_tunnel_key.c:49 | a v4 src with a v6 dst is sent; the kernel refuses `Missing either ipv4 or ipv6 src and dst` | ng-047 | confirmed | copies (23W) |
| W253 | m_tunnel_key.c:321,459-466 | no set or unset word sends t_action 0: `Unknown tunnel key action` | ng-048 | confirmed | copies (23W) |
| W254 | m_tunnel_key.c:327-332 | `tunnel_key` alone ends in NEXT_ARG | ng-049 | confirmed | copies (23W) |
| W255 | m_tunnel_key.c:335-431 | prefixes: `s` is set, `d` dst_ip, `i` id, `t` tos, `n` nocsum (matches() order); `nofrag` is a strcmp | ec-126 | confirmed | copies (23W) |
| W256 | m_tunnel_key.c:61,73,450 | id, dst_port and index are base 10; the port's message is `Illegal "dst port"` (with a space) | ng-050, ng-051, ng-052 | confirmed | copies (23W) |
| W257 | m_tunnel_key.c:303-305 | tos and ttl are tried in base 10, then base 16: `tos 1a` is 26, but `ttl 010` is 10 | ec-127 | confirmed (request bytes held by the 23W replay) | copies (23W) |
| W258 | m_tunnel_key.c:150-190 | geneve's strtok_r merges empty fields, so `0102::01020304` shifts DATA into TYPE and fails; a missing DATA is refused by the kernel (`Missing tunnel key geneve option class, type or data`) | ng-053, ng-054 | confirmed | copies (23W) |
| W259 | m_tunnel_key.c:170-180; utils.c:1216 | geneve DATA is len/2 bytes: an odd last nibble is dropped unchecked and 1 char gives 0 bytes; the kernel refuses under 4 bytes (`less than 4 bytes long`, ERANGE) for both | ec-128, ng-055, ng-056 | confirmed | copies (23W) |
| W260 | m_tunnel_key.c:204-213 | `geneve_opts ''` sends an empty ENC_OPTS: `Empty list of tunnel options` | ng-058 | confirmed | copies (23W) |
| W261 | m_tunnel_key.c:252-289 | erspan's fields shift the same way: `2::1:16` is ver 2, index 1, dir 16, no hwid: `Missing tunnel key erspan option dir or hwid` | ng-057 | confirmed | copies (23W) |
| W262 | m_tunnel_key.c:391-405 | two option kinds send two ENC_OPTS nests; the kernel accepts it and keeps the last | ec-129 | confirmed | copies (23W) |
| W263 | m_tunnel_key.c:439 | NO_CSUM is always sent, even for unset; unset also sends the addresses, which the kernel accepts | ec-130 | confirmed | copies (23W) |
| W264 | m_tunnel_key.c:444-457 | index then control: `unset index 5 pipe` adds a second (gact) action | ec-131 | confirmed (request bytes held by the 23W replay) | copies (23W) |
| W265 | m_tunnel_key.c:150-288 | strtok_r writes NULs into argv, which persist in a batch line: line 2's simple shows `e_opts\0` `0102\080\000880022\00103\0` | ec-256 | confirmed | copies (23W) |
| W266 | m_tunnel_key.c:18-31,321-339 | the usage omits tos, ttl, index and CONTROL; a second set/unset prints `unexpected "set" - action already specified` | ng-059 | confirmed | copies (23W) |
| W267 | m_ife.c:150-163 | `ife index 5` counts as ok and sends flags 0 (decode) with no METALST; accepted while a meta module is loaded, EINVAL with no extack otherwise (K79). *Corrected:* the sweep predicted EINVAL | ec-138 | confirmed, corrected | copies (23W) |
| W268 | m_ife.c:163-166 | `ife pipe` prints `IFE requires decode/encode specified`, the usage, exit(-1), which ends a `-force` batch; every invarg exits too | ng-066, ng-158 | confirmed | copies (23W) |
| W269 | m_ife.c:73-75 | the kind-word loop eats `ife` and `i`; at the end of the line, NEXT_ARG | ec-139, ng-067 | confirmed | copies (23W) |
| W270 | m_ife.c:76-80,119,129 | `d` is decode (so dst needs `ds`), `e` encode, `a` allow, `t` type; the last of decode/encode wins | ec-140, ec-141 | confirmed | copies (23W) |
| W271 | m_ife.c:184-202 | `use mark 0` sends nothing for mark; use overrides allow; METALST is always mark, prio, tcindex in that order | ec-142, ec-143, ec-144 | confirmed (request bytes held by the 23W replay) | copies (23W) |
| W272 | m_ife.c:97-153 | mark, prio, tcindex, type and index are base 0 (`use mark 010` is 8; `index 0x5` is 5) | ec-145 | confirmed | copies (23W) |
| W273 | m_ife.c:171-172 | decode silently drops dst, src, type and allow/use (but still prints `dst MAC address <…>` and `IFE type`) | ec-146 | confirmed | copies (23W) |
| W274 | m_ife.c:168,177 | the nest opens after parsing; TYPE is a host-order u16 (0xED3E is sent 3e ed); encode always sends METALST | ec-132 | confirmed (request bytes held by the 23W replay) | copies (23W) |
| W275 | m_ife.c:53 | tc_ife's 2 bytes of tail padding are zeroed by `= { 0 }`; gotc pins zeros | ec-133 | confirmed (request bytes held by the 23W replay) | copies (23W) |
| W276 | m_ct.c:274 | `ct commit nat src addr 1.1.1.1` as the last words ends in NEXT_ARG: something must follow the range | ng-077 | confirmed | copies (23W) |
| W277 | m_ct.c:255 | `ct nat` as the last word ends in NEXT_ARG, though the usage shows `[nat]` | ng-078 | confirmed | copies (23W) |
| W278 | m_ct.c:263-265 | `nat src foo` prints the usage and exits | ng-079 | confirmed | copies (23W) |
| W279 | m_ct.c:50,58 | a bad nat address is get_addr's message and exit(1); the second address takes the first's family (`inet address is expected rather than "2001:db8::1"`); `Illegal nat address range` can't be reached | ng-080, ng-081 | confirmed | copies (23W) |
| W280 | m_ct.c:37-76 | SPRINT_BUF(64) with strncpy 63: a 63-byte range is left unterminated and parsed past buffer[63]. On the workbench the next stack byte was NUL in every run, so the full range was sent; gotc refuses it by name | ec-167, ec-168 | confirmed (stack byte NUL in 3 runs) | refuses by name (23W): `ct nat argument of N bytes: tc reads past its unterminated 63-byte copy (W280)` |
| W281 | m_ct.c:53-64 | `addr any` sends a 0-byte IPV6_MIN/MAX: ERANGE `binary attribute size out of range` (K82); with no second address, MAX repeats MIN | ec-169, ng-082 | confirmed | copies (23W) |
| W282 | m_ct.c:85-95 | ports are base 10; `80-` prints `ct: Illegal nat port range`; min ≤ max is unchecked (2000-1000 is accepted) | ec-170, ng-083, ng-084 | confirmed | copies (23W) |
| W283 | m_ct.c:167-183 | helper `%[^-]` keeps 3 fields: `ipv4-udp-netbios-ns` sends `netbios`, which the kernel can't find (`act_ct: Failed to add helper`); a 22-byte name passes tc's 32 and fails the kernel's 16 (ERANGE, K83) | ng-085, ng-086 | confirmed | copies (23W) |
| W284 | m_ct.c:177; inet_proto.c:42 | proto is base 10, then getprotobyname: `6` works, `0x6` is `ct: Illegal "helper"` | ec-171, ng-087 | confirmed | copies (23W) |
| W285 | m_ct.c:201-212 | the too-long message names the label even when the mask is too long (`argument "01" is wrong: 2 Max allowed size 32`) | ec-166, ng-088, ng-089 | confirmed | copies (23W) |
| W286 | m_ct.c:211-217 | the hex invarg messages embed `\n`, so they end with a blank line | ng-090 | confirmed | copies (23W) |
| W287 | m_ct.c:211-222 | odd lengths aren't refused: `00g` sends 1 byte, `0` sends 0 bytes, and the default mask is 16 bytes of 0xff | ec-172, ec-173 | confirmed (request bytes held by the 23W replay) | copies (23W) |
| W288 | m_ct.c:290-295,353 | index is parsed only inside the loop: in `ct commit pipe index 5` the word `index` becomes a second action kind, sent, and refused `Failed to load TC action module` (ENOENT). *Corrected:* the sweep said tc refuses it | ng-091 | confirmed, corrected | copies (23W) |
| W289 | m_ct.c:328-332 | `ct clear zone 5 mark 1` is sent and accepted (clear returns early); `force` without commit passes | ec-174, ec-175 | confirmed | copies (23W) |
| W290 | m_ct.c:107-111 | zone's slash split is dead (mask_type UNSPEC): `zone 5/1` is `ct: Illegal "zone"`; zone and mark are base 0 | ec-176, ng-092 | confirmed | copies (23W) |
| W291 | m_ct.c:138,196 | the NULs written at `/` for mark and label persist in a batch line: line 2's simple shows `x1\00xff\0label\001\0ff` | ec-257 | confirmed | copies (23W) |
| W292 | m_ct.c:240-321 | prefixes: `c` is clear, `co` commit, `z` zone, `m` mark, `h`/`hel` help (exits) | ec-177, ec-178, ng-093 | confirmed | copies (23W) |
| W293 | m_gate.c:110 | each entry nest is bounded by 1024 against the whole message: the 31st open entry gets `addattr_l ERROR: … bound of 1024`, its header is dropped and addattr_nest_end rewrites the first child's length to cover the entry; the kernel warns `Attribute isn't type 'entry'`, skips it and returns 0 with a shorter schedule (K80) | ec-196, ec-197, ec-198, ec-199 | confirmed | copies (23W) |
| W294 | m_gate.c:280-290; utils_math.c:145-160 | a numeric ipv followed by a word that isn't a size reads get_size's uninitialised sz64 into maxoctets_uint. The value is a stack fragment that changes per run: three runs of `sched-entry open 1ms 1 index 1` sent maxoctets 0x33874a91, 0x4c352a91 and 0x7fec5a91 (low byte fixed, as of an address), and `… 1 sched-entry close 1ms` was twice refused as `"maxoctets" is too large`, once sent as 0x365b8a7b. It sends an ASLR-derived value to the kernel, readable back with `tc actions ls`. No corpus row (not reproducible); gotc refuses it by name | (none, see the entry) | confirmed (trial batches; not in the corpus) | refuses by name (23W, unit test): `gate maxoctets "X": get_size stores an uninitialised value (W294)` |
| W295 | m_gate.c:280-290 | a fractional or suffixed maxoctets goes through get_size: `1.5` is 1 and `0kb` leaves -1. *Corrected:* the sweep said `1.5` is passed on as a kind; it is consumed, because get_size stored 1 and floor(1.5) is 1. The partial value is kept and the word read again only past 32 bits: `5G` stores the low 32 bits of 5 GiB (1 GiB) and then `Bad action type 5G` (23W unit test, TestGotcGateWrite) | ec-200, ec-201, ng-103 | confirmed, corrected | copies (23W) |
| W296 | m_gate.c:169-280 | bases: interval and the times try base 0/10 then strtod (`0x10` is 16 ns via strtod's hex); priority, flags, ipv and maxoctets are base 0; index is base 10 (`argument "0x1" is wrong: index`) | ec-202, ec-203, ng-104 | confirmed | copies (23W) |
| W297 | utils.c:1695-1730 | strtod times: inf, nan and 1e30 reach `*time = nsec`, a UB cast, and are sent (x86 gives 2^63) and accepted; fractions truncate (`1.9ns` is 1); interval 0.5 is 0, refused `Invalid interval for schedule entry`. gotc refuses the UB casts by name | ec-204, ec-205, ec-206, ec-207, ng-105 | confirmed | refuses by name (23W): `gate time "X": tc casts V to __s64, undefined behavior (W297)` |
| W298 | m_gate.c:181-197 | `base-time -1` is get_s64 and sent as u64 max; `-1ms` fails get_time64 (negative) and invarg exits | ec-208, ng-106 | confirmed | copies (23W) |
| W299 | m_gate.c:327-347 | 0 means unset: priority -1 and zero flags, base-time and cycle-time aren't sent, so a replace can't reset them | ec-209 | confirmed (request bytes held by the 23W replay) | copies (23W) |
| W300 | m_gate.c:41-57,161,230-255 | a bad state, a missing interval or a bad interval prints the entry usage and `"sched-entry" is incomplete`; `pas` typo in the usage; `index` missing from the usage | ng-107, ng-108, ng-109, ng-110 | confirmed | copies (23W) |
| W301 | m_gate.c:51,365 | invarg and `help` exit(-1); sched-entry errors return -1 | ng-111, ng-112 | confirmed | copies (23W) |
| W302 | m_gate.c:167-212 | `c` is cycle-time, `p` priority, `h` help (exits) | ec-210, ng-113 | confirmed | copies (23W) |
| W303 | m_gate.c:308-317 | a control word ends the options: in `… pipe index 5` the word `index` becomes a second action kind, refused `Failed to load TC action module`; a bad `goto chain` is reported twice. *Corrected:* the sweep said tc refuses it | ng-114, ng-115 | confirmed, corrected | copies (23W) |
| W304 | m_gate.c:272,292 | a closed entry's ipv and maxoctets are forced to -1 silently | ec-211 | confirmed (request bytes held by the 23W replay) | copies (23W) |
| W305 | m_gate.c:319,349 | `gate index 5` sends an empty ENTRY_LIST: `The entry list is empty` on create, accepted on bind | ec-236, ng-116 | confirmed | copies (23W) |
| W306 | m_gate.c loop | no check of the entry count, cycle-time against the intervals, or repeats: `cycle-time 1000` with two 1 ms entries is accepted | ec-212 | confirmed | copies (23W) |
| W307 | m_bpf.c:56; f_bpf.c:58 | the 16384 bound: 2038 instructions fit; from 2039 PARMS no longer fits and from 2042 OPS no longer fits, each with `addattr_l ERROR` and EINVAL with no extack (K84); past 4096 is refused with no message. *Corrected:* the sweep put the edge at 2040/2041 | ec-222, ng-120, ng-121, ng-122, ng-123 | confirmed, corrected | copies (23W) |
| W308 | bpf_legacy.c:284-310 | the header is `%hu%c`: `65537,` wraps to 1; `4 ,` and `0,` fail with no message of their own | ec-223, ng-124, ng-125 | confirmed | copies (23W) |
| W309 | bpf_legacy.c:320-322 | instruction fields are scanf'd: `0xffff` reads k 0 (text after k is ignored), code 65542 wraps to 6 and jt 256 to 0; a hex code is `Error at instruction 0!` | ec-224, ec-225, ng-126 | confirmed | copies (23W) |
| W310 | bpf_legacy.c:313-335 | a trailing `, ` is `Real program length exceeds encoded length parameter!`; too few instructions is `Parsed program length is less than encoded length parameter!`; a trailing `,` alone is accepted | ng-127, ng-128 | confirmed | copies (23W) |
| W311 | bpf_legacy.c:229-278 | bytecode-file: newlines become `,`, runs of blanks one blank; a leading blank line, CRLF or a directory fail with no message; a missing file is `Cannot fopen: No such file or directory`; `-` is a file name, not stdin | ec-221, ng-129, ng-130, ng-131, ng-132 | confirmed | copies (23W) |
| W312 | m_bpf.c:93-140 | `index` ends the loop: `bpf index 5` sends PARMS only (EINVAL with no extack on create, a bind works); a second program word is the next kind (`Bad action type bytecode`); `bpf drop` is `What mode is "drop"?` | ec-237, ng-133, ng-134, ng-135 | confirmed | copies (23W) |
| W313 | m_bpf.c:89,113-135 | bare `bpf` ends in NEXT_ARG; `help` prints the usage and returns -1 (bad action parsing); a bad index is `bpf: Illegal "index"` | ng-136, ng-137, ng-138 | confirmed | copies (23W) |
| W314 | bpf_legacy.c:838-858 | mode prefixes: `b` is bytecode; `o` object-file (an ELF load: `Error opening object nosuch.o`), `p` pinned and `f` fd (both bpf(2): `Couldn't retrieve pinned program`) | ec-226, ng-139, ng-140, ng-141 | confirmed | copies (23W); the eBPF modes are refused by name, `eBPF program via bpf(2)` |
| W315 | f_bpf.c:81,172 | options with no program word leave cfg.mode 0 (CBPF_BYTECODE), so OPS_LEN 0 and an empty OPS are sent: EINVAL with no extack | ng-145 | confirmed | copies (23W) |
| W316 | f_bpf.c:94-95 | `… bpf` with no words sends no OPTIONS: EINVAL with no extack | ng-146 | confirmed | copies (23W) |
| W317 | f_bpf.c:132-180 | CLASSID, ACT and POLICE go out in command order, then OPS_LEN, OPS, FLAGS_GEN, FLAGS; a repeated classid is sent twice and the kernel keeps the last | ec-253 | confirmed (request bytes held by the 23W replay) | copies (23W) |
| W318 | f_bpf.c:101-158 | `s` is skip_hw, `f` flowid (not fd as in the action's mode words) | ec-254 | confirmed | copies (23W) |
| W319 | f_bpf.c:112-164 | `What is "bogus"?` and the usage, rc 1; flowid's error says `Illegal "classid"`; a parse failure adds `Unable to parse bpf command line` | ng-147, ng-148, ng-149 | confirmed | copies (23W) |
| W320 | f_bpf.c:136-140 | `skip_hw skip_sw` is EINVAL with no extack; skip_sw on a dummy is EOPNOTSUPP with no extack (K85) | ng-150, ng-151 | confirmed | copies (23W) |

### Lead entries (23B)

One entry per lead, generated from the summary table and the tcact2write rows it names: **Trigger and outcome** is each
pinning row's exact command (a batch's lines after `with b.txt:`), tc's rc, the first lines of its stderr, and
whether the request was sent (from the row's classification). Where and what are as in the summary; the status
includes 23W's replay and 23B's HEAD check.

#### pedit: W216–W249

- **W216** (m_pedit.c:489-511): the man page's `at A offmask M shift S` is refused: the parser is positional (`at A M S`), so `offmask` fails get_u32 and the error names the offset, `Bad pedit construct (12)`
  - **Trigger and outcome:**
    - ec-089: `tc actions add action pedit munge offset 12 u32 at 4 0xff 24 set 1 index 1` → rc 0; stderr `Warning: act_pedit: Unsupported pedit command offload.` (sent and accepted)
    - ng-002: `tc actions add action pedit munge offset 12 u32 at 0 offmask f shift 0 set 1 index 1` → rc 255; stderr `Bad pedit construct (12)`; `Usage: ... pedit munge [ex] <MUNGE> [CONTROL]`; `Where: MUNGE := <RAW>|<LAYERED>` (tc fails it; no kernel refusal)
  - **gotc:** copies (23W).
  - **Status:** confirmed.
- **W217** (m_pedit.c:500): offmask is get_u32 base 16 with no `0x` (`10` is 0x10); at and shift are base 0
  - **Trigger and outcome:**
    - ec-090: `tc actions add action pedit munge offset 12 u32 at 0x4 10 2 set 1 index 1` → rc 0; stderr `Warning: act_pedit: Unsupported pedit command offload.` (sent and accepted)
  - **gotc:** copies (23W).
  - **Status:** confirmed (request bytes held by the 23W replay).
- **W218** (m_pedit.c:430-436,513-517,664): the word in `Bad pedit construct (X)` is wherever parse_munge left argv: the offset for a parse failure, the next word after a pack failure, `(null)` at the end of the line, the kind for a layered failure
  - **Trigger and outcome:**
    - ng-003: `tc actions add action pedit munge offset 2 u32 set 1` → rc 255; stderr `pack_key32: 32 bit offsets must begin in 32bit boundaries`; `Bad pedit construct ((null))`; `Usage: ... pedit munge [ex] <MUNGE> [CONTROL]` (tc fails it; no kernel refusal)
    - ng-004: `tc actions add action pedit munge offset 2 u32 set 1 index 1` → rc 255; stderr `pack_key32: 32 bit offsets must begin in 32bit boundaries`; `Bad pedit construct (index)`; `Usage: ... pedit munge [ex] <MUNGE> [CONTROL]` (tc fails it; no kernel refusal)
  - **gotc:** copies (23W).
  - **Status:** confirmed.
- **W219** (m_pedit.c:547): every layered failure first prints `bad pedit parsing`
  - **Trigger and outcome:**
    - ng-005: `tc actions add action pedit munge ip foo set 1 index 1` → rc 255; stderr `bad pedit parsing`; `Bad pedit construct (ip)`; `Usage: ... pedit munge [ex] <MUNGE> [CONTROL]` (tc fails it; no kernel refusal)
  - **gotc:** copies (23W).
  - **Status:** confirmed.
- **W220** (m_pedit.c:122-123): key 129 fails in pack_key with no message of its own; only the generic `Bad pedit construct (index)` follows (the kernel takes 255). *Corrected:* the sweep said silent
  - **Trigger and outcome:**
    - ec-088: `tc actions add action pedit munge offset 0 u32 set 1 munge offset 0 u32 set 1 munge offset 0 u32 set 1 munge offset 0 u32 set 1 munge offset 0 u32 set 1 munge offset 0 u32 set 1 munge offset 0 u32 set 1 munge offset 0 u32 set 1 munge offset … (3235 bytes)` → rc 0; stderr `Warning: act_pedit: Unsupported pedit command offload.` (sent and accepted)
    - ng-006: `tc actions add action pedit munge offset 0 u32 set 1 munge offset 0 u32 set 1 munge offset 0 u32 set 1 munge offset 0 u32 set 1 munge offset 0 u32 set 1 munge offset 0 u32 set 1 munge offset 0 u32 set 1 munge offset 0 u32 set 1 munge offset … (3260 bytes)` → rc 255; stderr `Bad pedit construct (index)`; `Usage: ... pedit munge [ex] <MUNGE> [CONTROL]`; `Where: MUNGE := <RAW>|<LAYERED>` (tc fails it; no kernel refusal)
  - **gotc:** copies (23W).
  - **Status:** confirmed, corrected.
- **W221** (m_pedit.c:173-175,203-205): `pack_key8 bad value (val 100 mask 0` has no closing parenthesis; pack_key16's message has no values
  - **Trigger and outcome:**
    - ng-007: `tc actions add action pedit munge ip ttl set 256 index 1` → rc 255; stderr `pack_key8 bad value (val 100 mask 0`; `bad pedit parsing`; `Bad pedit construct (ip)` (tc fails it; no kernel refusal)
    - ng-008: `tc actions add action pedit munge ip dport set 65536 index 1` → rc 255; stderr `pack_key16 bad value`; `bad pedit parsing`; `Bad pedit construct (ip)` (tc fails it; no kernel refusal)
  - **gotc:** copies (23W).
  - **Status:** confirmed.
- **W222** (m_pedit.c:394-397): `retain is not supported for fields longer the 32 bits` (sic), also for `eth dst preserve` and an ip6 retain
  - **Trigger and outcome:**
    - ng-009: `tc actions add action pedit ex munge eth dst preserve index 1` → rc 255; stderr `retain is not supported for fields longer the 32 bits`; `bad pedit parsing`; `Bad pedit construct (eth)` (tc fails it; no kernel refusal)
    - ng-010: `tc actions add action pedit ex munge ip6 src set ::1 retain 0xff index 1` → rc 255; stderr `retain is not supported for fields longer the 32 bits`; `bad pedit parsing`; `Bad pedit construct (ip6)` (tc fails it; no kernel refusal)
  - **gotc:** copies (23W).
  - **Status:** confirmed.
- **W223** (m_pedit.c:351-352,400-406): `invert` on eth or ip6 fields sets 0xff… (mask 0) instead of inverting: pack_mac and pack_ipv6 zero the mask
  - **Trigger and outcome:**
    - ec-091: `tc actions add action pedit ex munge eth dst invert index 1` → rc 0; stderr empty (sent and accepted)
    - ec-092: `tc actions add action pedit ex munge ip6 dst invert index 1` → rc 0; stderr empty (sent and accepted)
  - **gotc:** copies (23W).
  - **Status:** confirmed (request bytes held by the 23W replay).
- **W224** (m_pedit.c:376-392): `preserve` sets retain 0, and a following `retain M` overrides it; `set V retain M` masks V silently
  - **Trigger and outcome:**
    - ec-093: `tc actions add action pedit munge offset 12 u32 preserve retain 0xff index 1` → rc 0; stderr `Warning: act_pedit: Unsupported pedit command offload.` (sent and accepted)
    - ec-094: `tc actions add action pedit munge offset 12 u32 set 0x1234 retain 0xff index 1` → rc 0; stderr `Warning: act_pedit: Unsupported pedit command offload.` (sent and accepted)
  - **gotc:** copies (23W).
  - **Status:** confirmed (request bytes held by the 23W replay).
- **W225** (m_pedit.c:386): `r` after a command is retain: `ip ttl set 5 r` ends in NEXT_ARG, rc 255
  - **Trigger and outcome:**
    - ng-011: `tc actions add action pedit munge ip ttl set 5 r` → rc 255; stderr `Command line is not complete. Try option "help"` (tc fails it; no kernel refusal)
  - **gotc:** copies (23W).
  - **Status:** confirmed.
- **W226** (m_pedit.c:636): a bare `p` after a key is `pedit`, not pass: NEXT_ARG, rc 255
  - **Trigger and outcome:**
    - ng-012: `tc actions add action pedit munge ip ttl set 5 p` → rc 255; stderr `Command line is not complete. Try option "help"` (tc fails it; no kernel refusal)
  - **gotc:** copies (23W).
  - **Status:** confirmed.
- **W227** (m_pedit.c:466-489): `a` is `at`; `u` is u32 and `u1` u16 (matches() against u32 first)
  - **Trigger and outcome:**
    - ec-095: `tc actions add action pedit munge offset 12 u32 a 0 f 0 set 1 index 1` → rc 0; stderr `Warning: act_pedit: Unsupported pedit command offload.` (sent and accepted)
    - ec-096: `tc actions add action pedit munge offset 12 u set 1 index 1` → rc 0; stderr `Warning: act_pedit: Unsupported pedit command offload.` (sent and accepted)
    - ec-097: `tc actions add action pedit munge offset 12 u1 set 1 index 1` → rc 0; stderr `Warning: act_pedit: Unsupported pedit command offload.` (sent and accepted)
  - **gotc:** copies (23W).
  - **Status:** confirmed.
  - **Extended in increment 24:** flower's ip_proto mixes names and hex the same way: `t` is tcp, but `a` and `e` are 0x0a and 0x0e, and `ip_proto 17` is 0x17 (W328, W329; tcflowerwrite ec-113–ec-115, ng-007). See [increment 24](iproute2-tc-flower-write.md#lead-entries).
- **W228** (m_pedit.c:33-41): the usage contradicts the parser: `munge [ex]` (ex goes before munge), retain listed as a CMD, eth missing, icmp listed
  - **Trigger and outcome:**
    - ng-013: `tc actions add action pedit help` → rc 255; stderr `Usage: ... pedit munge [ex] <MUNGE> [CONTROL]`; `Where: MUNGE := <RAW>|<LAYERED>`; `\t<RAW>:= <OFFSETC>[ATC]<CMD>` (tc fails it; no kernel refusal)
  - **gotc:** copies (23W).
  - **Status:** confirmed.
- **W229** (m_pedit.c:141-145,438-440): `Munge parameters not supported` is dead code; `only 'set' command is supported` also covers decrement, while invert, clear and preserve pass without ex
  - **Trigger and outcome:**
    - ng-014: `tc actions add action pedit munge ip ttl add 1 index 1` → rc 255; stderr `Non extended mode. only 'set' command is supported`; `bad pedit parsing`; `Bad pedit construct (ip)` (tc fails it; no kernel refusal)
    - ng-015: `tc actions add action pedit munge ip ttl decrement index 1` → rc 255; stderr `Non extended mode. only 'set' command is supported`; `bad pedit parsing`; `Bad pedit construct (ip)` (tc fails it; no kernel refusal)
  - **gotc:** copies (23W).
  - **Status:** confirmed.
- **W230** (m_pedit.c:59-66,73-114): an unknown kind prints `Unknown action  hence option "bar" is unparsable` (two spaces; it names the next word), then bad pedit parsing and `Bad pedit construct (foo)`; at the end of the line, NEXT_ARG
  - **Trigger and outcome:**
    - ng-016: `tc actions add action pedit munge foo bar index 1` → rc 255; stderr `Unknown action  hence option "bar" is unparsable`; `bad pedit parsing`; `Bad pedit construct (foo)` (tc fails it; no kernel refusal)
    - ng-017: `tc actions add action pedit munge foo` → rc 255; stderr `Command line is not complete. Try option "help"` (tc fails it; no kernel refusal)
  - **gotc:** copies (23W).
  - **Status:** confirmed.
- **W231** (m_pedit.c:535-538): a kind of 16 or more bytes leaves `k[16]` unterminated and reads past it into the dlopen name; the output is the unknown-kind output, naming the whole word
  - **Trigger and outcome:**
    - ng-018: `tc actions add action pedit munge abcdefghijklmnopq bar index 1` → rc 255; stderr `Unknown action  hence option "bar" is unparsable`; `bad pedit parsing`; `Bad pedit construct (abcdefghijklmnopq)` (tc fails it; no kernel refusal)
  - **gotc:** copies (23W): no kind of 16 bytes or more exists, so gotc gives the unknown-kind output tc gives.
  - **Status:** confirmed (output deterministic).
- **W232** (ll_addr.c via m_pedit.c:318): eth MACs: exactly six groups; trailing junk after the sixth is accepted; a dotted quad or a short MAC is refused; the colon NULs persist in a batch line (line 2's simple shows `th\0dst\0set\002\000…`)
  - **Trigger and outcome:**
    - ec-098: `tc actions add action pedit ex munge eth dst set 02:00:00:00:00:01junk index 1` → rc 0; stderr empty (sent and accepted)
    - ec-255: `tc -batch b.txt with b.txt: actions add action pedit ex munge eth dst set 02:00:00:00:00:01 index 1 / actions add action simple sdata x` → rc 0; stderr empty (sent and accepted)
    - ng-019: `tc actions add action pedit ex munge eth dst set aa index 1` → rc 255; stderr `bad pedit parsing`; `Bad pedit construct (eth)`; `Usage: ... pedit munge [ex] <MUNGE> [CONTROL]` (tc fails it; no kernel refusal)
    - ng-020: `tc actions add action pedit ex munge eth dst set 1.2.3.4 index 1` → rc 255; stderr `bad pedit parsing`; `Bad pedit construct (eth)`; `Usage: ... pedit munge [ex] <MUNGE> [CONTROL]` (tc fails it; no kernel refusal)
    - also ng-021, ng-022
  - **gotc:** copies (23W).
  - **Status:** confirmed; partly fixed at HEAD (5faf18f672c1).
  - **Extended in increment 24:** flower's MACs go through the same ll_addr_a2n: seven groups and trailing junk are accepted at v7.2.0 and sent as the first six bytes (W374, tcflowerwrite ec-064, ec-065), and the colon NULs persist in a batch line (W406, ec-173). See [increment 24](iproute2-tc-flower-write.md#lead-entries).
- **W233** (m_pedit.c:298-301): `ip src` drops a prefix length (`10.0.0.1/8`), takes legacy IPv4 (`010.1` is 8.1.0.0) and any/all/default as 0.0.0.0
  - **Trigger and outcome:**
    - ec-099: `tc actions add action pedit munge ip src set 10.0.0.1/8 index 1` → rc 0; stderr `Warning: act_pedit: Unsupported pedit command offload.` (sent and accepted)
    - ec-100: `tc actions add action pedit munge ip src set 010.1 index 1` → rc 0; stderr `Warning: act_pedit: Unsupported pedit command offload.` (sent and accepted)
    - ec-101: `tc actions add action pedit munge ip dst set any index 1` → rc 0; stderr `Warning: act_pedit: Unsupported pedit command offload.` (sent and accepted)
  - **gotc:** copies (23W).
  - **Status:** confirmed (request bytes held by the 23W replay).
- **W234** (m_pedit.c:308-311): `ip6 src any` sets :: (bytelen 0, val stays zero); `/64` is dropped
  - **Trigger and outcome:**
    - ec-102: `tc actions add action pedit ex munge ip6 src set any index 1` → rc 0; stderr empty (sent and accepted)
    - ec-103: `tc actions add action pedit ex munge ip6 src set 2001:db8::1/64 index 1` → rc 0; stderr empty (sent and accepted)
  - **gotc:** copies (23W).
  - **Status:** confirmed (request bytes held by the 23W replay).
- **W235** (m_pedit.c:456): the offset is get_integer, base 0 and signed: `-4` passes the alignment check and is sent as 0xfffffffc; the kernel accepts it
  - **Trigger and outcome:**
    - ec-104: `tc actions add action pedit munge offset -4 u32 set 1 index 1` → rc 0; stderr `Warning: act_pedit: Unsupported pedit command offload.` (sent and accepted)
  - **gotc:** copies (23W).
  - **Status:** confirmed.
- **W236** (p_ip.c:139-143): `icmp_code` edits the type byte: offset 20, the same as icmp_type
  - **Trigger and outcome:**
    - ec-105: `tc actions add action pedit munge ip icmp_code set 3 index 1` → rc 0; stderr `Warning: act_pedit: Unsupported pedit command offload.` (sent and accepted)
  - **gotc:** copies (23W).
  - **Status:** confirmed (request bytes held by the 23W replay).
- **W237** (p_ip.c:51,76): `d` is dsfield and `p` precedence (both offset 1, the tos byte)
  - **Trigger and outcome:**
    - ec-106: `tc actions add action pedit munge ip d set 1 index 1` → rc 0; stderr `Warning: act_pedit: Unsupported pedit command offload.` (sent and accepted)
    - ec-107: `tc actions add action pedit munge ip p set 1 index 1` → rc 0; stderr `Warning: act_pedit: Unsupported pedit command offload.` (sent and accepted)
  - **gotc:** copies (23W).
  - **Status:** confirmed.
- **W238** (p_ip6.c:51): flow_lbl's retain is 0x7ffff (19 bits), so bit 19 of the 20-bit label can't be set
  - **Trigger and outcome:**
    - ec-108: `tc actions add action pedit ex munge ip6 flow_lbl set 0xfffff index 1` → rc 0; stderr empty (sent and accepted)
  - **gotc:** copies (23W).
  - **Status:** confirmed (request bytes held by the 23W replay).
- **W239** (p_icmp.c:25): `icmp` always fails (its parser returns -1), though the usage and man page list it
  - **Trigger and outcome:**
    - ng-023: `tc actions add action pedit munge icmp type set 1 index 1` → rc 255; stderr `bad pedit parsing`; `Bad pedit construct (icmp)`; `Usage: ... pedit munge [ex] <MUNGE> [CONTROL]` (tc fails it; no kernel refusal)
  - **gotc:** copies (23W).
  - **Status:** confirmed.
- **W240** (p_ip6/tcp/udp/eth.c:31; p_ip.c:115-119): without `ex`, ip6, tcp, udp and eth fail with only `bad pedit parsing`; with `ex`, `ip sport`, `ip dport` and icmp_* fail the same way
  - **Trigger and outcome:**
    - ng-024: `tc actions add action pedit munge ip6 src set ::1 index 1` → rc 255; stderr `bad pedit parsing`; `Bad pedit construct (ip6)`; `Usage: ... pedit munge [ex] <MUNGE> [CONTROL]` (tc fails it; no kernel refusal)
    - ng-025: `tc actions add action pedit munge tcp dport set 80 index 1` → rc 255; stderr `bad pedit parsing`; `Bad pedit construct (tcp)`; `Usage: ... pedit munge [ex] <MUNGE> [CONTROL]` (tc fails it; no kernel refusal)
    - ng-026: `tc actions add action pedit munge udp sport set 53 index 1` → rc 255; stderr `bad pedit parsing`; `Bad pedit construct (udp)`; `Usage: ... pedit munge [ex] <MUNGE> [CONTROL]` (tc fails it; no kernel refusal)
    - ng-027: `tc actions add action pedit munge eth type set 0x800 index 1` → rc 255; stderr `bad pedit parsing`; `Bad pedit construct (eth)`; `Usage: ... pedit munge [ex] <MUNGE> [CONTROL]` (tc fails it; no kernel refusal)
    - also ng-028, ng-029
  - **gotc:** copies (23W).
  - **Status:** confirmed.
- **W241** (m_pedit.c:640-646): `ok>1` counts `pedit` words too: `pedit pedit ex munge` prints `'ex' must be before first 'munge'`
  - **Trigger and outcome:**
    - ng-030: `tc actions add action pedit pedit ex munge ip ttl set 1 index 1` → rc 255; stderr `'ex' must be before first 'munge'`; `Usage: ... pedit munge [ex] <MUNGE> [CONTROL]`; `Where: MUNGE := <RAW>|<LAYERED>` (tc fails it; no kernel refusal)
  - **gotc:** copies (23W).
  - **Status:** confirmed.
- **W242** (m_pedit.c:633-681): `pedit pipe` sends nkeys 0 (with ex, an empty KEYS_EX): the kernel refuses a create (`Pedit requires keys to be passed`) but binds an existing index (K86)
  - **Trigger and outcome:**
    - ec-235: `tc filter add dev d0 egress pref 1 protocol all handle 1 matchall action pedit index 1` → rc 0; stderr empty (sent and accepted)
    - ng-031: `tc actions add action pedit pipe index 1` → rc 255; stderr `Error: act_pedit: Pedit requires keys to be passed.`; `We have an error talking to the kernel` (sent; the kernel refuses)
    - ng-032: `tc actions add action pedit ex pipe index 1` → rc 255; stderr `Error: act_pedit: Pedit requires keys to be passed.`; `We have an error talking to the kernel` (sent; the kernel refuses)
  - **gotc:** copies (23W).
  - **Status:** confirmed.
- **W243** (m_pedit.c:681-693): index after control: `… set 1 index 5 pipe` leaves `pipe` for m_action.c, which adds a second (gact) action
  - **Trigger and outcome:**
    - ec-109: `tc actions add action pedit munge ip ttl set 1 index 5 pipe` → rc 0; stderr `Warning: act_pedit: Unsupported pedit command offload.` (sent and accepted)
  - **gotc:** copies (23W).
  - **Status:** confirmed (request bytes held by the 23W replay).
- **W244** (m_pedit.c:681): `goto chain x` is reported twice (`Illegal "chain index"`), then gact's usage
  - **Trigger and outcome:**
    - ng-033: `tc actions add action pedit munge ip ttl set 1 goto chain x index 1` → rc 255; stderr `Illegal "chain index"`; `Illegal "chain index"`; `Usage: ... gact <ACTION> [RAND] [INDEX]` (tc fails it; no kernel refusal)
  - **gotc:** copies (23W).
  - **Status:** confirmed.
- **W245** (m_pedit.c:670-672): an unknown word after a key becomes the next action kind: `Bad action type foo` and gact's usage
  - **Trigger and outcome:**
    - ng-034: `tc actions add action pedit munge ip ttl set 1 foo index 1` → rc 255; stderr `Bad action type foo`; `Usage: ... gact <ACTION> [RAND] [INDEX]`; `Where: \tACTION := reclassify | drop | continue | pass | pipe |` (tc fails it; no kernel refusal)
  - **gotc:** copies (23W).
  - **Status:** confirmed.
  - **Extended in increment 24:** flower: a key after `action` is the next action kind (W339, tcflowerwrite ng-019). See [increment 24](iproute2-tc-flower-write.md#lead-entries).
- **W246** (m_pedit.c:52,653; NEXT_ARG sites): `help` and every NEXT_ARG site exit(-1); a bare `ip src` returns -1 (argc < 2)
  - **Trigger and outcome:**
    - ng-035: `tc actions add action pedit munge ip src` → rc 255; stderr `bad pedit parsing`; `Bad pedit construct (ip)`; `Usage: ... pedit munge [ex] <MUNGE> [CONTROL]` (tc fails it; no kernel refusal)
    - ng-036: `tc actions add action pedit munge ip src set` → rc 255; stderr `Command line is not complete. Try option "help"` (tc fails it; no kernel refusal)
  - **gotc:** copies (23W).
  - **Status:** confirmed.
  - **Extended in increment 24:** flower's NEXT_ARG sites and `mpls lse`'s missarg (`"depth" is required`) exit(-1) (W399, W405; tcflowerwrite ng-077, ng-079); flower's own `help` returns -1 instead (ng-031, rc 1). See [increment 24](iproute2-tc-flower-write.md#lead-entries).
- **W247** (m_pedit.c:686): index is base 10: `index 0x5` prints `Pedit: Illegal "index"`
  - **Trigger and outcome:**
    - ng-037: `tc actions add action pedit munge ip ttl set 1 index 0x5` → rc 255; stderr `Pedit: Illegal "index"`; `bad action parsing`; `parse_action: bad value (8:pedit)!` (tc fails it; no kernel refusal)
  - **gotc:** copies (23W).
  - **Status:** confirmed.
- **W248** (m_pedit.c:697-705): addattr results are ignored: three 128-key ex actions pass 16384, `addattr_l ERROR` is printed and the rest is sent; the kernel refuses with `Not enough extended keys to parse`
  - **Trigger and outcome:**
    - ec-238: `tc filter add dev d0 egress pref 1 protocol all handle 1 matchall action pedit ex munge offset 0 u32 set 1 munge offset 0 u32 set 1 munge offset 0 u32 set 1 munge offset 0 u32 set 1 munge offset 0 u32 set 1 munge offset 0 u32 set 1 munge of … (6497 bytes)` → rc 0; stderr empty (sent and accepted)
    - ng-157: `tc actions add action pedit ex munge offset 0 u32 set 1 munge offset 0 u32 set 1 munge offset 0 u32 set 1 munge offset 0 u32 set 1 munge offset 0 u32 set 1 munge offset 0 u32 set 1 munge offset 0 u32 set 1 munge offset 0 u32 set 1 munge off … (9686 bytes)` → rc 255; stderr `addattr_l ERROR: message exceeded bound of 16384`; `Error: act_pedit: Not enough extended keys to parse.`; `We have an error talking to the kernel` (sent; the kernel refuses)
  - **gotc:** copies (23W).
  - **Status:** confirmed.
  - **Extended in increment 24:** flower ignores addattr's result inside its loop: pedit actions past 16384 in a flower filter print `addattr_l ERROR` and drop the key, but parse_done's addattr32s then fail and return -1, so nothing is sent (W341, tcflowerwrite ng-020). See [increment 24](iproute2-tc-flower-write.md#lead-entries).
- **W249** (m_pedit.c:153-165): an ex `add` on ip6 or eth sends independent 32- and 16-bit ADD keys, with no carry between them
  - **Trigger and outcome:**
    - ec-110: `tc actions add action pedit ex munge ip6 src add ::1 index 1` → rc 0; stderr empty (sent and accepted)
    - ec-111: `tc actions add action pedit ex munge eth dst add 00:00:00:00:00:01 index 1` → rc 0; stderr empty (sent and accepted)
  - **gotc:** copies (23W).
  - **Status:** confirmed (request bytes held by the 23W replay).

#### tunnel_key: W250–W266

- **W250** (m_tunnel_key.c:45,357-370; utils.c:738): `src_ip bogus` is get_addr's `Error: any valid address is expected rather than "bogus".` and exit(1), which also ends a `-force` batch; `Illegal "src_ip"` can't be reached
  - **Trigger and outcome:**
    - ng-045: `tc actions add action tunnel_key set src_ip bogus dst_ip 10.0.0.2 id 1 index 1` → rc 1; stderr `Error: any valid address is expected rather than "bogus".` (tc fails it; no kernel refusal)
    - ng-159: `tc -force -batch b.txt with b.txt: actions add action tunnel_key set src_ip bogus dst_ip 10.0.0.2 id 1 index 1 / actions add action gact pass index 2` → rc 1; stderr `Error: any valid address is expected rather than "bogus".` (ack-then-fail)
  - **gotc:** copies (23W).
  - **Status:** confirmed.
  - **Extended in increment 24:** flower's addresses are get_prefix's message and exit(1), which ends a `-force` batch: `dst_ip 1.2.3.400` (W403, tcflowerwrite ng-081, ng-085). See [increment 24](iproute2-tc-flower-write.md#lead-entries).
- **W251** (m_tunnel_key.c:49-50; utils.c:578): `src_ip any` (or default) is AF_UNSPEC with bytelen 0: a 0-byte IPV6_SRC, ERANGE with `Failed to parse nested tunnel key attributes` (K81)
  - **Trigger and outcome:**
    - ng-046: `tc actions add action tunnel_key set src_ip any dst_ip 10.0.0.2 id 1 index 1` → rc 255; stderr `Error: Failed to parse nested tunnel key attributes.`; `We have an error talking to the kernel` (sent; the kernel refuses)
  - **gotc:** copies (23W).
  - **Status:** confirmed.
  - **Extended in increment 24:** flower's `dst_ip any` sends a 0-byte IPV4_DST and mask, and `enc_dst_ip any` a 0-byte ENC_IPV6_DST: ERANGE with no extack (W368, tcflowerwrite ng-038, ng-039). See [increment 24](iproute2-tc-flower-write.md#lead-entries).
- **W252** (m_tunnel_key.c:49): a v4 src with a v6 dst is sent; the kernel refuses `Missing either ipv4 or ipv6 src and dst`
  - **Trigger and outcome:**
    - ng-047: `tc actions add action tunnel_key set src_ip 10.0.0.1 dst_ip 2001:db8::2 id 1 index 1` → rc 255; stderr `Error: Missing either ipv4 or ipv6 src and dst.`; `We have an error talking to the kernel` (sent; the kernel refuses)
  - **gotc:** copies (23W).
  - **Status:** confirmed.
- **W253** (m_tunnel_key.c:321,459-466): no set or unset word sends t_action 0: `Unknown tunnel key action`
  - **Trigger and outcome:**
    - ng-048: `tc actions add action tunnel_key src_ip 10.0.0.1 dst_ip 10.0.0.2 id 1 index 1` → rc 255; stderr `Error: Unknown tunnel key action.`; `We have an error talking to the kernel` (sent; the kernel refuses)
  - **gotc:** copies (23W).
  - **Status:** confirmed.
- **W254** (m_tunnel_key.c:327-332): `tunnel_key` alone ends in NEXT_ARG
  - **Trigger and outcome:**
    - ng-049: `tc actions add action tunnel_key` → rc 255; stderr `Command line is not complete. Try option "help"` (tc fails it; no kernel refusal)
  - **gotc:** copies (23W).
  - **Status:** confirmed.
- **W255** (m_tunnel_key.c:335-431): prefixes: `s` is set, `d` dst_ip, `i` id, `t` tos, `n` nocsum (matches() order); `nofrag` is a strcmp
  - **Trigger and outcome:**
    - ec-126: `tc actions add action tunnel_key s src_ip 10.0.0.1 d 10.0.0.2 i 7 t 1 n index 1` → rc 0; stderr empty (sent and accepted)
  - **gotc:** copies (23W).
  - **Status:** confirmed.
- **W256** (m_tunnel_key.c:61,73,450): id, dst_port and index are base 10; the port's message is `Illegal "dst port"` (with a space)
  - **Trigger and outcome:**
    - ng-050: `tc actions add action tunnel_key set src_ip 10.0.0.1 dst_ip 10.0.0.2 id 0x7 index 1` → rc 255; stderr `Illegal "id"`; `bad action parsing`; `parse_action: bad value (10:tunnel_key)!` (tc fails it; no kernel refusal)
    - ng-051: `tc actions add action tunnel_key set src_ip 10.0.0.1 dst_ip 10.0.0.2 id 7 dst_port 0x12b5 index 1` → rc 255; stderr `Illegal "dst port"`; `bad action parsing`; `parse_action: bad value (12:tunnel_key)!` (tc fails it; no kernel refusal)
    - ng-052: `tc actions add action tunnel_key set src_ip 10.0.0.1 dst_ip 10.0.0.2 id 7 index 0x1` → rc 255; stderr `tunnel_key: Illegal "index"`; `bad action parsing`; `parse_action: bad value (10:tunnel_key)!` (tc fails it; no kernel refusal)
  - **gotc:** copies (23W).
  - **Status:** confirmed.
  - **Extended in increment 24:** flower's enc_key_id and l2tpv3_sid are base 10 too (`enc_key_id 0x64` is `Illegal "enc_key_id"`), an icmp mask is base 10, and enc_dst_port takes no mask (W369, tcflowerwrite ng-040–ng-044). See [increment 24](iproute2-tc-flower-write.md#lead-entries).
- **W257** (m_tunnel_key.c:303-305): tos and ttl are tried in base 10, then base 16: `tos 1a` is 26, but `ttl 010` is 10
  - **Trigger and outcome:**
    - ec-127: `tc actions add action tunnel_key set src_ip 10.0.0.1 dst_ip 10.0.0.2 id 7 tos 1a ttl 010 index 1` → rc 0; stderr empty (sent and accepted)
  - **gotc:** copies (23W).
  - **Status:** confirmed (request bytes held by the 23W replay).
  - **Extended in increment 24:** flower's ip_tos, ip_ttl, enc_tos and enc_ttl are the same base 10 then base 16, with a hex mask: `ip_tos 16/16` is 0x10/0x16 and `1a` is 26 (W358, tcflowerwrite ec-127, ec-128). See [increment 24](iproute2-tc-flower-write.md#lead-entries).
- **W258** (m_tunnel_key.c:150-190): geneve's strtok_r merges empty fields, so `0102::01020304` shifts DATA into TYPE and fails; a missing DATA is refused by the kernel (`Missing tunnel key geneve option class, type or data`)
  - **Trigger and outcome:**
    - ng-053: `tc actions add action tunnel_key set src_ip 10.0.0.1 dst_ip 10.0.0.2 id 7 geneve_opts 0102::01020304 index 1` → rc 255; stderr `Illegal "geneve_opts"`; `bad action parsing`; `parse_action: bad value (12:tunnel_key)!` (tc fails it; no kernel refusal)
    - ng-054: `tc actions add action tunnel_key set src_ip 10.0.0.1 dst_ip 10.0.0.2 id 7 geneve_opts 0102:80 index 1` → rc 255; stderr `Error: Missing tunnel key geneve option class, type or data.`; `We have an error talking to the kernel` (sent; the kernel refuses)
  - **gotc:** copies (23W).
  - **Status:** confirmed.
- **W259** (m_tunnel_key.c:170-180; utils.c:1216): geneve DATA is len/2 bytes: an odd last nibble is dropped unchecked and 1 char gives 0 bytes; the kernel refuses under 4 bytes (`less than 4 bytes long`, ERANGE) for both
  - **Trigger and outcome:**
    - ec-128: `tc actions add action tunnel_key set src_ip 10.0.0.1 dst_ip 10.0.0.2 id 7 geneve_opts 0102:80:00112233 index 1` → rc 0; stderr empty (sent and accepted)
    - ng-055: `tc actions add action tunnel_key set src_ip 10.0.0.1 dst_ip 10.0.0.2 id 7 geneve_opts 0102:80:0 index 1` → rc 255; stderr `Error: Tunnel key geneve option data is less than 4 bytes long.`; `We have an error talking to the kernel` (sent; the kernel refuses)
    - ng-056: `tc actions add action tunnel_key set src_ip 10.0.0.1 dst_ip 10.0.0.2 id 7 geneve_opts 0102:80:0011223 index 1` → rc 255; stderr `Error: Tunnel key geneve option data is less than 4 bytes long.`; `We have an error talking to the kernel` (sent; the kernel refuses)
  - **gotc:** copies (23W).
  - **Status:** confirmed.
  - **Extended in increment 24:** flower's geneve DATA is the same len/2 hex2mem: a 9-nibble DATA drops the last (W388, tcflowerwrite ec-156), and 3 bytes is the kernel's `less than 4 bytes long` (ng-065). See [increment 24](iproute2-tc-flower-write.md#lead-entries).
- **W260** (m_tunnel_key.c:204-213): `geneve_opts ''` sends an empty ENC_OPTS: `Empty list of tunnel options`
  - **Trigger and outcome:**
    - ng-058: `tc actions add action tunnel_key set src_ip 10.0.0.1 dst_ip 10.0.0.2 id 7 geneve_opts '' index 1` → rc 255; stderr `Error: Empty list of tunnel options.`; `We have an error talking to the kernel` (sent; the kernel refuses)
  - **gotc:** copies (23W).
  - **Status:** confirmed.
- **W261** (m_tunnel_key.c:252-289): erspan's fields shift the same way: `2::1:16` is ver 2, index 1, dir 16, no hwid: `Missing tunnel key erspan option dir or hwid`
  - **Trigger and outcome:**
    - ng-057: `tc actions add action tunnel_key set src_ip 10.0.0.1 dst_ip 10.0.0.2 id 7 erspan_opts 2::1:16 index 1` → rc 255; stderr `Error: Missing tunnel key erspan option dir or hwid.`; `We have an error talking to the kernel` (sent; the kernel refuses)
  - **gotc:** copies (23W).
  - **Status:** confirmed.
  - **Extended in increment 24:** flower's erspan fields are base 0 and unchecked, the kernel truncating dir and hwid to their bitfields (W393, tcflowerwrite ec-164, ng-069). flower splits with strsep, not strtok_r, so an empty field is skipped and still counted. See [increment 24](iproute2-tc-flower-write.md#lead-entries).
- **W262** (m_tunnel_key.c:391-405): two option kinds send two ENC_OPTS nests; the kernel accepts it and keeps the last
  - **Trigger and outcome:**
    - ec-129: `tc actions add action tunnel_key set src_ip 10.0.0.1 dst_ip 10.0.0.2 id 7 geneve_opts 0102:80:00880022 vxlan_opts 4660 index 1` → rc 0; stderr empty (sent and accepted)
  - **gotc:** copies (23W).
  - **Status:** confirmed.
  - **Extended in increment 24:** flower likewise: `geneve_opts … vxlan_opts 5` sends two ENC_OPTS pairs and the readback shows the last (W350, tcflowerwrite ec-158). See [increment 24](iproute2-tc-flower-write.md#lead-entries).
- **W263** (m_tunnel_key.c:439): NO_CSUM is always sent, even for unset; unset also sends the addresses, which the kernel accepts
  - **Trigger and outcome:**
    - ec-130: `tc actions add action tunnel_key unset src_ip 10.0.0.1 dst_ip 10.0.0.2 nocsum index 1` → rc 0; stderr empty (sent and accepted)
  - **gotc:** copies (23W).
  - **Status:** confirmed.
- **W264** (m_tunnel_key.c:444-457): index then control: `unset index 5 pipe` adds a second (gact) action
  - **Trigger and outcome:**
    - ec-131: `tc actions add action tunnel_key unset index 5 pipe` → rc 0; stderr empty (sent and accepted)
  - **gotc:** copies (23W).
  - **Status:** confirmed (request bytes held by the 23W replay).
- **W265** (m_tunnel_key.c:150-288): strtok_r writes NULs into argv, which persist in a batch line: line 2's simple shows `e_opts\0` `0102\080\000880022\00103\0`
  - **Trigger and outcome:**
    - ec-256: `tc -batch b.txt with b.txt: actions add action tunnel_key geneve_opts 0102:80:00880022,0103:81:00a000b0 set src_ip 10.0.0.1 dst_ip 10.0.0.2 id 1 index 1 / actions add action simple sdata x` → rc 0; stderr empty (sent and accepted)
  - **gotc:** copies (23W).
  - **Status:** confirmed.
  - **Extended in increment 24:** flower's option NULs persist the same way: geneve's `,` and the `/` of vxlan, erspan, gtp, pfcp and the flags (W406, tcflowerwrite ec-172, ec-174). See [increment 24](iproute2-tc-flower-write.md#lead-entries).
- **W266** (m_tunnel_key.c:18-31,321-339): the usage omits tos, ttl, index and CONTROL; a second set/unset prints `unexpected "set" - action already specified`
  - **Trigger and outcome:**
    - ng-059: `tc actions add action tunnel_key set set src_ip 10.0.0.1 dst_ip 10.0.0.2 index 1` → rc 255; stderr `unexpected "set" - action already specified`; `Usage: tunnel_key unset`; `       tunnel_key set <TUNNEL_KEY>` (tc fails it; no kernel refusal)
  - **gotc:** copies (23W).
  - **Status:** confirmed.

#### ife: W267–W275

- **W267** (m_ife.c:150-163): `ife index 5` counts as ok and sends flags 0 (decode) with no METALST; accepted while a meta module is loaded, EINVAL with no extack otherwise (K79). *Corrected:* the sweep predicted EINVAL
  - **Trigger and outcome:**
    - ec-138: `tc actions add action ife index 5` → rc 0; stderr empty (sent and accepted)
  - **gotc:** copies (23W).
  - **Status:** confirmed, corrected.
- **W268** (m_ife.c:163-166): `ife pipe` prints `IFE requires decode/encode specified`, the usage, exit(-1), which ends a `-force` batch; every invarg exits too
  - **Trigger and outcome:**
    - ng-066: `tc actions add action ife pipe` → rc 255; stderr `IFE requires decode/encode specified`; `Usage:... ife {decode|encode} [{ALLOW|USE} ATTR] [dst DMAC] [src SMAC] [type TYPE] [CONTROL] [index INDEX]`; `\tALLOW := Encode direction. Allows encoding specified metadata` (tc fails it; no kernel refusal)
    - ng-158: `tc -force -batch b.txt with b.txt: actions add action ife pipe / actions add action gact pass index 2` → rc 255; stderr `IFE requires decode/encode specified`; `Usage:... ife {decode|encode} [{ALLOW|USE} ATTR] [dst DMAC] [src SMAC] [type TYPE] [CONTROL] [index INDEX]`; `\tALLOW := Encode direction. Allows encoding specified metadata` (ack-then-fail)
  - **gotc:** copies (23W).
  - **Status:** confirmed.
- **W269** (m_ife.c:73-75): the kind-word loop eats `ife` and `i`; at the end of the line, NEXT_ARG
  - **Trigger and outcome:**
    - ec-139: `tc actions add action ife ife i decode index 1` → rc 0; stderr empty (sent and accepted)
    - ng-067: `tc actions add action ife decode ife` → rc 255; stderr `Command line is not complete. Try option "help"` (tc fails it; no kernel refusal)
  - **gotc:** copies (23W).
  - **Status:** confirmed.
- **W270** (m_ife.c:76-80,119,129): `d` is decode (so dst needs `ds`), `e` encode, `a` allow, `t` type; the last of decode/encode wins
  - **Trigger and outcome:**
    - ec-140: `tc actions add action ife e a mark ds 02:00:00:00:00:01 t 0x1234 index 1` → rc 0; stderr `dst MAC address <02:00:00:00:00:01>`; `IFE type 0x1234` (sent and accepted)
    - ec-141: `tc actions add action ife encode decode index 1` → rc 0; stderr empty (sent and accepted)
  - **gotc:** copies (23W).
  - **Status:** confirmed.
- **W271** (m_ife.c:184-202): `use mark 0` sends nothing for mark; use overrides allow; METALST is always mark, prio, tcindex in that order
  - **Trigger and outcome:**
    - ec-142: `tc actions add action ife encode use mark 0 index 1` → rc 0; stderr `IFE type 0xED3E` (sent and accepted)
    - ec-143: `tc actions add action ife encode use tcindex 1 use mark 2 allow prio index 1` → rc 0; stderr `IFE type 0xED3E` (sent and accepted)
    - ec-144: `tc actions add action ife encode allow mark use mark 9 index 1` → rc 0; stderr `IFE type 0xED3E` (sent and accepted)
  - **gotc:** copies (23W).
  - **Status:** confirmed (request bytes held by the 23W replay).
- **W272** (m_ife.c:97-153): mark, prio, tcindex, type and index are base 0 (`use mark 010` is 8; `index 0x5` is 5)
  - **Trigger and outcome:**
    - ec-145: `tc actions add action ife encode use mark 010 index 0x5` → rc 0; stderr `IFE type 0xED3E` (sent and accepted)
  - **gotc:** copies (23W).
  - **Status:** confirmed.
- **W273** (m_ife.c:171-172): decode silently drops dst, src, type and allow/use (but still prints `dst MAC address <…>` and `IFE type`)
  - **Trigger and outcome:**
    - ec-146: `tc actions add action ife decode dst 02:00:00:00:00:01 type 0x1234 allow mark index 1` → rc 0; stderr `dst MAC address <02:00:00:00:00:01>`; `IFE type 0x1234` (sent and accepted)
  - **gotc:** copies (23W).
  - **Status:** confirmed.
- **W274** (m_ife.c:168,177): the nest opens after parsing; TYPE is a host-order u16 (0xED3E is sent 3e ed); encode always sends METALST
  - **Trigger and outcome:**
    - ec-132: `tc actions add action ife encode type 0xED3E dst 02:00:00:00:00:01 src 02:00:00:00:00:02 use mark 7 index 1` → rc 0; stderr `IFE type 0xED3E`; `dst MAC address <02:00:00:00:00:01>`; `src MAC address <02:00:00:00:00:02>` (sent and accepted)
  - **gotc:** copies (23W).
  - **Status:** confirmed (request bytes held by the 23W replay).
- **W275** (m_ife.c:53): tc_ife's 2 bytes of tail padding are zeroed by `= { 0 }`; gotc pins zeros
  - **Trigger and outcome:**
    - ec-133: `tc actions add action ife encode allow mark allow prio allow tcindex index 1` → rc 0; stderr `IFE type 0xED3E` (sent and accepted)
  - **gotc:** copies (23W).
  - **Status:** confirmed (request bytes held by the 23W replay).

#### ct: W276–W292

- **W276** (m_ct.c:274): `ct commit nat src addr 1.1.1.1` as the last words ends in NEXT_ARG: something must follow the range
  - **Trigger and outcome:**
    - ng-077: `tc actions add action ct commit nat src addr 1.1.1.1` → rc 255; stderr `Command line is not complete. Try option "help"` (tc fails it; no kernel refusal)
  - **gotc:** copies (23W).
  - **Status:** confirmed.
- **W277** (m_ct.c:255): `ct nat` as the last word ends in NEXT_ARG, though the usage shows `[nat]`
  - **Trigger and outcome:**
    - ng-078: `tc actions add action ct nat` → rc 255; stderr `Command line is not complete. Try option "help"` (tc fails it; no kernel refusal)
  - **gotc:** copies (23W).
  - **Status:** confirmed.
- **W278** (m_ct.c:263-265): `nat src foo` prints the usage and exits
  - **Trigger and outcome:**
    - ng-079: `tc actions add action ct commit nat src foo index 1` → rc 255; stderr `Usage: ct clear`; `\tct commit [force] [zone ZONE] [mark MASKED_MARK] [label MASKED_LABEL] [nat NAT_SPEC] [helper HELPER]`; `\tct [nat] [zone ZONE]` (tc fails it; no kernel refusal)
  - **gotc:** copies (23W).
  - **Status:** confirmed.
- **W279** (m_ct.c:50,58): a bad nat address is get_addr's message and exit(1); the second address takes the first's family (`inet address is expected rather than "2001:db8::1"`); `Illegal nat address range` can't be reached
  - **Trigger and outcome:**
    - ng-080: `tc actions add action ct commit nat src addr bogus index 1` → rc 1; stderr `Error: any valid address is expected rather than "bogus".` (tc fails it; no kernel refusal)
    - ng-081: `tc actions add action ct commit nat src addr 10.0.0.1-2001:db8::1 index 1` → rc 1; stderr `Error: inet address is expected rather than "2001:db8::1".` (tc fails it; no kernel refusal)
  - **gotc:** copies (23W).
  - **Status:** confirmed.
  - **Extended in increment 24:** flower's addresses take get_prefix's message and exit(1) the same way (W403, tcflowerwrite ng-081, ng-082). See [increment 24](iproute2-tc-flower-write.md#lead-entries).
- **W280** (m_ct.c:37-76): SPRINT_BUF(64) with strncpy 63: a 63-byte range is left unterminated and parsed past buffer[63]. On the workbench the next stack byte was NUL in every run, so the full range was sent; gotc refuses it by name
  - **Trigger and outcome:**
    - ec-167: `tc actions add action ct commit nat src addr 2001:0db8:0000:0000:0000:0000:0000:0001-2001:0db8:0000:0000::9 index 1` → rc 0; stderr empty (sent and accepted)
    - ec-168: `tc actions add action ct commit nat src addr 2001:0db8:0000:0000:0000:0000:0000:0001-2001:0db8:0000:0000::09 index 1` → rc 0; stderr empty (sent and accepted)
  - **gotc:** refuses by name (23W): `ct nat argument of N bytes: tc reads past its unterminated 63-byte copy (W280)`.
  - **Status:** confirmed (stack byte NUL in 3 runs).
  - **Extended in increment 24:** flower: a MAC shorter than six bytes sends uninitialised stack bytes (W370, tcflowerwrite ec-066–ec-068), which gotc refuses by name like this read. See [increment 24](iproute2-tc-flower-write.md#lead-entries).
- **W281** (m_ct.c:53-64): `addr any` sends a 0-byte IPV6_MIN/MAX: ERANGE `binary attribute size out of range` (K82); with no second address, MAX repeats MIN
  - **Trigger and outcome:**
    - ec-169: `tc actions add action ct commit nat src addr 10.0.0.1 index 1` → rc 0; stderr empty (sent and accepted)
    - ng-082: `tc actions add action ct commit nat src addr any index 1` → rc 255; stderr `Error: binary attribute size out of range.`; `We have an error talking to the kernel` (sent; the kernel refuses)
  - **gotc:** copies (23W).
  - **Status:** confirmed.
  - **Extended in increment 24:** flower's `dst_ip any` and `enc_dst_ip any` send 0-byte addresses the same way (W368, tcflowerwrite ng-038, ng-039). See [increment 24](iproute2-tc-flower-write.md#lead-entries).
- **W282** (m_ct.c:85-95): ports are base 10; `80-` prints `ct: Illegal nat port range`; min ≤ max is unchecked (2000-1000 is accepted)
  - **Trigger and outcome:**
    - ec-170: `tc actions add action ct commit nat src addr 10.0.0.1 port 2000-1000 index 1` → rc 0; stderr empty (sent and accepted)
    - ng-083: `tc actions add action ct commit nat src addr 10.0.0.1 port 80- index 1` → rc 255; stderr `ct: Illegal nat port range`; `bad action parsing`; `parse_action: bad value (10:ct)!` (tc fails it; no kernel refusal)
    - ng-084: `tc actions add action ct commit nat src addr 10.0.0.1 port 0x50 index 1` → rc 255; stderr `ct: Illegal nat port range`; `bad action parsing`; `parse_action: bad value (10:ct)!` (tc fails it; no kernel refusal)
  - **gotc:** copies (23W).
  - **Status:** confirmed.
- **W283** (m_ct.c:167-183): helper `%[^-]` keeps 3 fields: `ipv4-udp-netbios-ns` sends `netbios`, which the kernel can't find (`act_ct: Failed to add helper`); a 22-byte name passes tc's 32 and fails the kernel's 16 (ERANGE, K83)
  - **Trigger and outcome:**
    - ng-085: `tc actions add action ct commit helper ipv4-udp-netbios-ns index 1` → rc 255; stderr `Error: act_ct: Failed to add helper.`; `We have an error talking to the kernel` (sent; the kernel refuses)
    - ng-086: `tc actions add action ct commit helper ipv4-tcp-abcdefghijklmnopqrstuv index 1` → rc 255; stderr `Error: Attribute failed policy validation.`; `We have an error talking to the kernel` (sent; the kernel refuses)
  - **gotc:** copies (23W).
  - **Status:** confirmed.
- **W284** (m_ct.c:177; inet_proto.c:42): proto is base 10, then getprotobyname: `6` works, `0x6` is `ct: Illegal "helper"`
  - **Trigger and outcome:**
    - ec-171: `tc actions add action ct commit helper ipv4-6-ftp index 1` → rc 0; stderr `Warning: act_api: Failed to setup tc actions for offload.` (sent and accepted)
    - ng-087: `tc actions add action ct commit helper ipv4-0x6-ftp index 1` → rc 255; stderr `ct: Illegal "helper"`; `bad action parsing`; `parse_action: bad value (6:ct)!` (tc fails it; no kernel refusal)
  - **gotc:** copies (23W).
  - **Status:** confirmed.
- **W285** (m_ct.c:201-212): the too-long message names the label even when the mask is too long (`argument "01" is wrong: 2 Max allowed size 32`)
  - **Trigger and outcome:**
    - ec-166: `tc actions add action ct commit label 0123456789abcdef0123456789abcdef index 1` → rc 0; stderr empty (sent and accepted)
    - ng-088: `tc actions add action ct commit label 0123456789abcdef0123456789abcdef01 index 1` → rc 255; stderr `Error: argument "0123456789abcdef0123456789abcdef01" is wrong: 34 Max allowed size 32` (tc fails it; no kernel refusal)
    - ng-089: `tc actions add action ct commit label 01/0123456789abcdef0123456789abcdef01 index 1` → rc 255; stderr `Error: argument "01" is wrong: 2 Max allowed size 32` (tc fails it; no kernel refusal)
  - **gotc:** copies (23W).
  - **Status:** confirmed.
  - **Extended in increment 24:** flower's ct_label shares the message: a too-long mask names the label (W378, tcflowerwrite ng-062, ng-063). See [increment 24](iproute2-tc-flower-write.md#lead-entries).
- **W286** (m_ct.c:211-217): the hex invarg messages embed `\n`, so they end with a blank line
  - **Trigger and outcome:**
    - ng-090: `tc actions add action ct commit label zz index 1` → rc 255; stderr `Error: argument "zz" is wrong: ct: labels must be a hex string` (tc fails it; no kernel refusal)
  - **gotc:** copies (23W).
  - **Status:** confirmed.
  - **Extended in increment 24:** flower's `ct_label zz` is the same invarg with an embedded newline, so its `Illegal "ct_label"` can't be reached (W379, tcflowerwrite ng-064). See [increment 24](iproute2-tc-flower-write.md#lead-entries).
- **W287** (m_ct.c:211-222): odd lengths aren't refused: `00g` sends 1 byte, `0` sends 0 bytes, and the default mask is 16 bytes of 0xff
  - **Trigger and outcome:**
    - ec-172: `tc actions add action ct commit label 00g index 1` → rc 0; stderr empty (sent and accepted)
    - ec-173: `tc actions add action ct commit label 0 index 1` → rc 0; stderr empty (sent and accepted)
  - **gotc:** copies (23W).
  - **Status:** confirmed (request bytes held by the 23W replay).
  - **Extended in increment 24:** flower's ct_label: `123` sends 1 byte and `1` sends 0 bytes with a 16-byte ff mask (W380, tcflowerwrite ec-149, ec-150); `01/` sends a 0-byte mask (W381, ec-151). See [increment 24](iproute2-tc-flower-write.md#lead-entries).
- **W288** (m_ct.c:290-295,353): index is parsed only inside the loop: in `ct commit pipe index 5` the word `index` becomes a second action kind, sent, and refused `Failed to load TC action module` (ENOENT). *Corrected:* the sweep said tc refuses it
  - **Trigger and outcome:**
    - ng-091: `tc actions add action ct commit pipe index 5` → rc 255; stderr `Error: Failed to load TC action module.`; `We have an error talking to the kernel` (sent; the kernel refuses)
  - **gotc:** copies (23W).
  - **Status:** confirmed, corrected.
- **W289** (m_ct.c:328-332): `ct clear zone 5 mark 1` is sent and accepted (clear returns early); `force` without commit passes
  - **Trigger and outcome:**
    - ec-174: `tc actions add action ct clear zone 5 mark 1 index 1` → rc 0; stderr empty (sent and accepted)
    - ec-175: `tc actions add action ct force index 1` → rc 0; stderr empty (sent and accepted)
  - **gotc:** copies (23W).
  - **Status:** confirmed.
- **W290** (m_ct.c:107-111): zone's slash split is dead (mask_type UNSPEC): `zone 5/1` is `ct: Illegal "zone"`; zone and mark are base 0
  - **Trigger and outcome:**
    - ec-176: `tc actions add action ct zone 010 index 1` → rc 0; stderr empty (sent and accepted)
    - ng-092: `tc actions add action ct zone 5/1 index 1` → rc 255; stderr `ct: Illegal "zone"`; `bad action parsing`; `parse_action: bad value (5:ct)!` (tc fails it; no kernel refusal)
  - **gotc:** copies (23W).
  - **Status:** confirmed.
  - **Extended in increment 24:** flower's ct_zone and ct_mark are base 0 too: `ct_zone 010` is 8 (W377, tcflowerwrite ec-147). See [increment 24](iproute2-tc-flower-write.md#lead-entries).
- **W291** (m_ct.c:138,196): the NULs written at `/` for mark and label persist in a batch line: line 2's simple shows `x1\00xff\0label\001\0ff`
  - **Trigger and outcome:**
    - ec-257: `tc -batch b.txt with b.txt: actions add action ct commit mark 0x1/0xff label 01/ff index 1 / actions add action simple sdata x` → rc 0; stderr empty (sent and accepted)
  - **gotc:** copies (23W).
  - **Status:** confirmed.
  - **Extended in increment 24:** flower's ct_zone, ct_mark and ct_label slashes persist the same way (W406, tcflowerwrite ec-171, ec-173). See [increment 24](iproute2-tc-flower-write.md#lead-entries).
- **W292** (m_ct.c:240-321): prefixes: `c` is clear, `co` commit, `z` zone, `m` mark, `h`/`hel` help (exits)
  - **Trigger and outcome:**
    - ec-177: `tc actions add action ct co z 5 m 1 index 1` → rc 0; stderr empty (sent and accepted)
    - ec-178: `tc actions add action ct c index 1` → rc 0; stderr empty (sent and accepted)
    - ng-093: `tc actions add action ct h` → rc 255; stderr `Usage: ct clear`; `\tct commit [force] [zone ZONE] [mark MASKED_MARK] [label MASKED_LABEL] [nat NAT_SPEC] [helper HELPER]`; `\tct [nat] [zone ZONE]` (tc fails it; no kernel refusal)
  - **gotc:** copies (23W).
  - **Status:** confirmed.

#### gate: W293–W306

- **W293** (m_gate.c:110): each entry nest is bounded by 1024 against the whole message: the 31st open entry gets `addattr_l ERROR: … bound of 1024`, its header is dropped and addattr_nest_end rewrites the first child's length to cover the entry; the kernel warns `Attribute isn't type 'entry'`, skips it and returns 0 with a shorter schedule (K80)
  - **Trigger and outcome:**
    - ec-196: `tc actions add action gate sched-entry open 1000 -1 -1 sched-entry open 1000 -1 -1 sched-entry open 1000 -1 -1 sched-entry open 1000 -1 -1 sched-entry open 1000 -1 -1 sched-entry open 1000 -1 -1 sched-entry open 1000 -1 -1 sched-entry open  … (874 bytes)` → rc 0; stderr empty (sent and accepted)
    - ec-197: `tc actions add action gate sched-entry open 1000 -1 -1 sched-entry open 1000 -1 -1 sched-entry open 1000 -1 -1 sched-entry open 1000 -1 -1 sched-entry open 1000 -1 -1 sched-entry open 1000 -1 -1 sched-entry open 1000 -1 -1 sched-entry open  … (902 bytes)` → rc 0; stderr `addattr_l ERROR: message exceeded bound of 1024`; `Warning: Attribute isn't type 'entry'.` (sent and accepted)
    - ec-198: `tc actions add action gate sched-entry open 1000 -1 -1 sched-entry open 1000 -1 -1 sched-entry open 1000 -1 -1 sched-entry open 1000 -1 -1 sched-entry open 1000 -1 -1 sched-entry open 1000 -1 -1 sched-entry open 1000 -1 -1 sched-entry open  … (1154 bytes)` → rc 0; stderr `addattr_l ERROR: message exceeded bound of 1024`; `addattr_l ERROR: message exceeded bound of 1024`; `addattr_l ERROR: message exceeded bound of 1024` (sent and accepted)
    - ec-199: `tc actions add action gate sched-entry close 1000 sched-entry close 1000 sched-entry close 1000 sched-entry close 1000 sched-entry close 1000 sched-entry close 1000 sched-entry close 1000 sched-entry close 1000 sched-entry close 1000 sched- … (862 bytes)` → rc 0; stderr `addattr_l ERROR: message exceeded bound of 1024`; `addattr_l ERROR: message exceeded bound of 1024`; `Warning: Attribute isn't type 'entry'.` (sent and accepted)
  - **gotc:** copies (23W).
  - **Status:** confirmed.
  - **Extended in increment 24:** flower's loop ignores addattr's result the same way, though parse_done's own addattr32s then end the parse (W341, tcflowerwrite ng-020). See [increment 24](iproute2-tc-flower-write.md#lead-entries).
- **W294** (m_gate.c:280-290; utils_math.c:145-160): a numeric ipv followed by a word that isn't a size reads get_size's uninitialised sz64 into maxoctets_uint. The value is a stack fragment that changes per run: three runs of `sched-entry open 1ms 1 index 1` sent maxoctets 0x33874a91, 0x4c352a91 and 0x7fec5a91 (low byte fixed, as of an address), and `… 1 sched-entry close 1ms` was twice refused as `"maxoctets" is too large`, once sent as 0x365b8a7b. It sends an ASLR-derived value to the kernel, readable back with `tc actions ls`. No corpus row (not reproducible); gotc refuses it by name
  - **Trigger and outcome:** no corpus row. In 23C's trial runs `tc actions add action gate sched-entry open 1ms 1 index 1` sent the maxoctets values above with rc 0, and `… 1 sched-entry close 1ms` was refused twice and sent once; gotc's refusal is pinned by TestGotcGateWrite.
  - **gotc:** refuses by name (23W, unit test): `gate maxoctets "X": get_size stores an uninitialised value (W294)`.
  - **Status:** confirmed (trial batches; not in the corpus).
- **W295** (m_gate.c:280-290): a fractional or suffixed maxoctets goes through get_size: `1.5` is 1 and `0kb` leaves -1. *Corrected:* the sweep said `1.5` is passed on as a kind; it is consumed, because get_size stored 1 and floor(1.5) is 1. The partial value is kept and the word read again only past 32 bits: `5G` stores the low 32 bits of 5 GiB (1 GiB) and then `Bad action type 5G` (23W unit test, TestGotcGateWrite)
  - **Trigger and outcome:**
    - ec-200: `tc actions add action gate sched-entry open 1ms 1 1.5 index 1` → rc 0; stderr empty (sent and accepted)
    - ec-201: `tc actions add action gate sched-entry open 1ms 1 0kb index 1` → rc 0; stderr empty (sent and accepted)
    - ng-103: `tc actions add action gate sched-entry open 1ms 1 2147483648 index 1` → rc 255; stderr `"maxoctets" is too large`; `bad action parsing`; `parse_action: bad value (8:gate)!` (tc fails it; no kernel refusal)
  - **gotc:** copies (23W).
  - **Status:** confirmed, corrected.
- **W296** (m_gate.c:169-280): bases: interval and the times try base 0/10 then strtod (`0x10` is 16 ns via strtod's hex); priority, flags, ipv and maxoctets are base 0; index is base 10 (`argument "0x1" is wrong: index`)
  - **Trigger and outcome:**
    - ec-202: `tc actions add action gate priority 0x2 sched-entry open 0x10 0x3 0x10 index 1` → rc 0; stderr empty (sent and accepted)
    - ec-203: `tc actions add action gate base-time 0x10 cycle-time 1.5 sched-entry open 1000000 -1 -1 index 1` → rc 0; stderr empty (sent and accepted)
    - ng-104: `tc actions add action gate sched-entry open 1000000 -1 -1 index 0x1` → rc 255; stderr `Error: argument "0x1" is wrong: index` (tc fails it; no kernel refusal)
  - **gotc:** copies (23W).
  - **Status:** confirmed.
- **W297** (utils.c:1695-1730): strtod times: inf, nan and 1e30 reach `*time = nsec`, a UB cast, and are sent (x86 gives 2^63) and accepted; fractions truncate (`1.9ns` is 1); interval 0.5 is 0, refused `Invalid interval for schedule entry`. gotc refuses the UB casts by name
  - **Trigger and outcome:**
    - ec-204: `tc actions add action gate base-time inf sched-entry open 1000000 -1 -1 index 1` → rc 0; stderr empty (sent and accepted)
    - ec-205: `tc actions add action gate base-time nan sched-entry open 1000000 -1 -1 index 1` → rc 0; stderr empty (sent and accepted)
    - ec-206: `tc actions add action gate cycle-time 1e30 sched-entry open 1000000 -1 -1 index 1` → rc 0; stderr empty (sent and accepted)
    - ec-207: `tc actions add action gate base-time 1.9ns sched-entry open 1000000 -1 -1 index 1` → rc 0; stderr empty (sent and accepted)
    - also ng-105
  - **gotc:** refuses by name (23W): `gate time "X": tc casts V to __s64, undefined behavior (W297)`.
  - **Status:** confirmed.
  - **Extended in increment 24:** flower's MAC prefix length: `/0` and `/65` and over shift a 64-bit value by 64 or more, which is undefined; `/49`–`/64` are defined but give wrong masks (W372, tcflowerwrite ec-057–ec-060). See [increment 24](iproute2-tc-flower-write.md#lead-entries).
- **W298** (m_gate.c:181-197): `base-time -1` is get_s64 and sent as u64 max; `-1ms` fails get_time64 (negative) and invarg exits
  - **Trigger and outcome:**
    - ec-208: `tc actions add action gate base-time -1 sched-entry open 1000000 -1 -1 index 1` → rc 0; stderr empty (sent and accepted)
    - ng-106: `tc actions add action gate base-time -1ms sched-entry open 1000000 -1 -1 index 1` → rc 255; stderr `Error: argument "-1ms" is wrong: base-time` (tc fails it; no kernel refusal)
  - **gotc:** copies (23W).
  - **Status:** confirmed.
- **W299** (m_gate.c:327-347): 0 means unset: priority -1 and zero flags, base-time and cycle-time aren't sent, so a replace can't reset them
  - **Trigger and outcome:**
    - ec-209: `tc actions add action gate priority -1 flags 0 base-time 0 cycle-time 0 sched-entry open 1000000 -1 -1 index 1` → rc 0; stderr empty (sent and accepted)
  - **gotc:** copies (23W).
  - **Status:** confirmed (request bytes held by the 23W replay).
- **W300** (m_gate.c:41-57,161,230-255): a bad state, a missing interval or a bad interval prints the entry usage and `"sched-entry" is incomplete`; `pas` typo in the usage; `index` missing from the usage
  - **Trigger and outcome:**
    - ng-107: `tc actions add action gate sched-entry opn 1ms index 1` → rc 255; stderr `Usage: sched-entry <open | close> <interval> [ <interval ipv> <octets max bytes> ]`; `"sched-entry" is incomplete`; `bad action parsing` (tc fails it; no kernel refusal)
    - ng-108: `tc actions add action gate sched-entry` → rc 255; stderr `Usage: sched-entry <open | close> <interval> [ <interval ipv> <octets max bytes> ]`; `"sched-entry" is incomplete`; `bad action parsing` (tc fails it; no kernel refusal)
    - ng-109: `tc actions add action gate sched-entry open` → rc 255; stderr `Usage: sched-entry <open | close> <interval> [ <interval ipv> <octets max bytes> ]`; `"sched-entry" is incomplete`; `bad action parsing` (tc fails it; no kernel refusal)
    - ng-110: `tc actions add action gate sched-entry open zz index 1` → rc 255; stderr `Usage: sched-entry <open | close> <interval> [ <interval ipv> <octets max bytes> ]`; `"sched-entry" is incomplete`; `bad action parsing` (tc fails it; no kernel refusal)
  - **gotc:** copies (23W).
  - **Status:** confirmed.
- **W301** (m_gate.c:51,365): invarg and `help` exit(-1); sched-entry errors return -1
  - **Trigger and outcome:**
    - ng-111: `tc actions add action gate help` → rc 255; stderr `Usage: gate [ priority PRIO-SPEC ] [ base-time BASE-TIME ]`; `       [ cycle-time CYCLE-TIME ]`; `       [ cycle-time-ext CYCLE-TIME-EXT ]` (tc fails it; no kernel refusal)
    - ng-112: `tc actions add action gate priority zz sched-entry open 1ms index 1` → rc 255; stderr `Error: argument "zz" is wrong: priority` (tc fails it; no kernel refusal)
  - **gotc:** copies (23W).
  - **Status:** confirmed.
- **W302** (m_gate.c:167-212): `c` is cycle-time, `p` priority, `h` help (exits)
  - **Trigger and outcome:**
    - ec-210: `tc actions add action gate p 2 c 2000000 sched-entry open 1000000 -1 -1 index 1` → rc 0; stderr empty (sent and accepted)
    - ng-113: `tc actions add action gate h` → rc 255; stderr `Usage: gate [ priority PRIO-SPEC ] [ base-time BASE-TIME ]`; `       [ cycle-time CYCLE-TIME ]`; `       [ cycle-time-ext CYCLE-TIME-EXT ]` (tc fails it; no kernel refusal)
  - **gotc:** copies (23W).
  - **Status:** confirmed.
- **W303** (m_gate.c:308-317): a control word ends the options: in `… pipe index 5` the word `index` becomes a second action kind, refused `Failed to load TC action module`; a bad `goto chain` is reported twice. *Corrected:* the sweep said tc refuses it
  - **Trigger and outcome:**
    - ng-114: `tc actions add action gate sched-entry open 1000000 -1 -1 pipe index 5` → rc 255; stderr `Error: Failed to load TC action module.`; `We have an error talking to the kernel` (sent; the kernel refuses)
    - ng-115: `tc actions add action gate sched-entry open 1000000 -1 -1 goto chain x` → rc 255; stderr `Illegal "chain index"`; `Illegal "chain index"`; `Usage: ... gact <ACTION> [RAND] [INDEX]` (tc fails it; no kernel refusal)
  - **gotc:** copies (23W).
  - **Status:** confirmed, corrected.
- **W304** (m_gate.c:272,292): a closed entry's ipv and maxoctets are forced to -1 silently
  - **Trigger and outcome:**
    - ec-211: `tc actions add action gate sched-entry close 1000000 3 8000 index 1` → rc 0; stderr empty (sent and accepted)
  - **gotc:** copies (23W).
  - **Status:** confirmed (request bytes held by the 23W replay).
- **W305** (m_gate.c:319,349): `gate index 5` sends an empty ENTRY_LIST: `The entry list is empty` on create, accepted on bind
  - **Trigger and outcome:**
    - ec-236: `tc filter add dev d0 egress pref 1 protocol all handle 1 matchall action gate index 1` → rc 0; stderr empty (sent and accepted)
    - ng-116: `tc actions add action gate index 5` → rc 255; stderr `Error: The entry list is empty.`; `We have an error talking to the kernel` (sent; the kernel refuses)
  - **gotc:** copies (23W).
  - **Status:** confirmed.
- **W306** (m_gate.c loop): no check of the entry count, cycle-time against the intervals, or repeats: `cycle-time 1000` with two 1 ms entries is accepted
  - **Trigger and outcome:**
    - ec-212: `tc actions add action gate cycle-time 1000 sched-entry open 1000000 -1 -1 sched-entry open 1000000 -1 -1 index 1` → rc 0; stderr empty (sent and accepted)
  - **gotc:** copies (23W).
  - **Status:** confirmed.

#### bpf action and filter: W307–W320

- **W307** (m_bpf.c:56; f_bpf.c:58): the 16384 bound: 2038 instructions fit; from 2039 PARMS no longer fits and from 2042 OPS no longer fits, each with `addattr_l ERROR` and EINVAL with no extack (K84); past 4096 is refused with no message. *Corrected:* the sweep put the edge at 2040/2041
  - **Trigger and outcome:**
    - ec-222: `tc actions add action bpf bytecode-file bpf.txt index 1` → rc 0; stderr empty (sent and accepted)
    - ng-120: `tc actions add action bpf bytecode-file bpf.txt index 1` → rc 255; stderr `addattr_l ERROR: message exceeded bound of 16384`; `RTNETLINK answers: Invalid argument`; `We have an error talking to the kernel` (sent; the kernel refuses)
    - ng-121: `tc actions add action bpf bytecode-file bpf.txt index 1` → rc 255; stderr `addattr_l ERROR: message exceeded bound of 16384`; `RTNETLINK answers: Invalid argument`; `We have an error talking to the kernel` (sent; the kernel refuses)
    - ng-122: `tc actions add action bpf bytecode-file bpf.txt index 1` → rc 255; stderr `addattr_l ERROR: message exceeded bound of 16384`; `RTNETLINK answers: Invalid argument`; `We have an error talking to the kernel` (sent; the kernel refuses)
    - also ng-123
  - **gotc:** copies (23W).
  - **Status:** confirmed, corrected.
  - **Extended in increment 24:** flower meets the same 16384 bound, and there the request is not sent (W341, tcflowerwrite ng-020). See [increment 24](iproute2-tc-flower-write.md#lead-entries).
- **W308** (bpf_legacy.c:284-310): the header is `%hu%c`: `65537,` wraps to 1; `4 ,` and `0,` fail with no message of their own
  - **Trigger and outcome:**
    - ec-223: `tc actions add action bpf bytecode '65537,6 0 0 0' index 1` → rc 0; stderr empty (sent and accepted)
    - ng-124: `tc actions add action bpf bytecode '4 ,6 0 0 0' index 1` → rc 255; stderr `bad action parsing`; `parse_action: bad value (5:bpf)!`; `Illegal "action"` (tc fails it; no kernel refusal)
    - ng-125: `tc actions add action bpf bytecode '0,6 0 0 0' index 1` → rc 255; stderr `bad action parsing`; `parse_action: bad value (5:bpf)!`; `Illegal "action"` (tc fails it; no kernel refusal)
  - **gotc:** copies (23W).
  - **Status:** confirmed.
- **W309** (bpf_legacy.c:320-322): instruction fields are scanf'd: `0xffff` reads k 0 (text after k is ignored), code 65542 wraps to 6 and jt 256 to 0; a hex code is `Error at instruction 0!`
  - **Trigger and outcome:**
    - ec-224: `tc actions add action bpf bytecode '1,6 0 0 0xffff' index 1` → rc 0; stderr empty (sent and accepted)
    - ec-225: `tc actions add action bpf bytecode '1,65542 256 0 4294967296' index 1` → rc 0; stderr empty (sent and accepted)
    - ng-126: `tc actions add action bpf bytecode '1,0x6 0 0 0' index 1` → rc 255; stderr `Error at instruction 0!`; `bad action parsing`; `parse_action: bad value (5:bpf)!` (tc fails it; no kernel refusal)
  - **gotc:** copies (23W).
  - **Status:** confirmed.
- **W310** (bpf_legacy.c:313-335): a trailing `, ` is `Real program length exceeds encoded length parameter!`; too few instructions is `Parsed program length is less than encoded length parameter!`; a trailing `,` alone is accepted
  - **Trigger and outcome:**
    - ng-127: `tc actions add action bpf bytecode '1,6 0 0 0, ' index 1` → rc 255; stderr `Real program length exceeds encoded length parameter!`; `bad action parsing`; `parse_action: bad value (5:bpf)!` (tc fails it; no kernel refusal)
    - ng-128: `tc actions add action bpf bytecode '2,6 0 0 0' index 1` → rc 255; stderr `Parsed program length is less than encoded length parameter!`; `bad action parsing`; `parse_action: bad value (5:bpf)!` (tc fails it; no kernel refusal)
  - **gotc:** copies (23W).
  - **Status:** confirmed.
- **W311** (bpf_legacy.c:229-278): bytecode-file: newlines become `,`, runs of blanks one blank; a leading blank line, CRLF or a directory fail with no message; a missing file is `Cannot fopen: No such file or directory`; `-` is a file name, not stdin
  - **Trigger and outcome:**
    - ec-221: `tc actions add action bpf bytecode-file - index 1` → rc 0; stderr empty (sent and accepted)
    - ng-129: `tc actions add action bpf bytecode-file bpf.txt index 1` → rc 255; stderr `bad action parsing`; `parse_action: bad value (5:bpf)!`; `Illegal "action"` (tc fails it; no kernel refusal)
    - ng-130: `tc actions add action bpf bytecode-file bpf.txt index 1` → rc 255; stderr `bad action parsing`; `parse_action: bad value (5:bpf)!`; `Illegal "action"` (tc fails it; no kernel refusal)
    - ng-131: `tc actions add action bpf bytecode-file . index 1` → rc 255; stderr `bad action parsing`; `parse_action: bad value (5:bpf)!`; `Illegal "action"` (tc fails it; no kernel refusal)
    - also ng-132
  - **gotc:** copies (23W).
  - **Status:** confirmed.
- **W312** (m_bpf.c:93-140): `index` ends the loop: `bpf index 5` sends PARMS only (EINVAL with no extack on create, a bind works); a second program word is the next kind (`Bad action type bytecode`); `bpf drop` is `What mode is "drop"?`
  - **Trigger and outcome:**
    - ec-237: `tc filter add dev d0 egress pref 1 protocol all handle 1 matchall action bpf index 1` → rc 0; stderr empty (sent and accepted)
    - ng-133: `tc actions add action bpf bytecode '1,6 0 0 0' bytecode '1,6 0 0 1' index 1` → rc 255; stderr `Bad action type bytecode`; `Usage: ... gact <ACTION> [RAND] [INDEX]`; `Where: \tACTION := reclassify | drop | continue | pass | pipe |` (tc fails it; no kernel refusal)
    - ng-134: `tc actions add action bpf drop` → rc 255; stderr `What mode is "drop"?`; `bad action parsing`; `parse_action: bad value (2:bpf)!` (tc fails it; no kernel refusal)
    - ng-135: `tc actions add action bpf index 5` → rc 255; stderr `RTNETLINK answers: Invalid argument`; `We have an error talking to the kernel` (sent; the kernel refuses)
  - **gotc:** copies (23W).
  - **Status:** confirmed.
- **W313** (m_bpf.c:89,113-135): bare `bpf` ends in NEXT_ARG; `help` prints the usage and returns -1 (bad action parsing); a bad index is `bpf: Illegal "index"`
  - **Trigger and outcome:**
    - ng-136: `tc actions add action bpf` → rc 255; stderr `Command line is not complete. Try option "help"` (tc fails it; no kernel refusal)
    - ng-137: `tc actions add action bpf help` → rc 255; stderr `Usage: ... bpf ... [ index INDEX ]`; `BPF use case:`; ` bytecode BPF_BYTECODE` (tc fails it; no kernel refusal)
    - ng-138: `tc actions add action bpf bytecode '1,6 0 0 0' index zz` → rc 255; stderr `bpf: Illegal "index"`; `bad action parsing`; `parse_action: bad value (5:bpf)!` (tc fails it; no kernel refusal)
  - **gotc:** copies (23W).
  - **Status:** confirmed.
- **W314** (bpf_legacy.c:838-858): mode prefixes: `b` is bytecode; `o` object-file (an ELF load: `Error opening object nosuch.o`), `p` pinned and `f` fd (both bpf(2): `Couldn't retrieve pinned program`)
  - **Trigger and outcome:**
    - ec-226: `tc actions add action bpf b '1,6 0 0 0' index 1` → rc 0; stderr empty (sent and accepted)
    - ng-139: `tc actions add action bpf o nosuch.o index 1` → rc 255; stderr `Error opening object nosuch.o: No such file or directory`; `Cannot initialize ELF context!`; `bad action parsing` (tc fails it; no kernel refusal)
    - ng-140: `tc actions add action bpf p /sys/fs/bpf/nosuch index 1` → rc 255; stderr `Couldn't retrieve pinned program '/sys/fs/bpf/nosuch': No such file or directory`; `bad action parsing`; `parse_action: bad value (5:bpf)!` (tc fails it; no kernel refusal)
    - ng-141: `tc actions add action bpf f 3 index 1` → rc 255; stderr `Couldn't retrieve pinned program '3': No such file or directory`; `bad action parsing`; `parse_action: bad value (5:bpf)!` (tc fails it; no kernel refusal)
  - **gotc:** copies (23W); the eBPF modes are refused by name, `eBPF program via bpf(2)`.
  - **Status:** confirmed.
- **W315** (f_bpf.c:81,172): options with no program word leave cfg.mode 0 (CBPF_BYTECODE), so OPS_LEN 0 and an empty OPS are sent: EINVAL with no extack
  - **Trigger and outcome:**
    - ng-145: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 bpf classid 1:1` → rc 2; stderr `RTNETLINK answers: Invalid argument`; `We have an error talking to the kernel` (sent; the kernel refuses)
  - **gotc:** copies (23W).
  - **Status:** confirmed.
- **W316** (f_bpf.c:94-95): `… bpf` with no words sends no OPTIONS: EINVAL with no extack
  - **Trigger and outcome:**
    - ng-146: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 bpf` → rc 2; stderr `RTNETLINK answers: Invalid argument`; `We have an error talking to the kernel` (sent; the kernel refuses)
  - **gotc:** copies (23W).
  - **Status:** confirmed.
- **W317** (f_bpf.c:132-180): CLASSID, ACT and POLICE go out in command order, then OPS_LEN, OPS, FLAGS_GEN, FLAGS; a repeated classid is sent twice and the kernel keeps the last
  - **Trigger and outcome:**
    - ec-253: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 bpf classid 1:1 bytecode '1,6 0 0 0' classid 1:2 da action gact pass` → rc 0; stderr empty (sent and accepted)
  - **gotc:** copies (23W).
  - **Status:** confirmed (request bytes held by the 23W replay).
- **W318** (f_bpf.c:101-158): `s` is skip_hw, `f` flowid (not fd as in the action's mode words)
  - **Trigger and outcome:**
    - ec-254: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 bpf bytecode '1,6 0 0 0' s f 1:1` → rc 0; stderr empty (sent and accepted)
  - **gotc:** copies (23W).
  - **Status:** confirmed.
- **W319** (f_bpf.c:112-164): `What is "bogus"?` and the usage, rc 1; flowid's error says `Illegal "classid"`; a parse failure adds `Unable to parse bpf command line`
  - **Trigger and outcome:**
    - ng-147: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 bpf bytecode '1,6 0 0 0' bogus` → rc 1; stderr `What is "bogus"?`; `Usage: ... bpf ...`; `BPF use case:` (ack-then-fail)
    - ng-148: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 bpf bytecode '1,6 0 0 0' flowid zz` → rc 1; stderr `Illegal "classid"` (ack-then-fail)
    - ng-149: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 bpf bytecode '1,6 0 0'` → rc 1; stderr `Error at instruction 0!`; `Unable to parse bpf command line` (ack-then-fail)
  - **gotc:** copies (23W).
  - **Status:** confirmed.
- **W320** (f_bpf.c:136-140): `skip_hw skip_sw` is EINVAL with no extack; skip_sw on a dummy is EOPNOTSUPP with no extack (K85)
  - **Trigger and outcome:**
    - ng-150: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 bpf bytecode '1,6 0 0 0' skip_hw skip_sw` → rc 2; stderr `RTNETLINK answers: Invalid argument`; `We have an error talking to the kernel` (sent; the kernel refuses)
    - ng-151: `tc filter add dev d0 ingress pref 1 protocol ip handle 1 bpf bytecode '1,6 0 0 0' skip_sw` → rc 2; stderr `RTNETLINK answers: Operation not supported`; `We have an error talking to the kernel` (sent; the kernel refuses)
  - **gotc:** copies (23W).
  - **Status:** confirmed.
  - **Extended in increment 24:** flower: `skip_sw skip_hw` is EINVAL with no extack, and skip_sw on a dummy EOPNOTSUPP (W351, K107; tcflowerwrite ng-025, ng-026). See [increment 24](iproute2-tc-flower-write.md#lead-entries).

### K77–K89. Kernel notes

Each note is cited to linux v7.4-rc4 and observed on 7.3.1.

| note | where | what | pinned by |
|---|---|---|---|
| K77 | act_pedit.c:604-622; include/net/tc_act/tc_pedit.h:65-77 | every legacy pedit add (no KEYS_EX) warns `act_pedit: Unsupported pedit command offload`: tcf_pedit_cmd returns __PEDIT_CMD_MAX without keys_ex, so the offload translation tried for a software-only action fails on its first key. An ex pedit whose keys mix set and add warns the same way | ec-001 and 45 other legacy rows |
| K78 | act_ct.c:1654-1662; act_api.c:269-273 | a ct with a helper warns `act_api: Failed to setup tc actions for offload.`: the helper makes offload setup return -EOPNOTSUPP, and the generic message is the one shown (K66's pattern) | ec-162, ec-163, ec-171 |
| K79 | act_ife.c:348-366,600-612 | an ife with no METALST (decode, or `ife index N`) uses every meta kind loaded; with none loaded it is EINVAL with no extack | first trial batch (scratch): `ife decode index 1` refused, then accepted once act_meta_* were loaded |
| K80 | act_gate.c:275-290 | an ENTRY_LIST member that isn't TCA_GATE_ONE_ENTRY gets the warning `Attribute isn't type 'entry'` and is skipped; the action is created (rc 0) with the shorter schedule | ec-197, ec-198, ec-199 |
| K81 | act_tunnel_key.c:386-393 | a 0-byte address attribute fails the policy (ERANGE), and the specific message is replaced by `Failed to parse nested tunnel key attributes` | ng-046 |
| K82 | act_ct.c:1190,1230-1245 | NAT_IPV4/IPV6 MIN and MAX are EXACT_LEN: a 0-byte address is ERANGE `binary attribute size out of range` | ng-082 |
| K83 | act_ct.c:1194,1356-1372 | HELPER_NAME is limited to NF_CT_HELPER_NAME_LEN (16): longer is ERANGE `Attribute failed policy validation`; an unknown helper is EINVAL `act_ct: Failed to add helper` | ng-085, ng-086 |
| K84 | act_bpf.c:330-339; cls_bpf.c:348 | act_bpf with neither OPS (with OPS_LEN) nor FD is EINVAL with no extack, so PARMS alone (`bpf index 5`) and OPS_LEN without OPS (W307) look the same; OPS_LEN 0 or past 4096 is EINVAL in both act_bpf and cls_bpf | ng-120–ng-122, ng-135, ng-145 |
| K85 | cls_bpf.c:30,516-520; cls_api.c tc_flags_valid | SKIP_HW with SKIP_SW is EINVAL with no extack; SKIP_SW on a device that can't offload is EOPNOTSUPP with no extack; no OPTIONS at all is EINVAL | ng-146, ng-150, ng-151 |
| K86 | act_pedit.c:95-110,190-222 | the keys check comes after the idr lookup: a bind of an existing index with nkeys 0 succeeds; a create is refused `Pedit requires keys to be passed`; a KEYS_EX shorter than nkeys is `Not enough extended keys to parse` | ec-235, ng-031, ng-032, ng-157 |
| K87 | act_gate.c:195-200,445-452 | a create with an empty ENTRY_LIST is `The entry list is empty` (a bind works); an interval of 0 is `Invalid interval for schedule entry` | ng-116, ec-236, ng-105 |
| K88 | act_tunnel_key.c:95-112,185-195,270-280,465-503 | geneve: class, type and data are all required, and data under 4 bytes is ERANGE; an empty ENC_OPTS, a v4/v6 mix and t_action 0 are refused with their own messages; erspan needs dir or hwid | ng-047, ng-048, ng-054–ng-058 |
| K89 | act_gate.c:181-182,484-491 | base-time and cycle-time take any u64: x86's 2^63 from W297's UB casts, and W298's u64 max, are accepted | ec-204–ec-206, ec-208 |

### Bug-class candidates (increment 23)

These are for the user's review. [bug-classes.md](bug-classes.md) is unchanged.

- **A helper that exits inside a parser, so the parser's own error is unreachable** (W250, W279): get_addr's exit(1)
  makes `Illegal "src_ip"` and `Illegal nat address range` dead, and ends a `-force` batch.
- **strtok-style splitting that merges empty fields and shifts positional fields** (W258, W261): `a::b` silently
  becomes `a:b`, so a field lands in the next slot.
- **A per-nest bound smaller than the message bound** (W293): addattr_nest(n, 1024, …) inside a 16384-byte message
  drops the nest header and leaves its children with a rewritten length.
- **An out-parameter written from an uninitialised local on an early return** (W294): get_size stores sz64 even when
  get_size64 failed before setting it, and the stack value reaches the kernel.
- **A word that ends one action's options and becomes the next action's kind** (W243, W264, W288, W303, W312): when
  index is parsed only before (or only inside) the loop, `… pipe index 5` sends an action of kind `index`.
