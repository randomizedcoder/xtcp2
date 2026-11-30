# iproute2 tc qdisc and class writes: help that carries on, ingress that eats words, silent failures and copy-paste messages

**Status (2026-11-28, increments 17, 18 and 19):**

- **Filter and chain writes** (increment 20, W64–W122, K49–K55) are in
  [iproute2-tc-filter-write.md](iproute2-tc-filter-write.md).

- **Not submitted to netdev.** These are drafts for the user's review, recorded here only, like the other write-ups in
  this directory. No patch, no PR, no sign-off.
- **Scope:** the write paths of `tc qdisc` and `tc class` (`tc/tc_qdisc.c` tc_qdisc_modify, `tc/tc_class.c`
  tc_class_modify), the shared parsers they reach (`tc/m_estimator.c`, `tc/tc_stab.c`, `tc/tc_core.c`,
  `tc/tc_util.c`, `lib/utils.c`), and the parse_qopt/parse_copt of increment 9's kinds: pfifo, bfifo,
  pfifo_head_drop, prio, pfifo_fast, fq_codel, fq, htb, tbf, sfq, netem, ingress and clsact. Leads are **W1+**; kernel
  notes continue [iproute2-tc-aqm.md](iproute2-tc-aqm.md)'s K32–K43 at **K44**.
- **Source:**
  - Line numbers are iproute2 **v7.2.0**, the version the corpus was captured with. Kernel behaviour is from the
    corpus (kernel 7.3.1) and linux **v7.4-rc4**.
  - **"At HEAD"** means the GitHub mirror's `main` on 2026-11-27 (`35033e4713fe`), checked with
    `gh api repos/iproute2/iproute2/commits?path=...`. None of the files above has a commit since v7.2.0
    (2026-08-17) except `lib/utils.c`, whose one commit (`552d9842b1f4`) bounds resolve_address's cache and touches
    none of the code below. **Every finding is present at HEAD.**
- **How they were found:** in increment 17 ([gotc-status.md](../gotc-status.md), V037–V039).
  - The plan's bug-class sweep ([bug-classes.md](bug-classes.md)) listed W1–W9.
  - Porting the units (17P, V038) added W10–W14; porting the kind parsers (17W, V039) added W15–W25.
  - `gotc` (built with `gotc_write`) replays all 125 tcqwrite rows byte for byte, requests included, and 173 tdc
    writes of these kinds exactly. Every captured finding is reproduced by an independent implementation.
- **Corpus:** `pkg/xtcpnl/testdata/7_3_1/ws/tcqwrite/` (125 rows), kernel 7.3.1, tc 7.2.0. "ec-N" and "ng-N" below
  are its rows.
