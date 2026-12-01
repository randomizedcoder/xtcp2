# iproute2 tc action writes: parsers that hand unknown words to the next action, a copy that sends the environment, and "0 means unset"

**Status (2026-11-30, increment 22, tasks 22C, 22W, 22B and 22L):**

- **Not submitted to netdev.** These are drafts for the user's review, recorded here only, like the other write-ups in
  this directory. No patch, no PR, no sign-off.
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
    - **No commit after v7.2.0:** m_action.c, the twelve m_*.c, tc_util.c, tc_core.c, tc.c, q_tbf.c and
      utils_math.c. Every lead in those files is open at HEAD.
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
  - It refuses increment 23's six kinds by name.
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
| W182 | m_action.c:792-798,855-857 | `flush action nosuch` prints `bad action nosuch`, rc 0 | ec-239 | confirmed | copies it |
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
- **W183:** `skip_sw skip_hw` are both sent; act_api.c:171-176's validity check fails with EINVAL and no extack (K69).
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
- **W167:** `ppsburst64 = tc_calc_xmittime(pps64, ppsburst64)` (m_police.c:251). tc_calc_xmittime returns an unsigned
  tick count, so 1000 packets at 1 pps overflows it, and the kernel reads back `pkts_burst 274`.
- **W169:** goto in the slash form is goto chain 0.
  - **Conform side:** `goto/pass` sends tcf_action GOTO_CHAIN, which a standalone action can't hold:
    `can't goto NULL proto/chain` (act_api.c:84-90).
  - **Exceed side:** `pass/goto` sends RESULT GOTO_CHAIN: `goto chain not allowed on fallback` (act_police.c:136-141).
  - **Other forms:** `foo/pass` returns -1 with no message of its own. `jump 1/pass` is `Invalid "jump count" (1/pass)`.
- **W170:** `p 2mbit` is peakrate, and `o` is `ok` (readback `action pass`).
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
- **W162:** ll_name_to_index falls back to `if%u` parsing, so `if3junk` is ifindex 3, which here is d0 (readback
  `Redirect to device d0`). A missing device prints `Cannot find device "nosuch"`, `bad action parsing`,
  `parse_action: bad value (7:mirred)!` and `Illegal "action"`.

## skbedit, vlan, csum: W171–W175

- **W171:** `id 010` is 8 (readback `push id 8`). `id 4095` reaches the kernel: ERANGE with no extack (K68).
- **W172:** ll_addr_a2n zero-fills a short MAC, takes a dotted quad as bytes, and stops at six groups.
  `zz:00:…` prints `"zz" is invalid lladdr.` then `argument "zz" is wrong: dst_mac is invalid`: both are cut at the
  first `:`.
  - **At HEAD** (5faf18f672c1, 2026-08-23, after v7.2.0): ll_addr_a2n parses with strtoul and no longer writes to
    arg. Eight groups and trailing garbage are refused, and both messages name the whole argument. A short MAC is still
    zero-filled and a dotted quad still taken as bytes, so ec-147 and ec-148 would still pass at HEAD, and ng-038's
    stderr would change.
  - **gotc:** `llAddrA2N` copies v7.2.0, the version the corpus was captured with.
- **W173:** with `index` first, csum's loop never sees an UPDATE word. The kernel stores flags 0, and tc prints them
  as `csum (?empty)`.
- **W174:**
  - `priority 10` is read as hex (`:10`), and `100000001` wraps to `:1`.
  - A second `mark` replaces the value but keeps the first mask (`6/0xff`).
  - `mark 010` is base 0, so 8.
- **W175:** each kind reads its control before `index`. A control after `index` is the next action, a gact. tc's
  request holds two actions, and gotc's matches it (ec-121, ec-137, ec-150, ec-163).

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
- **W190:** simple reads `index` and then stops; `drop` after it is a gact action.
- **W191:** a bare kind word hits NEXT_ARG first, so the user sees `Command line is not complete. Try option "help"`
  rather than the kind's explain text.
- **W192:** `nat ingress 10.0.0.0/33 1.1.1.1` prints `Illegal nat construct (ingress)` then nat's usage.
- **W193:** parse_nat_args ORs the egress flag into sel.flags and overwrites the addresses, so the second `nat`'s
  addresses are kept under the first's direction: readback `egress 11.0.0.0/8 3.0.0.0`.
- **W194:** NEW is read with get_addr, which drops `/16` silently.
- **W195:** get_addr_ipv4's inet_aton accepts `010` (octal) and `10.1`. get_prefix accepts `/0x10` and a dotted
  netmask.
