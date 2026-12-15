# Kernel: a single nexthop accepts group attributes, and a group accepts onlink, unparsed (NH12, NH13)

**Status:** recorded only. Not submitted to netdev.

**Found:** 2026-12-15, in workbench breadth wave W12, by the bug-class sweep in
[iproute2-neigh-nexthop-write.md](iproute2-neigh-nexthop-write.md).

**Code checked:** linux v7.4-rc4 (`b6a9fa34ce41`). **Seen live:** workbench kernel 7.3.1, ip 7.2.0, the same on two
fresh boots. The rows are under `pkg/xtcpnl/testdata/7_3_1/ws/nbnhx/`, and their requests are pinned by
`TestWsNbnhxCorpus`.

## Summary

- **NH12:** `RTM_NEWNEXTHOP` for a single nexthop (no NHA_GROUP) is acked when it also carries
  `NHA_GROUP_TYPE` and `NHA_RES_GROUP`. Those are parsed only in the group branch, so on a single nexthop they
  are never validated. `buckets 0`, which a group refuses, is accepted.
- **NH13:** a group with `RTNH_F_ONLINK` in `nh_flags` is acked, and the flag is not kept.

## Code (v7.4-rc4)

- **The group branch parses the group attributes.** `rtm_to_nh_config` (net/ipv4/nexthop.c:3111) sets
  `cfg->nh_flags = nhm->nh_flags` (:3150). Only the `tb[NHA_GROUP]` branch (:3177-3207) reads NHA_GROUP_TYPE
  and NHA_RES_GROUP (`rtm_to_nh_config_grp_res`, :3072). That branch ends "no other attributes should be set",
  but nothing refuses NHA_OIF, NHA_GATEWAY or the flags there.
- **The single path ignores them.** It (:3209-3283) refuses blackhole with a gateway, and fdb with an oif, but
  not group-only attributes.
- **A group drops `nh_flags`.** `nexthop_create_group` (:2771) never copies `cfg->nh_flags` into the new
  nexthop. Only `nexthop_create` (:2968) does.

## Seen live

- **`nbnhx/nh12-single-resilient`:** `ip nexthop add id 7 dev d0 type resilient buckets 0`.
  - Sent: `… 1=07000000 5=03000000 12{1=0000} 3=0100`.
  - rc 0. Readback: `id 7 dev d0 scope host`.
- **`nbnhx/nh12-group-buckets0`:** the same on a group is refused, `Error: Number of buckets needs to be
  non-0.`, rc 2.
- **`nbnhx/nh13-group-onlink`:** `ip nexthop add id 100 group 21 onlink`.
  - Sent: `f=0x4`.
  - rc 0. Readback: `id 100 group 21 scope global`, with no `onlink` (`nh_fill_node` prints `nh->nh_flags`,
    :931).

## Expected vs actual

- **Expected:** strict validation refuses an attribute that doesn't apply, as it does for NHA_FDB with NHA_OIF.
- **Actual:** the attribute is acked and dropped.

## Possible fix (not proposed upstream)

- **Single path:** refuse NHA_GROUP_TYPE, NHA_RES_GROUP and NHA_HW_STATS_ENABLE when there is no NHA_GROUP.
- **Group branch:** refuse `nh_flags` other than 0.
