# gobridge: `bridge` read-only clone (link, vlan, vni, mst, fdb, mdb) — captures first

**Status doc:** [gobridge-status.md](gobridge-status.md) tracks progress against this plan.

Increment 6 of the iproute2 → Go conversion, after the five genl-clone increments
([genl-clones.md](genl-clones.md)). Same rhythm: captures → parser → table tests →
read-only render clone → bug hunt (recorded only, never sent). The ledger continues at
**V096 / DOC031**.

## Context

All five genl-clones increments are on `main`: devlink, vdpa, fou, mptcp and tipc, merged in
PR #309. goip now covers every `ip` object except `tunnel`, `tunl6` and `tuntap`.

The user chose **`bridge`** next, working **bottom-up**: bridging (L2) sits below tunnelling,
so it goes first. `ip tunnel`/`ip -6 tunnel`/`ip tuntap` is the following increment, and it
will need an ioctl/sysfs sidecar.

**Scope:** the read-only show paths of `bridge`'s L2 objects. `fdb show`/`mdb show` are
deferred to increment 7; they are large (`fdb.c` 975 and `mdb.c` 1108 lines), and their
write rows are already captured in `7_3_0/ws/fdb*`/`mdb*`. `monitor` is an event stream
and is out of scope.

| command | request(s) after `ll_init_map`'s AF_UNSPEC link dump | `-j` |
|---|---|---|
| `bridge link [show] [dev D] [master M]` | RTM_GETLINK dump, `PF_BRIDGE` (no ext mask) | yes |
| `bridge vlan [show] [dev D] [vid V]`, `-com` | RTM_GETLINK dump `PF_BRIDGE` + `RTEXT_FILTER_BRVLAN[_COMPRESSED]` | yes |
| `bridge -d vlan show` | RTM_GETVLAN dump (`rtnl_brvlandump_req`) | yes |
| `bridge -s vlan show` | RTM_GETSTATS dump (bridge vlan xstats) | yes |
| `bridge vlan tunnelshow` | link dump + BRVLAN filter, tunnel-info subject | yes |
| `bridge vlan global show [dev D] [vid V]` | RTM_GETVLAN dump, global-options flag | yes |
| `bridge vni [show] [dev D]`, `-s` | RTM_GETTUNNEL dump (`rtnl_tunneldump_req`, `TUNNEL_MSG_FLAG_STATS`) | yes |
| `bridge mst [show] [dev D]` | RTM_GETLINK dump `PF_BRIDGE` + `RTEXT_FILTER_MST` | yes |

The options in scope are `-j -p -s -d -c -com -o -t`. Options match by prefix, and
`-color` is tested before `-compressvlans`, so `-c` is colour and compression is `-com`
(as `bridge.8` says; the pre-scan had them the other way round). The kernel is stock NixOS:
`CONFIG_BRIDGE=m`, `BRIDGE_VLAN_FILTERING=y`, `VXLAN=m`, so it needs no patch.

**Reuse (do not rebuild):**
- **Existing decoders in `pkg/xtcpnl`:**
  - `ParseBrVlan` (`xtcpnl_brvlan.go`) for RTM_NEWVLAN entries and global options.
  - `ParseBridgeSlaveData` (`xtcpnl_bridge_slave.go`) for the `IFLA_BRPORT_*` enum,
    which is the same enum inside `IFLA_PROTINFO`.
  - `xtcpnl_bridge_xstats.go` for vlan stats.
  - `xtcpnl_vxlan.go`, the link and ifinfomsg decoders, and the `xtcpnl_rtnetlink_requests.go`
    builders (`BuildDumpStatsRequest`, …).
- **Clone template:** `internal/gotipc`.
  - `print.go` mirrors json_writer. Also see the shared `internal/jsonw`.
  - `mnl.go` holds the control callbacks.
  - Tests follow `corpus_test.go`, `unit_test.go` and `imports_test.go`.
  - **Replay source:** the ws-pcap replay core (`Msg`/`Reply`/`splitMsgs`/`splitFull`/
    `ReplaySource`/`canon`) is already copied three times (`internal/{govdpa,gotipc,godevlink}/source.go`).
    gobridge would be the fourth copy, so 6S extracts it first.
- **Capture:** `tools/nlcapgen/matrix_tipc.go` / `matrix_mptcp.go` pattern, registered in
  `tools/nlcapgen/main.go` `families`.
  - The runner is `nix/microvms/workbench/nlcap_batch.py`, with `proto: "route"`.
  - Mind memory `nlcap-pre-steps-mount-ns`: each pre step runs in its own mount ns, and a
    background process must close stdout/stderr.

## Tasks (ledger continues at V096 / DOC031)

New branch: `goip/bridge`, from `main`. The new docs are `docs/netlink/gobridge.md`
(design) and `docs/netlink/gobridge-status.md` (status, ledger and decision log). The
decision log opens with: "bottom-up order: bridge before tunnels (user, 2026-11-22)".

### 6S — extract `internal/wsreplay` (refactor, no behaviour change) — V096

Move the shared replay core into `internal/wsreplay`, with a per-clone `Canon func([]byte) []byte`:
- godevlink zeroes the genl command byte;
- govdpa/gotipc zero only seq/pid;
- gobridge is rtnetlink and zeroes seq/pid.

The three clones keep their thin wrappers (gotipc keeps `OwnAddr`/`NodeName`).

**Gate:** the three corpus tests are unchanged and green.

**TestReplay** (`internal/wsreplay/replay_test.go`):

| description | input | expected |
|---|---|---|
| positive: request matched → its replies | pcap with 1 tx | `Talk` returns the replies; `Pending()==0` |
| positive: canon zeroes seq/pid | request whose seq differs from the capture | matched |
| negative: request differs in body | one byte flipped | `ErrReplay` (rc 2 path) |
| negative: more requests than captured | 2nd `Talk` on a 1-tx pcap | `ErrReplay` |
| boundary: empty pcap | 0 tx | first `Talk` → `ErrReplay`; `Pending()==0` |
| boundary: reply with only NLMSG_DONE | DONE-only tx | one message, type DONE |
| corner: multi-message datagram | 3 msgs in one datagram | split into 3, in order |
| corner: canon hook supplied | godevlink-style hook | cmd byte ignored when matching |

### 6C — capture space `bridge` (NC-BR) — V097

`tools/nlcapgen/matrix_bridge.go`: `proto: "route"`, modules `["bridge","vxlan"]`, one
fresh `wsN` per row.

**Fixtures:** the pre steps are built with `ip`/`bridge` writes. Fixed MACs and
`addrgenmode none` come before up (memory `goip-parity-veth-dad-race`).

| fixture | pre | commands captured (each plain and `-j`; plus the flags listed) |
|---|---|---|
| `bare` | none | `link`, `vlan`, `vlan global show`, `vni`, `mst`, `-d vlan show`, `-s vlan show` |
| `br` | `br0` with `vlan_filtering 1`; ports `d1`, `d2` (dummy); `d1` vid 10 pvid untagged, vids 20-25; `d2` vid 30; `br0 self` vid 1; `d2` learning off, cost 7, priority 5, hairpin on | `link`, `link show dev d1`, `link show master br0`, `-d link`, `vlan`, `-com vlan`, `vlan show dev d1`, `vlan show vid 22`, `-com vlan show vid 22` (B14), `-d vlan show`, `-s vlan show`, `-s -d vlan show`, `mst` with mst disabled (B10) |
| `brglob` | `br` + `bridge vlan global set dev br0 vid 10 mcast_snooping 0 mcast_igmp_version 3` | `vlan global show`, `vlan global show dev br0 vid 10`, `-d vlan global show` |
| `brmst` | `br` + `ip link set br0 type bridge mst_enabled 1`; `bridge vlan global set dev br0 vid 10 msti 3`; `bridge mst set dev d1 msti 3 state 2` | `mst`, `mst show dev d1` |
| `vxtun` | `br` + `vx0` vxlan `external` `dstport 4789` as a br0 port, `vlan_tunnel on`, `bridge vlan add dev vx0 vid 100 tunnel_info id 1000` | `vlan tunnelshow`, `vlan tunnelshow dev vx0` |
| `brwide` | `br` + port `d3` with vids `2-4094` | `-com vlan show`, `-com vlan show dev d3` (`VLAN_ID_LEN` boundary; no uncompressed row, which would be 4093 lines) |
| `vnif` | `vx1` vxlan `external vnifilter` `dstport 4790`; `bridge vni add dev vx1 vni 100-102`; `vni 200 group 239.1.1.1` | `vni`, `vni show dev vx1`, `-s vni show` (`-j -s` covers B17); also `vni 16777214-16777215` (column-width boundary) |

**Negatives:** each `expect` comes from the source, and 6C confirms it live.
- `bridge badobj`
- `bridge link badcmd`
- `bridge vlan badcmd`
- `bridge vni badcmd` (strcmp, so `vni sh` is also refused)
- `bridge mst badcmd`
- `bridge link show dev nosuch`, `bridge vlan show dev nosuch`, `bridge vni show dev nosuch` (nodev)
- `bridge link show dev` (incomplete command)
- `bridge link show dev d1 dev d2` (duparg)
- `bridge -z link` (unknown option)
- `bridge vlan show vid abc` and `bridge vlan show vid 70000` (atoi: no validation, B5)
- `bridge link show bogus` and `bridge vni show bogus` (unknown words ignored, B2)
- `bridge link show dev master` on a fixture with a port named `master` (bug lead B1)

