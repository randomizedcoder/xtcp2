# Kernel: an altname list is applied one by one, so a failure leaves the earlier names (LW8)

**Status:** recorded only. Not submitted to netdev.

**Found:** 2026-12-14, in workbench breadth wave W11, by the bug-class sweep in
[iproute2-link-addr-write.md](iproute2-link-addr-write.md), where the ip side of the same lead is LW8.

**Code checked:** linux v7.4-rc4 (`b6a9fa34ce41`). **Seen live:** workbench kernel 7.3.1, ip 7.2.0.

## Summary

`RTM_NEWLINKPROP` with several `IFLA_ALT_IFNAME`s in its `IFLA_PROP_LIST` adds them in order and returns at the
first error. The names added before it are not removed. So the request fails (the caller sees, for example,
EEXIST) and part of it took effect anyway. `RTM_DELLINKPROP` has the same shape.

## Code (v7.4-rc4)

- **The loop returns on the first error.** `rtnl_linkprop` (net/core/rtnetlink.c:4459-4505) walks the list with
  `nla_for_each_nested` and calls `rtnl_alt_ifname` for each `IFLA_ALT_IFNAME` (:4492-4499). On an error it returns
  it. It does not call `netdev_state_change` for the names already added, though `changed` is set.
- **Each name is committed as it goes.** `rtnl_alt_ifname` (:4417-4457) → `netdev_name_node_alt_create`
  (net/core/dev.c:346-362), which adds the node to the name hash and the device's list at once. The name's only
  check is a lookup for a duplicate (EEXIST, dev.c:351-353).
- **History.** The loop is as 36fbf1e52bd3 ("net: rtnetlink: add linkprop commands to add and delete alternative
  ifnames", 2019) wrote it.

## Seen live

Row `linkaddrx/lw8-prop-partial` (pkg/xtcpnl/testdata/7_3_1/ws/linkaddrx/) runs this on the `d0` dummy:

```
ip link property add dev d0 altname a1 altname d0
```

- **Sent:** one NEWLINKPROP, `prop #3 52{53="a1" 53="d0"}` (TestWsLinkaddrxCorpus).
- **Result:** rc 2, `RTNETLINK answers: File exists`, because `d0` is the device's own name.
- **Readback** (`ip -d link show`): `altname a1`.

No RTM_NEWLINK notification is sent for the a1 change, because the early return skips `netdev_state_change`. A
listener on RTNLGRP_LINK does not learn about a1 until something else changes the link.

## Expected vs actual

- **Expected:** all or nothing. Either the request fails and no name is added, or it succeeds.
- **Actual:** it fails, a1 is added, and no notification is sent.

## Possible fixes (kernel side, not proposed upstream)

1. Check every name for a duplicate (and for a duplicate within the list) before adding any.
2. Or, on an error, destroy the names this request added, and keep the notification for what stayed.
3. At least call `netdev_state_change` when `changed` is set, even on the error path.
