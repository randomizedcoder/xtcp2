# Kernel: a large bridge multicast interval reads back as a different number (K44)

**Status:** recorded only. Not submitted to netdev.

**Found:** 2026-12-05, in the gobridge increment 27 capture (27C, `docs/netlink/gobridge-status.md` V121). Kernel
notes K29–K44 for bridge vlan writes are in [iproute2-bridge-write.md](iproute2-bridge-write.md); this note is K44
there.

**Code checked:** linux v7.4-rc4 (`b6a9fa34ce41`), and torvalds `master` at `8e5ca834ee39` (2026-12-05), where
`kernel/time/time.c`, `net/bridge/br_vlan_options.c` and `br_multicast.c` have no commits since rc4. **Seen live:**
workbench kernel 7.3.1, `bridge` 7.2.0.

## Summary

`bridge vlan global set dev br0 vid 10 mcast_membership_interval -1` sends 18446744073709551615 (bridge's
`get_u64` accepts the sign, B105). The kernel acks, and `bridge vlan global show` then reports
`mcast_membership_interval 1844674407370`. That number is neither the value sent nor a clamp: the kernel stored the
largest number of jiffies it can, and its conversion back to clock ticks overflows on the way out. Four of the six
per-VLAN multicast intervals take any u64 unchecked (membership, querier, last member, query response); only the
query and startup query intervals are clamped (K43). A caller that writes a large value reads back an unrelated
one.

## Code (v7.4-rc4)

- **Stored unchecked.** `br_vlan_process_global_one_opts` (net/bridge/br_vlan_options.c:594-600) sets
  `v->br_mcast_ctx.multicast_membership_interval = clock_t_to_jiffies(val)`, and the querier, last member and query
  response intervals the same way. There is no policy range and no clamp.
- **Saturated on the way in.** `clock_t_to_jiffies` (kernel/time/time.c:694-708) returns `~0UL` for anything at or
  above `~0UL / (HZ / USER_HZ)`.
- **Overflowed on the way out.** The dump (br_vlan_options.c:421-422) reports
  `jiffies_to_clock_t(multicast_membership_interval)`. `jiffies_to_clock_t` (time.c:674-685) takes its generic arm
  when `TICK_NSEC % (NSEC_PER_SEC / USER_HZ) != 0`, as with HZ=1000: `div_u64((u64)x * TICK_NSEC, NSEC_PER_SEC /
  USER_HZ)`. With `x = ~0UL` and `TICK_NSEC = 1000000`, the product wraps to 2^64 − 10^6, and dividing by 10^7 gives
  1844674407370: the number in the readback, which also shows the workbench kernel is HZ=1000.
- **Not only per-VLAN.** The bridge-wide intervals (`IFLA_BR_MCAST_MEMBERSHIP_INTVL` and the rest, br_netlink.c)
  go through the same two helpers; that path is read from source, not seen live here.

## Seen live

| row | command | readback (vid 10) |
|---|---|---|
| `brvlanwrite/ec-094` | `… vid 10 mcast_membership_interval 30000` | `mcast_membership_interval 30000` |
| `brvlanwrite/ec-110` | `… vid 10 mcast_membership_interval -1` | `mcast_membership_interval 1844674407370` |
| `brvlanwrite/ec-108` | `… vid 10 mcast_query_interval 18446744073709551615` | `mcast_query_interval 8640000` (clamped, K43) |

`ec-110`'s request carries `BRIDGE_VLANDB_GOPTS_MCAST_MEMBERSHIP_INTVL` = 0xffffffffffffffff (its `ip.pcap`), and the
kernel acks it with error 0.

## What a fix could look like (for the user to judge, not sent)

- Give the per-VLAN intervals the clamp, or a policy range, that the query interval has (`br_multicast_set_query_intvl`),
  so an absurd value is refused or reported.
- Independently, `jiffies_to_clock_t` could saturate instead of wrapping when `x * TICK_NSEC` would overflow, so that
  a saturated value at least reads back as a large one.

## Question 1 (2026-12-29): would a maintainer take this as a bug?

**Probably not as it stands. Parked, not drafted.** The per-VLAN stores are Nikolay Aleksandrov's `2da0aea21f1c`
(2021); the bridge-wide ones in `br_netlink.c` (lines 1493-1517 on net-next `52ea7895c537`) are the same. The two
clamps that exist were added for crashes, not for readback: `99b40610956a` (query interval minimum, 2021, "a
crash") and `d1547bf460ba` (2025, a soft lockup), and the first says the value is overwritten "without returning
an error to avoid breaking user-space". A membership interval this large (more than 500 years) causes no crash
that I know of, only a readback that differs, and the way a user reaches it is `-1` accepted by iproute2's
`get_u64` (B105, our [posting 24](next-postings/24-lib-unsigned-minus-sign/), I10), which is where it would be
fixed if anywhere. The `jiffies_to_clock_t()` wrap is generic time code with other maintainers; not worth a
posting without a user.
