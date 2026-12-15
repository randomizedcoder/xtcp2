# The iproute2 findings record

One directory per finding, one line per finding in the index below, and a
check that keeps both honest
([`test-goip-docs`](../../../nix/checks/goip-docs.nix): every artifact listed
here, every note linked from a reader, every link under `docs/netlink/`
resolved). What left the repo and what happened to it on the list is the
[email log](email-log.md); the consolidated inventory and prioritisation is
[summary.md](summary.md). The bar is set by the flagship,
[iproute2-bond-partner-state-width.md](iproute2-bond-partner-state-width.md):
found by a capture, reproduced, fixed, tested, reviewed — and ready to send.

## The index

| artifact | the finding | affected | fixed upstream | evidence | sent |
|---|---|---|---|---|---|
| [iproute2-bond-partner-state-width.md](iproute2-bond-partner-state-width.md) | `ip` reads the u16 `IFLA_BOND_SLAVE_AD_PARTNER_OPER_PORT_STATE` as a u8; big-endian hosts always print `0 <>` | ≤ HEAD | no (patches 0001–0003, this directory) | the LACP pair captures; `testsuite/tests/ip/link/show_bond_slave_lacp_state.t` | not yet; series ready |
| [iproute2-rta-addattr-uninit-padding.md](iproute2-rta-addattr-uninit-padding.md) | `rta_addattr_l` sends uninitialized stack bytes as attribute padding, so request bytes vary run to run | 7.2.0, 7.3.0 | yes — `c5b76cbb` (2026-11-09, untagged) | V038 (`cubic\0p\0` vs `cubic\0\0\0`); V069's 9 verdiff request diffs | nothing to send |
| [iproute2-print-json-bugs.md](iproute2-print-json-bugs.md) ([P1-P14 detail](iproute2-print-json-p1-p14.md)) | `print_proto_down` reads the u32 reason value as a u8, gates it on `IFLA_BROADCAST` instead of the nest, and misses a space | ≤ HEAD | no | linkpd rows ec-004, pw-001, pw-006, rn1-004 (V065) | not yet; three lines |
| [iproute2-rt-names-table-load.md](iproute2-rt-names-table-load.md) | `rtnl_tab_initialize` accepts `id == size` (one pointer past the table); the name tables load lazily, so id 0 prints differently across one dump | ≤ HEAD | no | V062's 32 `dscp 0` readbacks; V066's realms | not yet; R1 is one character |
| [iproute2-devlink-print-widths.md](iproute2-devlink-print-widths.md) | `resource_show` prints three u64 fields through `print_uint`, and `pr_out_param_value_print` has no `U64` case | ≤ HEAD | no | the 22-row devlink ws corpus (genl-clones 1C/V079); both latent on netdevsim | not yet; drafts |
| [iproute2-vdpa-vstats-and-print-paths.md](iproute2-vdpa-vstats-and-print-paths.md) | `print_queue_type` mislabels rx and control queues without `MAX_VQP`, reads the u32 `QUEUE_INDEX` as u16, and emits JSON keys `"link "` and `"link_announce "` with trailing spaces; five more | ≤ HEAD | no | the `vdpa_sim_net` ws corpus (findings 1–4 reached) | not yet; drafts |
| [iproute2-ipfou-print-path.md](iproute2-ipfou-print-path.md) | `ip fou` can neither set nor show `FOU_ATTR_REMCSUM_NOPARTIAL`; the zero-check reads `af_bit_len(family)/8` bytes, not the attribute's length | ≤ HEAD | no | the 13-row fou ws corpus (genl-clones 3C/V085) | not yet; drafts |
| [iproute2-mptcp-show-paths.md](iproute2-mptcp-show-paths.md) | `ip -j mptcp limits show` prints text, not JSON; `limits show` accepts `subflows`/`add_addr_accepted` and silently reads the other; four more | ≤ HEAD | no | the 26-row mptcp ws corpus (findings 1, 2, 5, 6 demonstrated) | not yet; drafts |
| [iproute2-tipc-print-paths.md](iproute2-tipc-print-paths.md) | `tipc -j link get broadcast` dies of SIGSEGV, `tipc -h node get identity` calls a NULL help, `parse_attrs` writes `tb[type]` unbounded; thirteen more, two more crashes | ≤ HEAD | no | the 93-row tipc ws corpus (pw-022, exit 139) | not yet; drafts |
| [iproute2-bridge-print-paths.md](iproute2-bridge-print-paths.md) | `bridge fdb show` cannot filter a port name, a dump stops at the first port, four NULL reads, filters that leak between batch lines, and inconsistent exits and JSON — B1-B57 and K1-K9 | ≤ HEAD | no | the bridge ws corpus (6C/V097, 6X-C/V101, 7C/V108) and the `gobridge` unit rows | not yet; drafts |
| [iproute2-bridge-monitor.md](iproute2-bridge-monitor.md) | `bridge monitor` joins groups its bare form never joins (fdb, mdb, vlan, vni — the plain command silently misses them), a word order that decides which tool printed a line, `-j` ignored in monitor mode, `file` mode that ignores its selectors, and statics that outlive their command — B58–B76 and K10–K17 | ≤ HEAD | no | the `ws/brmonitor` corpus (25C/V111) and the `gobridge` monitor clone (25R/V113) | not yet; drafts |
| [iproute2-bridge-write.md](iproute2-bridge-write.md) | `bridge link set` and `bridge mst set` narrow their numbers through `atoi`/`strtol` (an MSTI of 70000 is sent as 4464, `mcast_router abc` turns router mode off), always send an empty `IFLA_PROTINFO`, test the wrong pointer for an empty MSTI, let `hwmode` wipe `master`, and print four different device-lookup errors — B77–B90 and K18–K28. `bridge vlan add`/`del`/`set`/`global set` narrow `vid` into a `short` (70000 is 4464, 65535 the "missing" sentinel, 40000 passes the client), keep range state across repeated `vid` words, swallow the word after `help`, accept a sign in unsigned numbers, and drop an option past the request's bound with rc 0 — B91–B106 and K29–K44. `bridge vni add`/`del` take any 32-bit VNI through `atoi`, send a comma list and ranges undocumented by the man page, overflow the request buffer on a long list (a stack-smashing abort at 91 items), and send `remote any` as a type-0 attribute — B107–B113 and K45–K53. `bridge fdb add`/`append`/`replace`/`del`/`flush` narrow `vlan` and the flush's `brport` ifindex into a `short` (a port at ifindex ≥ 32768 or a vlan ≥ 32768 widens a flush to the whole bridge), swallow the word after flush's `help`, never clear PERMANENT in flush's `dynamic`, read `port` names from `/etc/services`, and mix `exit` and `return` for a missing device — B114–B127 and K54–K69 | ≤ HEAD | no | the `ws/brlinkwrite` corpus (26C/V116), the encoder oracle (26P/V117) and the `gobridge` write clone (26W/V118); the `ws/brvlanwrite` corpus (27C/V121) and the `gobridge` vlan write clone (27W/V123); the `ws/brvniwrite` corpus (28C/V127), the encoder oracle (28P/V128) and the `gobridge` vni write clone (28W/V129); the `ws/brfdbwrite` corpus (29C/V133), the encoder oracle (29P/V134) and the `gobridge` fdb write clone (29W/V135) | not yet; drafts |
| [kernel-bridge-setport-partial-apply.md](kernel-bridge-setport-partial-apply.md) | A bridge port setlink refused with ERANGE or EINVAL has already committed its port flags (`hairpin on cost 70000` is refused, yet hairpin is on) — K25; the vlan option, global option and master-then-self paths do the same (K31, K34, K36, K40, K42); the vxlan vni add/del range lands part of a list before EEXIST or ENOENT (K47); and fdb master+self, the vid-0 copy loop and the master+self bulk flush commit their first step (K54, K55, K61) | kernel 7.3.1 observed; 7.4-rc4 and torvalds `292ac9b693fa` checked | no | `ws/brlinkwrite` ng-049 (26C/V116); `ws/brvlanwrite` ng-102–ng-106 (27C/V121); `ws/brvniwrite` ng-017/ng-018/ng-051/ng-052 (28C/V127); `ws/brfdbwrite` ng-095–ng-098 (29C/V133) | not yet; recorded only |
| [kernel-bridge-learning-sync-ignored.md](kernel-bridge-learning-sync-ignored.md) | A software bridge acks `IFLA_BRPORT_LEARNING_SYNC` on a port, changes nothing and never reports it — K27 | kernel 7.3.1 observed; 7.4-rc4 and torvalds `28a23309c8e4` checked | no | `ws/brlinkwrite` ec-011/ec-012, `TestWsBrLinkWrite` (26P/V117) | not yet; recorded only |
| [kernel-bridge-dellink-drops-extack.md](kernel-bridge-dellink-drops-extack.md) | A bridge VLAN delete passes a NULL extack, so `vlan del … vid 4095` is a bare EINVAL where the add says `Vlan id is invalid` — K29 | kernel 7.3.1 observed; 7.4-rc4 and torvalds `8e5ca834ee39` checked | no | `ws/brvlanwrite` ng-001/ng-002/ng-008/ng-009 (27C/V121) | not yet; recorded only |
| [kernel-bridge-vlan-del-missing-acked.md](kernel-bridge-vlan-del-missing-acked.md) | Deleting a VLAN a bridge port does not have is acked: `nbp_vlan_delete`'s ENOENT is dropped — K30 | kernel 7.3.1 observed; 7.4-rc4 and torvalds `8e5ca834ee39` checked | no | `ws/brvlanwrite` ec-024/ec-025/ec-119 (27C/V121) | not yet; recorded only |
| [kernel-bridge-vlan-interval-readback-overflow.md](kernel-bridge-vlan-interval-readback-overflow.md) | A per-VLAN multicast interval is stored unchecked and saturated, and `jiffies_to_clock_t` overflows on the way out, so 2^64-1 reads back as 1844674407370 — K44 | kernel 7.3.1 observed; 7.4-rc4 and torvalds `8e5ca834ee39` checked | no | `ws/brvlanwrite` ec-110 (27C/V121) | not yet; recorded only |
| [kernel-vxlan-vnifilter-vni-unbounded.md](kernel-vxlan-vnifilter-vni-unbounded.md) | The vxlan vni filter accepts a VNI ≥ 2^24, unlike `IFLA_VXLAN_ID` (K45), and `vxlan_vni_add_del` loops a wire `u32` range with a signed `int`, so an END of 0xffffffff never terminates until the rhashtable cap (~2^25 RTNL-held allocations) — K52, source only | kernel 7.3.1 observed (K45); 7.4-rc4 and torvalds `55b53566aca7` checked | no | `ws/brvniwrite` ec-029–ec-032 (K45); K52 has no row, by design (28C/V127) | not yet; recorded only |
| [kernel-vxlan-fdb-src-vni-unreachable.md](kernel-vxlan-fdb-src-vni-unreachable.md) | On a non-metadata vxlan the fdb lookup keys on the device's VNI but the insert keys on the request's `src_vni`, so an entry added with another `src_vni` cannot be deleted (ENOENT), appended or replaced (EEXIST), never forwards, and is hidden by the dump; an EXCL add then duplicates the MAC — K69 | kernel 7.3.1 observed; 7.4-rc4 and torvalds `292ac9b693fa` checked | no | `ws/brfdbwrite` ng-018–ng-021, ec-069, ec-132 (29C/V133) | not yet; recorded only |
| [kernel-fdb-bulk-flush-deletes-local.md](kernel-fdb-bulk-flush-deletes-local.md) | An fdb bulk flush (`bridge fdb flush dev br0`) with no flag filter deletes the bridge's own and its ports' local MAC entries, which sysfs `flush` and `IFLA_BR_FDB_FLUSH` spare; the match never masks the wanted flags (source only), and a mask mapping to nothing is no filter — K60 | kernel 7.3.1 observed; 7.4-rc4 and torvalds `292ac9b693fa` checked | no | `ws/brfdbwrite` ec-096, ec-099, ec-113, ec-118, ec-119 (29C/V133) | not yet; recorded only |
| [kernel-vxlan-fdb-delete-nomatch-success.md](kernel-vxlan-fdb-delete-nomatch-success.md) | A vxlan fdb delete whose remote matches nothing (a `dst` without the port it was added with) returns 0: acked, nothing deleted — K62 | kernel 7.3.1 observed; 7.4-rc4 and torvalds `292ac9b693fa` checked | no | `ws/brfdbwrite` ec-072–ec-074, ng-032 (29C/V133) | not yet; recorded only |
| [kernel-vxlan-fdb-update-existing.md](kernel-vxlan-fdb-update-existing.md) | Updating an existing vxlan fdb entry: APPEND on a unicast MAC is acked and ignored, a refused REPLACE has already written the state and flags, and REPLACE on a nexthop entry is a no-op that succeeds — K63 | kernel 7.3.1 observed; 7.4-rc4 and torvalds `292ac9b693fa` checked | no | `ws/brfdbwrite` ec-142, ec-143, ec-071, ng-031 (29C/V133) | not yet; recorded only |
| [iproute2-tunnel-tuntap.md](iproute2-tunnel-tuntap.md) | `ip tunnel show` overflows the stack on a long name, `ip tuntap` double-fcloses its file, text inside `-j`, an uninitialized byte, filters that match the wrong tunnels — T1-T25 | 7.2.0, ≤ HEAD | no | the 217-row tunnel corpus (8C/V002) and the `tnlsys` sidecars | not yet; T23 drafted ([posting 29](next-postings/29-read-prop-double-fclose/)), rest drafts |
| [iproute2-tc-qdisc-class.md](iproute2-tc-qdisc-class.md) | `tc qdisc show`'s `-g` walks a freed graph, a double free across batch lines, text inside `-j`, JSON keys that differ by path, filters that stick between commands — Q1-Q36 | 7.2.0, ≤ HEAD | Q14 only — `9dd1bec6b863` (2026-11-09, untagged) | the tc corpus (`ws/tcqdisc/` 142 rows, `ws/tcclass/` 82; 9C/V002), replayed byte for byte by `gotc` | not yet; drafts |
| [iproute2-tc-filter.md](iproute2-tc-filter.md) | Filter and chain JSON, overflowing preferences, sticky filters, handle parsers and exit statuses | 7.2.0; later status in note | see note | `ws/tcfilter/`, increment 10 | not yet; drafts |
| [iproute2-tc-flower.md](iproute2-tc-flower.md) | Flower options lost or truncated in JSON, inconsistent masks, unchecked reads and get keys | 7.2.0; later status in note | see note | `ws/tcflower/`, increment 11 | not yet; drafts |
| [iproute2-tc-action.md](iproute2-tc-action.md) | Action totals, missing or duplicate JSON keys, spacing and unchecked reads | 7.2.0; later status in note | see note | `ws/tcaction/`, `ws/tcaction2/`, increments 12–13 | not yet; drafts |
| [kernel-act-get-skips-hw-stats.md](kernel-act-get-skips-hw-stats.md) | An action get skips the hardware stats refresh performed by a dump | kernel 7.3.1 observed; 7.4-rc4 and net-next checked | see note | increment 13 live diff, V022 | not yet; recorded only |
| [iproute2-tc-monitor.md](iproute2-tc-monitor.md) | A 16 KiB monitor buffer under a 64 KiB event, absent event words, ignored JSON and persistent statics | 7.2.0; later status in note | see note | `ws/tcmonitor/`, increment 14 | not yet; drafts |
| [iproute2-tc-sched.md](iproute2-tc-sched.md) | Scheduling qdisc text-only fields, inconsistent keys, hard newlines and reads past arrays | 7.2.0; later status in note | see note | `ws/tcsched/`, increment 15 | not yet; drafts |
| [iproute2-tc-aqm.md](iproute2-tc-aqm.md) | AQM printer spacing, text-only fields, unchecked gred and cake reads and u32 wraps | 7.2.0; later status in note | see note | `ws/tcaqm/`, increment 16 | not yet; drafts |
| [iproute2-tc-write.md](iproute2-tc-write.md) | Qdisc and class write help, argument consumption, silent failures and diagnostics | 7.2.0; later status in note | see note | `ws/tcqwrite/`, increment 17 | not yet; drafts |
| [iproute2-tc-filter-write.md](iproute2-tc-filter-write.md) | Filter and chain writes: narrowed selectors, a renamed check, sticky cookies and a realm cache that answers with the wrong number — W64–W122, K49–K55 | 7.2.0; later status in note | see note | `ws/tcfwrite/` (183 rows), increment 20 | not yet; drafts |
| [iproute2-tc-ematch-write.md](iproute2-tc-ematch-write.md) | The ematch grammar's write path: a lexer that shares one buffer among its tokens, a parser that undoes what it never took, and state that outlives the line — W123–W155, K56–K62 | 7.2.0; later status in note | see note (every finding present at HEAD) | `ws/tcematch/` (257 rows), increment 21 | not yet; drafts |
| [iproute2-tc-action-write.md](iproute2-tc-action-write.md) | `tc action` writes: parsers that hand unknown words to the next action, a copy that sends the environment, and "0 means unset" | 7.2.0; later status in note | see note | `ws/tcactwrite/` (363 rows), increment 22 | not yet; drafts |
| [iproute2-tc-flower-write.md](iproute2-tc-flower-write.md) | `tc filter` flower writes: a keyword chain that captures common prefixes, a MAC length nobody checks, and option buffers one byte short — W321–W410, K90–K112 | 7.2.0; later status in note | see note | `ws/tcflowerwrite/` (262 rows), increment 24 | not yet; drafts |
| [iproute2-netshaper-print-and-write.md](iproute2-netshaper-print-and-write.md) | netshaper: help says `get` but only `show` parses, `-j` refused though its printers pass JSON keys, errors on stdout, a type-varying `scope` key, a second `leaves` word that drops the first set, repeated `handle`/`parent` overwrites; the kernel side checked and clean; two `ip xfrm` leads (no JSON at all, a DELSA message naming POLICY) — N1–N7, X1–X2 | v6.18.0 (N1–N3), v7.2.0 (N4–N7); ≤ HEAD | no | none yet: found by reading `d7e038f9` (= `origin/main`); live rows need a 7.4-rc guest | not yet; recorded only |
| [iproute2-xfrm-print-paths.md](iproute2-xfrm-print-paths.md) | xfrm: a crafted AEAD `alg_key_len` is `alloca`'d and copied before any check, crashing `ip`; an ESN `bmp_len` and a sec_ctx `ctx_len` read past the payload; six truncated-attribute `return`s drop the rest; `nokeys` leaks keys on SA events; the kernel's iptfs attributes print nowhere and iptfs prints as `mode 5`; `list` ends a `-batch` — X1–X22, the crafted-reply sweep (`ip xfrm monitor file`), 34 corpus rows checked into the repo | 2004–2021; ≤ HEAD | no | the crafted corpus (`internal/goip/testdata/xfrm-crafted/`, `TestXfrmMonitorCrafted`); live `nokeys`/`-batch`/`-j` checks on iproute2 7.2.0 | X1–X3 **sent 2026-12-08** ([series 6](next-postings/series-6-xfrm-reply-lengths/)); X12 drafted ([posting 23](next-postings/23-xfrm-monitor-nokeys/)), held; rest recorded only |
| [bug-classes.md](bug-classes.md) | not a finding report but the working checklist: the dozen recurring shapes the ~70 recorded bugs fall into, run over the target code before every conversion increment captures | — | — | every increment's plan since 6 (`bridge`) | not for sending |

