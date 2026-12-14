# Sibling check, 2026-11-28

Why: Stephen widened our cast patch (3 v2 2/2) because the same pattern was
elsewhere in the tree. Every drafted patch was then checked against
`origin/main` `35033e47` for the same bug at other sites. Each folder's README
has a `## Sibling check` section with the pattern, the search and the verdicts.
This file is the roll-up: what was widened, and the new follow-up findings
(not drafted unless stated).

## Held series

- **tc series** (`series-1-tc-small-fixes/`): see its README.
- **Kernel** (`../kernel-postings/1-cls-matchall-notify/`): `cls_cgroup` has the
  same bug as matchall; now three patches.

## tc-monitor (11 patches)

Widened: MO01 (+1 site, `chain_usage()` in `tc/tc_filter.c`; new subject
`tc: balance the brackets in the monitor and chain usage`, +2/-2).
None: MO08, MO09, MO10a, MO12, MO13.

Follow-ups:
- `lib/libnetlink.c:1319` `rtnl_from_file()`: same 16384-byte buffer as MO05; with MO05 applied rtmon can record an event the replay rejects. **Send with MO05 or right after.** (ran)
- `ip/xfrm_monitor.c:264`: stamp printed before the type switch (MO02). (ran)
- `ip/xfrm_monitor.c:314`: `%08d` length (MO03). (ran)
- `ip/ipmonitor.c:267`, `bridge/monitor.c:36`: stale link names (MO10). (ran) `ip/ipmptcp.c:570`, `ip/ipxfrm.c:479`, `:886`: same, by reading.
- `ip/ipmonitor.c:319`, `ip/xfrm_monitor.c:391`, `bridge/monitor.c:139`: `exit(-1)` on failed `fopen()` ends a `-force` batch (MO16). (ran)
- Unbalanced usage brackets (MO01), by reading: `ip/iprule.c:51`, `ip/xfrm_policy.c:43`, `genl/genl.c:98`, `misc/lnstat.c:74`.
- Cannot tell: `lib/mnl_utils.c:125`, `rdma/stat.c:738` fixed receive buffers.
- Build note: `rtmon` is not relinked when only `libnetlink.a` changes.

## tc-write (10 patches; W01, W11, W21, W22 are in the held series)

Widened: W03 (+1, `tc_class.c:431`; `tc: name the value in the duplicate handle
and parent errors`), W10 (+2 functions; `lib: reject a time that does not fit
the result type`, +9; now 2/2 of `series-2-lib-overflow/`), W15 (+3 sites;
`tc: name the right option in four error messages`). **W20 is now contained in
W15: send one, not both.** None: W13, W14, W18, W19, W23, W25.

Follow-ups:
- Duplicate-argument message names the keyword, not the value, at 22 sites in ip (`ipaddress.c`, `ipnetns.c`, `xfrm_policy.c`, `xfrm_state.c`); three ran.
- `ip/iproute.c:1335-1341`: `rtt` x8 and `rttvar` x4 wrap after the parse (ran).
- `tc/q_taprio.c:314`, `:325`: `flags x`, `txtime-delay x` fail with no message (ran).
- Trailing text accepted: `q_red.c:94`, `q_sfq.c:129`, `f_u32.c:459` (ran); `q_gred.c:190`, `q_choke.c:90`, `m_ife.c:122`, `m_skbmod.c:85`, `em_u32.c:84`, `em_canid.c:58` (by reading).
- UBSan-only signed shifts: `tc_core.c:135`, `:164`, `tc_util.c:279`.
- `ip/iplink_ipoib.c:36` missing space; `misc/arpd.c:614` unchecked `strtod()`.
- Tree-wide, not widened: `invarg("...\n")` double newline (258 sites: ip 241, bridge 11, tc 6); parsers that fail silently (232 script hits, 164 unread).

## tc-aqm (18 patches)

