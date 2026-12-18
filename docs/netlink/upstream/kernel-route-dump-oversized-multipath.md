# Kernel: a multipath route over a page is accepted but can't be dumped (K12)

**Status:** recorded only. Not submitted to netdev.

**Found:** 2026-12-16, mid-task in workbench breadth wave W13: the readbacks of `rtx/rt1-nh-507` and
`rtx/rt2-via-253` stopped after the first route. Extends tc K62 in
[iproute2-tc-ematch-write.md](iproute2-tc-ematch-write.md), the same mechanism for a tc filter.

**Code checked:** linux v7.4-rc4 (`b6a9fa34ce41`), iproute2 v7.2.0. **Seen live:** workbench kernel 7.3.1, ip
7.2.0, on two fresh boots, and the host's kernel 7.3.5.

## Summary

IPv4 accepts a multipath route of up to 507 bare hops (RT1's limit, a 4096-byte request). Its RTM_NEWROUTE in a
dump is about as big. Past about 460 hops it no longer fits the first dump skb, and `ip route show table all`
prints the routes before it, then `Error: Buffer too small for object.` and `Dump terminated`, rc 2. The route
is never listed. `ip -4 route show table all` and `ip route show` list it, because there it doesn't start an
early skb.

## Code (v7.4-rc4)

- `netlink_dump` sizes the skb as `max(cb->min_dump_alloc, NLMSG_GOODSIZE)` unless the socket's
  `max_recvmsg_len` is bigger (net/netlink/af_netlink.c:2310-2321). NLMSG_GOODSIZE is a page less the skb
  overhead.
- `max_recvmsg_len` only grows when the caller reads; iproute2's first read is a zero-length `MSG_PEEK |
  MSG_TRUNC` (lib/libnetlink.c `rtnl_recvmsg`), which leaves it 0 and can trigger the next dump step.
- `inet_dump_fib` (net/ipv4/fib_frontend.c:1076-1103) returns `fib_table_dump`'s -EMSGSIZE. `netlink_dump`
  turns it into "more to come" only when the skb already holds something (af_netlink.c:2361-2368); in an empty
  skb it is the dump's result, sent as NLMSG_DONE with -EMSGSIZE. ip prints its own text for that errno,
  `Error: Buffer too small for object.` (lib/libnetlink.c:758), then `Dump terminated`.
- Route dumps have no `min_dump_alloc` (RTM_GETLINK's `rtnl_calcit` exists for this case).

## Seen live

- **Threshold** (host, stock ip, `ip route show table all`): 460 hops list; 470 and more fail.
- **`rtx/rt1-nh-507`:** rc 0. The readback's pcap ends in NLMSG_DONE with -90 (EMSGSIZE), and `dump.out` holds
  one line, `unicast 192.0.2.0/24 … src 192.0.2.10`.
- **`rtx/rt2-via-253`:** the same, with 253 gateway hops.
- Both pinned by `TestWsRtxCorpus` ("corner: the 507-hop route ends the dump with EMSGSIZE (K12)").

## Expected vs actual

- **Expected:** a route the kernel accepts can be listed.
- **Actual:** whether it lists depends on the routes before it and on the reader's first `recvmsg` size.

## Possible fix (not proposed upstream)

- Kernel: set `min_dump_alloc` for route dumps from the largest route, or retry an empty skb once at
  `max(NLMSG_GOODSIZE, 32 KiB)` before returning -EMSGSIZE.
- iproute2: make its first read a non-zero one, so `max_recvmsg_len` is 32 KiB before the second skb. That
  helps only an object that doesn't start the very first skb.

Which side gives way is open, as for K62.

**goip:** `goip route show table all` refuses the whole dump (`goip: dump: xtcpnl: rtnetlink error`) where ip
prints the routes before the error; recorded in `internal/goip/testdata/ws-readbacks.txt`.
