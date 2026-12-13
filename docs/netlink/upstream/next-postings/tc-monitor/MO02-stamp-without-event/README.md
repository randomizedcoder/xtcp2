# MO2: `tc -t monitor` prints a timestamp for a record that is not an event

Write-up: [iproute2-tc-monitor.md](../../../iproute2-tc-monitor.md), MO2.

## The bug

`accept_tcmsg()` prints the stamp before it tests the message type. A DONE,
ERROR, NOOP or unknown record then leaves a stamp with no event after it. A
file written by `rtmon file F all` has many such records (its own timestamps
and the link dump).

Fix: print the stamp only in the four branches that print an event. +8/-3.
`Fixes: 32a6fbe56316` (2015).

## Status (2026-11-27, origin/main 35033e47)

Patch: `0001-tc-monitor-print-the-timestamp-only-for-an-event.patch`.

- [x] The message's example (one NLMSG_DONE in `done.bin`), run as written.
      Stock: one `Timestamp:` line, rc 0. Patched (plain, ASan): nothing, rc 0.
- [x] An rtmon capture (16 tc events, 17 rtmon stamps, 5 link records), `-t`:
      stock 38 `Timestamp:` lines, patched 16. `-ts`: one stamp per event line.
- [x] Without `-t`: stdout and stderr identical to stock.
- [x] checkpatch: clean.
- [ ] Live `tc -t monitor` was not re-run with this patch alone (the live
      path only sees tc events, which all keep their stamp).

## Assessment

- Size: XS obvious
- Repro: command (a 16-byte file made with printf)
- Output change: text (fewer stamps under `-t`/`-ts`)
- Related: MO10 and MO12 add a branch at the top of the same function and
  conflict textually with this one (3-way merge fails; trivial by hand). A
  printer that drops a message (MO11's `filter_ifindex`) still gets a stamp.

Unsent.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: a monitor callback prints the `-timestamp` stamp before it looks at the message type.
Search: `git grep -nE 'print_timestamp\(|print_nlmsg_timestamp\(|NLMSG_TSTAMP' origin/main -- ':!include/uapi'`
and `git grep -nE 'rtnl_listen\(|rtnl_from_file\(|mnlu_socket_recv_run' origin/main -- ':!include/uapi'` (every monitor callback read).

| Site | Verdict | How checked |
|---|---|---|
| ip/xfrm_monitor.c:264 `xfrm_accept_msg()`: stamp (and `[nsid ...]`) before the type switch | SAME BUG, other tool (ip xfrm) | ran: stock `ip -t xfrm monitor file done.bin` prints one `Timestamp:` line and nothing else, rc 0 |
| ip/ipmonitor.c:46 `print_headers()` | already guarded (called by the printers) | ran: stock `ip -t monitor file done.bin` prints nothing |
| bridge/monitor.c:71 `print_headers()` | already guarded (same) | ran: `bridge -t monitor file done.bin` (origin/main build) prints nothing |
| ip/ipmptcp.c:520 | already guarded (after the family check) | by reading |
| dpll/dpll.c:2387, 2418 | already guarded (inside the command cases) | by reading |
| ip/rtmon.c, genl/ctrl.c, ip/ipioam6.c, ip/ipnetns.c, rdma/monitor.c, devlink | no `-timestamp` stamp | by reading |

Result: follow-up: ip/xfrm_monitor.c:264 (other tool, not widened).