Widened: Q74 (+2 sites, fq_codel and cake; `tc: do not negate a signed
drop_next`, 3 files, +3/-3). **Q76 no longer applies on top of the widened Q74**
(each applies alone). None: Q73, Q75, Q76, Q78, Q82, Q89. Search scripts:
`tc-aqm/tools/sibling/`.

Follow-ups:
- **`ip/link_vti.c:104`, `ip/link_vti6.c:106`: IFLA_VTI_LINK (u32) read with `rta_getattr_u8`. Ran: `ip link change vti1 type vti ikey 5` rebinds a vti on ifindex 300 to ifindex 44. Silent wrong install, no write-up yet.**
- Width mismatches, right on little-endian, by reading: `ip/ipmacsec.c:1051`, `misc/ss.c:2961`.
- `tc/q_htb.c:330-333` `-r` glues `cburst 1600bbuffer`; `:322,325` `-d` prints `1600b/1mpu` (ran).
- `tc/q_gred.c:372-469`: literal `\n`, so `-oneline` does not hold (ran).
- `tc/q_cake.c:586-611, 770-816`: per-tin attributes with no length check; a fix must sit on top of Q78.
- `tc/f_flower.c:2724-2793` (vxlan, erspan, gtp, pfcp options), `tc/em_ipt.c:181-190`: `tb[]` read with no NULL test (by reading).
- `ip/iplink_amt.c:142`, `tipc/nametable.c:64`: attribute value indexes a small name table unchecked (by reading).
- `ip/iproute_lwtunnel.c:617-626` geneve option walk (P12, no draft); `ip/ipnexthop.c:464, 488` diagnostic on stdout.
- Tree-wide, not widened: `rta_getattr_uN()` with no length check (842 of 974 reads, script); `tb[X]` with no NULL test (245 heuristic hits); literal `\n` in tc printers (43); type compared without masking `NLA_F_NESTED`.

## tc-flower (10 patches)

Widened: FL10 (+4 printers: vxlan, erspan, gtp, pfcp; `tc: flower: check the
enc_opts attributes before printing them`, +23/-4, five `Fixes:` tags, Cc adds
Michal Swiatkowski; nine new crafted cases SEGV on stock; still depends on
FL11). FL22: code unchanged, message now also names `tc chain get block`.
None: FL01, FL02, FL04, FL08, FL11, FL12, FL13, FL14. Order that applies as a
set: FL11, FL10, FL01, FL02. Open choice: FL10 as one patch or split per printer.

Follow-ups (other tools, all by reading):
- `ip/iproute_lwtunnel.c:618-678`: geneve, vxlan, erspan option reads unchecked (P12, no draft).
- u64 through `print_uint`: `devlink/devlink.c:8814`, `:3181` (new); `:9089-9098` and `rdma/utils.c:850,867` (already written up).
- `rdma/res.c:226`: u64 to `print_hex` (not in the write-ups).

## tc-action AC40-AC70 (19 patches)

Widened: AC70 (+skbmod; `tc: ife, skbmod: do not report the parsed arguments on
stderr`, 2 files, +0/-9, second `Fixes:`). None or cross-reference only: the
other 18.

