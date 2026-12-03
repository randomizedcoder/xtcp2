# iproute2 `bridge monitor`: groups a bare monitor never joins, word order that matters, `-j` ignored, a file mode that ignores its selectors, and statics that outlive their command

**Status (2026-12-03, increment 25):**

- **Not submitted to netdev.** These are drafts for the user's review, recorded here only, like the other write-ups in
  this directory. No patch, no PR, no sign-off.
- **Source:**
  - Line numbers are iproute2 **v7.2.0** (`880505966c17`, 2026-08-17): `bridge/monitor.c`, `bridge/bridge.c`,
    `bridge/link.c`, `bridge/fdb.c`, `bridge/mdb.c`, `bridge/vlan.c`, `bridge/vni.c`, `lib/libnetlink.c`,
    `lib/ll_map.c` and `lib/utils.c`, read with `git show v7.2.0:<path>`. That is the version the corpus is captured
    with.
  - **"At HEAD"** is checked in 25B (DOC035) against the GitHub mirror's `main`.
- **How they were found:** in increment 25 ([gobridge.md](../gobridge.md), [gobridge-status.md](../gobridge-status.md)).
  - The plan's bug-class sweep listed leads B58–B75 and kernel notes K10–K16. The numbers continue
    [iproute2-bridge-print-paths.md](iproute2-bridge-print-paths.md) (B1–B57, K1–K9), so B and K stay unique across
    the bridge docs.
  - Each lead below is **predicted** until a `ws/brmonitor` row (25C, V111) confirms, corrects or drops it.
- **Kernel cross-check:** `net/bridge/br_netlink.c`, `br_if.c`, `br_fdb.c`, `br_mdb.c`, `br_vlan.c`,
  `br_vlan_options.c` and `drivers/net/vxlan/vxlan_vnifilter.c` at v7.4-rc4.
- **Corpus:** `pkg/xtcpnl/testdata/7_3_1/ws/brmonitor/`, cited below as `brmonitor/<id>` (25C).

## Contents