The bond series' artifacts, all against `e11870d5`:

| artifact | what it is |
|---|---|
| [0000-cover-letter.patch](0000-cover-letter.patch) | Cover letter: issue → test → fix, LLM use disclosed |
| [0001-iplink_bond_slave-read-ad_partner_oper_port_state-as.patch](0001-iplink_bond_slave-read-ad_partner_oper_port_state-as.patch) | The one-line fix, with `Fixes:` |
| [0002-testsuite-fix-test_on_not-on-multi-line-output.patch](0002-testsuite-fix-test_on_not-on-multi-line-output.patch) | Fix the broken negative-match helper the test needs |
| [0003-testsuite-add-bond-slave-LACP-port-state-test.patch](0003-testsuite-add-bond-slave-LACP-port-state-test.patch) | Generator table + table-driven `.t` test |
| [second-opinion-review-2026-10-10.txt](second-opinion-review-2026-10-10.txt) | The review before sending |
| [test-results-2026-10-10.txt](test-results-2026-10-10.txt) | x86_64 and qemu-s390x results |
| [alternative-two-postings](alternative-two-postings) | The fix-alone-then-tests layout, kept as the fallback |
| [iproute2-rtnl-config-objects.md](iproute2-rtnl-config-objects.md) | addrlabel, ntable, netconf and token: del ignores the label it requires, IPv4 prefixes reach the kernel, unknown and repeated words accepted, `-j` with a dev prints text, a second token dev dropped — RA, RT, RN, RK | 7.2.0, ≤ HEAD | no | the W1 workbench rows (addrlabel, ntable, netconf, token) | not yet; recorded only |
| [iproute2-netns-nsid.md](iproute2-netns-nsid.md) | `netns list-id nsid -1` names `(null)`, `set` with a missing pid fails silently, JSON drops an unassigned current-nsid — RS | 7.2.0, ≤ HEAD | no | the W1 nsid rows | not yet; recorded only |
| [kernel-neigh-queue-len-unbounded.md](kernel-neigh-queue-len-unbounded.md) | RTM_SETNEIGHTBL takes any NDTPA_QUEUE_LEN and the byte limit wraps (RT5) | kernel 7.3.1 observed; 7.4-rc4 checked | no | `ntable/chg-queue-max` | not yet; RT5 drafted and verified ([kernel 3](kernel-postings/3-ntable-queue-len-bound/)), held |
| [iproute2-mroute-mrule.md](iproute2-mroute-mrule.md) | IPv4 `mroute show` filters on table 253 while IPv6 shows all, JSON `expires` holds an age, `-f link` exits 0 silently, `mrule from/to` always refused as `???` — MR, MU | 7.2.0, ≤ HEAD | no | the W2 workbench rows (mroute, mrule) | not yet; recorded only |
| [kernel-ipmr-rule-selectors-ignored.md](kernel-ipmr-rule-selectors-ignored.md) | ipmr/ip6mr rules accept tos, src and dst, store none of it, and compare every rule equal (MU2) | kernel 7.3.1 observed; 7.4-rc4 checked | no | `mrule/tos-ignored`, `mrule/dup-tos` | not yet; recorded only |
| [iproute2-macsec.md](iproute2-macsec.md) | `address` without `port` sends port 0, `replay off window N` drops the window, `-d link show` prints the window with %d, short salts and key ids zero-padded, XPN SAs print PN and SSCI run together — MS | 7.2.0, ≤ HEAD | no | the W3 macsec rows | not yet; recorded only |
| [iproute2-vrf.md](iproute2-vrf.md) | `-j vrf show NAME` prints text, two names exit through the usage, Invalid VRF exits 255 — MV | 7.2.0, ≤ HEAD | no | the W3 vrf rows | not yet; recorded only |
| [iproute2-l2tp.md](iproute2-l2tp.md) | `show` filters do nothing, a cookie carries into the next session in a dump, `del tunnel ... session_id` deletes the session — L2 | 7.2.0, ≤ HEAD | no | the W4 l2tp rows | not yet; recorded only |
| [iproute2-ila-seg6-ioam6.md](iproute2-ila-seg6-ioam6.md) | ila: columns run together, a misspelt message, parse errors still send the request; sr: SECRETLEN is a u8; ioam: data and wide in different bases — IL, SR, IO | 7.2.0, ≤ HEAD | no | the W4 ilaobj and W6 sr/ioam rows | not yet; recorded only |
| [kernel-ila-add-requires-nothing.md](kernel-ila-add-requires-nothing.md) | ILA_CMD_ADD requires no attribute, so an empty add stores a 0:0:0:0 mapping (IL4) | kernel 7.3.1 observed; 7.4-rc4 checked | no | `ilaobj/err-no-loc` and siblings | not yet; recorded only |
| [kernel-l2tp-duplicate-session-in-tunnel.md](kernel-l2tp-duplicate-session-in-tunnel.md) | A UDP-encap L2TPv3 tunnel accepts the same session id twice, and the dump hides the second (L2-6) | kernel 7.3.1 observed; 7.4-rc4 checked | no | `l2tp/dup-session-udp` | not yet; recorded only |
| [iproute2-xfrm-objects.md](iproute2-xfrm-objects.md) | xfrm state and policy objects: `seq` sent big-endian, `output-mark 0` with a mask sends the mask alone, `count` ignores what follows, the GRE key filter uses the low 16 bits, `-s` prints seq as decimal behind `0x` — X23-X29 | 7.2.0, ≤ HEAD | no | the W5 xfrmobj rows | not yet; recorded only |
| [iproute2-tcp-metrics.md](iproute2-tcp-metrics.md) | `-j tcp_metrics show ADDR` prints text, an exact miss is rc 2 while a prefix miss is rc 0, fo_mss and SYN-drop print paths — TM | 7.2.0, ≤ HEAD | no | the W7 tcpm rows | not yet; recorded only |
| [iproute2-route-get.md](iproute2-route-get.md) | `ip route get ... connected` resends the unchanged request (route printed twice, no connected lookup; since `86bf43c7`, v4.16) and under `-j` prints text after the closed array; invarg messages with a stray `\n`; a last `vrf`/`oif`/`dev` silently wins; a missing VRF reads `Invalid VRF`; `fl` is not `flowlabel`; `tos -FFFFFFFFFFFFFFFF` is tos 1; flowlabel unchecked for family and width — L1-L11 | 7.2.0, ≤ HEAD | no | the W10 `routegetx` rows; `routeget4`/`routeget6` ng rows | not yet; recorded only |