Follow-ups:
- **PARMS cast with no length check in five more action printers** (`m_bpf.c:171`, `m_ct.c:508`, `m_gate.c:467`, `m_ife.c:235`, `m_tunnel_key.c:706`), in no drafted patch; an 8-byte PARMS prints garbage on stock (ran). Belongs with AC21 ("nine printers"). Tested diff, +10/-5: `tc-action/tools/sib-parms-five.diff`. `m_gact.c:179` is the same (L28, not drafted).
- `ip/iproute_lwtunnel.c:617-678`: geneve walk and vxlan/erspan NULL reads; SEGV on stock ASan with crafted records (ran, `tc-action/tools/sib-lwt.py`). Same as P12, AC46/AC47, FL10.
- `ip/iproute_lwtunnel.c:129`: seg6 `hmac 0xabcd` reads back as `hmac ABCD` in text since `90c5c969f0b9` (ran); JSON still `0xabcd`. New.
- `ip/ipioam6.c:91-92, 121-122` and `ip/ipseg6.c:61-71`: attribute payload copied into fixed stack buffers with no bound (by reading). New; worth a proper look (possible stack overflow on a crafted reply).
- `tc/m_action.c:486`: flush line is a bare `fprintf` under `-j`. `tc/em_ipt.c:181-190`: no presence test. `tc/f_u32.c:1256, 1336`: `nkeys` walk (L5).
- Decide together: AC68 goes ahead while AC35 and AC44 hold the same double-space fix back.
- Tree-wide, not widened: literal `\n` in `print_*()` formats (130 lines); `%#x` printing 0 as `0` (72 lines); presence-test scan outside tc (81 hits).

## tc-action AC03-AC39 (19 patches)

Widened (5):
- AC21: +6 printers (gact PARMS and PROB, tunnel_key, ife, ct, gate, bpf); `tc: actions: check the parameter length before printing`, 15 files, +34/-17; ran with crafted records. **This covers the five printers listed as a follow-up in the AC40-AC70 section above; `tools/sib-parms-five.diff` is superseded.** With AC17 (mirred, skbedit) and AC40 (pedit) every action is covered.
- AC04: +1 (flush line); `tc: actions: keep the echo headings out of JSON output`, +6/-5. A JSON flush is now `{}`.
- AC08: +1 (`Dump terminated` return, same function; by reading), +2/-2.
- AC10: +4 sites (`m_pedit.c`, `m_ct.c` x2, `m_ematch.c`); `tc: initialise the buffers that strncpy() fills`, 4 files, +6/-6; by reading only.
- AC37: +2 (simple, skbmod); `tc: police, simple, skbmod: print the kind in brief text output`, +9/-3.
Tree-wide, not widened: AC38 (`addattr` return ignored at 1196 of 1449 calls).

New conflicts between drafts (each still applies alone): AC04 with AC03, AC05,
AC11 and MO09; AC21 with AC27 and AC58; AC37 with AC22.

Follow-ups:
- `tc/m_action.c:555, 584`: `-j -echo actions add|del|flush` prints invalid JSON (`[{{"total acts":0},...`); needs a decision on the shape (ran).
- `ip/iplink_netkit.c:51`: static `seen_mode`/`seen_peer`, so the second netkit line of an `ip -batch` file fails with `duplicate "mode"` (ran with `-force`). New.
- `tc/tc_util.c:790, 799`: `\n` before the rate-estimator line breaks `-oneline` (ran).
- 18 action printers: `struct tcf_t` cast with no length check; also `m_action.c:161, 414, 553` (by reading).
- `ip/ipioam6.c:69, 73`: zero prints without `0x` (ran). `ip/ipaddress.c:1139-1147`: `new-netns` etc. text only, no JSON.
- `ip/iproute.c:846, 869`: `strncpy` into an uninitialised buffer, 63-byte names only (by reading).

## Numbered postings 2-20 (21 patches; 2, 2b, 3 v2 1/2 and 4 are sent: search only)

Widened: posting 12 (+3: `print_srh()` for seg6 and seg6local, its HMAC TLV
offset, the 4-byte `mode` read; `iproute_lwtunnel: check the srh length before
printing`, +19/-3, two more `Fixes:`; crafted messages give ASan overflows on
stock, and the HMAC case SEGVs on the plain build). Sent postings: 2 and 3 v2
1/2 have no siblings; 2b and 4 have follow-ups only. None: 5, 8-11, 13-16, 18, 19.
Posting 7 needs `git am -3` on top of 3 v2 (context has the removed cast);
regenerate once Stephen's widened cast patch is on `main`. Scripts: `sibling-tools/`.