**As captured (V097).** `matrix_bridge.go` is the final list: 44 commands over nine
fixtures (the seven above plus `brmstnov`, MST on with a VLAN-less port, and `brmaster`, a
port named `master`), each plain and `-j`, and 25 negatives: 113 rows. Two setup facts
changed the fixtures: MST can only be enabled while no port has VLANs, so `brmst` sets
`mst_enabled 1` when `br0` is created; and a VLAN must be on a port before its
`tunnel_info`, or the kernel answers a bare EINVAL.

**Gate:**
- Run `free -g`, the VM port check and a bracketed `pgrep` first.
- Prebuild the workbench.
- Run two fresh-boot batches. They must agree on rc and message types everywhere, and
  byte-for-byte except on an allow-list of named rows. Stats counters and the vxlan
  random source port are the expected exceptions; record the list in V097.
- Commit the first batch to `pkg/xtcpnl/testdata/7_3_1/ws/bridge/`.

**TestBridgeSpace** (`tools/nlcapgen/matrix_bridge_test.go`):

| description | input | expected |
|---|---|---|
| positive: every row is route with bridge+vxlan modules | all rows | `proto=="route"`, modules set, no `initns` |
| positive: bare link show, plain | bare/0 | cmd `bridge link show`, 0 pre, rc 0 |
| positive: `-com vlan` uses the compressed filter fixture | br, `-com vlan` | cmd `bridge -com vlan show`, pre has range 20-25 |
| positive: mst fixture enables mst before setting state | brmst pre | `mst_enabled 1` precedes `mst set` |
| positive: vnif fixture adds vnis after vnifilter | vnif pre | `vnifilter` precedes `bridge vni add` |
| negative: unknown object | `bridge badobj` | rc and iproute2 refusal from the source |
| negative: nodev on each object's filter | 3 nodev rows | each refused before the object's dump |
| negative: duparg | `dev d1 dev d2` | iproute2 refusal |
| negative: unknown option | `bridge -z link` | iproute2 refusal, no wire |
| boundary: empty namespace | bare rows | rc 0; mst/vni print only their header |
| boundary: total row count | all rows | exactly N (pinned when written) |
| corner: `vid abc` | row | exists; expect = `vid 0` behaviour |
| corner: `vni` uses strcmp | `bridge vni sh` | refused (unlike `vlan sh`) |
| corner: deterministic generation | two runs, same seed | byte-identical JSONL |

### 6P — parser additions + tests (NP-BR) — V098

- **New in `pkg/xtcpnl`:**
  - `xtcpnl_bridge_link.go`: `ParseBridgeLink(body)` for AF_BRIDGE RTM_NEWLINK. It covers
    the ifinfomsg fields bridge prints, `IFLA_MASTER`/`IFLA_OPERSTATE`/`IFLA_MTU`, and
    `IFLA_PROTINFO`, decoded through `ParseBridgeSlaveData`. It also covers `IFLA_AF_SPEC`:
    `IFLA_BRIDGE_FLAGS`/`MODE`, the `VLAN_INFO` list with range flags, `VLAN_TUNNEL_INFO`,
    and `IFLA_BRIDGE_MST` entries.
  - `xtcpnl_vnifilter.go`: `ParseTunnelMsg(body)` for RTM_NEWTUNNEL. It decodes
    `tunnel_msg` plus `VXLAN_VNIFILTER_ENTRY` {start, end, group/group6, stats nest}.
- **Request builders, one per row above:**
  - `BuildBridgeLinkDump(extMask)`, `BuildBrVlanDump(flags)` and `BuildTunnelDump(ifindex, flags)`.
  - Stats reuse `BuildDumpStatsRequest`.
  - These are added only where the existing builders cannot produce `bridge`'s exact bytes.
- **TestParseBridgeLink / TestParseTunnelMsg** (`xtcpnl_bridge_link_test.go`):

  | description | input | expected |
  |---|---|---|
  | positive: port with protinfo | captured br `d2` | cost 7, priority 5, learning off, hairpin on |
  | positive: vlan list with pvid/untagged | captured `d1` BRVLAN | vid 10 flags PVID\|UNTAGGED; vids 20..25 |
  | positive: compressed range | captured `-com` reply | one RANGE_BEGIN 20 / RANGE_END 25 pair |
  | positive: tunnel info | captured vxtun `vx0` | vid 100 → tunnel id 1000 |
  | positive: mst entries | captured brmst `d1` | msti 3, state 2 |
  | positive: vnifilter entries | captured vnif | 100-102; 200 group 239.1.1.1 |
  | negative: body shorter than ifinfomsg / tunnel_msg | 3 bytes | error, no panic |
  | negative: truncated attr | 3-byte tail | error (strict house rule) |
  | negative: wrong-width VLAN_INFO | 2-byte entry | error |
  | negative: RANGE_END without BEGIN | crafted | error |
  | boundary: vid 4094 / vid 1 | crafted | decoded exactly |
  | boundary: empty AF_SPEC nest | crafted | zero vlans, no error |
  | corner: NLA_F_NESTED on PROTINFO | flag set | masked, decoded |
  | corner: unknown IFLA_BRIDGE_* type | type MAX+3 | ignored, siblings intact |
  | corner: vnifilter v6 group | crafted group6 | decoded as IPv6 |

- **Fuzz and coverage:** `FuzzParseBridgeLink` and `FuzzParseTunnelMsg`, seeded from the
  corpus, plus `TestNetlinkUniverse` coverage.
- **O3/O4** (`xtcpnl_ws_bridge_test.go`):
  - `TestBridgeParseCmd` is a table that classifies every captured cmd form into its
    request sequence, with negatives.
  - `TestWsBridgeCorpus`: O3 rebuilds every request byte for byte. O4 checks each `-j`
    row's objects against the decoded replies. Counts are pinned.

### 6R — render clone `gobridge` (NR-BR) — V099

`cmd/gobridge/main.go` (thin) + `internal/gobridge/`, with a `nix/binaries.nix` entry.
- **`gobridge.go`** mirrors `bridge.c`:
  - `matches()` option parsing (`-s/-d/-c/-com/-j/-p/-o/-t`, unknown option → bridge's text and
    rc);
  - the `cmds[]` dispatch, with `help` for every object;
  - the writes (`link set`, `vlan add/del/set`, `vlan global set`, `vni add/del`,
    `mst set`, `fdb add/append/replace/del/flush`, `mdb add/replace/del/flush`) →
    `notImplemented` (rc 255). `fdb` and `mdb` were refused whole until increment 7 (7R)
    cloned their `show` and `get`; `monitor` until increment 25 (25R, `monitor.go`).
- **One file per object:** `link.go`, `vlan.go` (show/compressed/details/stats/tunnelshow/
  global), `vni.go` and `mst.go`. Each mirrors its `bridge/*.c` printer: column widths,
  the `-com` range printing, the headers printed before the dump, and the `-s` stats blocks.
- **Supporting files:** `print.go` (json_writer, reusing `internal/jsonw` where it fits),
  `mnl.go`-style rtnl dump/ack handling, and `source.go` (a `wsreplay` wrapper; a live
  `NETLINK_ROUTE` source for `cmd/gobridge`).
- **TestGobridgeCorpus:** every row replays byte-exact (stdout, stderr, rc) and consumes all
  its recorded requests. Every `-j` stdout is valid JSON.
- **TestGobridgeUnit** (fake source):

  | description | input | expected |
  |---|---|---|
  | positive: `-com vlan show` prints `20-25` | range reply | `d1 … 20-25` line |
  | positive: `-j link show` objects | 2 ports | `[{…},{…}]\n` |
  | positive: `-s vlan show` stats block | 1 vlan with counters | RX/TX lines as bridge prints them |
  | negative: unknown object | `badobj` | bridge's text, rc 255 |
  | negative: nodev | `vlan show dev nosuch` | `Cannot find device "nosuch"`, rc per source, no dump sent |
  | negative: write refused | `vlan add …` | not-implemented, rc 255, no request |
  | negative: dump error mid-way | NLMSG_ERROR after 1 reply | first line printed, "Dump terminated", rc 1 |
  | negative: replay mismatch | wrong request | rc 2 |
  | boundary: empty dumps | DONE only | headers only for `vni`/`mst`; empty for `link`/`vlan`; `[]` under `-j` |
  | boundary: vid 4094 | reply | printed exactly |
  | corner: `vni sh` (strcmp) vs `vlan sh` (matches) | both | `vni` refused, `vlan` accepted |
  | corner: `link show dev master` | port named `master` | reproduces B1 exactly |
  | corner: `vid abc` | args | filter vid 0, as atoi does |

- **Imports and mutants:** an `imports_test.go` hygiene guard, then mutants under
  `systemd-run --user --scope -q -p MemoryMax=6G go test -timeout=180s`. Examples: drop the
  range compression; swap PVID/UNTAGGED; skip the vni header; drop `RTEXT_FILTER_MST`. Each
  must fail.

### 6B — bug hunt (DOC031): `docs/netlink/upstream/iproute2-bridge-print-paths.md`

The file is marked **"Not submitted to netdev"** (no patch, PR or sign-off). Each finding
gets file:line, its reachability, the corpus or unit row that pins it, and how gobridge
handles it.

Bug-hunting is a deliberate part of this increment, not left to chance. The increments so
far have recorded about 70 iproute2 findings across 12 docs in `docs/netlink/upstream/`. The
hunt has three steps.

**1. The bug-class checklist.** Before 6C, distil the 12 prior docs into
`docs/netlink/upstream/bug-classes.md`, one row per class. Each row gives the class, a
prior example (doc and finding number), and a grep or reading recipe for spotting it:

