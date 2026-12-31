# Kernel: a resilient group's timers wrap at 2^32 jiffies (KF4)

**Status:** recorded only. Not submitted to netdev.

**Found:** 2026-12-18, in workbench breadth wave W15, reading the `fibx/fx2-idle-max` capture for FX2 in
[iproute2-fib-selftest-write.md](iproute2-fib-selftest-write.md). The readback printed a timer ten times smaller
than the one set.

**Code checked:** linux v7.4-rc4 (`b6a9fa34ce41`). **Seen live:** workbench kernel 7.3.1 (CONFIG_HZ=1000), ip 7.2.0,
the same on two fresh boots. The rows are under `pkg/xtcpnl/testdata/7_3_1/ws/fibx/`, and their requests are
pinned by `TestWsFibxCorpus`.

## Summary

`rtm_nh_get_timer` converts NHA_RES_GROUP_IDLE_TIMER and NHA_RES_GROUP_UNBALANCED_TIMER from clock_t to jiffies as
an `unsigned long`, and refuses only `~0UL`. The value is then stored in `struct nh_res_table`'s `u32 idle_timer`
and `u32 unbalanced_timer`, which drop the high bits. At HZ=1000 any timer above 4294967 s (about 49.7 days) wraps
with no error: the group gets a different, shorter timer than the one acked.

## Code (v7.4-rc4)

- include/net/nexthop.h:95-96: `u32 idle_timer; u32 unbalanced_timer;` in `struct nh_res_table`.
  `struct nh_config` (:45-46) holds them as `unsigned long`.
- net/ipv4/nexthop.c:3047-3070 `rtm_nh_get_timer`: `timer = clock_t_to_jiffies(value); if (timer == ~0UL)` "Timer
  value too large". On 64 bits, `clock_t_to_jiffies` of a u32 never returns `~0UL`, so the check never fires.
- :577-578 (`nexthop_res_table_alloc`) and :2332-2335 (`replace_nexthop_grp`) assign the `unsigned long` to the u32
  fields.
- :656-659 report the stored value back with `jiffies_to_clock_t`.
- The fields date from `283a72a5599e` ("nexthop: Add implementation of resilient next-hop groups", 2021-03-11).

## Seen live

- **`fibx/fx2-idle-max`:** `ip nexthop add id 10 group 1/2 type resilient buckets 8 idle_timer 42949671`. Sent
  `12{1=0800 2=3cffffff}`, IDLE_TIMER 4294967100 (42949671 s). rc 0.
  - The dump reply's IDLE_TIMER is `d5989919`, 429496533 (4294965.33 s).
  - That is 42949671000 jiffies mod 2^32 = 4294965336, divided by 10.
  - Readback: `idle_timer 4.29497e+06` (the `%g` is FX6).
- **`fibx/fx2-unbal-max`:** the same for `unbalanced_timer 42949671`: rc 0, readback `unbalanced_timer
  4.29497e+06`.
- **`fibx/fx2-idle-0`** and the default (120 s) read back as set.

## Expected vs actual

- **Expected:** a timer the kernel can't hold is refused with "Timer value too large". The check exists for that.
- **Actual:** acked, and silently replaced by the value mod 2^32 jiffies. A timer just past the limit becomes a
  few seconds. With HZ=250 the limit is about 198.8 days; with HZ=100, ip's own cap is lower than the kernel's.

## Possible fix (not proposed upstream)

In `rtm_nh_get_timer`, refuse `timer > U32_MAX` (or `timer >= U32_MAX`) with the existing extack, or widen the two
fields to `unsigned long`. The deadline arithmetic (:1131, :1137, :1864-1872) already adds them to `unsigned long`
jiffies. Check `tools/testing/selftests/net/fib_nexthops.sh` first: none of its timers comes near the limit.
