# Kernel: a nexthop gateway of 0.0.0.0 or :: becomes a device nexthop (NH14)

**Status:** recorded only. Not submitted to netdev.

**Found:** 2026-12-15, in workbench breadth wave W12, by the bug-class sweep in
[iproute2-neigh-nexthop-write.md](iproute2-neigh-nexthop-write.md).

**Code checked:** linux v7.4-rc4 (`b6a9fa34ce41`). **Seen live:** workbench kernel 7.3.1, ip 7.2.0, the same on two
fresh boots. The rows are under `pkg/xtcpnl/testdata/7_3_1/ws/nbnhx/`, and their requests are pinned by
`TestWsNbnhxCorpus`.

## Summary

`RTM_NEWNEXTHOP` with `NHA_GATEWAY` 0.0.0.0 (or `::`) and an oif is acked, and creates a nexthop with no gateway:
a device-only nexthop. The caller asked for a gateway and gets a link-scope route through the device, with no
error or extack. The iproute2 half, `get_addr` turning `default` and `any` into a zero address, is B121 in
[iproute2-bridge-write.md](iproute2-bridge-write.md).

## Code (v7.4-rc4)

- **IPv4.** `nh_create_ipv4` (net/ipv4/nexthop.c:2878-2915) sets `.fc_gw4 = cfg->gw.ipv4` and
  `.fc_gw_family = cfg->gw.ipv4 ? AF_INET : 0` (:2885-2886). A zero gateway is therefore "no gateway".
- **IPv6.** `nh_create_ipv6` (:2917-2960) sets RTF_GATEWAY only `if (!ipv6_addr_any(&cfg->gw.ipv6))`
  (:2934-2935).
- **No check that it was given.** `rtm_to_nh_config` copies NHA_GATEWAY by family (:3228-3245), checking only
  its length, and nothing refuses a zero address after it was given explicitly.

## Seen live

- **`nbnhx/nh14-via-zero4`:** `ip nexthop add id 8 via 0.0.0.0 dev d0`.
  - Sent: `6=00000000 5=03000000`.
  - rc 0. Readback: `id 8 dev d0 scope host`.
- **`nbnhx/nh14-via-zero6`:** `ip -6 nexthop add id 8 via :: dev d0`.
  - Sent: `6[16]`, all zero.
  - rc 0. Readback: `id 8 dev d0 scope link`.

## Expected vs actual

- **Expected:** a present NHA_GATEWAY of all zeros is refused with an extack ("Invalid gateway address"), or
  documented as meaning "no gateway".
- **Actual:** it silently means "no gateway".

## Possible fix (not proposed upstream)

In `rtm_to_nh_config`, refuse an all-zero NHA_GATEWAY with an extack.
