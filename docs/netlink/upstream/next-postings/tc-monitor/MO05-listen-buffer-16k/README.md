# MO5: `tc monitor` exits with `Truncated message` on an event over 16384 bytes

Write-up: [iproute2-tc-monitor.md](../../../iproute2-tc-monitor.md), MO5 (and K21).

## The bug

`rtnl_listen()` receives into `char buf[16384]`. The kernel sizes a filter
event to fit the filter, so it can be larger. A cBPF filter with 2040
instructions gives a 16396-byte event: `Truncated message`, rc 2, and the
monitor is gone.

Fix: receive with `rtnl_recvmsg()`, which the dump and talk paths use: it
peeks the length (MSG_PEEK|MSG_TRUNC) and allocates to fit. +9/-21, lib/ only.
No `Fixes:`: a fixed buffer is there since the import (e557212edafa only
raised it to 16K).

## Status (2026-11-27, origin/main 35033e47)

Patch: `0001-lib-libnetlink-size-the-rtnl_listen-buffer-to-the-me.patch`.

- [x] The message's example, run as written (`tc monitor` in the background,
      then the 2040-op filter). Stock: `Truncated message`, monitor rc 2.
      Patched: the `added filter ... bytecode '2040,...` line prints, the
      monitor keeps running (a later qdisc event prints too; killed, rc 143).
- [x] 2038 ops (fits in 16384): same output stock and patched.
- [x] ASan/UBSan build: same output, no report.
- [x] `ip -o monitor` and `ip -o monitor all-nsid` over link, address and
      route changes (36 lines): identical to stock apart from the random MAC,
      plain and ASan.
- [x] checkpatch: clean. No new compiler warnings.
- [ ] Not run: `bridge monitor`, `ip xfrm monitor`, `rtmon`, genl (other
      `rtnl_listen()` users; bridge was not built), ENOBUFS, EOF.

## Assessment

- Size: S (not XS: it changes the receive path of every monitor)
- Repro: command
- Output change: none
- Related: K21. One syscall more per datagram (the peek) and a malloc/free
  per datagram instead of a stack buffer. By inspection only: when
  `rtnl_recvmsg()` skips a datagram not sent by the kernel it retries without
  resetting `msg_controllen`, so with `all-nsid` the next datagram could lose
  its nsid cmsg; the old loop reset it. If that matters, reset it in
  `rtnl_recvmsg()`'s `again:` path.

Unsent.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: a netlink message received or read into a fixed-size buffer, failing when the message is larger.
Search: `git grep -nE 'recvmsg\(|recvfrom\(|[^_]recv\(|mnl_socket_recvfrom' origin/main -- ':!include/uapi'`,
`git grep -nE 'char\s+\*?buf\[(16384|8192|32768|4096|MNL_SOCKET_BUFFER_SIZE)\]' origin/main -- ':!include/uapi'`,
`git grep -nE 'Truncated message|MSG_TRUNC' origin/main -- ':!include/uapi'`

| Site | Verdict | How checked |
|---|---|---|
| lib/libnetlink.c:1319 `rtnl_from_file()`, `char buf[16384]`, `len > sizeof(buf)` is "malformed" | SAME BUG, same file, different fix (no helper to reuse; needs its own allocation and a size bound) | ran: a file with one 16388-byte message gives `!!!malformed message: len=16388 @16` from stock `tc monitor file` (rc 255) and `ip monitor file` (rc 1). With THIS patch applied, `rtmon file F all` records the 16396-byte filter event (stock rtmon exits 2 with `Truncated message`), and `tc monitor file F` then stops at `!!!malformed message: len=16396 @8140` |
| other `rtnl_listen()` callers: ip/ipmonitor.c, ip/xfrm_monitor.c, ip/rtmon.c, ip/ipmptcp.c, ip/ipioam6.c, ip/ipnetns.c, bridge/monitor.c, genl/ctrl.c | covered by this patch (the buffer is in the library) | by reading; rtmon ran |
| lib/mnl_utils.c:125 `mnlu_socket_recvfrom()`: fixed buffer, MSG_TRUNC gives ENOSPC (devlink, rdma, dpll, dcb, vdpa monitors and requests, MNL_SOCKET_BUFFER_SIZE) | cannot tell: same shape, other library and tools; I did not look for an event larger than the buffer | by reading |
| rdma/stat.c:738 (`buf[MNL_SOCKET_BUFFER_SIZE]`) | cannot tell (same as above) | by reading |
| misc/arpd.c:438 `buf[8192]` (neighbour messages) | different semantics: small fixed-size messages | by reading |
| lib/libnetlink.c:697 (peek of an error reply), lib/bpf_legacy.c:3034 (fd passing) | different semantics | by reading |
| lib/libnetlink.c:927, 1091 (dump, talk) | already guarded (`rtnl_recvmsg()`) | by reading |

Result: follow-up: `rtnl_from_file()` (lib/libnetlink.c:1319) has the same
16384-byte limit. Not widened: it needs new allocation code and a decision on
an upper bound for a length read from a file, and it would overlap MO13's
lines. Worth sending with or right after this patch, since this patch lets
rtmon write a file that the replay then rejects. Also noted while testing:
`rtmon` in ip/Makefile does not depend on libnetlink.a, so it is not relinked
when only the library changes.
