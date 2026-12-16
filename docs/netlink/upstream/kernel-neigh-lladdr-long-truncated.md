# Kernel: a too-long neighbour lladdr is acked and truncated (NB6)

**Status:** recorded only. Not submitted to netdev.

**Found:** 2026-12-15, in workbench breadth wave W12, by the bug-class sweep in
[iproute2-neigh-nexthop-write.md](iproute2-neigh-nexthop-write.md).

**Code checked:** linux v7.4-rc4 (`b6a9fa34ce41`). **Seen live:** workbench kernel 7.3.1, ip 7.2.0, the same on two
fresh boots. The rows are under `pkg/xtcpnl/testdata/7_3_1/ws/nbnhx/`, and their requests are pinned by
`TestWsNbnhxCorpus`.

## Summary

`RTM_NEWNEIGH` refuses an `NDA_LLADDR` shorter than the device's address length, but accepts a longer one. It
then stores the first `addr_len` bytes and returns 0, so the rest of the caller's address is dropped without
an error.

## Code (v7.4-rc4)

- **Only "too short" is checked.** `neigh_add` (net/core/neighbour.c:2134-2136) refuses
  `nla_len(tb[NDA_LLADDR]) < dev->addr_len` with "Invalid link address".
- **Then it copies `addr_len` bytes.** `__neigh_update` (:1500-1502) does
  `memcpy(&neigh->ha, lladdr, dev->addr_len)`.
- **The policy bounds it only at MAX_ADDR_LEN.** `nda_policy` (:2010) gives NDA_LLADDR
  `{ .type = NLA_BINARY, .len = MAX_ADDR_LEN }`, a maximum of 32, not the device's length.

## Seen live

- **`nbnhx/nb6-lladdr-8`:** `ip neigh add 192.0.2.9 lladdr 02:00:00:00:00:01:02:03 dev d0` (a veth, addr_len 6).
  - Sent: `2=0200000000010203`, 8 bytes.
  - rc 0. Readback: `lladdr 02:00:00:00:00:01 PERMANENT`.
- **`nbnhx/nb6-lladdr-5`:** 5 bytes are refused, `Error: Invalid link address.`, rc 2.
- **`nbnhx/nb5-lladdr-21`:** ip 7.2.0's 21-byte lladdr (NB5) is truncated the same way.

## Expected vs actual

- **Expected:** the length must equal `addr_len`, as `rtnl_setlink`'s IFLA_ADDRESS check (and, for an L2 device,
  the bridge fdb's ETH_ALEN check) requires.
- **Actual:** any length of at least `addr_len` is accepted, and the extra bytes are dropped silently.

## Possible fix (not proposed upstream)

Use `!=` in place of `<` at :2134. That could break a caller that relies on the slack today, so it may want an
extack-only warning first.
