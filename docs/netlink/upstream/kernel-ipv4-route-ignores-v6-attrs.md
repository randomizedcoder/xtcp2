# Kernel: IPv4 acks RTA_EXPIRES, RTA_PREF and RTA_TTL_PROPAGATE and drops them (K4)

**Status:** recorded only. Not submitted to netdev.

**Found:** 2026-12-16, in workbench breadth wave W13, by the bug-class sweep in
[iproute2-route-write.md](iproute2-route-write.md).

**Code checked:** linux v7.4-rc4 (`b6a9fa34ce41`). **Seen live:** workbench kernel 7.3.1, ip 7.2.0, the same on two
fresh boots, and the host's kernel 7.3.5. The rows are under `pkg/xtcpnl/testdata/7_3_1/ws/rtx/`, and their
requests are pinned by `TestWsRtxCorpus`.

## Summary

An IPv4 `RTM_NEWROUTE` carrying RTA_EXPIRES (an IPv6 route lifetime), RTA_PREF (the RFC 4191 router preference)
or RTA_TTL_PROPAGATE (an MPLS route attribute) is acked, and the route is installed without them: permanent,
with no preference. The caller is told nothing.

## Code (v7.4-rc4)

- `rtm_ipv4_policy` (net/ipv4/fib_frontend.c:687-708) has no entry for RTA_PREF (20), RTA_EXPIRES (23) or
  RTA_TTL_PROPAGATE (26), and its `strict_start_type` is RTA_DPORT + 1 (30). Attributes below 30 that the policy
  doesn't name pass `nlmsg_validate_deprecated` (:763-764).
- `rtm_to_fib_config`'s attribute loop (:797-858) has no case for them.

## Seen live

- **`rtx/k4-v4-expires-pref`:** `ip route add 198.51.100.0/24 dev d0 expires 10 pref high ttl-propagate
  disabled`.
  - Sent: `… 23=0a000000 20=01 26=00 4=03000000`.
  - rc 0. Readback: `unicast 198.51.100.0/24 dev d0 table main proto boot scope link`, permanent, no pref.

## Expected vs actual

- **Expected:** EINVAL with an extack naming the attribute, or at least for `expires`, whose silent loss turns a
  temporary route into a permanent one.
- **Actual:** acked and dropped.

## Possible fix (not proposed upstream)

Refuse the three in `rtm_to_fib_config` with `NL_SET_ERR_MSG_ATTR`. Raising `strict_start_type` would refuse
every unknown attribute, which is the general fix and the riskier one.