| class | prior example |
|---|---|
| attribute read at the wrong width (u8 for u16, u16 for u32) | bond partner state; mptcp #3; vdpa #2 |
| print width or sign mismatch (`print_int`/`%d` on u32, `print_uint` on u64) | devlink #1; mptcp #7; vdpa #5; P10 |
| attribute read without a presence or length check; struct cast over `RTA_DATA` | tipc #5; fou #3; nexthop-rpl #1; P12 |
| unbounded table index or `tb[type]` write | tipc #3/#4; rt-names R1 |
| `-j` accepted but ignored, or text mixed into JSON | mptcp #1; tipc #8 |
| invalid or unbalanced JSON on an error path | tipc #7; vdpa #7; P11 |
| JSON keyed by data, a value whose type varies, keys with trailing spaces | tipc #15; vdpa #3; P7–P9 |
| wrong exit status: success after an error, or inconsistent codes | tipc #9; P4 |
| argument parsing: unknown words ignored, a missing value read as NULL, no validation | ethtool #1; mptcp #2; vdpa #4; lwt #3 |
| message text: typos, stray `\n`, help text that doesn't match the code | mptcp #6; tipc #14 |
| buffers: unbounded `sprintf`, uninitialised padding | vdpa #8; rta-addattr |
| crash on a reachable path (NULL `print_*` key or help function) | tipc #1/#2 |

The checklist is reused for every later increment: tunnel, tc and the rest.

**2. Apply every class to `bridge/{bridge,link,vlan,vni,mst}.c`** and to the shared helpers
they call: `lib/bridge.c`, `lib/json_print.c` `print_range`, and `lib/utils.c`
`nodev`/`duparg`. Cross-check each attribute read against the kernel's fill function
(`net/bridge/br_netlink.c`, `br_netlink_tunnel.c`, `br_mst.c`, `br_vlan_options.c`,
`br_vlan.c`; `drivers/net/vxlan/vxlan_vnifilter.c`). Kernel-side quirks get recorded too,
as tipc #16 was.

**3. Confirm against the newest upstream code before recording.** Use the local
`~/Downloads/iproute2` refs (read-only; no fetch) or upstream on the web. Check whether
each finding is already fixed (the 2024–25 log has `f4b86f75 bridge: catch invalid stp
state` and `5682cf3a bridge: fix memory leak in error path`), and add the "Still present in
the latest code" section the ethtool doc uses.

**Leads already found by a pre-scan.** These are unverified; 6B confirms or drops each one.
"Pinned by" means the 6C row or the gobridge unit row that will show it.

| # | where | class | lead | pinned by |
|---|---|---|---|---|
| B1 | `link.c:647-658` | arg parse | `dev`/`master` aren't `else if`: after `dev X`, X is tested as the keyword `master`, so `link show dev master` misparses | ng row with a bridge named `master` |
| B2 | `link.c`, `vni.c:346`, `mst.c:124`, `vlan.c:1118` | arg parse | show loops silently ignore unknown words (`link show bogus` → rc 0) | ng `link show bogus`, `vni show bogus` |
| B3 | `vni.c:376`, `mst.c:141` | message text | "Dump ternminated", "Cannon send dump request" | source only (error path), noted |
| B4 | `mst.c:155-158` vs siblings | exit status | `mst_show` returns -1 (rc 255) on a dump error where `link`/`vlan`/`vni` `exit(1)` | gobridge unit rows (dump error per object) |
| B5 | `vlan.c:1125,1242` | arg parse | `vid` uses `atoi`: `abc`→0 (no filter), `-1`/`70000` accepted | ng `vlan show vid abc`, `vid 70000` |
| B6 | `vni.c:371`, `mst.c:147`, `vlan.c:1149` | error path | the text header is printed before the dump, so a failed dump leaves a header on stdout | unit: dump error → header + "Dump terminated" |
| B7 | `link.c:267-269` | logic | the `master M` filter passes any link with **no** `IFLA_MASTER`; reachable via self-mode `ndo_bridge_getlink` drivers (ixgbe, bnxt, mlx5) | unit row (crafted reply); latent in the VM |
| B8 | `vlan.c:738` | presence/length | `bridge_vlan_xstats` cast over `RTA_DATA(i)` with no `RTA_PAYLOAD` check | unit/fuzz: short `BRIDGE_XSTATS_VLAN` |
| B9 | `vlan.c:801` | presence/length | router-port `*port_ifindex` read from `RTA_DATA` unchecked | unit: short router-port attr |
| B10 | `mst.c:75-80` | exit status / logic | a PF_BRIDGE reply without `IFLA_AF_SPEC` returns -1, aborting the **whole** dump, and this happens before the `dev` filter is applied | `br` fixture `mst` row (mst disabled) |
| B11 | `mst.c:46` | message text | "BUG: broken MST entry" has no `\n` | unit: MST entry missing STATE |
| B12 | `link.c:277-279` | sign | `mtu` goes through `print_int` with `"%u"`; `master` is held in an `int` | unit: mtu > INT_MAX |
| B13 | `link.c:72-80`, `:97-105` | JSON type varies | `"state"` is a string for a known STP state and an unsigned number otherwise; likewise `"hwmode"` (string vs hex) | unit: state 5, hwmode 7 |
| B14 | `vlan.c:584-595` | logic | `filter_vlan_check` assumes ascending vids and breaks on the first greater one; with `-c`, `vid 22` prints the whole range `20-25` | 6C `-c vlan show vid 22` |
| B15 | `vlan.c:630-650` | presence | tunnel info without `TUNNEL_ID` prints tunid 0 | unit: entry without ID |
| B16 | `vlan.c:688-692`, `vni.c:289` | stderr | a non-NEWLINK/TUNNEL message prints "Not RTM_NEWLINK: …" and continues (rc 0) | unit |
| B17 | `vni.c` `-s` / `lib/bridge.c` stats | JSON | check the `-j -s` paths for text mixed into JSON or an open object left on error | 6C `-j -s vni show`, `-j -s vlan show` |

| B18 | `vlan.c:881-882` | presence (copy-paste) | `mcast_last_member_count` is guarded by `tb[MCAST_MLD_VERSION]`: a reply without LAST_MEMBER_CNT reads NULL, and one without MLD_VERSION never prints the count | unit: crafted global options |
| B19 | `vlan.c:836` | presence | `BRIDGE_VLANDB_GOPTS_ID` read with no presence check | unit: global entry without ID |
| B20 | `vlan.c:955` | presence/length | `vinfo = RTA_DATA(vtb[ENTRY_INFO])` with no presence or length check | unit: entry without INFO |
| B21 | `vlan.c:1325-1330` | arg parse | `vlan global` dispatches with `strcmp` where `vlan` uses `matches()`: `vlan global sh` prints the usage, rc 255 | 6C `vlan global sh` |
| B22 | `vlan.c:1167`, `:1190` | logic | `-s vlan tunnelshow` takes the stats path and prints VLAN stats, not tunnels | 6C `-s vlan tunnelshow` |
| B23 | `vni.c:258` | length | `GROUP6` is `memcpy`'d 16 bytes with no length check | unit: short GROUP6 |
| B24 | `lib/ll_map.c` `ll_name_to_index` | arg parse | `dev if999` falls through to `ll_idx_a2n` and is taken as ifindex 999: rc 0, the kernel's ENODEV ignored, header only | 6C `vlan show dev if999` |
| B25 | `lib/bridge.c:41` vs `vlan.c:1314` | JSON key varies | `-j -s vlan show` keys a VLAN `"vid"`; `-j vlan show` and `-j -d` key it `"vlan"` | 6C `-j -s vlan show` |
| B26 | `lib/bridge.c:10-19` | JSON | a compressed range's flags hold only RANGE_BEGIN/END, so `"flags": []` is printed, while a VLAN with no flags has no key | 6C `-j -com vlan show` |
| B27 | `vlan.c:1295` | length | `print_vlan_info` casts each `IFLA_BRIDGE_VLAN_INFO` to `struct bridge_vlan_info` with no `RTA_PAYLOAD` check; `ParseBridgeLink` refuses a short one | 6P unit row (2-byte VLAN_INFO) |
| K1 | `br_netlink.c` `br_fill_ifinfo` | kernel | the bridge's own PF_BRIDGE entry carries `IFLA_MASTER` naming itself | 6P unit row |
| K2 | `br_netlink_tunnel.c` | kernel | `tunnel_info` for a VLAN not yet on the port is a bare EINVAL, no extack | setup only (6C fixture order) |

**Status after 6C (live, V097).**
- **Confirmed:** B1 (broader than written: in `dev master master br0` the dev value is
  re-read as the keyword, so the third word becomes the master filter and `br0` is
  dropped; the output is empty, rc 0. `master br0 dev master` is "Command line is not
  complete", so no form filters on a port named `master`), B2, B3 (`vni show dev d1`
  prints "Dump ternminated"), B5 (`vid abc` = no filter, `vid 70000` empty, `vid 0 vid 5`
  escapes duparg), B6 (vni and mst headers stay on stdout before the error), B10 (MST off,
  rc 255 with only the header; with `dev d1`, d1's entry prints and then the dump aborts on
  d2), B21, B22, B24, B25, B26.
- **Dropped:** B14. `-com vlan show vid 22` prints `20-25`, the range holding 22, which is
  a fair answer.
- **Unit only** (no stock-kernel reply shows them): B4, B7, B8, B9, B11, B12, B13, B15,
  B16, B18, B19, B20, B23, B27 (found in 6P). B17 is clean: every `-j -s` output parses.

