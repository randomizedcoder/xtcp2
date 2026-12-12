# MO10: `tc monitor` keeps a link's first name after a rename or an ifindex reuse

Write-up: [iproute2-tc-monitor.md](../../../iproute2-tc-monitor.md), MO10.

## The bug

Live mode fills the name cache once and listens only to RTNLGRP_TC, so the
cache never learns about a later rename or delete.

The write-up's cause is half of it. Even with link events delivered, a
rename is not stored: `ll_entry_update()` in lib/ll_map.c rehashes the entry
but leaves the old string (this hits `ip monitor` too). That is drafted
separately as [MO10a](../MO10a-ll-map-rename-keeps-old-name/README.md).

Fix: join RTNLGRP_LINK and pass NEWLINK/DELLINK to `ll_remember_index()`, as
ip monitor does; they print nothing. +6/-1. `Fixes: 5bec34845bba` (2006).

## Status (2026-11-27, origin/main 35033e47)

Patch: `0001-tc-monitor-follow-link-changes-in-the-name-cache.patch`.

- [x] Reused ifindex (the message's example: d3 index 10 deleted, d4 index
      10 added). Stock: `dev d3`. This patch alone (plain, ASan): `dev d4`.
- [x] Rename d0 to d1. Stock: `dev d0`. This patch alone: still `dev d0`.
      This patch plus MO10a (plain, ASan): `dev d1`.
- [x] `-ts` with both: one stamp per tc event, none for the link events.
- [x] File mode: the 5 `Unknown message ... type 00000010` lines of an rtmon
      capture go away (its link records now fill the cache).
- [x] checkpatch: clean.

## Assessment

- Size: S
- Repro: command
- Output change: text (the right name; fewer stderr lines for an rtmon file)
- Related: needs MO10a for the rename case. Conflicts textually with MO2 and
  MO12 (all three edit the top of `accept_tcmsg()`). The monitor now also
  receives every link event; they are dropped after the cache update.

Unsent.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: a monitor prints names from the ifindex cache but does not follow link events, so a renamed or reused ifindex keeps its first name.
Search: `git grep -nE 'll_init_map|ll_remember_index' origin/main -- ':!include/uapi'`,
`git grep -nE 'rtnl_listen\(' origin/main -- ':!include/uapi'`, and
`git grep -n 'll_index_to_name\|print_iface' origin/main -- ip/ipmptcp.c ip/ipxfrm.c`

| Site | Verdict | How checked |
|---|---|---|
| ip/ipmonitor.c:267: RTNLGRP_LINK only joined for `link` or no object, so `ip monitor route` (address, neigh, ...) never updates the cache | SAME BUG, other tool (ip) | ran: stock, d3 index 10 deleted, d4 index 10 added, `ip monitor route` prints `192.0.2.0/24 dev d3 scope link` |
| bridge/monitor.c:36: `accept_msg()` never calls `ll_remember_index()`, even with link events delivered | SAME BUG, other tool (bridge) | ran (origin/main build): `bridge monitor fdb` and `bridge monitor all` print `dev d5` / `dev d7` for an fdb entry on the new device d6 / d8 with the reused index |
| ip/ipmptcp.c:570 (`ip mptcp monitor`, `print_iface()`) | SAME BUG, other tool, by the same reasoning (genl socket, no link events) | by reading |
| ip/ipxfrm.c:479, 886 under `ip xfrm monitor` | SAME BUG, other tool: the name is looked up once and cached | by reading |
| ip/rtmon.c, genl/ctrl.c, ip/ipioam6.c, ip/ipnetns.c, rdma, devlink, dpll | do not print cached link names | by reading |

Result: follow-up: ip monitor without `link`, bridge monitor, ip mptcp monitor,
ip xfrm monitor (other tools, not widened).
