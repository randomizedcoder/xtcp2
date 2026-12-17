# Kernel: any IPv6 route `pref` but low or high becomes medium (K5)

**Status:** recorded only. Not submitted to netdev.

**Found:** 2026-12-16, in workbench breadth wave W13, by the bug-class sweep in
[iproute2-route-write.md](iproute2-route-write.md).

**Code checked:** linux v7.4-rc4 (`b6a9fa34ce41`). **Seen live:** workbench kernel 7.3.1, ip 7.2.0, the same on two
fresh boots, and the host's kernel 7.3.5. The rows are under `pkg/xtcpnl/testdata/7_3_1/ws/rtx/`, and their
requests are pinned by `TestWsRtxCorpus`.

## Summary

RTA_PREF is a u8 that RFC 4191 gives three values: 0 medium, 1 high, 3 low; 2 is reserved and "MUST NOT be
sent". IPv6 maps every value but low and high to medium, so 2 and 7 are acked as medium. The iproute2 half
(`pref` takes any u8) is RT14 in [iproute2-route-write.md](iproute2-route-write.md).

## Code (v7.4-rc4)

`rtm_to_fib6_config` (net/ipv6/route.c:5323-5329): `if (pref != ICMPV6_ROUTER_PREF_LOW && pref !=
ICMPV6_ROUTER_PREF_HIGH) pref = ICMPV6_ROUTER_PREF_MEDIUM;`. The policy is `NLA_U8` with no range.

## Seen live

- **`rtx/rt14-pref-7`:** `ip -6 route add 2001:db8:2::/64 dev d0 pref 7`. Sent `20=07`. rc 0, readback `pref
  medium`.
- **`rtx/k5-pref-2`:** the same with `pref 2` (ICMPV6_ROUTER_PREF_INVALID). Sent `20=02`. rc 0, readback `pref
  medium`.

## Expected vs actual

- **Expected:** EINVAL for 2 and anything past 3 (`NLA_POLICY_MAX` plus a check for 2).
- **Actual:** silently medium.

## Possible fix (not proposed upstream)

Refuse values other than 0, 1 and 3 with an extack.
