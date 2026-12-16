# Kernel: IPv4 drops a route's RTA_SRC and `rtm_src_len` (K1)

**Status:** recorded only. Not submitted to netdev.

**Found:** 2026-12-16, in workbench breadth wave W13, by the bug-class sweep in
[iproute2-route-write.md](iproute2-route-write.md).

**Code checked:** linux v7.4-rc4 (`b6a9fa34ce41`). **Seen live:** workbench kernel 7.3.1, ip 7.2.0, the same on two
fresh boots, and the host's kernel 7.3.5. The rows are under `pkg/xtcpnl/testdata/7_3_1/ws/rtx/`, and their
requests are pinned by `TestWsRtxCorpus`.

## Summary

An IPv4 `RTM_NEWROUTE` with RTA_SRC and a non-zero `rtm_src_len` is acked, and the route is installed as an
ordinary destination route: the source is dropped, so the route matches every source. IPv6 builds a
source-specific route from the same attributes. The iproute2 half (ip sends `from` for IPv4 and the man page
doesn't say it is ignored) is RT16 in [iproute2-route-write.md](iproute2-route-write.md).

## Code (v7.4-rc4)

- **IPv4.** `rtm_to_fib_config` (net/ipv4/fib_frontend.c:757-890) copies `rtm_dst_len`, `rtm_table`,
  `rtm_protocol`, `rtm_scope`, `rtm_type` and `rtm_flags` (:780-785), never `rtm_src_len`. Its attribute loop
  (:797-858) has no RTA_SRC case, though `rtm_ipv4_policy` lists RTA_SRC (:690).
- **IPv6.** `rtm_to_fib6_config` (net/ipv6/route.c:5203-) sets `.fc_src_len = rtm->rtm_src_len` (:5236) and reads
  RTA_SRC into `fc_src`.
- **Lookup side.** `inet_rtm_getroute` does read RTA_SRC, so `ip route get … from` works while `add … from`
  silently doesn't.

## Seen live

- **`rtx/k1-from-v4`:** `ip route add 198.51.100.0/24 from 203.0.113.0/24 dev d0`.
  - Sent: `route new 2 dl=24 sl=24 … 1=c6336400 2=cb007100 4=03000000`.
  - rc 0. Readback: `unicast 198.51.100.0/24 dev d0 table main proto boot scope link`, with no `from`.
  - `ip route get 198.51.100.1 from 192.0.2.10`, a source outside 203.0.113.0/24, uses it:
    `198.51.100.1 from 192.0.2.10 dev d0`.

## Expected vs actual

- **Expected:** EINVAL with an extack ("IPv4 does not support source-specific routes"), as IPv4 already refuses
  a bad `rtm_tos`.
- **Actual:** acked, and the route matches traffic it was meant to exclude.

## Possible fix (not proposed upstream)

In `rtm_to_fib_config`, refuse `rtm_src_len != 0` or RTA_SRC with an extack.