- **W213:** with no sdata no DEF_DATA is sent, and act_simple.c:127-133 refuses with EINVAL, no extack.

## connmark, ctinfo, sample: W208–W212, W214, W215

- **W208:** the statemask's get_u32 fails, so the word is left for parse_action, which reads it as a kind.
- **W209:** cpmark 0 is "unset", so no CPMARK is sent. The kernel accepts a ctinfo with no mode at all (K76).
- **W210:** the loop that skips the kind word matches any word, so a stray word after the kind is eaten.
- **W211 and W212**
  - **W211:** the missing-count message is the first check.
  - **W212:** `index` short-circuits the checks, and the kernel refuses with extack
    `sample rate and group are required` (act_sample.c:83-87).
  - **Related:** `rate 0` is `invalid sample rate` (act_sample.c:94-97, ng-060).
- **W214:** tc's TcConnmark has its 2 bytes of tail padding zeroed, and gotc's encoder zeroes them too (ec-180–ec-183).
- **W215:** parse_action_control reports the bad chain index, then connmark's own fallback reports it again. gact's
  usage follows, rc 255.

## skbmod and mpls: W196–W207

- **W196:** `sscanf("%hhx:%hhx:…")` takes the first six fields and ignores what follows.
  - **A bare `0x`** (22R, PR #375 review): glibc's `%x` takes `0x` as a prefix and can't give the `x` back, so a group
    that is `0x` with no hex digit after it is no conversion. `skbmod set dmac 0x:2:3:4:5:6` is refused with
    `Invalid dst mac address`, rc 255, and vlan's `dst_mac 0x:…` (ll_addr_a2n's `%x`) with `"0x" is invalid lladdr.`
    `00x:` is 0, the second 0 being a digit. Checked against glibc 2.44 and host tc 7.2.0. gotc had read `0x` as 0
    and sent the request; it now refuses as tc does (TestScanfMac, TestLlAddrA2N).
- **W197:**
  - act_skbmod.c:152-155 replaces the whole flag set with SWAPMAC, so the dmac in `set dmac X swap mac` is dropped
    (readback `swap mac`).
  - `skbmod mac` alone is swap mac, because the kind loop eats words (W210).
- **W198 and W199**
  - **W198:** etype 0 sends the flag with no ETYPE attribute; the kernel refuses with EINVAL, no extack.
  - **W199:** the debug lines are printed on success too.
- **W200:** skbmod reads its index with `get_u32(&p.index, *argv, 0)` (m_skbmod.c:127), base 0, where the other
  eleven kinds pass base 10: `skbmod swap mac index 010` creates index 8 (ec-206). gotc copies it, and a mutant that
  reads it in base 10 is killed by that row.
- **W201:** mpls's missarg is exit(-1), so the rest of a `-force` batch never runs (ng-093). Compare nat's -1 return in
  ng-094, which carries on, rc 1.
- **W202:** `mpls help` (ng-076, rc 255) prints usage() from m_mpls.c:26-37. It lists pop, push, mac_push and modify,
  but not dec_ttl, which the parser takes (m_mpls.c:114), nor `index`. It shows push's label in brackets, though
  push without a label is a missarg exit (m_mpls.c:179; W201, ng-093). This is from reading the text against the
  parser: the row pins the text, not a wrong outcome. gotc prints the same usage.
- **W203 and W207:** the kernel refuses both, each with an extack (K74). `mac_push` with no label passes tc's check.
- **W204:**
  - `pop protocol 0` is tc's own refusal.
  - `push label 5 protocol 0` sends no PROTO, and the kernel defaults to mpls_uc.
- **W205 and W206:** `ind` is compared with strcmp, so it isn't `index`, and the action word is never found. `t` is
  matches()' prefix of `tc`.

## Batches: W185, W201

- **The rows:** ng-092 (police's invarg), ng-093 (mpls's missarg) and ng-094 (nat's -1 return), each under `-force`.
- **Outcome:** the first two end tc on line 1 (rc 255, line 2 never runs). The third prints `Command failed b.txt:1`
  and runs line 2 (rc 1).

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
| K69 | act_api.c:171-176,1452-1458; 280-281,1582-1584 | SKIP_SW with SKIP_HW is EINVAL with no extack; SKIP_SW alone on a standalone action is EINVAL with no extack when nothing took it into hardware | ng-077, ng-078 |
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
