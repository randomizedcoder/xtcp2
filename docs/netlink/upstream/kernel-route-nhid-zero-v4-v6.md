# Kernel: `nhid 0` is "none" on IPv4 and a nexthop id on IPv6 (K2)

**Status:** recorded only. Not submitted to netdev.

**Found:** 2026-12-16, in workbench breadth wave W13, by the bug-class sweep in
[iproute2-route-write.md](iproute2-route-write.md).

**Code checked:** linux v7.4-rc4 (`b6a9fa34ce41`). **Seen live:** workbench kernel 7.3.1, ip 7.2.0, the same on two
fresh boots, and the host's kernel 7.3.5. The rows are under `pkg/xtcpnl/testdata/7_3_1/ws/rtx/`, and their
requests are pinned by `TestWsRtxCorpus`.

## Summary

RTA_NH_ID 0 next to RTA_OIF is acked by IPv4, which treats the id as absent, and refused by IPv6, which treats
the attribute as present. No nexthop object can have id 0. The iproute2 half (ip sends `nhid 0`) is RT5 in
[iproute2-route-write.md](iproute2-route-write.md).

## Code (v7.4-rc4)

- **IPv4.** `rtm_to_fib_config` reads `cfg->fc_nh_id = nla_get_u32(attr)` (net/ipv4/fib_frontend.c:853-854) and
  checks the exclusion with `if (cfg->fc_nh_id)` (:871): a value test, so 0 passes as "no nexthop id".
- **IPv6.** `rtm_to_fib6_config` checks `if (tb[RTA_NH_ID])` (net/ipv6/route.c:5260-5267): a presence test, so 0
  with RTA_OIF is "Nexthop specification and nexthop id are mutually exclusive".

## Seen live

- **`rtx/rt5-nhid0-v4`:** `ip route add 198.51.100.0/24 nhid 0 dev d0`. Sent `… 30=00000000 4=03000000`. rc 0,
  readback `unicast 198.51.100.0/24 dev d0 table main proto boot scope link`.
- **`rtx/rt5-nhid0-v6`:** `ip -6 route add 2001:db8:2::/64 nhid 0 dev d0`. `Error: Nexthop specification and
  nexthop id are mutually exclusive.`, rc 2.

## Expected vs actual

- **Expected:** one answer for both families; refusing id 0 ("Invalid nexthop id") is the one that can't hide
  a caller's bug.
- **Actual:** IPv4 acks and ignores it; IPv6 refuses it with a message about something else.

## Possible fix (not proposed upstream)

Test presence on IPv4 too, and refuse an id of 0 in both with an extack.
