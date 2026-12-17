# Kernel: IPv6 accepts a `nat` route and forwards it as unicast; it ignores `realm` and `scope` (K11)

**Status:** recorded only. Not submitted to netdev.

**Found:** 2026-12-16, in workbench breadth wave W13, by the bug-class sweep in
[iproute2-route-write.md](iproute2-route-write.md).

**Code checked:** linux v7.4-rc4 (`b6a9fa34ce41`). **Seen live:** workbench kernel 7.3.1, ip 7.2.0, the same on two
fresh boots, and the host's kernel 7.3.5. The rows are under `pkg/xtcpnl/testdata/7_3_1/ws/rtx/`, and their
requests are pinned by `TestWsRtxCorpus`.

## Summary

- **K11.** IPv4 refuses an `RTN_NAT` route ("Invalid scope": its `fib_props` scope is NOWHERE). IPv6 has no
  check on the route type beyond the reject types and `local`: a `nat` (or `xresolve`, `broadcast`) route is
  stored with that type and, at lookup, forwards like unicast.
- **Extras, same function:** IPv6 drops RTA_FLOW (`realm`) and `rtm_scope` with no error.

## Code (v7.4-rc4)

- **IPv4.** `fib_props[RTN_NAT]` has scope RT_SCOPE_NOWHERE (net/ipv4/fib_semantics.c:129-132), and
  `fib_create_info` refuses any scope under it: "Invalid scope" (:1393-1396).
- **IPv6.** `rtm_to_fib6_config` maps only the reject types to RTF_REJECT and `local` to RTF_LOCAL
  (net/ipv6/route.c:5246-5256) and keeps `fc_type`. `ip6_rt_init_dst` (:1159-1185) gives anything that isn't
  reject, local, anycast or multicast `ip6_forward`.
- **Extras.** `rtm_to_fib6_config` never reads `rtm_scope`, and `rtm_ipv6_policy` has no RTA_FLOW.

## Seen live

- **`rtx/k11-nat-v6`** (corner): `ip -6 route add nat 2001:db8:2::5 dev d0` (`ty=10 t=255`). rc 0, readback `nat
  2001:db8:2::5 dev d0 table local …`.
- **`rtx/k11-nat-v4`** (negative): `ip route add nat 198.51.100.5 dev d0` (`ty=10 s=254`). `Error: Invalid
  scope.`, rc 2.
- **`rtx/kx-v6-realm`** (corner): `ip -6 route add 2001:db8:2::/64 dev d0 realm 5` sends `11=05000000`; rc 0, no
  realm in the readback.
- **`rtx/kx-v6-scope-link`** (corner): `… scope link` sends `s=253`; rc 0, readback `scope global`.

## Expected vs actual

- **Expected:** IPv6 refuses route types it has no meaning for (nat, xresolve, broadcast), as IPv4 does, and
  refuses RTA_FLOW and a non-universe scope.
- **Actual:** acked; the readback shows a `nat` route that does nothing NAT-like.

## Possible fix (not proposed upstream)

In `rtm_to_fib6_config`, refuse `rtm_type` outside unicast, local, anycast, multicast and the reject types, with
an extack; refuse RTA_FLOW. Low: no one depends on IPv6 nat routes.
