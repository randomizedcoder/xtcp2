# Kernel: IPv6 `prepend` appends, and a duplicate `append` clears `expires` (K9, K10)

**Status:** recorded only. Not submitted to netdev.

**Found:** 2026-12-16, in workbench breadth wave W13, by the bug-class sweep in
[iproute2-route-write.md](iproute2-route-write.md).

**Code checked:** linux v7.4-rc4 (`b6a9fa34ce41`). **Seen live:** workbench kernel 7.3.1, ip 7.2.0, the same on two
fresh boots, and the host's kernel 7.3.5. The rows are under `pkg/xtcpnl/testdata/7_3_1/ws/rtx/`, and their
requests are pinned by `TestWsRtxCorpus`.

## Summary

- **K9.** `ip route prepend` is NLM_F_CREATE without APPEND or REPLACE. On IPv4 it adds a separate route ahead of
  the existing one. On IPv6 a route with the same prefix and metric and a different gateway becomes an ECMP
  sibling, appended last: `prepend` and `append` give the same result, and the "prepended" hop is second.
- **K10.** An IPv6 `append` of a route that already exists (same gateway) returns EEXIST, but first rewrites the
  existing route: with no `expires` in the request, the existing route's expiry is cleared and it becomes
  permanent.

## Code (v7.4-rc4)

`fib6_add_rt2node` (net/ipv6/ip6_fib.c):

- **K10.** On `rt6_duplicate_nexthop` (:1172-1193): if the existing route expires and the new one doesn't,
  `fib6_clean_expires(iter)` and `fib6_may_remove_gc_list`; otherwise `fib6_set_expires(iter, rt->expires)`;
  then `return -EEXIST`. The ADDRCONF/PREFIX_RT flags and the PMTU are also rewritten before the error.
- **K9.** A non-duplicate with the same metric that `rt6_qualify_for_ecmp` counts as a sibling (:1195-1209),
  whatever NLM_F_APPEND says, and the new route is linked after the existing siblings.

## Seen live

- **`rtx/k9-prepend-v6`** (corner): pre `ip -6 route add 2001:db8:2::/64 via 2001:db8:1::1 dev d0`; then `ip -6
  route prepend 2001:db8:2::/64 via 2001:db8:1::2 dev d0` (`nf=0x400`). rc 0, readback one route with `nexthop via
  2001:db8:1::1 … nexthop via 2001:db8:1::2`: the prepended hop is last.
- **`rtx/k9-prepend-v4`** (positive): the IPv4 form. rc 0, readback two routes, `via 192.0.2.2` first.
  - **Extended in W15 (FX5):** `fibx/fx5-prepend-v4` repeats it. `fibx/fx5-prepend-v4-dup` prepends the existing
    route itself and gets `File exists`, rc 2, the route unchanged
    ([iproute2-fib-selftest-write.md](iproute2-fib-selftest-write.md#dropped-with-reasons)).
- **`rtx/k10-append-dup-expires`** (corner): pre `ip -6 route add 2001:db8:2::/64 via 2001:db8:1::1 dev d0
  expires 300`; then `ip -6 route append 2001:db8:2::/64 via 2001:db8:1::1 dev d0` (`nf=0xc00`). `RTNETLINK
  answers: File exists`, rc 2, and the readback has no `expires`: the route is now permanent.

## Expected vs actual

- **K9 expected:** `prepend` puts the new hop first, or IPv6 refuses `prepend` for a multipath join. **Actual:**
  the same as `append`.
- **K10 expected:** an error leaves the table as it was. **Actual:** the existing route's lifetime changes, and
  the caller is told the request failed.

## Possible fix (not proposed upstream)

- K9: link the new sibling first when NLM_F_APPEND is absent, or document that IPv6 ignores the order.
- K10: return -EEXIST before touching `iter` for a netlink request. The expiry update looks meant for routes
  the kernel itself refreshes (RA-learned ones); keeping it for those alone would keep that behaviour.