## The November batch (indexed 2026-12-10)

The material that arrived around the 2026-11-27 posting batch, one line each — the queue-era
per-finding rows above cover the rest. Every status line is the note's own.

| artifact | the finding |
|---|---|
| [ethtool-missing-value-and-coalesce-names.md](ethtool-missing-value-and-coalesce-names.md) | ethtool: missing-value parameters read NULL; `-c` misnames four coalescing keys |
| [iproute2-bond-partner-state-width.md](iproute2-bond-partner-state-width.md) | bond slave partner port state read as u8, sent as u16 |
| [iproute2-ila-seg6-ioam6.md](iproute2-ila-seg6-ioam6.md) | `ip ila`, `ip sr` and `ip ioam` (IL, SR, IO) |
| [iproute2-ipfou-print-path.md](iproute2-ipfou-print-path.md) | `ip fou`: a dropped REMCSUM_NOPARTIAL, and a zero-check that trusts the family's width |
| [iproute2-l2tp.md](iproute2-l2tp.md) | `ip l2tp` (L2) |
| [iproute2-lwtunnel-encap-parsing.md](iproute2-lwtunnel-encap-parsing.md) | `ip route`/`ip nexthop` `encap` argument parsing (seg6, seg6local, ila, xfrm, ioam6, rpl) |
| [iproute2-macsec.md](iproute2-macsec.md) | `ip macsec` and the macsec link (MS) |
| [iproute2-mptcp-show-paths.md](iproute2-mptcp-show-paths.md) | `ip mptcp`: `-j limits show` prints text, `limits show` takes a set's arguments, family read at the wrong width |
| [iproute2-mroute-mrule.md](iproute2-mroute-mrule.md) | `ip mroute` and `ip mrule` (MR, MU) |
| [iproute2-netns-nsid.md](iproute2-netns-nsid.md) | `ip netns set` and `list-id` (RS) |
| [iproute2-nexthop-rpl-readback-overreads.md](iproute2-nexthop-rpl-readback-overreads.md) | `print_rpl_srh` and `parse_nh_group_stats_rta` trust the attribute's length |
| [iproute2-rtnl-config-objects.md](iproute2-rtnl-config-objects.md) | addrlabel, ntable, netconf and token (RA, RT, RN, RK) |
| [iproute2-tc-monitor.md](iproute2-tc-monitor.md) | `tc monitor`: a 16 KiB receive under a 64 KiB event, event words that never print, `-j` ignored, statics that outlive their command |
| [iproute2-tcp-metrics.md](iproute2-tcp-metrics.md) | `ip tcp_metrics` (TM) |
| [iproute2-vrf.md](iproute2-vrf.md) | `ip vrf` (MV) |
| [iproute2-xfrm-objects.md](iproute2-xfrm-objects.md) | `ip xfrm state` and `ip xfrm policy` objects (X23-X29) |
| [kernel-fdb-bulk-flush-deletes-local.md](kernel-fdb-bulk-flush-deletes-local.md) | fdb bulk flush with no flag filter deletes the bridge's own local entries (K60); closed as intentional |
| [kernel-ila-add-requires-nothing.md](kernel-ila-add-requires-nothing.md) | ILA_CMD_ADD requires no attribute, so an empty add stores a zero mapping (IL4) |
| [kernel-ipmr-rule-selectors-ignored.md](kernel-ipmr-rule-selectors-ignored.md) | ipmr and ip6mr rules accept selectors they ignore (MU2) |
| [kernel-l2tp-duplicate-session-in-tunnel.md](kernel-l2tp-duplicate-session-in-tunnel.md) | a UDP-encap L2TPv3 tunnel accepts the same session id twice, and the dump hides the second (L2-6) |
| [kernel-neigh-queue-len-unbounded.md](kernel-neigh-queue-len-unbounded.md) | RTM_SETNEIGHTBL takes any NDTPA_QUEUE_LEN, so the byte limit wraps (RT5) |
| [kernel-vxlan-vnifilter-vni-unbounded.md](kernel-vxlan-vnifilter-vni-unbounded.md) | the vxlan vni filter accepts any 32-bit VNI and loops a wire u32 with no domain check (K45, K52); fixed in net-next |
| [ethtool/](ethtool/) | the ethtool postings: missing-value v1/v2, selftest, coalesce names, cmdline tests, and the 2026-11-01 archive |
| [iproute2-addattr-l/](iproute2-addattr-l/) | the landed `addattr_l` zero-padding posting (2026-11-09, `104413f986e9`) |
| [iproute2-rta-addattr/](iproute2-rta-addattr/) | the landed `rta_addattr_l` zero-padding v2 (2026-11-09, `c5b76cbbfefd`) |
| [iproute2-lwtunnel/](iproute2-lwtunnel/) | the lwtunnel encap postings (postings 1-6 era) |
| [iproute2-nexthop-rpl-readback-overreads/](iproute2-nexthop-rpl-readback-overreads/) | the RPL readback postings |
| [iproute2-xfrm-deleteall/](iproute2-xfrm-deleteall/) | the xfrm deleteall dossier (postings 7/7b/8) |
| [kernel-postings/](kernel-postings/) | the kernel postings queue: [1-cls-matchall-notify](kernel-postings/1-cls-matchall-notify/) applied to net-next 2026-12-06, [2-l2tp-duplicate-session](kernel-postings/2-l2tp-duplicate-session/) drafted, [3-ntable-queue-len-bound](kernel-postings/3-ntable-queue-len-bound/) drafted and verified 2026-12-14 (RT5), next-3, and the [q1](kernel-postings/q1-ipmr-rule-selectors/) [q2](kernel-postings/q2-ila-empty-add/) question drafts (MU2/IL4, 2026-12-15) |
| [email-review-2026-11-01.txt](email-review-2026-11-01.txt) | suggested email revisions for the ethtool series (2026-11-01) |
| [pushback-review-2026-11-01.txt](pushback-review-2026-11-01.txt) | the ethtool pushback review and simpler posting plan (2026-11-01) |
| [recipient-review-2026-11-01.txt](recipient-review-2026-11-01.txt) | the ethtool recipient review (2026-11-01) |
| [flake.nix](flake.nix) / [flake.lock](flake.lock) | the stock-vs-patched static-analysis flake for an iproute2 tree (November) |

## When a note is owed

The rule, so the next capture does not decide this for itself:

- A capture, `verdiff` or replay difference that **both 7.2.0 boots agree
  on**, and that is **`ip`'s print path or request bytes** — not the
  kernel's, not goip's — obligates a note, in the same task, before goip is
  changed to match. A difference only one boot shows is a capture bug; fix
  the row.
- goip replicates `ip`'s behavior, faults included, behind the version
  knobs (the P14 doctrine, [goip-parity-next.md](../goip-parity-next.md)),
  and the note's "What it means for goip" section says so.
- An input the kernel cannot produce — a truncated attribute, an
  out-of-range width — gets a crafted-blob row
  ([goip-parity-events.md](../goip-parity-events.md), EP2) so the fault is
  exercised, not just described.
- Every iproute2 claim in a note is at `file:line` against a tag or hash
  that is pinned (`v7.2.0`, `v7.3.0`, or the scratch-clone HEAD the series
  is built on).
- A note goes upstream when the user decides, exactly as the bond series
  did; the index's "sent" column records the state. A finding already fixed
  upstream is still recorded — the note is how the corpus's tolerance for it
  is justified.