**Fresh boots (V402).** The 6C gate's fresh-boot batches ran 2026-12-04: two batches,
one on the first boot once settled and one on a second boot, 344 of 344 rows over the
four `ws/bridge*` families each, and `verdiff` agrees with the corpus everywhere but the
named timer rows (bridgex ec-021/022/023 and pw-021/022/023; bridgemdb ec-005/006/008
and pw-005/006/008) — boot against boot, the same 0/6/0/6. A body-level pass (seq and
pid zeroed) finds only V097's two classes: `IFLA_BRPORT_FORWARD_DELAY_TIMER` and the
NLMSG_ERROR bodies' echoed request seq. The first fresh-boot attempt lost 34 rows to the
batch firing 24 s after qemu started, `up` returning at ssh before the guest's systemd
settles; `up` now waits for `is-system-running` (the first wave's ns crosstalk is
recorded in V402; the mechanism is not pinned down, the wait is measured).

**Boundaries the columns must survive.** `VXLAN_ID_LEN` is 17, exactly the width of
`16777214-16777215`, and `VLAN_ID_LEN` is 9. The capture pins vni range `16777214-16777215`
and vlan range `2-4094`; 6R mirrors the `%-*s` padding, including a negative width if one
appears.

## 6X — the rest of the read-only surface (V101–V104, DOC033)

After 6R, gobridge refused six things bridge does without writing: `-batch`, `-force`,
`-netns`, `-family`/`-4`/`-6`, and `-s` router-port stats. 6X clones them, captures
first. Its rows go to `ws/bridgex/`, a separate family, so 6C's row ids stay as
captured.