Follow-ups (all new):
- **`ip/iproute.c:806-812`: `ip route flush` writes past `flushb` on the stack when a route with about 225 nexthops is not the first in the round (ran: stock ASan, WRITE of size 3648; `sibling-tools/bigroute2.sh`).** Same lines in `ip/ipaddress.c:1571` and `ip/ipneigh.c:372` (by reading; messages too small today). Sibling of postings 7/7b.
- `tc/tc_qdisc.c:71` and 9 more `strncpy(d, *argv, sizeof(d)-1)` sites: an over-long device name is cut and the command acts on the shorter name (`dev dummy0123456789xyz` configures `dummy0123456789`, rc 0; ran).
- `tc/m_ct.c:41`: an IPv6 NAT range over 63 characters is cut and installs a wrong end address (ran).
- `tc/m_ematch.c:549`, `tc/em_u32.c:84`: ematch numbers accept trailing junk (ran).
- `tc/m_action.c:306-316`: `no_percpu hw_stats immediate`, the documented order, is rejected (ran). Sibling of 2b.
- Unknown trailing words ignored, rc 0: `ip/iplink_gtp.c:44`, `ip/ipaddrlabel.c:150`, `bridge/mdb.c:448`, `bridge/vlan.c:1116`, `:1233` (ran). Siblings of 4.
- `ip/iplink_hsr.c:64-71`: `get_u8()` return code tested where the value was meant (ran). Sibling of 17.
- `ip/ipseg6.c:71`, `ip/ipioam6.c:92, 122`: payload copied into fixed arrays with no bound (by reading; second report of these).
- `misc/lnstat.c:275, 320`, `genl/ctrl.c:385` (by reading).

## tc-sched (19 folders, 20 patches)

Widened (4):
- Q40: +1 (`level`, same commit); `tc: hfsc: drop the extra spaces before "default" and "level"`, +2/-2.
- Q42: +1 (`q_htb.c:378`); `tc: hfsc, htb: do not end the class stats with a blank line`, +0/-2. The htb half changes a long-standing layout: needs discussion.
- Q55: +4 (netem limit; htb prio, quantum, r2q); `tc: print u32 qdisc options as unsigned`, 3 files, +7/-7. Changes JSON for values above 2^31; size now S.
- Q62: +1 (`q_fq.c:421` weights, crafted only); `tc: etf, fq: print signed values with print_int`, +2/-2, second `Fixes:`, Cc Eric Dumazet.
**Q41 and Q42 no longer apply on top of Q40** (each applies alone): send the three hfsc patches as a series. Q37 and Q38 are siblings of each other and could be squashed.

Follow-ups:
- `tc/q_htb.c:333`: bare `fprintf` makes `tc -j -r class show` invalid JSON (ran; Q12, not drafted).
- `tc/tc_class.c:374-378`: `\n` after xstats even when nothing was printed (ran). `tc/q_netem.c:776, 862-868`: double spaces (ran).
- dcb `show ... help` or an unknown word returns with the JSON object open (5 files, by reading); `dcb/dcb_apptrust.c:113`: `selectors[nselectors++]` into a 256-entry array unbounded by the reply (by reading).
- Exit with a JSON container open: `ip/ipaddress.c:1750`, `ip/ipstats.c:776`, `rdma/stat.c:308, 311`, `rdma/stat-mr.c:30`, `bridge/mdb.c:204, 476-498` (by reading).
- `tc/q_netem.c:717, 719`: `NETEM_LOSS_GI`/`GE` cast with no length check (by reading).
- Usage text missing accepted keywords: `q_taprio.c`, `q_dualpi2.c`, `q_cake.c` (ran help). fq JSON keys `"weights "` and `"priomap "` end in a space.
- Tree-wide, not widened: JSON key only when nonzero (about 25 tests in `tc/q_*.c`); literal `\n` (131 lines); unchecked struct casts (124).
