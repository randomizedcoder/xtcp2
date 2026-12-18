# Kernel: a top-level `onlink` or `via` with a multipath means different things on IPv4 and IPv6 (K7, K8)

**Status:** recorded only. Not submitted to netdev.

**Found:** 2026-12-16, in workbench breadth wave W13, by the bug-class sweep in
[iproute2-route-write.md](iproute2-route-write.md).

**Code checked:** linux v7.4-rc4 (`b6a9fa34ce41`). **Seen live:** workbench kernel 7.3.1, ip 7.2.0, the same on two
fresh boots, and the host's kernel 7.3.5. The rows are under `pkg/xtcpnl/testdata/7_3_1/ws/rtx/`, and their
requests are pinned by `TestWsRtxCorpus`.

## Summary

An `RTM_NEWROUTE` with RTA_MULTIPATH can also carry route-level fields that each hop might inherit. IPv4 and IPv6
disagree on two of them:

- **K7, a top-level RTNH_F_ONLINK** (`rtm_flags`): IPv4 drops it from every hop, so a hop's gateway that is
  not on-link fails; IPv6 gives it to every hop.
- **K8, a top-level RTA_GATEWAY:** IPv4 only checks that it equals hop 1's gateway; IPv6 gives it to every hop
  without one, and counts it as a gateway for the check that refuses device-only hops.

## Code (v7.4-rc4)

- **K7, IPv4.** `fib_get_nhs` builds each hop's config with `fib_cfg.fc_flags = (cfg->fc_flags & ~0xFF) |
  rtnh->rtnh_flags` (net/ipv4/fib_semantics.c:771): the route's low flag byte, where RTNH_F_ONLINK (0x4) is, is
  masked off.
- **K7, IPv6.** `rtm_to_fib6_config` adds `rtm_flags & RTNH_F_ONLINK` to `cfg->fc_flags` (net/ipv6/route.c:5258),
  and `ip6_route_multipath_add` copies `cfg` into each hop's `r_cfg` (:5474) before OR-ing the hop's own
  (:5494).
- **K8, IPv4.** After the hops, `fib_get_nhs` compares the route's gateway with hop 0's only
  (net/ipv4/fib_semantics.c:825-842), "Nexthop gateway does not match RTA_GATEWAY or RTA_VIA".
- **K8, IPv6.** `ip6_route_multipath_add`'s `memcpy(&r_cfg, cfg, …)` (:5474) carries the top-level
  `fc_gateway` and RTF_GATEWAY into every hop, replaced only by a hop's own RTA_GATEWAY (:5482-5486).
  `rtm_to_fib6_multipath_config` starts each hop's `has_gateway` from `cfg->fc_flags & RTF_GATEWAY` (:5172), so
  a device-only hop passes "Device only routes can not be added for IPv6 using the multipath API" (:5191-5194)
  when the route has a `via`.

## Seen live

- **`rtx/k7-onlink-mp-v4`** (negative): `ip route add 198.51.100.0/24 onlink nexthop via 203.0.113.1 dev d0
  nexthop via 203.0.113.2 dev d0`. Sent `rf=0x4` and hops with `f=0x0`. `Error: Nexthop has invalid gateway.`,
  rc 2 (ENETUNREACH).
- **`rtx/k7-onlink-hop-v4`** (positive): the same with `onlink` in each hop (`f=0x4`). rc 0, each hop `onlink`.
- **`rtx/k7-onlink-mp-v6`** (corner): the IPv6 form with a top-level `onlink` (`rf=0x4`, hops `f=0x0`). rc 0,
  readback `nexthop via 2001:db8:3::1 dev d0 weight 1 onlink` and the same for `::2`.
- **`rtx/k8-via-devhop-v6`** (corner): `ip -6 route add 2001:db8:2::/64 via 2001:db8:1::2 nexthop dev d0`. rc 0,
  readback `2001:db8:2::/64 via 2001:db8:1::2 dev d0`: the device-only hop got the route's gateway.
- **`rtx/k8-via-mp-v6`** (corner): `… via 2001:db8:1::2 nexthop dev d0 nexthop via 2001:db8:1::3 dev d0`. rc 0,
  readback two hops, `via 2001:db8:1::2` and `via 2001:db8:1::3`.
- **`rtx/k8-devonly-v6`** (negative): `… nexthop dev d0 nexthop dev d1` (no top-level via). `Error: Device only
  routes can not be added for IPv6 using the multipath API.`, rc 2.
- **`rtx/k8-via-devhop-v4`** (negative): `ip route add 198.51.100.0/24 via 192.0.2.1 nexthop dev d0`. `Error:
  Nexthop gateway does not match RTA_GATEWAY or RTA_VIA.`, rc 2.

## Expected vs actual

- **Expected:** one rule for both families. Either the route-level field is refused next to RTA_MULTIPATH, or
  it is inherited by every hop and documented.
- **Actual:** the same request is refused on IPv4 and installs a different route on IPv6; on IPv6 a top-level
  `via` is the only way past the device-only check.

## Possible fix (not proposed upstream)

Refuse RTA_GATEWAY/RTA_VIA and a top-level RTNH_F_ONLINK next to RTA_MULTIPATH on both families, with an extack.
That breaks IPv6 callers that rely on the inheritance, so documenting IPv6's rule and making IPv4 inherit
`onlink` is the compatible alternative.
