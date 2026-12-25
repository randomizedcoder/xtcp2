# Kernel: a nexthop dump ignores NHA_FDB, so `ip nexthop flush fdb` deletes every nexthop (NH16)

**Status:** recorded only. Not submitted to netdev.

**Found:** 2026-12-24, while writing goip's nexthop selectors (wave W17, `docs/netlink/ws-breadth-status.md`).

**Code checked:** net/ipv4/nexthop.c in linux v7.4-rc4 and net-next/main as fetched to 2026-12-22, the same in both.
**Seen live:** ip 7.3.0 in `unshare -rn` on a 7.3.5 host.

## The bug

- **The flag is read and never used.** `__nh_valid_dump_req` sets `filter->fdb_filter = nla_get_flag(tb[NHA_FDB])`
  (:3544). Nothing reads `fdb_filter`: `nh_dump_filtered` (:3483) tests the group flag, the device, the master and the
  family only.
- **Since the start.** 38428d68719c ("nexthop: support for fdb ecmp nexthops", 2020) parsed the flag and did not pass
  it to `nh_dump_filtered`. 56450ec6b7fc (2021) moved it into `struct nh_dump_filter`, still unread.
- **`ip` trusts the kernel.** `nh_dump_filter` (ip/ipnexthop.c) sends NHA_FDB, and neither `print_nexthop_nocache` nor
  `flush_nexthop` checks the reply. ip-nexthop(8) says of `fdb`: "show only fdb nexthops and nexthop groups".

## Reproducer

```
ip link add d0 type dummy; ip link set d0 up; ip addr add 10.0.0.2/24 dev d0
ip nexthop add id 1 via 10.0.0.1 dev d0
ip nexthop add id 5 via 10.0.0.9 fdb
ip route add 10.9.0.0/16 nhid 1
ip nexthop show fdb
ip nexthop flush fdb
```

- **Expected:** `show` lists id 5 only. `flush` deletes id 5 only.
- **Actual:** `show` lists both. `flush` prints `Flushed 2 nexthops`, rc 0, and the route over id 1 goes with it.

## Impact

`ip nexthop flush fdb` on a host that uses nexthop objects for routing deletes its routes. It needs CAP_NET_ADMIN and
that exact command, so it is a data-loss trap for an administrator, not a security problem.

## Possible fix (not proposed upstream)

In `nh_dump_filtered`, before the early `return false`, drop a nexthop that is not fdb when the flag is set. The bit is
`nh_info->fdb_nh` for a single nexthop and `nh_group->fdb_nh` for a group. A resilient bucket dump shares the
function, but its policy (`rtm_nh_policy_dump_bucket`) has no NHA_FDB, so it is not affected.

A check in `ip` as well would protect a new `ip` on an old kernel.

## Before sending

- Search lore again: a web search on 2026-12-24 found no fix or report.
- A selftest belongs in `fib_nexthops.sh`, which only tests that `nexthop bucket list fdb` is refused.

## goip

goip sends the flag and prints or deletes what comes back, as `ip` does. Its count can differ: `ip` counts acked
deletes, and a group that went with its last member fails with ENOENT.
