# Kernel: RTM_SETNEIGHTBL takes any NDTPA_QUEUE_LEN, so the byte limit wraps (RT5)

**Status:** recorded only. Not submitted to netdev.

**Found:** 2026-12-09, probing the W1 `ntable` capture family on the workbench (`docs/netlink/coverage-status.md`,
"Workbench breadth"). The id is RT5 in the rtnl configuration objects' series (`iproute2-rtnl-config-objects.md`).

**Code checked:** linux v7.4-rc4. **Seen live:** workbench kernel 7.3.1, ip 7.2.0.

## Summary

`ip ntable change name arp_cache dev d0 queue 4294967295` exits 0, and the next `ip ntable show` reports
`queue 1183684765`. The kernel stores `NDTPA_QUEUE_LEN` as a byte count, `queue × SKB_TRUESIZE(ETH_FRAME_LEN)`,
in an `int`, with no range check. Any `queue` above `INT_MAX / SKB_TRUESIZE(ETH_FRAME_LEN)` wraps. The sysctl
that sets the same value (`net.ipv4.neigh.<dev>.unres_qlen`) refuses those values.

## Code (v7.4-rc4)

- **The policy is a bare u32.** `nl_ntbl_parm_policy[NDTPA_QUEUE_LEN] = { .type = NLA_U32 }`
  (net/core/neighbour.c:2451). `NDTPA_QUEUE_LENBYTES` is the same (2452).
- **The set multiplies and truncates.** `neightbl_set` does
  `NEIGH_VAR_SET(p, QUEUE_LEN_BYTES, nla_get_u32(tbp[i]) * SKB_TRUESIZE(ETH_FRAME_LEN))` (neighbour.c:2541-2544).
  The product is computed as `size_t` and stored into `int data[]` (include/net/neighbour.h:90). For 4294967295,
  the low 32 bits are `-SKB_TRUESIZE(ETH_FRAME_LEN)`.
- **The dump divides the negative value as unsigned.** `neightbl_fill_parms` puts
  `NEIGH_VAR(parms, QUEUE_LEN_BYTES) / SKB_TRUESIZE(ETH_FRAME_LEN)` (neighbour.c:2283-2284). The `int` is
  promoted to `size_t`, so the reply's `NDTPA_QUEUE_LEN` is `(2^64 − T) / T` truncated to u32: 1183684765 here.
- **The sysctl clamps.** `proc_unres_qlen` bounds the value by `unres_qlen_max`, which is
  `INT_MAX / SKB_TRUESIZE(ETH_FRAME_LEN)` (neighbour.c:3635-3651). The netlink path has no such bound.
- **`NDTPA_QUEUE_LENBYTES`** is stored straight from a u32, so values above `INT_MAX` also go negative. This was
  read from the code but not run.

## Trigger

In a fresh network namespace on the workbench:

```
ip link add d0 type dummy
ip ntable change name arp_cache dev d0 queue 4294967295     # rc 0
ip -j ntable show name arp_cache dev d0                     # "queue":1183684765
ip ntable change name arp_cache dev d0 app_probes 4294967295  # rc 0, read back as-is (no wrap: stored as u32)
```

## Impact (read from the code, not confirmed live)

`__neigh_event_send` compares `neigh->arp_queue_len_bytes + skb->truesize` (unsigned) against
`NEIGH_VAR(neigh->parms, QUEUE_LEN_BYTES)` (`int`, negative here). The usual conversions turn the negative limit
into a very large unsigned value, so the per-neighbour unresolved queue is effectively unbounded instead of
refused. This was not exercised.

## Pinning rows

- `ntable/chg-queue-max` (W1 capture): the change is acked, rc 0. The readback shows the wrapped value.
- `ntable/chg-queue-zero` (boundary): 0 is stored and read back as 0.

## goip

goip sends what ip sends (`NDTPA_QUEUE_LEN` u32 4294967295) and prints the kernel's reply. It matches ip. This is
not goip's to fix.
