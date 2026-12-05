# iproute2 `bridge monitor`: groups a bare monitor never joins, word order that matters, `-j` ignored, a file mode that ignores its selectors, and statics that outlive their command

**Status (2026-12-04, increment 25):**

- **Not submitted to netdev.** These are drafts for the user's review, recorded here only, like the other write-ups in
  this directory. No patch, no PR, no sign-off.
- **Source:**
  - Line numbers are iproute2 **v7.2.0** (`880505966c17`, 2026-08-17): `bridge/monitor.c`, `bridge/bridge.c`,
    `bridge/link.c`, `bridge/fdb.c`, `bridge/mdb.c`, `bridge/vlan.c`, `bridge/vni.c`, `lib/libnetlink.c`,
    `lib/ll_map.c` and `lib/utils.c`, read with `git show v7.2.0:<path>`. That is the version the corpus is captured
    with.
  - **"At HEAD"** is the [HEAD check](#head-check) (25B, DOC038): every B lead is still present, and every K
    note's kernel code is unchanged.
- **How they were found:** in increment 25 ([gobridge.md](../gobridge.md), [gobridge-status.md](../gobridge-status.md)).
  - The plan's bug-class sweep listed leads B58–B75 and kernel notes K10–K16. The numbers continue
    [iproute2-bridge-print-paths.md](iproute2-bridge-print-paths.md) (B1–B57, K1–K9), so B and K stay unique across
    the bridge docs.
  - 25C (V111) settled each lead against a `ws/brmonitor` row: 20 confirmed, B62 and K11 corrected, B71 dropped,
    B68 and B74 source only, and B76 and K17 new. Each entry keeps its prediction where the capture differed.
  - 25P (V112) decoded every notification in the corpus; none was rejected, and K11 gained a detail.
  - 25R (V113) cloned the monitor in gobridge. Its fuzz run found B20 reachable through `monitor file`
    ([B65's section](#b65-b66-b75-file-mode)).
  - 25L (V114) ran gobridge beside `bridge` 7.2.0 on the workbench, every row, live rows side by side: identical on
    44 of 44 in two batches, and `bridge` identical to its corpus on 44 of 44. That repeat was on the corpus's own
    boot, not a second one (the VM is shared and was not rebooted). No lead or K note behaved differently live, and
    nothing new was found; B66 was also seen with the ifindexes shifted.
- **Kernel cross-check:** `net/bridge/br_netlink.c`, `br_if.c`, `br_fdb.c`, `br_mdb.c`, `br_vlan.c`,
  `br_vlan_options.c` and `drivers/net/vxlan/vxlan_vnifilter.c` at v7.4-rc4.
- **Corpus:** `pkg/xtcpnl/testdata/7_3_1/ws/brmonitor/`, cited below as `brmonitor/<id>` (25C).

## Contents

- [HEAD check](#head-check)
- [Summary](#summary)
- [B58, B68. The groups a monitor joins](#b58-b68-the-groups-a-monitor-joins)
- [B59, B60, B72. Arguments](#b59-b60-b72-arguments)
- [B61, B71. `-j` ignored](#b61-b71--j-ignored)
- [B62–B64, B69, B74. State that outlives its command](#b62b64-b69-b74-state-that-outlives-its-command)
- [B65, B66, B75. File mode](#b65-b66-b75-file-mode)
- [B67, B70, B73, B76. The printers in monitor mode](#b67-b70-b73-b76-the-printers-in-monitor-mode)
- [K10–K17. Kernel notes](#k10k17-kernel-notes)
- [Bug-class candidates](#bug-class-candidates)

## HEAD check

Checked 2026-12-04 (25B, DOC038).

- **iproute2:** the GitHub mirror's `main`, `d7e038f99479` (2026-12-02), is 98 commits past v7.2.0.
  - `bridge/monitor.c`, `bridge/link.c`, `bridge/fdb.c`, `bridge/mdb.c`, `bridge/vlan.c`, `lib/ll_map.c` and
    `man/man8/bridge.8` are byte-identical to v7.2.0. In `bridge/`, the only change is `1392041d`, which fixes the
    typo in vni.c's "Dump ternminated", half of B3 (recorded on B3 in [iproute2-bridge-print-paths.md](iproute2-bridge-print-paths.md#b3-message-typos-dump-ternminated-cannon-send-dump-request)). No lead here is affected.
  - In `lib/utils.c`, `print_timestamp` and `print_nlmsg_timestamp` are unchanged (B64, B75). The commits there are
    `getcmdline` (`fde561a2`, `e11870d5`) and `resolve_address`.
  - `include/libnetlink.h` gains RTM_GETMULTICAST helpers (`b8cdda55`) and loses a cast (`65af2682`).
    `NLMSG_TSTAMP` and `rtnl_add_nl_group` are unchanged.
  - Four commits touch `lib/libnetlink.c`. Each was checked against every lead:
    - `255cac0a`: `rtnl_open` connects the socket to the kernel. Notifications come from port 0, so a live
      monitor still receives them.
    - `9a5e7be5`: the sequence number is a counter, not `time(NULL)`.
    - `9bfcf248`: `rtnl_listen` and `__rtnl_recvmsg` drop datagrams that a non-kernel sender sent.
    - `c6d58ffb`: the NLMSG_OK loops change. `rtnl_listen`'s `!!!malformed message: len=N` (exit 1) becomes
      `!!!Remnant of size N` (still exit 1). That path is live only; no row reaches it. ng-009 and ng-010 are file
      mode, and `rtnl_from_file` is unchanged.

    `rtnl_close` still sets `fd = -1`, so B63 is present. None of the four touches the group arithmetic, the file
    branch or the printers, so **every B lead is still present at HEAD**. B71 stays dropped.
- **Linux:** torvalds `master`, `007722b8211f` (2026-12-03, the net-7.4-rc6 merge).
  - Since v7.4-rc4, `net/bridge/` has two commits:
    - `da4a53461d46` ("bridge: mcast: Fix source list rollback on failure", `br_mdb.c`). It changes only the
      rollback of a failed add or replace with a source list. K14's rows are successful adds, deletes and router
      changes, so K14 is unaffected.
    - `75dc1bad7897`: bridge netfilter conntrack.
  - `drivers/net/vxlan/vxlan_vnifilter.c`, `include/uapi/linux/rtnetlink.h` and `include/uapi/linux/if_bridge.h`
    have no commits. **Every K note's code is unchanged.**

## Summary

| ID | File:line (v7.2.0) | Class | Finding | Pinned by | Status | At HEAD | gobridge |
|---|---|---|---|---|---|---|---|
| B58 | monitor.c:80, :108-112 | C9, C14 | A bare monitor joins neither RTNLGRP_BRVLAN nor RTNLGRP_TUNNEL; only `all`, `vlan` and `vni` do | ec-008, ec-009 | confirmed | present | copied |
| B59 | monitor.c:90-113 | C9 | `f` is `file`, not `fdb`; `vni` and `all` need the whole word | ng-002, ng-003, ng-005, ng-006, ec-012, ec-013 | confirmed | present | copied |
| B60 | monitor.c:93-112 | C9 | Word order changes the groups: `all link` is the link group with `all`'s vlan, vni and banners | ec-010, ec-011 | confirmed | present | copied |
| B61 | monitor.c (do_monitor) | C5 | `-j` prints text: no JSON object is ever opened | ec-016, ec-023 | confirmed | present | copied |
| B62 | monitor.c:25, :112 | C16 | `prefix_banner` is never reset: a later `monitor` line in the batch prints `[LINK]`, `[NEIGH]`… | ec-028, ng-013 | corrected | present | copied |
| B63 | monitor.c:87; libnetlink.c:185 | C16 | `rtnl_close(&rth)` closes the batch's socket; a later show fails with EBADF, exit 1 | ng-012 | confirmed | present | copied |
| B64 | fdb.c:949, link.c:691, mdb.c:1083, vlan.c:1346, vni.c:389 | C16 | Every show command zeroes `timestamp`, so a later `monitor` line prints no stamps | ec-029 | confirmed | present | copied |
| B65 | monitor.c:133-145 | C14 | File mode ignores the selectors | ec-020 | confirmed | present | copied |
| B66 | monitor.c:133-145; ll_map.c | C14 | File mode names each ifindex by asking the live host, not the recording | ec-019, ng-011 | confirmed | present | copied |
| B67 | link.c:252 | C14 | `print_linkinfo` takes AF_UNSPEC: every netdev event prints as a bridge link line | ec-001, ec-014 | confirmed | present | copied |
| B68 | monitor.c:80 | C14 | `~RTMGRP_TC` joins about 30 unrelated groups, read and dropped | source | source only | present | copied |
| B69 | batch | C16 | An earlier show line's filters apply to a later `monitor` line | ec-027 | confirmed | present | copied |
| B70 | vlan.c:1071 | C14 | The vlan monitor resets the current port, so every event prints its port name again | ec-005 | confirmed | present | copied |
| B71 | mdb.c:430-433 | C6 | `print_mdb_mon`'s JSON branch is unreachable while B61 holds | ec-023 | dropped | — | — |
| B72 | monitor.c:29; bridge.8 | C10 | The usage hides `file`'s argument; `help` exits 255; the man page omits `vni` and `file` | ng-001, ng-007 | confirmed | present | copied |
| B73 | monitor.c:63 | C10 | Unknown message types are dropped silently | ec-019 | confirmed | present | copied |
| B74 | batch | C16 | A live `monitor` line never returns, so the batch's later lines never run | source | source only | present | copied |
| B75 | monitor.c:51, :70 | C14 | `-t` in file mode stamps each record with the current time, and prints the file's own stamps | ec-022 | confirmed | present | copied |
| B76 | vlan.c:948, :966-967, :1007 | C3 | An RTM_DELVLAN entry carries no STATE, and `print_vlan_rtm` prints `state disabled` for it | ec-005, ec-019 | new in 25C | present | copied |
| K10 | br_netlink.c:786-804 | kernel | `bridge vlan add` sends RTM_NEWLINK AF_BRIDGE and RTM_NEWVLAN | ec-008, ec-009 | confirmed | unchanged | — |
| K11 | br_if.c:351, :685 | kernel | A port add sends two AF_UNSPEC and three AF_BRIDGE RTM_NEWLINKs for the port; a delete ends with RTM_DELLINK AF_BRIDGE | ec-001 | corrected | unchanged | — |
| K12 | br_vlan.c:2004 | kernel | A vlan range add is one RTM_NEWVLAN with a range entry | ec-005 | confirmed | unchanged | — |
| K13 | vxlan_vnifilter.c:758 | kernel | A vni range add is one RTM_NEWTUNNEL per VNI | ec-006 | confirmed | unchanged | — |
| K14 | br_mdb.c:582-593, :617 | kernel | mdb add, replace and delete send one MDBA_MDB entry; a router port change MDBA_ROUTER with the port alone | ec-004 | confirmed | unchanged | — |
| K15 | br_fdb.c:199 | kernel | AF_INET neighbour events arrive on RTNLGRP_NEIGH too | ec-002 | confirmed | unchanged | — |
| K16 | br_fdb.c | kernel | An fdb replace is one RTM_NEWNEIGH, with no RTM_DELNEIGH first | ec-002 | confirmed | unchanged | — |
| K17 | br_vlan.c:364; br_fdb.c:457 | kernel | A vlan add on a port also sends RTM_NEWNEIGH for the port's own address in that vid | ec-007, ec-008, ec-009, ec-011 | new in 25C | unchanged | — |

## B58, B68. The groups a monitor joins

`do_monitor` starts from `groups = ~RTMGRP_TC` (monitor.c:80). The legacy bitmask covers groups 1 to 32, so
RTNLGRP_BRVLAN (33) and RTNLGRP_TUNNEL (35) are never in it. Only `vlan`, `vni` and `all` join them, through
`rtnl_add_nl_group` (monitor.c:150-158).

- **B58 (confirmed, brmonitor/ec-008 and ec-009):** a bare `bridge monitor` and `bridge monitor all` differ on the
  same trigger, `bridge vlan add dev d1 vid 20`. The bare monitor prints the fdb entry K17 adds and the RTM_NEWLINK
  AF_BRIDGE line for d1, and no vlan event:

  ```
  02:00:00:00:01:01 dev d1 vlan 20 master br0 permanent
  4: d1: <BROADCAST,NOARP,UP,LOWER_UP> mtu 1500 master br0 state forwarding priority 32 cost 100
  ```

  `all` prints the same two lines with banners, and `[VLAN]d1 20` between them. Neither the usage nor bridge.8
  says that the bare form is not "everything". Both rows exit 0 under SIGTERM.
- **B68 (source only):** the same mask joins about 30 groups that no printer handles (addresses, routes, netconf,
  nsid…). Each message wakes the monitor and is dropped in `accept_msg`'s `default`, which under load adds ENOBUFS
  risk. No row loads the monitor, so nothing pins it.

## B59, B60, B72. Arguments

- **B59 (confirmed):** `file`, `link`, `fdb`, `mdb` and `vlan` go through `matches()` in that order, so `f` is
  `file` and takes the next word: `bridge monitor f` prints `Command line is not complete. Try option "help"`,
  rc 255 (ng-003). `fd` is `fdb` (ec-013) and `v` is `vlan` (ec-012). `vni` and `all` are `strcmp`, so `vn` and `a`
  print `Argument "vn" is unknown, try "bridge monitor help".`, rc 255 (ng-006, ng-005). `h` reaches `help`
  past every selector (ng-002).
- **B60 (confirmed):** `link`, `fdb`, `mdb`, `vlan` and `vni` set `groups = 0`; `all` sets it back to
  `~RTMGRP_TC`. `all` also sets `lvlan`, `lvni` and `prefix_banner`, which nothing clears. On a vlan add and an fdb
  add, `monitor all link` (ec-010) prints `[VLAN]` and `[LINK]` lines and no `[NEIGH]`, while `monitor link all`
  (ec-011) prints all three.
- **B72 (confirmed, ng-001 and ng-007; the man page from source):** `help` prints
  `Usage: bridge monitor [file | link | fdb | mdb | vlan | vni | all]` and exits 255 (C8). The line does not say
  that `file` takes a name, and a bare `file` gets `Command line is not complete. Try option "help"`, rc 255.
  bridge.8 lists neither `vni` nor `file FILE`.

## B61, B71. `-j` ignored

- **B61 (confirmed, ec-016 live and ec-023 over a file):** `do_monitor` never calls `new_json_obj`, so
  `is_json_context()` stays false in every printer, and `bridge -j monitor …` prints exactly the text form.
- **B71 (dropped):** `print_mdb_mon` (mdb.c:430-433) prints the header and `print_bool(PRINT_ANY, "deleted", …)`
  outside any JSON object, which would be invalid JSON under `-j`. B61 keeps the JSON side from ever running: ec-023
  prints `Deleted dev br0 port d1 grp 239.1.1.1 permanent vid 10` as text. Unreachable while B61 holds.

## B62–B64, B69, B74. State that outlives its command

These extend [B28, B29](iproute2-bridge-print-paths.md#b28-b29-batch-lines-inherit-the-previous-lines-filters) and
[B30](iproute2-bridge-print-paths.md#b30-a-failed-dump-ends-a--force-batch).

- **B62 (corrected):** `prefix_banner` is a file static set by `all` and never reset.
  - *Predicted:* in `bridge -batch`, `monitor file F all` followed by `fdb show` or `link show` makes those lines
    print `[NEIGH]` or `[LINK]`, because their printers call `print_headers` too.
  - *Seen:* a show line never gets to print. B63 has closed `rth`, so the show's dump request fails first
    (`fdb.c:408-411`, `link.c:674-676`: `perror("Cannot send dump request")` then `exit(1)`). brmonitor/ng-013,
    `monitor file m.bin all` then `fdb show`, prints the file with banners, then
    `Cannot send dump request: Bad file descriptor`, rc 1. The banner does outlive its line, but only another
    `monitor file` line can show it: ec-028, `monitor file m.bin all` then `monitor file m.bin`, prints the file
    twice, both times with `[LINK]`, `[NEIGH]`, `[MDB]`, `[VLAN]` and `[TUNNEL]`. Unit row "corner: all's banner
    outlives its line (B62)".
- **B63 (confirmed, ng-012):** `do_monitor` starts with `rtnl_close(&rth)` (libnetlink.c:185 sets `fd = -1`), which
  closes the socket `bridge.c` opened for the whole batch. The file branch never opens another, so `monitor file
  m.bin` then `vlan show` prints the file, then `Cannot send dump request: Bad file descriptor`, rc 1. The failed send
  never reaches the wire; every request that did, the file's name lookups, was acknowledged, so the row is
  ack-then-fail. `exit(1)` ends even a `-force` batch.
- **B64 (confirmed, ec-029):** `fdb show`, `link show`, `mdb show`, `vlan show` and `vni show` each set
  `timestamp = 0`. `bridge -t -batch` with `fdb show` then `monitor file m.bin` prints no `print_timestamp` lines;
  the one `Timestamp:` line is the file's own NLMSG_TSTAMP record.
  - **Extended in increment 26:** `mst` is the one object that never zeroes it. `do_mst` (mst.c:244-263) has no
    `timestamp = 0`, unlike `do_link` (link.c:691) and the others, so neither `mst show` nor `mst set` resets
    `-t`: `bridge -t -batch` with an `mst` line then `monitor file m.bin` keeps the stamps. Source only, no row
    (B88 in [iproute2-bridge-write.md](iproute2-bridge-write.md#b86-b88-mst-sets-checks-and-dispatch)).
- **B69 (confirmed, ec-027):** the show commands' filters are statics too, and the printers apply them in monitor
  mode. After `fdb show dev d1`, `monitor file m.bin` prints the fdb events on d1 without `dev d1` (the filter
  hides the column) and drops the delete on d2 altogether. Link, mdb, vlan and vni events are unaffected.
- **B74 (source only):** a live `monitor` line runs `rtnl_listen` until a signal, so the batch's later lines never
  run, and nothing says so. A capture of it would only be a batch killed by SIGTERM, so no row pins it.

## B65, B66, B75. File mode

- **B65 (confirmed, ec-020):** the file branch (monitor.c:133-145) hands every record to `accept_msg`, whatever words
  were given. `bridge monitor file m.bin link` prints the same fdb, mdb, vlan and vni lines as `monitor file m.bin`
  (ec-019).
- **B66 (confirmed, ec-019 and ng-011):** the file branch never runs `ll_init_map`, so each ifindex in a record is
  named by `ll_link_get`, which asks the live host (on a socket of its own). ec-019's file holds a vxlan remote and
  vni 500 recorded on vx0 and vx1, ifindex 4. In the row's netns ifindex 4 is d1, so bridge prints
  `00:00:00:00:00:00 dev d1 dst 192.0.2.2 port 4790 vni 200 self permanent` and `d1 500`. ng-011's record names
  ifindex 9, which the netns lacks: the kernel answers ENODEV, bridge prints `if9 500` and exits 0.
  25L (V114) saw it again with every ifindex one lower than in the recording (two batches run without the capture's
  `nlmon0` at ifindex 2): the port record's master, br0 at ifindex 3 when recorded, is named after the netns's
  ifindex 3, so `bridge monitor file m.bin` (ec-019) prints `6: d3: … master d1 state forwarding priority 32 cost 9`.
- **B75 (confirmed, ec-022):** with `-t`, every record in the file gets a `Timestamp: <now> usec` line, and the
  file's own NLMSG_TSTAMP record prints as well, as `Timestamp: Thu Jan  1 00:00:00 1970 7 us`, with no stamp of
  its own.
- **Extended B20:** `monitor file` hands a crafted RTM_NEWVLAN to `print_vlan_rtm`, which reaches B20's NULL read.
  See [iproute2-bridge-print-paths.md](iproute2-bridge-print-paths.md#b18-b19-b20-null-reads-in-the-vlan-option-printers).

## B67, B70, B73, B76. The printers in monitor mode

- **B67 (confirmed, ec-001 and ec-014):** `print_linkinfo` (link.c:252) accepts AF_UNSPEC as well as AF_BRIDGE, so
  `monitor link` prints every netdev event as a bridge link line: br0's changes, d3's MTU change and down
  (`6: d3: <BROADCAST,NOARP> mtu 1400`), and `ip link add mk0 type dummy` (`7: mk0: <BROADCAST,NOARP> mtu 1500`).
- **B70 (confirmed, ec-005):** `print_vlan_rtm` in monitor mode resets `vlan_rtm_cur_ifidx = -1` (vlan.c:1071)
  without `close_vlan_port`, so each event opens the port block again. In text, every event starts with its port
  name: `d1 20`, `d2 30-32`, `Deleted d1 20`, `br0 10`, `d2 3999`, each under no header.
- **B73 (confirmed, ec-019):** `accept_msg`'s `default` drops unknown types silently: the file's RTM_NEWROUTE record
  prints nothing, where `ip monitor` and `tc monitor` print a line for such records.
- **B76 (new in 25C, ec-005 live and ec-019 from a file):** `print_vlan_opts` starts with `__u8 state = 0`
  (vlan.c:948), sets it only when `BRIDGE_VLANDB_ENTRY_STATE` is present (:966-967), and prints it unconditionally
  (`print_stp_state(state)`, :1007). The kernel's RTM_DELVLAN entry carries only `BRIDGE_VLANDB_ENTRY_INFO`, so
  every vlan delete prints a state the kernel never sent:

  ```
  Deleted d1                20
                      state disabled
  ```

  BR_STATE_DISABLED is 0, so the absent attribute reads as "disabled". gobridge copies it. Class: C3's family (an
  absent attribute used without its presence test), here as a default value rather than a NULL read; see the
  candidates below.

## K10–K17. Kernel notes

Read at v7.4-rc4. K1–K9 are in
[iproute2-bridge-print-paths.md](iproute2-bridge-print-paths.md#k1-k2-k3-kernel-notes).

25L (V114) reproduced every live row's notifications on the workbench, two batches identical to the corpus with
stamps masked, so no K note changed. It ran on the boot the corpus was captured on, so it is a repeat, not a second
boot.

- **K10 (confirmed, ec-008 and ec-009):** `bridge vlan add` goes through RTM_SETLINK, and sends RTM_NEWLINK AF_BRIDGE
  on RTNLGRP_LINK (`br_ifinfo_notify`) and RTM_NEWVLAN on RTNLGRP_BRVLAN (`br_vlan_notify`, br_netlink.c:786-804),
  after K17's RTM_NEWNEIGH.
- **K11 (corrected, ec-001):**
  - *Predicted:* a port add sends RTM_NEWLINK in both AF_UNSPEC and AF_BRIDGE; a port delete sends RTM_DELLINK
    AF_BRIDGE (br_if.c:351).
  - *Seen:* `ip link set d3 master br0` sends two AF_UNSPEC RTM_NEWLINKs for d3, then three AF_BRIDGE ones (the last
    two byte-identical; `br_ifinfo_notify` at br_if.c:685 and the STP port-state changes), then one AF_UNSPEC for
    br0. The first AF_BRIDGE message differs from the other two only in `IFLA_BRPORT_FORWARD_DELAY_TIMER`, 0 and then
    1500 (25P, `TestWsBrMonitor`). `bridge` prints all five port lines. `ip link set d3 nomaster` sends an AF_BRIDGE
    RTM_NEWLINK with state disabled, the RTM_DELLINK AF_BRIDGE, then AF_UNSPEC for d3 and for br0.
- **K12 (confirmed, ec-005):** `bridge vlan add dev d2 vid 30-32` sends one RTM_NEWVLAN whose entry holds
  `ENTRY_INFO` vid 30 and `ENTRY_RANGE` 32.
- **K13 (confirmed, ec-006):** `bridge vni add dev vx1 vni 600-602`, one request with a range, sends three
  RTM_NEWTUNNELs, one per VNI (vxlan_vnifilter.c:758 is in a loop).
- **K14 (confirmed, ec-004):** mdb add, replace and delete each send one RTM_NEWMDB or RTM_DELMDB with one
  MDBA_MDB entry. `mcast_router 2` sends RTM_NEWMDB with MDBA_ROUTER holding only MDBA_ROUTER_PORT's ifindex
  (br_mdb.c:582-593): no timer and no type, which the dump's router entries carry, so bridge prints
  `router port dev d2 master br0` with nothing after it.
- **K15 (confirmed, ec-002):** `ip neigh add 192.0.2.5 … dev br0` arrives as an AF_INET RTM_NEWNEIGH on
  RTNLGRP_NEIGH; `print_fdb` drops it silently.
- **K16 (confirmed, ec-002):** `bridge fdb replace` moving 02:00:00:00:0a:01 from d1 to d2 sends one RTM_NEWNEIGH on
  d2, with no RTM_DELNEIGH for d1.
- **K17 (new in 25C, ec-007, ec-008, ec-009, ec-011):** a vlan add on a port also adds the port's own address as a
  local fdb entry in that vid (`br_fdb_add_local`, br_vlan.c:364), and `fdb_add_local` notifies it (br_fdb.c:457):
  `02:00:00:00:01:01 dev d1 vlan 20 master br0 permanent` comes before the RTM_NEWLINK. Any monitor that joins
  RTNLGRP_NEIGH, the bare one included, sees a vlan add as an fdb event.

## Bug-class candidates

For the user; [bug-classes.md](bug-classes.md) is left untouched.

- A library close on a handle the whole batch shares, inside one command, which breaks the lines after it (B63).
- A mode switch (file against live) that silently drops the user's selectors (B65).
- An absent attribute printed as its zero value, here a state the kernel never sent (B76): C3's presence test
  missing, without the crash.