- [Summary](#summary)
- [B58, B68. The groups a monitor joins](#b58-b68-the-groups-a-monitor-joins)
- [B59, B60, B72. Arguments](#b59-b60-b72-arguments)
- [B61, B71. `-j` ignored](#b61-b71--j-ignored)
- [B62–B64, B69, B74. State that outlives its command](#b62b64-b69-b74-state-that-outlives-its-command)
- [B65, B66, B75. File mode](#b65-b66-b75-file-mode)
- [B67, B70, B73. The printers in monitor mode](#b67-b70-b73-the-printers-in-monitor-mode)
- [K10–K16. Kernel notes](#k10k16-kernel-notes)
- [Bug-class candidates](#bug-class-candidates)

## Summary

| ID | File:line (v7.2.0) | Class | Finding | Pinned by | Status | At HEAD | gobridge |
|---|---|---|---|---|---|---|---|
| B58 | monitor.c:80, :108-112 | C9, C14 | A bare monitor joins neither RTNLGRP_BRVLAN nor RTNLGRP_TUNNEL; only `all`, `vlan` and `vni` do | 25C | predicted | 25B | copied |
| B59 | monitor.c:90-113 | C9 | `f` is `file`, not `fdb`; `vni` and `all` need the whole word | 25C | predicted | 25B | copied |
| B60 | monitor.c:93-112 | C9 | Word order changes the groups: `all link` is the link group with `all`'s banners | 25C | predicted | 25B | copied |
| B61 | monitor.c (do_monitor) | C5 | `-j` prints text: no JSON object is ever opened | 25C | predicted | 25B | copied |
| B62 | monitor.c:25, :112 | C16 | `prefix_banner` is never reset; later batch lines print `[LINK]`, `[NEIGH]`… | 25C | predicted | 25B | copied |
| B63 | monitor.c:87; libnetlink.c | C16 | `rtnl_close(&rth)` closes the batch's socket; the file branch never reopens it | 25C | predicted | 25B | copied |
| B64 | fdb.c:949, link.c:691, mdb.c:1083, vlan.c:1346, vni.c:389 | C16 | Every show command zeroes `timestamp`, so a later `monitor` line prints no stamps | 25C | predicted | 25B | copied |
| B65 | monitor.c:133-145 | C14 | File mode ignores the selectors | 25C | predicted | 25B | copied |
| B66 | monitor.c:133-145; ll_map.c | C14 | File mode resolves names against the live host, not the recording | 25C | predicted | 25B | copied |
| B67 | link.c:252 | C14 | `print_linkinfo` takes AF_UNSPEC: every netdev event prints as a bridge link line | 25C | predicted | 25B | copied |
| B68 | monitor.c:80 | C14 | `~RTMGRP_TC` joins about 30 unrelated groups, read and dropped | source | predicted | 25B | copied |
| B69 | batch | C16 | An earlier show line's filters apply to a later `monitor` line | 25C | predicted | 25B | copied |
| B70 | vlan.c:1071 | C14 | The vlan monitor resets the current port without closing it | 25C | predicted | 25B | copied |
| B71 | mdb.c:430-433 | C6 | `print_mdb_mon`'s non-JSON branch is dead because of B61 | source | predicted | 25B | — |
| B72 | monitor.c:29; bridge.8 | C10 | The usage hides `file`'s argument; `help` exits 255; the man page omits `vni` and `file` | 25C | predicted | 25B | copied |
| B73 | monitor.c:63 | C10 | Unknown message types are dropped silently | 25C | predicted | 25B | copied |
| B74 | batch | C16 | A live `monitor` line never returns, so the batch's later lines never run | source | predicted | 25B | copied |
| B75 | monitor.c:51, :70 | C14 | `-t` in file mode stamps each record with the current time | 25C | predicted | 25B | copied |
| K10 | br_netlink.c:786-804 | kernel | `bridge vlan add` sends RTM_NEWLINK AF_BRIDGE and RTM_NEWVLAN | 25C | predicted | 25B | — |
| K11 | br_if.c:351 | kernel | A port add sends RTM_NEWLINK AF_UNSPEC and AF_BRIDGE; a delete RTM_DELLINK AF_BRIDGE | 25C | predicted | 25B | — |
| K12 | br_vlan.c:2004 | kernel | A vlan range add is one RTM_NEWVLAN with a range entry | 25C | predicted | 25B | — |
| K13 | vxlan_vnifilter.c:758 | kernel | A vni range add is one RTM_NEWTUNNEL per VNI | 25C | predicted | 25B | — |
| K14 | br_mdb.c:544, :640 | kernel | mdb add and delete send one MDBA_MDB entry; a router port change MDBA_ROUTER | 25C | predicted | 25B | — |
| K15 | br_fdb.c:199 | kernel | AF_INET neighbour events arrive on RTNLGRP_NEIGH too | 25C | predicted | 25B | — |
| K16 | br_fdb.c | kernel | An fdb replace is one RTM_NEWNEIGH, with no RTM_DELNEIGH first | 25C | predicted | 25B | — |

## B58, B68. The groups a monitor joins

`do_monitor` starts from `groups = ~RTMGRP_TC` (monitor.c:80). The legacy bitmask covers groups 1 to 32, so
RTNLGRP_BRVLAN (33) and RTNLGRP_TUNNEL (35) are never in it. Only `vlan`, `vni` and `all` join them, through
`rtnl_add_nl_group` (monitor.c:150-158).

- **B58 (predicted):** a bare `bridge monitor` and `bridge monitor all` differ on the same trigger. On
  `bridge vlan add vid 10 dev p0`, the bare monitor prints only the RTM_NEWLINK AF_BRIDGE line, and `all` prints that
  line and the `[VLAN]` event too. Neither the usage nor bridge.8 says that the bare form is not "everything".
- **B68 (predicted, source):** the same mask joins about 30 groups that no printer handles (addresses, routes,
  netconf, nsid…). Each message wakes the monitor and is dropped in `accept_msg`'s `default`, which under load adds
  ENOBUFS risk. This is source only; no row loads the monitor.

## B59, B60, B72. Arguments

- **B59 (predicted):** `file`, `link`, `fdb`, `mdb` and `vlan` go through `matches()` in that order, so `f` is
  `file` and takes the next word (`bridge monitor f` → `Command line is not complete. Try option "help"`, rc 255),
  `fd` is `fdb`, and `v` is `vlan`. `vni` and `all` are `strcmp`, so `vn` and `a` are
  `Argument "…" is unknown, try "bridge monitor help".`, rc 255.
- **B60 (predicted):** `link`, `fdb`, `mdb`, `vlan` and `vni` set `groups = 0`; `all` sets it back to `~RTMGRP_TC`.
  `all` also sets `lvlan`, `lvni` and `prefix_banner`, which nothing clears. So `monitor all link` joins only the
  link group plus BRVLAN and TUNNEL, with banners on, while `monitor link all` joins everything.
- **B72 (predicted):** the usage line `bridge monitor [file | link | fdb | mdb | vlan | vni | all]` does not say
  that `file` takes a name. `help` prints it and exits 255 (C8). bridge.8 lists neither `vni` nor `file FILE`.

## B61, B71. `-j` ignored

- **B61 (predicted):** `do_monitor` never calls `new_json_obj`, so `is_json_context()` stays false in every printer,
  and `bridge -j monitor …` prints the text form.
- **B71 (predicted, source):** `print_mdb_mon` (mdb.c:430-433) prints the header and "Deleted " outside any JSON
  object. With B61 the JSON side never runs, so the branch is dead. It is dropped unless a 25C row reaches it.

## B62–B64, B69, B74. State that outlives its command

These extend [B28, B29](iproute2-bridge-print-paths.md#b28-b29-batch-lines-inherit-the-previous-lines-filters) and
[B30](iproute2-bridge-print-paths.md#b30-a-failed-dump-ends-a--force-batch).

- **B62 (predicted):** `prefix_banner` is a file static set by `all` and never reset. In `bridge -batch`,
  `monitor file F all` followed by `fdb show` or `link show` makes those lines print `[NEIGH]` or `[LINK]`, because
  their printers call `print_headers` too.
- **B63 (predicted):** `do_monitor` starts with `rtnl_close(&rth)`, which closes the socket `bridge.c` opened for the
  whole batch. The file branch never opens another, so a later dump line fails with
  `Cannot send dump request: Bad file descriptor`.
- **B64 (predicted):** `fdb show`, `link show`, `mdb show`, `vlan show` and `vni show` each set `timestamp = 0`. So
  `bridge -t -batch` with `fdb show` and then `monitor file F` prints no stamps on the monitor line.
- **B69 (predicted):** the show commands' filters (`filter_index`, `filter_vlan`, `filter_state`, `filter_dynamic`,
  `filter_dev_index`, `filter_master_index`) are statics too, and the printers apply them in monitor mode. So
  `fdb show dev p0` followed by `monitor file F` prints only p0's fdb events.
- **B74 (predicted, source):** a live `monitor` line runs `rtnl_listen` until a signal, so the batch's later lines
  never run, and nothing says so.

## B65, B66, B75. File mode

- **B65 (predicted):** the file branch (monitor.c:133-145) hands every record to `accept_msg`, whatever words were
  given. `bridge monitor file F link` prints fdb, mdb, vlan and vni records too.
- **B66 (predicted):** the file branch never runs `ll_init_map`, so a `master` or port name is resolved on demand
  against the live host (`ll_link_get` opens its own socket), not against the recording.
- **B75 (predicted):** with `-t`, every record in a file gets `print_timestamp`'s current time, and the file's own
  NLMSG_TSTAMP records print as well.

## B67, B70, B73. The printers in monitor mode

- **B67 (predicted):** `print_linkinfo` (link.c:252) accepts AF_UNSPEC as well as AF_BRIDGE, so `monitor link` prints
  every netdev event, such as `ip link add type dummy` or an MTU change, as a bridge link line.
- **B70 (predicted):** `print_vlan_rtm` in monitor mode resets `vlan_rtm_cur_ifidx = -1` (vlan.c:1071) without
  `close_vlan_port`, so each event opens the port block again. The text layout is confirmed in 25C.
- **B73 (predicted):** `accept_msg`'s `default` drops unknown types silently, where `ip monitor` and `tc monitor`
  print a line for them.

## K10–K16. Kernel notes

Read at v7.4-rc4. K1–K9 are in
[iproute2-bridge-print-paths.md](iproute2-bridge-print-paths.md#k1-k2-k3-kernel-notes).

- **K10 (predicted):** `bridge vlan add` goes through RTM_SETLINK, and sends both RTM_NEWLINK AF_BRIDGE on
  RTNLGRP_LINK (`br_ifinfo_notify`) and RTM_NEWVLAN on RTNLGRP_BRVLAN (`br_vlan_notify`, br_netlink.c:786-804).
- **K11 (predicted):** a port add sends RTM_NEWLINK in both AF_UNSPEC and AF_BRIDGE; a port delete sends RTM_DELLINK
  AF_BRIDGE (br_if.c:351).
- **K12 (predicted):** a vlan range add sends one RTM_NEWVLAN with a range entry.
- **K13 (predicted):** a vni range add sends one RTM_NEWTUNNEL per VNI (vxlan_vnifilter.c:758 is in a loop).
- **K14 (predicted):** mdb add, replace and delete each send one RTM_NEWMDB or RTM_DELMDB with one MDBA_MDB entry,
  and a router-port change sends MDBA_ROUTER (`br_rtr_notify`).
- **K15 (predicted):** AF_INET neighbour events come in on RTNLGRP_NEIGH too; `print_fdb` drops them silently.
- **K16 (predicted):** an fdb replace sends one RTM_NEWNEIGH, with no RTM_DELNEIGH first.

## Bug-class candidates

For the user; [bug-classes.md](bug-classes.md) is left untouched.

- A library close on a handle the whole batch shares, inside one command, which breaks the lines after it (B63).
- A mode switch (file against live) that silently drops the user's selectors (B65).
