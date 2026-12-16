# Kernel: `mtu` past 65520 and `advmss` past 65495 are clamped silently (K6)

**Status:** recorded only. Not submitted to netdev.

**Found:** 2026-12-16, in workbench breadth wave W13, by the bug-class sweep in
[iproute2-route-write.md](iproute2-route-write.md).

**Code checked:** linux v7.4-rc4 (`b6a9fa34ce41`). **Seen live:** workbench kernel 7.3.1, ip 7.2.0, the same on two
fresh boots, and the host's kernel 7.3.5. The rows are under `pkg/xtcpnl/testdata/7_3_1/ws/rtx/`, and their
requests are pinned by `TestWsRtxCorpus`.

## Summary

RTAX_MTU and RTAX_ADVMSS above what an IP packet can carry are acked and clamped: an `mtu` of 100000 is stored as
65520, an `advmss` of 70000 as 65495. Both families share the conversion.

## Code (v7.4-rc4)

`ip_metrics_convert` (net/ipv4/metrics.c:10-13, the clamp at :47-50): `if (type == RTAX_ADVMSS && val > 65535 - 40) val = 65535 -
40; if (type == RTAX_MTU && val > 65535 - 15) val = 65535 - 15;`. No extack.

## Seen live

- **`rtx/k6-mtu-100000`:** `ip route add 198.51.100.0/24 dev d0 mtu 100000`. Sent `8{2=a0860100}`. rc 0,
  readback `mtu 65520`.
- **`rtx/k6-advmss-70000`:** `… advmss 70000`. Sent `8{8=70110100}`. rc 0, readback `advmss 65495`.
- **`rtx/k6-mtu-v6`:** `ip -6 route add 2001:db8:2::/64 dev d0 mtu 100000`. rc 0, readback `mtu 65520`.

## Expected vs actual

- **Expected:** EINVAL with an extack, or a documented clamp. The other u32 metrics are taken as given.
- **Actual:** a silent clamp; the caller reads back a different value from the one it set.

## Possible fix (not proposed upstream)

Refuse the out-of-range value with `NL_SET_ERR_MSG` in `ip_metrics_convert` (it already takes an extack).
Low: the clamp is old and harmless in effect.