- **Reachability:**
  - **In the corpus:** W1, W2, W3, W4, W9, W22.
  - **Latent, with unit rows** in `internal/gotc/qwrite_test.go`, `units_test.go` and `qw_*_test.go`: W5, W6, W8,
    W10–W21, W23–W25.
  - **Kernel notes:** K44, K45.
  - **Dropped:** W7 (parse_estimator's argv step is right).

## Contents

- [Summary](#summary)
- [W1, W2, W3. The argument loop](#w1-w2-w3-the-argument-loop)
- [W4, W5, W8. Return codes and unreachable arms](#w4-w5-w8-return-codes-and-unreachable-arms)
- [W6. A class has a sixteenth of a qdisc's room](#w6-a-class-has-a-sixteenth-of-a-qdiscs-room)
- [W9. Percent rates on a device with no speed](#w9-percent-rates-on-a-device-with-no-speed)
- [W10–W14. Units and the size table](#w10w14-units-and-the-size-table)
- [W15–W25. Kind parsers](#w15w25-kind-parsers)
- [W7. Dropped](#w7-dropped)
- [K44, K45. Kernel notes](#k44-k45-kernel-notes)
- [Increment 18: W26–W41, the increment-15 kinds](#increment-18-w26w41-the-increment-15-kinds)
- [K46. Kernel note](#k46-kernel-note)
- [Increment 19: W42–W63, the increment-16 kinds](#increment-19-w42w63-the-increment-16-kinds)
- [K47, K48. Kernel notes](#k47-k48-kernel-notes)

## Summary

| lead | where (v7.2.0) | what | pinned by | gotc |
|---|---|---|---|---|
| W1 | tc_qdisc.c:134, tc_class.c:106 | `help` prints usage, then parsing goes on and the write is sent | ec-088, ec-099 | same |
| W2 | tc_qdisc.c:88-108 | `ingress`/`clsact` overwrite an earlier `handle` and break; later words go to the kind's parser | ec-079, ng-011 | same |
| W3 | tc_qdisc.c:75 | the duplicate check is on a non-zero handle: `handle 0: handle 1:` is accepted; a real duplicate names the word `handle` as the value | ec-089 | same |
| W4 | tc_qdisc.c:160, tc_class.c:124-128 | parser failures return 1, other failures -1 (255) | ng-004, ng-005, ng-019 | same |
| W5 | tc_class.c:133 | class "Garbage instead of arguments" has no newline, and the arm is unreachable (get_qdisc_kind never returns NULL) | unit | same |
| W6 | tc_class.c:56 | class buffer is 4096 vs TCA_BUF_MAX; addattr_l overflow prints and the truncated request is sent | unit | refused |
| W8 | tc_qdisc.c:162, q_fifo.c:91 | pfifo_fast has no parse_qopt: any option is "does not support option parsing", rc 255 | unit | same |
| W9 | tc_util.c:186-223, lib/utils.c:53-103 | a percent rate reads `/sys/class/net/DEV/speed`; a dummy's read fails, two messages and rc 1 | ng-013 | same |
| W10 | lib/utils.c:1643 | get_time has no range check: `5000s` is 705032704 | unit | same |
| W11 | tc_util.c get_rate64 | no overflow check: `inf` is 0, `nan` 9223372036854775808 | unit | same |
| W12 | tc_util.c strtod | strtod takes inf, nan and hex: `0x10bit` is `0x10b` then `it` | unit | same |
| W13 | tc_core.c:200 | `stab tsize 1` with mtu ≥ 2^31 never ends | unit | refused |
| W14 | tc_stab.c:92 | a stab of `mtu` or `tsize` alone fails with no message, rc 255 | unit | same |
| W15 | q_fq.c:197 | an `orphan_mask` error says `Illegal "initial_quantum"` | unit | same |
| W16 | q_fq.c:113,171 | percent `maxrate`/`defrate` go through 32-bit get_percent_rate | — | same |
| W17 | q_htb.c:239,249; q_tbf.c:216,229 | rate tables are built from the 32-bit-clamped rate beside RATE64 | ec-092 | same |
| W18 | q_htb.c:79-83 | `debug` stops silently at the first digit outside 0-3 | unit | same |
| W19 | q_tbf.c:69 | `"limit" and "/latency"`: a stray slash | unit | same |
| W20 | q_sfq.c:78,85 / 46,60 | `depth` errors say `Illegal "flows"`; `quantum` errors say `Illegal "limit"` | unit | same |
| W21 | q_sfq.c:164,176; tc_red.c | red with `avpkt 0` divides by zero (SIGFPE) | unit | refused |
| W22 | q_netem.c:402-414 | `duplicate P C` sets the correlation but does not mark it present, so it is never sent alone | ec-062 | same |
| W23 | q_netem.c:237 | a second `loss` prints `Illegal "duplicate loss argument\n"` with the newline inside the quotes | unit | same |
| W24 | q_netem.c:261-275 | `loss state P13` and `loss gemodel P` set 1-p through set_percent unchecked | unit | same |
| W25 | q_netem.c get_distribution | an empty or comment-only `.dist` file fails with no message | unit | same |

## W1, W2, W3. The argument loop

- **W1.** `else if (matches(*argv, "help") == 0) { usage(); }` has no return: usage goes to stderr and the loop goes
  on, so `tc qdisc add dev d0 root handle 1: help pfifo` (ec-088) prints the usage and adds the pfifo, rc 0. Same in
  tc_class.c:106 (ec-099).
- **W2.** `ingress` and `clsact` set `tcm_handle = TC_H_MAKE(TC_H_INGRESS, 0)` over any earlier `handle`, then
  `NEXT_ARG_FWD(); break;`. `handle 5: ingress` sends handle ffff: (ec-079), and `qdisc add ingress dev d0` hands
  `dev d0` to ingress_parse_opt: `What is "dev"?`, rc 1 (ng-011). Ingress's own parser skips `handle X` pairs
  unchecked.
- **W3.** `if (req.t.tcm_handle) duparg("handle", *argv);` runs before NEXT_ARG, so a zero first handle is not seen
  (ec-089: `handle 0: handle 1:` sends 1:), and a real duplicate prints `"handle" is the second value`, naming the
  keyword, not the value. The class `classid` check is after NEXT_ARG and names the value.

## W4, W5, W8. Return codes and unreachable arms

- **W4.** A kind parser failure is `return 1` (tc_qdisc.c:160); "classless" is `return 1` too; every other failure
  is -1, exit 255. It matters in `-batch` only for the exit status (ng-019).
- **W5.** get_qdisc_kind (tc.c:104) never returns NULL for a name: an unknown kind gets a calloc'd util with
  parse_noqopt. So the `else` arms with "Garbage instead of arguments" are unreachable, and the class one also lacks
  its newline.
- **W8.** pfifo_fast_qdisc_util (q_fifo.c:91) has only a printer, so `qdisc add ... pfifo_fast limit 5` is
  `qdisc 'pfifo_fast' does not support option parsing`, rc 255, while every other kind's bad option is rc 1.

## W6. A class has a sixteenth of a qdisc's room

tc_class_modify's request has `char buf[4096]`; tc_qdisc_modify's has TCA_BUF_MAX (64 KiB). An attribute that does
not fit makes addattr_l print `addattr_l ERROR: message exceeded bound of N` and return -1, which most parsers ignore;
the truncated request is then sent. gotc's builder refuses such a request instead.

## W9. Percent rates on a device with no speed

`htb rate 10%` on a dummy (ng-013): read_prop opens `/sys/class/net/d0/speed`, fgets fails (the kernel returns
EINVAL), and tc prints `property "speed" ... is currently unknown` then `Failed to parse ...`, then htb's own
`Illegal "rate"` and its usage, rc 1. Nothing says that the device simply has no speed.

## W10–W14. Units and the size table

Found porting tc_util.c and tc_core.c (V038), every value checked against tc's C built with gcc:

- **W10.** get_time multiplies and truncates to 32 bits with no check: `5000s` is 705032704 µs, `4294.967296s` is 0.
- **W11.** get_rate64 converts the double with no range check: `inf` gives 0 and `nan` gives 2^63.
- **W12.** strtod accepts `inf`, `nan(...)` and hex floats, so `0x10bit` parses as 0x10b followed by the suffix `it`.
- **W13.** tc_calc_size_table's `while ((s->mtu >> s->cell_log) > s->tsize - 1) s->cell_log++;`: with tsize 1 the
  bound is 0; cell_log is `__u8` and the shift count wraps mod 32, so mtu ≥ 2^31 never reaches 0 and tc spins.
- **W14.** parse_size_table returns -1 with no message when check_size_table_opts is false (only `mtu`/`tsize`
  given), and tc_qdisc_modify returns -1 silently.

## W15–W25. Kind parsers

Found porting the parse_qopts (V039):

- **W15.** q_fq.c:197, the `orphan_mask` arm, prints `Illegal "initial_quantum"`: a copy of the arm above.
- **W16.** fq's percent `maxrate`/`defrate` use get_percent_rate (32-bit), so 100% of a 400G link is refused although
  TCA_FQ_FLOW_MAX_RATE is a u32 of bytes/s anyway; the limit is real, the message is get_rate's.
- **W17.** htb (q_htb.c:239,249) and tbf (q_tbf.c:216,229) call tc_calc_rtable with the rate already clamped to
  2^32-1 while sending the real rate in TCA_*_RATE64 (ec-092, 40gbit). The kernel uses RATE64, so the table is
  wrong but unused.
- **W18.** htb `debug` reads up to 16 digits and stops quietly at the first outside 0-3; `opt.debug` is sent.
- **W19.** q_tbf.c:69: `tbf: specifying both "limit" and "/latency" is not allowed`, a stray slash.
- **W20.** q_sfq.c: the `depth` arm's errors print `Illegal "flows"` (78, 85), the `quantum` arm's `Illegal "limit"`.
- **W21.** sfq's red: `burst = (2 * qth_min + qth_max) / (3 * avpkt)` (164) and tc_red_eval_ewma divide by avpkt with
  no check, so `avpkt 0` is SIGFPE. gotc refuses rather than panic.
- **W22.** netem's duplicate arm (q_netem.c:402-414) reads an optional correlation into `cor.dup_corr` but, unlike
  delay, loss, reorder and corrupt (227, 255, 375, 390), does not `++present[TCA_NETEM_CORR]`; TCA_NETEM_CORR
  (582) is sent only when another correlation is. ec-062 shows the bytes.
- **W23.** q_netem.c:237: `explain1("duplicate loss argument\n")` puts a newline inside the quotes of
  `Illegal "%s"`.
- **W24.** `loss state P13` sets p31 = 1 - p13 and `loss gemodel P` sets r = 1 - p through set_percent with no range
  check.
- **W25.** get_distribution returns an error for a table with no numbers but prints nothing.

## W7. Dropped

parse_estimator's two NEXT_ARGs leave argv on the time constant and tc_qdisc_modify's `argc--; argv++` steps past
it; `est_help` prints and does not exit, after which invarg fails the word. Correct.

## K44, K45. Kernel notes

- **K44.** Each verb's errno, as the corpus captured them: add on an existing qdisc is `Exclusivity flag on, cannot
  modify.` (ng-001); change of a missing qdisc `Qdisc not found. To create specify NLM_F_CREATE flag.` (ng-002);
  delete of root without a handle `Cannot delete qdisc with handle of zero.` (ng-003); an unknown kind `Specified
  qdisc kind is unknown.` (ng-007); htb and sfq refuse change, replace and link alike with EINVAL `Change operation
  not supported by specified qdisc.` (ng-020–025); htb offload on a dummy is ENOTSUP `hw-tc-offload ethtool feature
  flag must be on.` (ng-014).
- **K45.** Extack comes back in the ack and tc prints it as `Error: ...` in place of `RTNETLINK answers`; a warning
  on success is printed too (ec-092: `Warning: sch_htb: quantum of class 10010 is big.`), rc 0.

## Increment 18: W26–W41, the increment-15 kinds

**Scope:** parse_qopt of drr, qfq, hfsc, ets, mqprio, taprio, multiq, cbs and etf, and parse_copt of drr, qfq, hfsc
and ets (tc/q_*.c at v7.2.0, with tc_util.c get_clockid). **At HEAD:** the GitHub mirror's `main` is still
`35033e4713fe` (2026-11-27), and none of these files has a commit since v7.2.0. The latest are q_hfsc.c
`3ebe6ec196b6` (JSON output), q_qfq.c `935b2aea0641` and q_multiq.c `4ac8d234f736` (all 2026-03-07), and
tc_core.c `6c1113633fde` (2025-12-07). **Every finding is present at HEAD.** **Corpus:**
`pkg/xtcpnl/testdata/7_3_1/ws/tcswrite/` (114 rows, V042). "ec-N" and "ng-N" in this section are its rows.
**Reproduced** by gotc's port (V044), which replays all 114 rows byte for byte. **Checked** on the host's tc 7.2.0
(kernel 7.3.3, unprivileged netns) for the crash leads: W38 dies with SIGFPE, rc 136, in both its forms; W26, W28
and W29 get past tc's parse and are refused by the kernel.

| lead | where (v7.2.0) | what | pinned by | gotc |
|---|---|---|---|---|
| W26 | q_ets.c:121 | `quanta[nquanta++]` has no bound: a 17th quantum is written past `quanta[16]`, and tc sends what the stack then holds (the kernel says `Invalid number of bands`) | tdc 65b6, unit | refused |
| W27 | q_ets.c:126,156 | a priomap band is a u32 stored in a `__u8` before the bound check: `priomap 256` is sent as band 0 | ec-066 | same |
| W28 | q_mqprio.c:118-127,226 | a repeated `fp` restarts idx but keeps summing `num_fp_entries`; past 16, add_tc_entries reads `fp[16..]` off the stack | unit | refused |
| W29 | q_taprio.c:212-235,93 | the same for taprio's `fp` and `max-sdu` | unit | refused |
| W30 | q_mqprio.c:99,209 | a repeated `queues` sums `cnt_off_pairs`: `queues 4@0 4@4 queues 4@0 4@4` with num_tc 2 fails `pair count 4 can not be higher than given num_tc 2` | ng-020 | same |
| W31 | q_mqprio.c:138,152 | `mode` and `shaper` are taken only after a nonzero `hw` (default 1), so `hw 0 mode channel` is invarg's `unknown argument` (rc 255) and `mode channel hw 0` is sent | ng-018, ng-019 | same |
| W32 | q_mqprio.c:171,186 | too few `min_rate`/`max_rate` values are an error only when no word follows | ng-022, ng-023 | same |
| W33 | q_mqprio.c:204 | an unknown word exits 255 through invarg, where every other error returns 1 | ng-016 (vs ng-017) | same |
| W34 | q_taprio.c:271-296 | a bad `base-time`, `cycle-time` or `cycle-time-extension` is `PREV_ARG; break`: no message, the rest of argv unread, the request sent (the kernel says `There should be at least one entry`) | ng-025, ng-026 | same |
| W35 | q_taprio.c:314-337 | a bad `flags` or `txtime-delay` returns -1 with no message; an unknown word prints a bare `Unknown argument` | ng-027, ng-028 | same |
| W36 | q_taprio.c:349 | with num_tc unset, `map` and `queues` are parsed and then dropped (the priomap goes only when num_tc > 0); the kernel says `'mqprio' configuration is necessary` | ng-029 | same |
| W37 | q_taprio.c:245-267 | sched entries are calloc'd and never freed, a leak per command under `-batch` | — | n/a |
| W38 | q_hfsc.c:396 | a convex curve at rate 0 (`rt rate 0`, `rt umax 0 dmax 10ms rate 0`) divides by zero: SIGFPE | unit, host | refused |
| W39 | q_hfsc.c:396 | `umax * TIME_UNITS_PER_SEC` is unsigned 32-bit: `umax 5000` wraps, giving the wrong convex d | ec-072 | same |
| W40 | q_hfsc.c:387 | the concave m1 is a double put into a u32 with no range check: `umax 100000 dmax 1us` is 10^11, sent as 1215752192 | ec-073 | same |
| W41 | q_hfsc.c:150-179, 299 | rt/ls/sc/ul have no duplicate check (the last wins; `rt ... sc ...` is accepted); a bad `m1` prints `Illegal "m1"`, then sc2 retries the same words, then `Illegal "rt"` | ec-074, ng-007 | same |

Earlier leads that recur here: W3's nonzero duplicate check in ets `bands` (ec-067), hfsc `default` (ec-068), cbs
(ec-069), etf `delta` (ec-070) and taprio `cycle-time` (ec-071); W16's 32-bit rates in hfsc (`m2 40gbit`, ng-008);
W9's percent rate on a dummy (`ls m2 10%`, ng-009).

**Notes:**

- **W26.** tc survives the write on the host because `quanta[16]` lands in other locals. What is sent depends on
  the compiler's stack layout. gotc refuses the 17th quantum by name, and the tdc row stays in `tdcWriteKnown`.
- **W28, W29.** add_tc_entries runs `tc < num_fp_entries` (or the max of both counts) with the arrays sized 16. Up
  to 16 in total, a repeat overwrites from index 0 and the count is the sum: `fp E fp P` sends two entries, P then
  0.
- **W31.** The word order matters because `hw` is parsed in place. The check is on the value parsed so far, not on
  the final one.
- **W34.** Unlike `flags` and `txtime-delay` (W35), which return -1, the three time words fall out of the loop, so
  `base-time zz sched-entry ...` sends a schedule with no entries.
- **W39.** The correct d for ec-072 is 100000 - 5000*10^6/12500000 = 99600 us. tc computes (5000*10^6 mod 2^32)
  / 12500000 = 56, and sends 99944.

## K46. Kernel note

- **K46.** A qdisc kind with no `change` op fails `qdisc change`/`replace` only when the request carries
  TCA_OPTIONS (sch_api.c qdisc_change). drr and qfq have no qdisc change op and send no options, so their change
  and replace succeed (ec-002/003, ec-006/007). mqprio and etf have none either but always send options, and get
  EINVAL `Change operation not supported by specified qdisc.` (ng-036..039, as K31). multiq's succeed for another
  reason: it has a change op, `multiq_tune` (sch_multiq.c:394 at v7.4-rc4) (ec-010/011).

## Increment 19: W42–W63, the increment-16 kinds

**Scope:** parse_qopt of red, gred, choke, sfb, codel, pie, fq_pie, hhf, cake, cake_mq, dualpi2, plug and skbprio
(tc/q_*.c and tc/tc_red.c at v7.2.0). None has a parse_copt. **At HEAD:** the GitHub mirror's `main` is still
`35033e4713fe` (2026-11-27), and none of these files has a commit since v7.2.0. The latest are q_cake.c
`24236c0eb5dd` (2026-01-15), q_gred.c `68ba2bc6e2d0` (2025-09-07), q_dualpi2.c `0ad8fef32236` (2025-08-08),
tc_red.c `b3a091d10004` (2023-01-14), and `8576afbb893b` (2024-03-12) for the other nine. **Every finding is present
at HEAD.** **Corpus:** `pkg/xtcpnl/testdata/7_3_1/ws/tcawrite/` (160 rows, V046). "ec-N" and "ng-N" in this section
are its rows. **Reproduced** by gotc's port (V048), which replays all 160 rows byte for byte. Every expected outcome
was first checked twice on the host's tc 7.2.0. No lead crashes tc or overruns memory, so gotc refuses none.

| lead | where (v7.2.0) | what | pinned by | gotc |
|---|---|---|---|---|
| W42 | q_gred.c:195-199 | `prio` is strtol'd with no check into a `__u8`: `prio 300` is sent as 44, `prio abc` as 0, rc 0 | ec-104, unit | same |
| W43 | q_red.c:174, q_gred.c:267, q_choke.c:159 | `max_P = probability * pow(2, 32)` into a u32: `probability 1` is 2^32, which x86 sends as MAX_P 0 | ec-105, ec-106 | same |
| W44 | q_choke.c:131,140 | the evals get `qth_min*avpkt` and `qth_max*avpkt` in 32 bits: large values wrap into a wrong Wlog/Plog, or a bogus `Burst ... too large` and `failed to calculate probability` | ng-011 | same |
| W45 | q_gred.c:65-77 | `vqs`/`default` are taken in order with no cross-check: `setup vqs 4 default 3 vqs 2` sends DPs 2 with def_DP 3 (K47) | ng-001 | same |
| W46 | q_gred.c:142-147 | `ecn`/`harddrop` (and any per-DP word) before `setup` don't count toward setup's `ok`: `ecn setup ...` drops the ecn silently; `limit 1k setup ...` is `Illegal "setup"` | ec-107, ng-002 | same |
| W47 | q_cake.c:131-139 | `rtt 0` makes interval 0, which is never sent, while `target = interval/20` is forced to 1: RTT absent, TARGET 1 | ec-108, ec-109 | same |
| W48 | q_cake.c:117-130 | `bandwidth` sets autorate 0 and `autorate-ingress` sets 1, so the later word wins: `autorate-ingress bandwidth 10Mbit` sends AUTORATE 0, the reverse 1 | ec-110, ec-111, ec-112 | same |
| W49 | q_cake.c:192-296 | each framing keyword adds to `overhead` (`ether-vlan ether-vlan` is 8) with no cap, while `overhead N` replaces the total and is capped at 256; `raw` stays set under a later framing | ec-113..116 | same |
| W50 | q_cake.c:140-145 | a second preset is `duparg`, exit 255 (every other cake error is 1); `rtt` and a preset override each other silently | ng-005, ec-117 | same |
| W51 | q_cake.c:375-387 | `mpu`, `memlimit` and `fwmark` are sent only when nonzero: `ethernet mpu 0` keeps ethernet's mpu 84, and 0 can't be set | ec-118, ec-119 | same |
| W52 | q_dualpi2.c:128-135 | `alpha nan` passes get_float_min_max's `< 0 \|\| > ALPHA_BETA_MAX` (both comparisons false) and `(uint32_t)(nan * 256)` is sent as 0, which the kernel refuses (K48); `alpha inf` is caught | ng-010, ng-014 | same |
| W53 | q_dualpi2.c:296-297 | `rtt_max = rtt_typ * 6` in 32 bits: `typical_rtt 2147.483648s` makes max_rtt 0, reported as `max_rtt=0us is too low and cause beta to overflow!` | ng-009 | same |
| W54 | q_dualpi2.c:220-233,358 | a bare `step_thresh 10` is a time (µs), `10p` packets; `step_thresh 0` is not sent; errno isn't reset before the packets strtoul | ec-120..122 | same |
| W55 | q_dualpi2.c:140-147,253-259 | `classic_protection %` parses an empty number as 0 and is accepted | ec-123 | same |
| W56 | q_red.c:148, q_gred.c:237 | the default burst divides by `3*avpkt` in 32 bits: avpkt 1431655766 wraps to 2, giving a huge burst and `failed to calculate EWMA constant` | ng-012 | same |
| W57 | q_red.c:143-146 | red checks neither `limit < max` nor `min < max` (choke does, ng-016): `limit 10000 max 90000` and `min 90000 max 90000` are sent | ec-124, ec-125 | same |
| W58 | q_choke.c:82 | `avpkt 0` is accepted; the EWMA eval then divides 0 by 0: `failed to calculate EWMA constant` | ng-015 | same |
| W59 | q_sfb.c:112-126 | `bin_size*5+1` and `max*4+3` are 32-bit (`target 1000000000` sends max 176258176); `help` is not a keyword, so it's `What is "help"?` | ec-126, ng-021 | same |
| W60 | q_plug.c:32-48 | the last action wins and `limit` stays in the struct: `limit 100 block` sends TCQ_PLUG_BUFFER with limit 100 | ec-128 | same |
| W62 | q_cake.c:304,316 | the overhead and mpu range messages end in a literal `\n` (backslash, n) and no newline | ng-006, ng-007 | same |
| W63 | q_cake.c:301,313 | strtol's long is stored in an int before the range check: `overhead 4294967296` is accepted as 0; an empty `overhead ""` is accepted as 0 too (strtol consumes nothing and `*p` is the terminator) | ec-127, unit | same |

Earlier leads that recur here: W10's unchecked get_time (`codel target 5000s` sends 705 s, ec-131); W16/W17's
32-bit rates in red, gred and choke (`bandwidth 40gbit` is `Illegal "bandwidth"`, ng-019); W9's percent rate on a
dummy (ng-020). "Zero means unset" recurs in red/choke's defaults and in codel, pie, fq_pie and hhf, where a 0 is
not sent (ec-129, ec-130); it is W51's class.

**Notes:**

- **W43.** C's double-to-u32 conversion of 2^32 is undefined; x86-64's cvttsd2si into 64 bits then truncation gives
  0, which the kernel takes as "compute max_P from Plog". gotc goes through `cDoubleToU32`, as for W40.
- **W45.** The kernel answers `default virtual queue above virtual queue count` (K47), so the bad request is caught,
  but tc's own `vqs` check (`DPs > MAX_DPs`) runs on whichever `vqs` came last.
- **W49.** `ethernet overhead 10` sends 10 and `overhead 10 ethernet` sends 48 (ec-114, ec-115): the order decides.
- **W63.** On LP64, `strtol` returns a long and `overhead` is an int, so 2^32 truncates to 0 before the `-64..256`
  check. The same is true of `mpu`.
- **W61** (dropped). The sweep suspected that red's stab table could wrap; tc_red_eval_idle_damping's xmit time is
  at least one tick, so the entries stay in range.

**Bug classes** (for [bug-classes.md](bug-classes.md), left to the user): a zero that means unset, so 0 can't be
sent (W51, W54, and the defaults above); an accumulating keyword whose cap only the explicit form checks (W49);
NaN passing a range check because both comparisons are false (W52, and sfb's get_prob); a long narrowed to an int
before its range check (W63).

## K47, K48. Kernel notes

- **K47.** sch_gred refuses a def_DP at or above DPs (`default virtual queue above virtual queue count`, ng-001),
  and a per-DP configuration on a gred that has had no `setup` (`virtual queue configuration can't be specified at
  initialization time`, ng-003). Both are EINVAL with an extack, rc 2.
- **K48.** sch_dualpi2's policy gives ALPHA and BETA the range 1..ALPHA_BETA_MAX (sch_dualpi2.c:764-777 at
  v7.4-rc4), so W52's NaN, sent as 0, is refused with `integer out of range` (ERANGE, ng-010). So is any alpha or
  beta under 1/256: tc warns that it `will be rounded to zero` and sends the 0 anyway.