| task | work | evidence |
|---|---|---|
| 6X-C | `matrix_bridgex.go`: 63 rows (23 commands × plain/`-j`, 17 negatives); fixture `brrtr` (multicast VLAN snooping, per-VLAN router ports) | V101 |
| 6X-P | `ParseMdbRouterPorts` (`MDBA_ROUTER` → `MDBA_ROUTER_PORT` + `MDBA_ROUTER_PATTR_*`), table tests, fuzz | V102 |
| 6X-R | gobridge: batch (`do_batch`, `getcmdline`, `makeargs`), `-force`, `-netns` (setns), `-family`/`-4`/`-6`, `br_print_router_port_stats`; `exit()` vs return kept apart | V103 |
| 6X-B | B28–B34 and K3 added to `upstream/iproute2-bridge-print-paths.md` | DOC033 |
| 6X-L | live diff beside `bridge`, `-netns` included (the one path a capture can't see) | V104 |

**Why these bugs, why here.** `-batch` runs every line in one process, so any state a
command leaves behind reaches the next line. That is a bug class of its own, not in
`bug-classes.md` yet: **C16, process state carried between batch lines**.

| # | where | class | lead | pinned by |
|---|---|---|---|---|
| B28 | `vlan.c:21`, `link.c:20-21`, `mst.c:23`, `vni.c:25` | C16 | each object's filters (`filter_index`, `filter_vlan`, `filter_dev_index`, `filter_master_index`) are file statics, set by a `dev`/`vid`/`master` word and never cleared: a later batch line inherits them | 6X-C `sticky-*` rows |
| B29 | `vlan.c:1123`, `:1240` | C16 + C8 | the `vid` duplicate test reads the static: a second batch line with `vid` is a duparg, `exit(-1)`, through `-force` | 6X-C `sticky-vid-duparg` |
| B30 | `vlan.c`, `link.c`, `vni.c`, `lib/ll_map.c` | C8 | every failed dump calls `exit(1)`, so `-force` doesn't carry a batch past it; only `mst` returns (B4) | 6X-C `dump-exit-force` |
| B31 | `lib/utils.c` `getcmdline` | C8 | a last line ending in `\` prints "Missing continuation line", ends the batch, and exits 0 | 6X-C `no-continuation` |
| B32 | `bridge.c:183` | C9 | words after `-batch FILE` are ignored silently | 6X-C `extra-words` |
| B33 | `bridge.c:152` | C9 | main's `NEXT_ARG` counts `argv[0]`, so `bridge -netns` passes `argv[argc]` (NULL) to `netns_switch`, which opens `/var/run/netns/(null)` | 6X-C `-netns` |
| B34 | `mdb.c:76-80` | C7 | `-j` router-port `"timer"` is `format_timer(timer, 1)`, the column-aligned text: `" 254.87"`, leading spaces in a JSON string | 6X-C `-j -s vlan global show` |
| B35 | `mdb.c:77`, `:84` | C3 | router-port TIMER and TYPE read with no length check (found in 6X-R) | 6X-R unit rows |
| B36 | `bridge.c` batch, `json_print.c` | C6 | `-j -batch` prints one array per command that gets as far as `new_json_obj`, not one document (found in 6X-R) | 6X-C `-j` batch rows; 6X-R unit row |
| B37 | `bridge.c:123` | C10 | `bridge -V` prints `bridge utility, 7.2.0`, without the `iproute2-` that `ip -V` and `tc -V` print (found in 6X-L) | 6X-L live; unit row |
| K3 | `br_mdb.c` `br_rports_fill_info` | kernel | a per-VLAN router port's `MDBA_ROUTER_PATTR_TYPE` is the port-wide `p->multicast_ctx.multicast_router`, not the VLAN's: per-VLAN permanent shows `temp`, per-VLAN temp shows `permanent` | 6X-C `brrtr -s` rows |

**TestBridgexSpace** (`tools/nlcapgen/matrix_bridgex_test.go`): 25 rows. Positive: a
two-line batch, stdin, `-force` with nothing failing, `-family inet`, `-s` router ports.
Negative: a failed line stops the batch; `-force` goes on with rc 1; nodev then the next
line; B29; B30; no file; `-batch` with no file; no such netns; B33; an unknown family; an
unterminated quote. Boundary: 511 words fit; the 512th exits. Corner: B28 (vlan, global,
mst), B31, B32, `-4`, `-o` router ports. Also: every positive command has a `-j` row,
every batch row's last pre step writes `b.txt`, and two runs give the same bytes.
**TestBatchFile**: 10 rows run each generated pre step in `sh` and compare `b.txt`:
quotes, `#`, a trailing backslash, printf escapes, and shell metacharacters all stay
literal.

## Increment 7 — fdb and mdb read paths (V105–V109, DOC034)

`fdb [show]`, `fdb get`, `mdb [show]` and `mdb get`, with `-j -p -s -d -o -t` and the
batch forms, byte for byte; the writes stay refused and `monitor` stays out. Planned
2026-11-23, after 6X, on the same branch so one PR covers gobridge. Findings continue in
[upstream/iproute2-bridge-print-paths.md](upstream/iproute2-bridge-print-paths.md) from
B38 / K4. `bridge/fdb.c` and `bridge/mdb.c` are the same at `v7.2.0` (the corpus binary)
and at `87cb3f41`; only the shared `lib/` files moved, so 7B checks those at both.

### What the requests look like (from source; 7C confirms them live)

| command | request (after `ll_init_map`'s link dump) | reply |
|---|---|---|
| `fdb show [br B] [brport\|dev D]` | RTM_GETNEIGH dump, `ndmsg{AF_BRIDGE, ifindex=D}`, `NDA_MASTER` u32 if `br`. Strict mode is on, and `send()` uses `sizeof(req)` (check the corpus datagram length). | NEWNEIGH: `NDA_LLADDR`, `MASTER`, `FLAGS_EXT`, `CACHEINFO`, `VLAN`, `FDB_EXT_ATTRS`; vxlan adds `DST/PORT/VNI/SRC_VNI/IFINDEX/NH_ID/LINK_NETNSID` |
| `fdb get ADDR {br B\|dev D} [vlan V] [vni N] [self\|master] [dynamic]` | RTM_GETNEIGH, REQUEST only; `NDA_LLADDR`, `NDA_VLAN` u16, `NDA_VNI`, `NDA_MASTER` | one NEWNEIGH, or an error (rc 254) |
| `mdb [show] [dev D] [vid V]` | **two** RTM_GETMDB dumps, `br_port_msg{PF_BRIDGE, 0}`; filtering is userspace-only (the kernel's strict check rejects an ifindex) | GETMDB (bridge, family 0) / NEWMDB (vxlan, AF_BRIDGE); `MDBA_MDB` plus `MDBA_ROUTER` |
| `mdb get dev D grp G [src S] [vid V] [src_vni N]` | RTM_GETMDB, `MDBA_GET_ENTRY` (`br_mdb_entry`) + `MDBA_GET_ENTRY_ATTRS` | one NEWMDB without `MDBA_ROUTER`; a flat JSON array |

**Reuse:**
- **gobridge** (`internal/gobridge`): as a template, `mst.go` (dispatch → `showArgs` → `resolveFilter` → header →
  `r.dump`). Also:
  - `dumpOrExit`, `retCode`/`exitCode`, `errCrash`, `errOverread`;
  - `vlan.go`'s `routerPortStats` and `formatTimer`;
  - `vni.go`'s `formatHost`;
  - `print.go`'s `out`;
  - `rtnl.go`'s `dump`, `talk`, `indexToName` and `dumpDone`;
  - the `runner` per-object statics pattern (B28).
- **`pkg/xtcpnl`:**
  - `xtcpnl_ndmsg.go`: `NdMsg`, `NdaCacheInfo`, the `Nda*`/`Nfea*` constants, `ParseNeigh`;
  - `xtcpnl_mdb.go`: `MdbEntry`, `ParseMdbEntry`, `ParseMdbDump`, the `MdbEattr*` constants;
  - `xtcpnl_mdb_router.go`: `ParseMdbRouterPorts`.
  - gobridge still renders from raw attribute tables (`ParseAttrTableFlags`, `WalkRawAttrs`), per the 6P
    decision.
- **goip** `render/neigh.go` and `obj_neigh.go`: reference only, since the imports guard forbids importing
  `internal/goip`. `fdb.c` has its own state and flag tables.
- **nlcapgen:**
  - `matrix_fdb.go`'s `fdbBrSetup`/`fdbVxSetup` and `matrix_mdb.go`'s `mdbBrSetup`/`mdbVxSetup` as fixture
    bases;
  - `matrix_bridge.go`'s `bc`/`brBad`/`bridgeSpace().Build`;
  - `matrix_bridgex.go`'s `bb`/`batchFile`.
- **Existing readbacks:**
  - 376 rows in `7_3_0/ws/{fdbbr,fdbvx,mdbbr,mdbvx}`;
  - each holds `bridge fdb|mdb show dev X` as `netlink_route_dump.pcap` plus `dump.out`;
  - they give byte-for-byte stdout before any new capture.

### Tasks

Each task is committed once verified, with `gobridge-status.md` in the same commit.

### 7S — readback replay first (V105)

**What:**
- Add `TestGobridgeReadbacks` (`internal/gobridge/readback_test.go`). It replays every 7_3_0 fdb/mdb row's
  `readback` cmd against `netlink_route_dump.pcap` and compares stdout to `dump.out`. Those rows keep no stderr
  or rc.
- It starts red: fdb and mdb are refused. The test is skipped until 7R, and the counts are pinned now.
- Add the builders to `xtcpnl_rtnetlink_requests.go`:
  - `BuildFdbDumpRequest(ifindex, master, seq)`, which reproduces bridge's exact bytes including any `sizeof(req)`
    padding;
  - `BuildMdbDumpRequest(seq)`;
  - `BuildFdbGetRequest(...)`;
  - `BuildMdbGetRequest(...)`.

**TestFdbMdbBuilders:**

| description | input | expected |
|---|---|---|
| positive: fdb dump, no filter | ifindex 0, master 0 | bytes equal the corpus `fdbbr` readback with `dev`, minus ifindex (built) |
| positive: fdb dump `dev d0` | corpus ifindex | byte-equal to the `fdbbr/bd-001` readback request |
| positive: fdb dump `br br0` | master idx | `NDA_MASTER` u32 present, ifindex 0 |
| positive: mdb dump | seq | byte-equal to the `mdbbr` readback request (both dumps) |
| positive: fdb get with vlan and vni | mac, vlan 10, vni 5 | LLADDR(6), VLAN u16, VNI u32 in source order |
| positive: mdb get with src | v4 grp, src | GET_ENTRY 28 bytes; ENTRY_ATTRS has NLA_F_NESTED and SOURCE u32 |
| negative: mac shorter than 6 | 5 bytes | error |
| boundary: vlan -1 (C "unset") | -1 | no `NDA_VLAN` |
| boundary: mdb get v6 src | 16-byte src | SOURCE 16 bytes |
| corner: send length vs `nlmsg_len` | strict fdb dump | datagram length as captured (256-byte buffer or nlmsg_len), pinned |

### 7C — capture spaces `bridgefdb` and `bridgemdb` (V106)

**Files and output:**
- `tools/nlcapgen/matrix_bridgefdb.go` and `matrix_bridgemdb.go`, registered in `main.go`.
- Corpus: `7_3_1/ws/bridgefdb/` and `7_3_1/ws/bridgemdb/`. Both match gobridge's existing `ws/bridge*` glob.

**Rows:**
- Each read command is captured plain and `-j`, plus the listed flags.
- Batch rows use `bb`/`batchFile`.
- Negatives take `expect` from the source; the capture then confirms it live.

| fixture | pre | commands |
|---|---|---|
| `fdbF` | `fdbBrSetup` + d1/d2, vlan_filtering. Entries: d1 A `permanent` (local); d1 B `static vlan 10`; d2 C `dynamic` (REACHABLE, so state `""`); d2 D `sticky`; d1 E `extern_learn`; d1 F `activity_notify` (shown under `-d`); d1 G `self` | `fdb`, `-s fdb`, `-d fdb`, `fdb show br br0`, `brport d1`, `dev d2`, `vlan 10`, `state permanent` / `static` / `reachable` / `all` / `0` / `s` (prefix → static), `dynamic` (NOARP static still shown), `br br0 dev d1` |
| `fdbVx` | `fdbVxSetup` + dst 10.0.0.1 `port 4790 vni 200 src_vni 300 via d1`; nexthop `ip nexthop add id 1 via 10.0.0.1 fdb` + `nhid 1` | `fdb show dev vx0`, `-d`, `-s` |
| `fdbGet` | `fdbF` | `fdb get B br br0 vlan 10`; `get A dev d1`; `get G dev d1 self`; `g A br br0` (prefix); missing entry (rc 254, "Fdb entry not found"); `br br0 dev d1` (kernel: "mutually exclusive", K4 lead); `vlan 0` (kernel "invalid vlan id"); `vlan 65535` (short → -1, not sent); `vlan 70000` (wraps to 4464); a bad mac; no address; two addresses (duparg2); `vni 16777216` ("invalid VNI\n\n") |
| `mdbM` | `mdbBrSetup` + snooping, igmp v3 and mld v2. Entries: d1 239.1.1.1 `permanent vid 10`; d2 ff0e::1 temp; *,G 239.2.2.2 `filter_mode include source_list 10.0.0.1,10.0.0.2`; S,G 232.1.1.1 src 10.0.0.1; L2 group 01:00:5e:… ; host join (port br0); d1 `mcast_router 2` | `mdb`, `-d mdb`, `-s mdb` (timers), `-d -s mdb`, `-o -d mdb` (`\`), `mdb show dev br0`, `vid 10`, `vid abc` (atoi), `mdb show bogus` and `mdb show help` (both ignored) |
| `mdbVx` | `mdbVxSetup` + entries with dst / `dst_port` / vni / `src_vni` / via | `mdb`, `-d mdb`, `mdb show dev vx0` |
| `mdbGet` | `mdbM` | `mdb get dev br0 grp 239.1.1.1 vid 10`; `src 10.0.0.1` S,G; v6 grp; missing (254, "MDB entry not found"); no grp (-1); bad grp; `mdb g …` (exact strcmp → unknown); `vid 5000` (kernel refuses) |
| batch | `fdbF`/`mdbM` + `b.txt` | static carry-over: `fdb show dev d1` then `fdb show` (the dev column is hidden and stays filtered); `state permanent` then `state static` (ORs); `fdb show vlan 10` twice (duparg exit 255 kills the batch); `fdb get … dynamic` then `fdb show` (dynamic leaks); `mdb show vid 10` twice (duparg); `-force` variants |

**Gate:**
- Run `free -g`, the port check and a bracketed `pgrep` first, then prebuild.
- Run two batches on a single boot. They must agree on rc and message types, and byte for byte except for a named
  allow-list (the `-s` cacheinfo/timer rows, recorded in V106).
- If the shared VM is free, two fresh-boot batches for both 6C and 7C.

**TestBridgefdbSpace / TestBridgemdbSpace:**

| description | input | expected |
|---|---|---|
| positive: every row is route + bridge/vxlan modules, written to `ws/bridge{fdb,mdb}` | all rows | proto route, modules set |
| positive: every read cmd has a `-j` twin | read rows | paired |
| positive: fixtures order setup before entries | `fdbVx` pre | `nexthop … fdb` precedes `nhid 1` |
| negative: each refusal row's expect comes from the source table | ng rows | rc 255 / 254 / -1→255 as listed |
| negative: writes are not in these spaces | all | no `add`/`del` as the captured cmd |
| boundary: `vlan 65535`, `vlan 70000`, `vni 16777216`, `vid 5000` | rows | exist, with the expect noted |
| boundary: row counts | per space | pinned |
| corner: `fdb g` vs `mdb g` | both | fdb accepted, mdb unknown |
| corner: batch rows write `b.txt` by `batchFile` | batch | `< b.txt` stdin rule |
| corner: deterministic generation | two runs | identical JSONL |

### 7P — parser additions + O3/O4 (V107)

**Parser changes:**
- Extend `ParseMdbDump` to return `MDBA_ROUTER` too, through `ParseMdbRouterPorts`.
- Add `ParseMdbGetReply` for a NEWMDB carrying one `ENTRY`.
- Add `ParseFdb(body)`, a raw-preserving view: widths kept, so the B48 cases are visible.
  - It covers `LINK_NETNSID` as s32 and `FDB_EXT_ATTRS`.
  - Where `ParseNeigh` already decodes a field, the two are cross-checked.

**O3/O4 tests:**
- `xtcpnl_ws_bridgefdb_test.go` and `_bridgemdb_test.go`.
- O3 rebuilds every request with the 7S builders.
- O4 checks each `-j` row's objects against the decoded replies.
- Counts are pinned.

**TestParseFdb / TestParseMdbGetReply / TestParseMdbDumpRouters:**

| description | input | expected |
|---|---|---|
| positive: bridge entry with all attributes | captured `fdbF` B | mac, master, vlan 10, NOARP, cacheinfo, flags_ext 0 |
| positive: vxlan entry | captured `fdbVx` | dst, port 4790, vni 200, src_vni 300, via, nhid |
| positive: activity_notify nest | captured F | notify true (NESTED flag masked) |
| positive: mdb dump with routers | captured `mdbM -d` | entries + router d1 |
| positive: mdb get reply | captured | one entry, no router |
| negative: body shorter than ndmsg / br_port_msg | 3 bytes | error |
| negative: truncated attribute | 3-byte tail | error |
| negative: `ENTRY_INFO` shorter than `br_mdb_entry` | 27 bytes | error (B59 pinned) |
| boundary: `LINK_NETNSID` -1 | crafted | -1 (s32), raw 0xffffffff |
| boundary: an empty `MDBA_MDB` nest | crafted | zero entries |
| corner: wrong-width `NDA_VLAN` (4 bytes) | crafted | reported; kept raw for the render |
| corner: one group split across two messages | crafted | both parts kept, in order |
| corner: an unknown NDA type | MAX+2 | ignored, siblings intact |

Also: `FuzzParseFdb` and `FuzzParseMdbGetReply`, seeded from the corpus; benchmarks; `TestNetlinkUniverse`
coverage.

### 7R — render: `fdb.go` and `mdb.go` in gobridge (V108)

**Behaviour to mirror:**
- **Dispatch** (`fdb.c:946`, `mdb.c:1080`): `fdb get` by prefix, `mdb get` exact; the writes stay
  `notImplemented`.
- **Statics on `runner`:** `fdbIndex`, `fdbMaster`, `fdbState` (OR-accumulating), `fdbVlan`, `fdbDynamic`,
  `mdbIndex`, `mdbVlan`. They are never reset, as in C (C16).
- **Exit paths:**
  - fdb: a failed dump is `exit(1)` with `[` left open.
  - mdb: a failed dump is `return -1`; under `-j` that is the `jsonw_destroy` assert abort, modelled with
    `errCrash` (rc 134, B57).
  - a failed get returns -2, so rc 254.
- **`print_fdb`:**
  - `-o` is ignored (a hard `\n`);
  - the reachable state prints `""` and leaves a trailing space;
  - `viaIfIndex` vs `viaIf`;
  - `used %d/%d` with `get_user_hz`;
  - the flags array is always present.
- **`print_mdb_entry`:**
  - the `index` key is JSON-only;
  - the source list's timers are unaligned and the `-s` timer is aligned;
  - the router ports are keyed by bridge name and only shown with `-d`;
  - `-o` gives `\`.
- **Live source:** `cmd/gobridge` works unchanged.
- **Docs:** update the package doc, `errNotImplemented`'s comment and the `gobridge.md` refusal list.

**Corpus:**
- `TestGobridgeCorpus` counts gain `bridgefdb: N` and `bridgemdb: M`.
- `TestGobridgeReadbacks` is enabled: all 376 must match.

**TestGobridgeFdbMdbUnit** (fakeSource):

| description | input | expected |
|---|---|---|
| positive: `fdb show` bridge entry | NEWNEIGH B | `B dev d1 vlan 10 master br0 static\n` |
| positive: `-j fdb show` | 2 entries | `[{…},{…}]`, `flags:[]` present |
| positive: `-s fdb` | cacheinfo 250/500 | `used 2/5 ` |
| positive: `-d mdb` with a source list | entry | ` filter_mode include source_list 10.0.0.1/0.00,…` |
| positive: `-d mdb` router ports | router nest | `router ports on br0: d1 ` |
| positive: `mdb get` | reply | flat array, no `router` key |
| negative: unknown fdb/mdb command | `fdb bogus` | `Command "bogus" is unknown, try "bridge fdb help".` rc 255 |
| negative: `fdb show dev nosuch` | — | nodev, rc 255, no dump sent |
| negative: `fdb show br nosuch` | — | `Cannot find bridge device "nosuch"`, rc 255 |
| negative: fdb dump error | NLMSG_ERROR | `Dump terminated`, rc 1, `[` open under `-j` |
| negative: mdb dump error under `-j` | error | assert abort modelled, rc 134 |
| negative: fdb get, kernel ENOENT | error | `Error: Fdb entry not found.` rc 254 |
| negative: writes refused | `fdb add …` | not implemented, rc 255, no request |
| boundary: empty dumps | DONE only | fdb: nothing / `[]`; mdb: `[{"mdb":[],"router":{}}]` |
| boundary: `state 0` | arg | no filter |
| boundary: `LINK_NETNSID` -1 | reply | text `-1`, JSON 4294967295 (B46) |
| corner: reachable state | NUD_REACHABLE | the line ends `"… \n"`, JSON `"state":""` |
| corner: unknown state 0x40 | — | `state=0x40` / `"0x40"` |
| corner: `filter_dynamic` | NOARP + PERMANENT | NOARP kept |
| corner: batch dev carry-over | 2 lines | the 2nd line hides the dev column |
| corner: L2 group `src` | AF_PACKET + SOURCE | `src (null)` text; a bare key in JSON (B58) |
| corner: router type 0 | TYPE 0 | `permanent` (B61) |

**Mutants:** 10, run under `systemd-run --user --scope -q -p MemoryMax=6G go test -timeout=180s`:
- drop the reachable `""`;
- `-o` honoured in fdb;
- reset the statics per line;
- `mdb get` accepted by prefix;
- drop `NDA_MASTER`;
- aligned source-list timers;
- dynamic filter dropping NOARP;
- the via key fixed;
- the router ports printed without `-d`;
- dump error → `exitCode(1)` for mdb.

Each must be killed. Coverage must stay ≥ 82%.

### 7B — bug hunt (DOC034): append to `upstream/iproute2-bridge-print-paths.md`

**Sweep:** go through every class in `bug-classes.md` (C1–C16) over `fdb.c`, `mdb.c` and the helpers they call
(`lib/utils.c`, `lib/libnetlink.c`, `lib/json_print.c`, `lib/json_writer.c`, `lib/ll_addr.c`, `lib/ll_map.c`).

**Per finding:**
- Check it at 7.2.0 and at HEAD (gh api on the GitHub mirror), recorded under "Still present".
- Give file:line, how it is reached, the row that pins it, and how gobridge handles it.
- The doc stays **"Not submitted to netdev"**.

**Leads from the pre-scan** (unverified; numbered B38+ when confirmed):

| lead | where | class | lead text | pinned by |
|---|---|---|---|---|
| F1 | fdb.c:360-365 | C9 | `dev`/`br` repeat silently override (no duparg); the vlan duparg tests the static | 7C rows |
| F2 | fdb.c:33,368,371 | C16 | `filter_index/master/state/vlan/dynamic` never reset: `state` ORs across lines, a 2nd `vlan` line dies with duparg, `fdb get dynamic` leaks into `show` | batch rows |
| F3 | fdb.c:229 | C14/C16 | the `dev` column is hidden whenever `filter_index` is set, stale included | batch row |
| F4 | fdb.c:207 | C14 | `dynamic` hides only PERMANENT and still shows NOARP static entries | `fdb show dynamic` |
| F5 | fdb.c:80-96 | C9 | `state s` matches `static`; `state 0` = no filter; `all` drops state-0 entries | rows |
| F6 | fdb.c:278-284 | C7 | `viaIfIndex` (uint) vs `viaIf` (string) by `LINK_NETNSID` presence | unit |
| F7 | fdb.c:57-78 | C7 | REACHABLE → `"state":""` and a trailing space; an unknown state is a hex string | `fdbF` dynamic row |
| F8 | fdb.c:291-294 | C2 | the s32 `LINK_NETNSID` goes through `print_uint` with `%d`: -1 vs 4294967295 | unit |
| F9 | fdb.c:127-144,300 | C2/C3 | `used %d/%d` of unsigned; the cacheinfo struct is cast with no length check | unit/fuzz |
| F10 | fdb.c:199-294 | C3 | every u16/u32 read is length-unchecked; `ll_addr_n2a` with a 0-length payload | unit |
| F11 | fdb.c:309, mdb.c:118 | C5 | a hard-coded `\n` ignores `-o` (fdb and mdb `-s` router lines) | `-o` rows |
| F12 | fdb.c:414-417 | C6 | `Dump terminated` → exit(1) with the JSON array open | unit |
| F13 | fdb.c:661-687 | C9/C10 | `fdb get`: "invalid VNI\n" double newline; vlan `atoi` into a short (65535 dropped, 70000 wraps); duparg2 before NEXT_ARG; a dead 2nd `dev` branch; unknown words become the address | 7C get rows |
| F14 | fdb.c:739, :174 | C10 | "An error :-)"; "Not RTM_NEWNEIGH" also printed for a DELNEIGH | source |
| M1 | mdb.c:448-461 | C9 | `mdb show` has no else: unknown words *and* `help` are ignored | rows |
| M2 | mdb.c:1097 | C9 | `mdb get` and `help` need an exact match, unlike fdb | rows |
| M3 | mdb.c:31,456 | C16 | `filter_index`/`filter_vlan` persist; a 2nd `vid` line dies with duparg | batch |
| M4 | mdb.c:475-498 + json_writer.c:122 | C12/C6 | a dump error under `-j` → `delete_json_obj` at depth>0 → assert abort | unit (live only if forceable) |
| M5 | mdb.c:202-214, 165 | C6 | `grp` NULL returns with the object open; an L2 entry's `src` → `inet_ntop` NULL → a bare JSON key / `(null)` | unit |
| M6 | mdb.c:310,103,338 | C3 | the `br_mdb_entry` and router-port ifindex are cast with no length or type check | unit/fuzz |
| M7 | mdb.c:98, 289-294 | C7 | router arrays keyed by bridge name; timers as padded strings (extends B34) | `-j -d -s` rows |
| M8 | mdb.c:87 | C14 | router type 0 (disabled) prints "permanent" | unit |
| M9 | mdb.c:883,671 | C9 | `mdb get vid` atoi into a short; `src_vni` has no 24-bit check | rows |
| M10 | mdb.c show vs get | C7 | the two JSON shapes differ (`[{mdb,router}]` vs a flat array) | rows |
| M11 | mdb.c:331 | C11 | `brifname` points into `ll_index_to_name`'s static buffer and may be clobbered within the loop | check, maybe drop |
| K4 | rtnetlink.c `valid_fdb_get_strict` | C15 | `fdb get br B dev D` is refused ("mutually exclusive") though the usage shows both | 7C row |
| K5 | br_mdb.c:382 vs vxlan_mdb.c:292 | C15 | the bridge mdb dump uses type GETMDB and family 0; vxlan uses NEWMDB with AF_BRIDGE | corpus |
| K6 | rtnetlink.c `rtnl_mdb_valid_dump_req` | C15 | the strict dump rejects an ifindex, so `mdb show dev` filters in userspace | note |

**Class update:** if a pattern repeats beyond C1–C16, add it to `bug-classes.md` (C17+). A candidate is "error
path leaves JSON writer depth > 0 → assert", if it isn't already covered by C6/C12.

### 7L — live diff (V109)

Run gobridge next to `bridge` in a named netns in the guest, over the `fdbF`, `fdbVx`, `mdbM` and `mdbVx`
fixtures: every 7C read command plus batch. The target is all identical, with exceptions named. A divergence is
fixed with a unit row added.

## Increment 25 — `bridge monitor` (V110–V114, DOC038)

`bridge monitor`, live and `file F`, with `-t`, `-j`, `-d`, `-s` and the batch forms, byte for byte. This finishes
gobridge's read side; only the writes are still refused. Planned 2026-12-03, after tc's increment 24, going
bottom-up. Leads are in [upstream/iproute2-bridge-monitor.md](upstream/iproute2-bridge-monitor.md) (B58-B76,
K10-K17), not submitted to netdev. The ledger rows in [gobridge-status.md](gobridge-status.md) have the detail.

| task | what | ledger |
|---|---|---|
| 25X | `nlmon.TstampText` (from goip); `xtcp2-nl-tcmon` made a generator; `xtcp2-nl-brmon-ws`, ready when the monitor's own socket (found by inode) is idle in recvmsg; `nix/checks/nlcap-brmon-ws.nix` | V110 |
| 25C | `ws/brmonitor`, 44 rows: 18 live over five fixtures, 12 file and batch rows over the live rows' own notifications, 14 negatives | V111 |
| 25P | `xtcpnl.BrEventKind`; `TestWsBrMonitor` decodes all 307 bridge events | V112 |
| 25R | `monitor.go` and `source_monitor.go`; corpus replay, 31 unit rows, a file fuzz, 8 mutants | V113 |
| 25B | the doc's HEAD check, summary and checklist; extension lines in [upstream/iproute2-bridge-print-paths.md](upstream/iproute2-bridge-print-paths.md) | DOC038 |
| 25L | gobridge next to `bridge` 7.2.0 on the workbench, every `brmonitor` row | V114 |

**How the clone is put together:**

- **Words:** do_monitor's order and matching (`f` is `file`; `vni` and `all` need the whole word). A selector
  zeroes the bind mask, and `all` restores `~RTMGRP_TC` with vlan, vni and the banner.
- **Live:** `MonitorSource.Subscribe` is rtnl_open on the mask, with `AddGroup` for BRVLAN (33) and TUNNEL (35).
  ll_init_map runs on the monitor's socket, then `nlmon` listens.
- **Replay:** a replay subscription plays the capture's notifications and answers the monitor's own dump from it.
- **File:** `nlmon.ReadFile`, every record to accept_msg. There's no ll_init_map, so names come from the main
  source.
- **Printing:** accept_msg dispatches on `xtcpnl.BrEventKind` to the show printers. Each calls `printHeaders`
  after its filters, as C does.
- **Batch state carried as bridge carries it:** the closed rth (B63), `prefix_banner` (B62), and a `-t` counter
  that every show zeroes (B64).
- **Crashes:** the crash bridge has on a crafted file (B20 through `monitor file`) is refused by name, as 6R's
  are.

## Increment 26 — writes: `bridge link set` and `bridge mst set` (V115–V119, DOC039)

gobridge's first writes, built only with the `gobridge_write` tag: `bridge link set` (and `change`) and `bridge mst
set`, each one RTM_SETLINK for PF_BRIDGE, byte for byte with bridge 7.2.0. The default `gobridge` stays untagged
and refuses them by name, as it refuses every other write. Planned 2026-12-04 after increment 25, going bottom-up:
the port first, then 27 vlan (add/del/set, global set), 28 vni, 29 fdb, 30 mdb. Leads are in
[upstream/iproute2-bridge-write.md](upstream/iproute2-bridge-write.md) (B77-B90, K18-K28). Two kernel defects have
their own docs: [kernel-bridge-setport-partial-apply.md](upstream/kernel-bridge-setport-partial-apply.md) (K25)
and [kernel-bridge-learning-sync-ignored.md](upstream/kernel-bridge-learning-sync-ignored.md) (K27). None is
submitted to netdev. The ledger rows in [gobridge-status.md](gobridge-status.md) have the detail.

| task | what | ledger |
|---|---|---|
| 26X | the `gobridge_write` tag wired as `gotc_write` is; no-write-encoders over internal/gobridge; `send_write.go` (dry-run delivery); `LiveSource.Talk` refuses anything but a GET in every build | V115 |
| 26C | `ws/brlinkwrite`, 141 rows over five fixtures: 92 accepted writes with readbacks, 46 refusals, 3 `-force` batches; two batches on one boot | V116 |
| 26P | `pkg/xtcpnl/xtcpnl_bridge_write.go` (tagged); `TestWsBrLinkWrite` rebuilds all 118 captured SETLINKs and checks 91 against the kernel's readback | V117 |
| 26W | `link_write.go` and `mst_write.go`; the corpus replay, 77 unit rows, a fuzz, 8 mutants | V118 |
| 26B | the doc's HEAD check; K25 and K27 written up on their own; B64's extension line | DOC039 |
| 26L | gobridge next to `bridge` 7.2.0 on the workbench, every `brlinkwrite` row | V119 |

**The dry-run model** (gotc's, from increment 17):

- **Nothing is applied.** A replay source matches the request with bridge's, byte for byte (seq and pid aside),
  and answers with the recorded ack, so a NAK prints as bridge prints it (`RTNETLINK answers: …`, or the extack)
  and returns -1.
- **On the kernel socket,** the request goes to the file `GOBRIDGE_WRITE_OUT` names, truncated by the run's first
  write. Without that variable, gobridge refuses with `ErrWriteNotApplied` (rc 1).
- **The socket never carries a write.** `LiveSource.Talk` refuses anything but an RTM_GET*, whatever the build.

**How the clone is put together:**

- **Words:** brlink_modify's strcmp, in its order. An unknown word is usage (B85); `dev` is checked after the loop
  (B90).
- **Values are narrowed as the C narrows them,** through `pkg/cint`: `atoi` into `__s8` (mcast_router, B77), `__u32`
  (cost, sent only when > 0, B78) and `__s16` (priority, B79), `strtol` into `__s8` (state, B80), `get_s32`
  (mcast_max_groups, B83) and `get_u32` (backup_nhid).
- **parse_on_off's failure is `retCode(-EINVAL)`:** rc 234, and a `-force` batch carries on (B84).
- **The request:** `xtcpnl.BuildBrLinkWriteRequest` writes PROTINFO always, even empty (B82), and with NLA_F_NESTED.
  It writes AF_SPEC only for a flag or a mode, and without NLA_F_NESTED. `hwmode` assigns the flags (B81).
- **mst set:** unknown words are ignored; the MSTI check reads the state (B86); the MSTI is a `__u16` (B87).
  `mst s` is a set, because do_mst matches set before show (B88).

## Increment 27 — writes: `bridge vlan add`, `del`, `set` and `global set` (V120–V124, DOC040)

The next layer up from increment 26, again built only with `gobridge_write`:

- `bridge vlan add` and `del` (vlan_modify) send RTM_SETLINK or RTM_DELLINK with `IFLA_AF_SPEC`.
- `bridge vlan set` (vlan_option_set) and `bridge vlan global set` (vlan_global_option_set) send RTM_NEWVLAN, which
  27X admitted to the write gate.

Each is byte for byte with bridge 7.2.0; the default `gobridge` refuses them by name. Leads are in
[upstream/iproute2-bridge-write.md](upstream/iproute2-bridge-write.md), increment 27 (B91–B106, K29–K44). Three
kernel defects have their own docs, none submitted to netdev:

- [kernel-bridge-dellink-drops-extack.md](upstream/kernel-bridge-dellink-drops-extack.md) (K29);
- [kernel-bridge-vlan-del-missing-acked.md](upstream/kernel-bridge-vlan-del-missing-acked.md) (K30);
- [kernel-bridge-vlan-interval-readback-overflow.md](upstream/kernel-bridge-vlan-interval-readback-overflow.md)
  (K44).

The vlan paths' partial applies (K31, K34, K36, K40, K42) are added to
[kernel-bridge-setport-partial-apply.md](upstream/kernel-bridge-setport-partial-apply.md).

| task | what | ledger |
|---|---|---|
| 27X | RTM_NEWVLAN admitted (`br_vlan_msg` in `FamilyHdrLen`); vlan.go's three refusals dispatched to `vlanModify`, `vlanSet`, `vlanGlobalSet`; the doc's predicted leads | V120 |
| 27C | `ws/brvlanwrite`, 227 rows over nine fixtures: 121 accepted writes with readbacks, 106 refusals, 12 batches; two batches on one boot | V121 |
| 27P | `BuildBrVlanModifyRequest` and `BuildBrVlanOptsRequest` (tagged); `TestWsBrVlanWrite` rebuilds every captured write and checks every accepted one against the kernel's readback | V122 |
| 27W | `vlan_write.go`; the corpus replay (230 rows with B106's three), 100 unit rows, a fuzz, 8 mutants | V123 |
| 27B | the doc's HEAD check and extension lines; K29, K30, K44 on their own (written in 27C) | DOC040 |
| 27L | gobridge next to `bridge` 7.2.0 on the workbench, every `brvlanwrite` row | V124 |

**How the clone is put together:**

- **The dry run is increment 26's.** `deliverWrite` and `GOBRIDGE_WRITE_OUT` are unchanged. Every gobridge write
  shares that one copy, so no shared package is needed yet (send_write.go's comment, corrected in 27X).
- **Words:**
  - add and del take strcmp keywords. A prefix of `help` swallows the next word (B100), and anything else is
    ignored.
  - set does the same, with the device looked up as the loop reads `dev` (B89's fifth text).
  - global set reads its 13 options from a table of attribute and width, with an exact `help`.
- **Values are narrowed as the C narrows them,** through `pkg/cint`:
  - `vid` is `atoi` into a short, `-1` meaning "not given" (B91–B95).
  - add keeps the range state across a repeated `vid` (B96), and global set keeps `vid_end` for the whole command
    (B97).
  - `state` is strtol into a u8 (B102), and every number goes through get_u8/u16/u32/u64 with base 0 and a sign
    (B104, B105).
- **Errors:**
  - parse_on_off's failure is `retCode(-EINVAL)` (rc 234; `-force` carries on), where `invarg` is `exitCode(255)`
    and ends the batch (B103).
  - add's checks run after the loop, in C's order; set's and global set's vid checks run in the loop.
- **The request:**
  - `BuildBrVlanModifyRequest` writes AF_SPEC without NLA_F_NESTED and `IFLA_BRIDGE_FLAGS` only when non-zero. It
    then writes VLAN_INFO, or TUNNEL_INFO in its place: flags dropped, one vid dropping the end id (B98).
  - `BuildBrVlanOptsRequest` writes the ENTRY or GLOBAL_OPTIONS nest with NLA_F_NESTED and the options as an
    ordered list, so repeats survive.
  - `vlanOpts.add` keeps addattr_l's running length and bounds (1048; 1024 for global set's options). It drops an
    option past the bound with C's message and sends the rest (B106).

## Increment 28 — writes: `bridge vni add` and `del` (V126–V130, DOC041)

The last two writes in `bridge/vni.c`, again built only with `gobridge_write`:

- `bridge vni add` (vni_modify) sends RTM_NEWTUNNEL, and `bridge vni del`/`delete` send RTM_DELTUNNEL, which 28X
  admitted to the write gate.

Each is byte for byte with bridge 7.2.0; the default `gobridge` refuses them by name. Leads are in
[upstream/iproute2-bridge-write.md](upstream/iproute2-bridge-write.md), increment 28 (B107–B113, K45–K53). Two kernel
notes stand on their own, none submitted to netdev:

- [kernel-vxlan-vnifilter-vni-unbounded.md](upstream/kernel-vxlan-vnifilter-vni-unbounded.md) (K45 and K52);
- K47 (the vni range's partial apply) is added to
  [kernel-bridge-setport-partial-apply.md](upstream/kernel-bridge-setport-partial-apply.md).

K53 (a 7.3.1 fdb duplicate on re-add) is fixed upstream by `b0e75977c688` (v7.4-rc1), so it is a note only.

| task | what | ledger |
|---|---|---|
| 28X | RTM_NEWTUNNEL and RTM_DELTUNNEL admitted (`tunnel_msg` in `FamilyHdrLen`); vni.go's three refusals dispatched to `vniModify`; the doc's predicted leads | V126 |
| 28C | `ws/brvniwrite`, 107 rows over six fixtures: 54 accepted writes with readbacks, 53 refusals, 8 batches; two batches on one boot | V127 |
| 28P | `BuildBrVniWriteRequest` (tagged); `TestWsBrVniWrite` rebuilds every captured write and checks every accepted one against the kernel's readback | V128 |
| 28W | `vni_write.go`; the corpus replay (107 rows), 28 unit rows, the bound and batch tables, a fuzz, 7 mutants | V129 |
| 28B | the doc's HEAD check and extension lines; K45/K52 on their own, K47 added to the partial-apply note | DOC041 |
| 28L | gobridge next to `bridge` 7.2.0 on the workbench, every `brvniwrite` row | V130 |

**How the clone is put together:**

- **The dry run is increment 26's,** unchanged: `deliverWrite` and `GOBRIDGE_WRITE_OUT`.
- **Words:** vni_modify takes exact strcmp keywords (dev, vni, group, remote, help). A second `vni`, or a second
  `group`/`remote`, is `duparg`; `dev` repeats, the last winning; `help` anywhere is usage; anything else is skipped
  (B113). The device is looked up after the request is built (B110's overflow precedes it).
- **The address** (group and remote) is `get_addr(AF_UNSPEC)`, copied from goip since gobridge may not import it:
  `default`/`all`/`any` are AF_UNSPEC and send a type-0 attribute (B111), a `:` is IPv6, else IPv4 by get_addr_ipv4's
  inet_aton rules; a bad address exits 1 (B112); `group` must be multicast (B111).
- **Values:** `vni` is `atoi` into a `__u32` with the long clamp (B107, and the atoi fix for K52), END only when
  non-zero (B108), the comma list and ranges undocumented (B109), the group in every nest (B113).
- **The request and B110:** `parseVniFilter` mirrors libnetlink's two bounds (nest 1048, child 1024), drops a child
  past 1024 with C's message (empty nests at items 84–90), and at the item whose nest header passes 1048 reproduces
  bridge's stack-protector abort (the stack-smashing line and exit 134) instead of corrupting memory.

## Increment 29 — writes: `bridge fdb add`, `append`, `replace`, `del` and `flush` (V132–V136, DOC042)

The fdb writes in `bridge/fdb.c`, again built only with `gobridge_write`:

- `bridge fdb add`, `append` and `replace` (fdb_modify) send RTM_NEWNEIGH with CREATE|EXCL, CREATE|APPEND or
  CREATE|REPLACE; `del`/`delete` send RTM_DELNEIGH with no flags.
- `bridge fdb flush` (fdb_flush) sends one RTM_DELNEIGH with NLM_F_BULK.

The write gate already admitted both types (goip's neigh writes), so 29X changed no gate. Each request is byte for
byte with bridge 7.2.0; the default `gobridge` refuses them by name. Leads are in
[upstream/iproute2-bridge-write.md](upstream/iproute2-bridge-write.md), increment 29 (B114–B127, K54–K69). Four kernel
notes stand on their own, none submitted to netdev:

- [kernel-fdb-bulk-flush-deletes-local.md](upstream/kernel-fdb-bulk-flush-deletes-local.md) (K60: a filterless flush
  takes the bridge's own MACs);
- [kernel-vxlan-fdb-delete-nomatch-success.md](upstream/kernel-vxlan-fdb-delete-nomatch-success.md) (K62);
- [kernel-vxlan-fdb-update-existing.md](upstream/kernel-vxlan-fdb-update-existing.md) (K63);
- [kernel-vxlan-fdb-src-vni-unreachable.md](upstream/kernel-vxlan-fdb-src-vni-unreachable.md) (K69, found by the
  capture);
- K54, K55 and K61 (master+self, the vid-0 copies and the bulk flush) are added to
  [kernel-bridge-setport-partial-apply.md](upstream/kernel-bridge-setport-partial-apply.md).

| task | what | ledger |
|---|---|---|
| 29X | preferred_family stored; `NDA_NDM_*_MASK`; the fdb dispatch stubs; the doc's predicted leads | V132 |
| 29C | `ws/brfdbwrite`, 241 rows over six fixtures: 143 accepted writes with readbacks, 98 refusals, 13 batches; two batches on one boot | V133 |
| 29P | `BuildBrFdbWriteRequest` and `BuildBrFdbFlushWriteRequest` (tagged); `TestWsBrFdbWrite` rebuilds all 392 captured fdb writes (brfdbwrite and 7_3_0's fdbbr/fdbvx) | V134 |
| 29W | `fdb_write.go`; the corpus replay (241 rows, and 7_3_0's 199), 108 unit rows, a fuzz, 8 mutants | V135 |
| 29B | the doc's HEAD check and extension lines; K60, K62 and K63 on their own; K54/K55/K61 added to the partial-apply note | DOC042 |
| 29L | gobridge next to `bridge` 7.2.0 on the workbench, every `brfdbwrite` row; it found and fixed two live-only gobridge bugs (the services symlink, and the missing NETLINK_GET_STRICT_CHK that let the kernel drop `fdb show br`'s filter) | V136 |

**How the clone is put together:**

- **The dry run is increment 26's,** unchanged: `deliverWrite` and `GOBRIDGE_WRITE_OUT`.
- **fdb_modify's words:** exact keywords first (dev, dst, nhid, port, vni, src_vni, via, self), then the prefixes
  in C's order (master, router, local/permanent, temp/static, dynamic, vlan, use, extern_learn, sticky), then the
  exact ext words. Any other word is the address (`to` optional, a prefix of help the usage, a second one duparg2
  `to`). The states OR together, so order decides (B124).
- **fdb_flush's words** are all exact, each state and flag word's arithmetic copied literally (`dynamic`'s
  precedence included, B118); `help` swallows the next word (B117).
- **The shorts:** both `vlan`s and flush's `brport` ifindex are C `short`s, so a negative value sends nothing and
  widens the scope (B114–B116).
- **The address** is `get_addr(preferred_family)`: 28's AF_UNSPEC copy generalized, with `-4`/`-6`/`-family` now
  stored by the option parser (29X). The vni writes keep AF_UNSPEC and replay unchanged.
- **`port NAME`** is `getservbyname(NAME, "udp")` over the services file (`/etc/services`, read through `os.Root`),
  which the corpus replay points at a fixture with the guest's vxlan and domain lines.
- **Exit paths:** `via nosuch` exits and ends a `-force` batch, while `dev nosuch` returns; `dst foo` exits 1
  (B121, B122).
