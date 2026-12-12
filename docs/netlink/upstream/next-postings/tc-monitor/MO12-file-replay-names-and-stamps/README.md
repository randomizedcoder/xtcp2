# MO12: `tc monitor file` cannot show when a recorded event happened

Write-up: [iproute2-tc-monitor.md](../../../iproute2-tc-monitor.md), MO12.

## The bug

MO12 has two parts:

- file mode skips `ll_init_map()`, so each unknown ifindex costs one
  RTM_GETLINK and the names are today's. Not drafted: the lookup works, and
  whether a replay should use live names is a design question. With MO10 a
  file's own link records (rtmon writes them) fill the cache instead.
- `-t` stamps the replay time. Drafted: rtmon, the tool that writes these
  files, puts an NLMSG_TSTAMP record before each event; `tc monitor` answers
  each with `Unknown message: length 00000024 type 0000000f`.

Fix: print NLMSG_TSTAMP with `print_nlmsg_timestamp()`, as ip monitor does.
+5/-0. `Fixes: 5bec34845bba` (2006).

## Status (2026-11-27, origin/main 35033e47)

Patch: `0001-tc-monitor-print-the-timestamps-of-an-rtmon-file.patch`.

- [x] The message's example, run as written (`rtmon file tc.rec all`, one
      qdisc add, replay). Stock: two `Unknown message ... type 0000000f`
      lines. Patched (plain, ASan): two `Timestamp: Fri Nov 27 17:36:10 2026
      765376 us` lines on stdout, the second right before the qdisc line.
- [x] A longer capture: 17 such stderr lines become 17 stdout lines; the
      event lines are unchanged.
- [x] checkpatch: clean.
- [ ] Not run: a short or malformed NLMSG_TSTAMP record
      (`print_nlmsg_timestamp()` reads 8 bytes unchecked, as in ip monitor).

## Assessment

- Size: S; needs discussion if new stdout lines for old files are a concern
- Repro: command
- Output change: text (new `Timestamp:` lines on stdout for rtmon files)
- Related: conflicts textually with MO2 and MO10 (same spot). The first
  stamp of a file is rtmon's header before the link dump.

Unsent.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: a `monitor file` replay that does not know rtmon's NLMSG_TSTAMP record.
Search: `git grep -nE 'print_nlmsg_timestamp\(|NLMSG_TSTAMP' origin/main -- ':!include/uapi'` and
`git grep -nE 'rtnl_from_file\(' origin/main -- ':!include/uapi'`

| Site | Verdict | How checked |
|---|---|---|
| ip/ipmonitor.c:138, bridge/monitor.c:51 | already handled | by reading |
| ip/xfrm_monitor.c:394 (`ip xfrm monitor file`) | different semantics: rtmon only records NETLINK_ROUTE, so no recorder writes an xfrm file with stamps | by reading |
| ip/ipaddress.c:1878, 1908, ip/iproute.c:2378, 2403, ip/iprule.c:959 (restore / showdump) | different semantics: files from `ip ... save`, no stamps | by reading |

Result: none.
