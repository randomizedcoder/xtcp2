# Kernel: a software bridge acks `IFLA_BRPORT_LEARNING_SYNC` and ignores it (K27)

**Status:** recorded only. Not submitted to netdev.

**Found:** 2026-12-05, in the gobridge increment 26 encoder oracle (26P, `docs/netlink/gobridge-status.md` V117).
Kernel notes K18–K28 for bridge writes are in [iproute2-bridge-write.md](iproute2-bridge-write.md); this note is
K27 there.

**Code checked:** linux v7.4-rc4 (`b6a9fa34ce41`), and torvalds `master` at `28a23309c8e4` (2026-12-05), where
`net/bridge/` has only `75dc1bad7897` (netfilter) and `da4a53461d46` (br_mdb.c) since rc4, and
`net/core/rtnetlink.c` and `include/uapi/linux/if_link.h` have none. **Seen live:** workbench kernel 7.3.1,
`bridge` 7.2.0.

## Summary

`bridge link set dev PORT learning_sync on|off` sends `IFLA_BRPORT_LEARNING_SYNC` inside `IFLA_PROTINFO` with no
flags, so `rtnl_bridge_setlink` hands it to the port's master, the software bridge. The bridge acks it with no
error and no extack, and changes nothing: no code on that path reads the attribute, and the bridge's dump never
reports it. The uapi documents the attribute as controlling "whether a given port will sync MAC addresses learned
on device port to bridge FDB", and iproute2's usage lists `learning_sync {on | off}` beside the flags that work, so
a caller has no way to tell the request was dropped, and no way to read the setting back.

## Code (v7.4-rc4)

- **The setter has no arm for it.** `br_setport` (net/bridge/br_netlink.c:951) maps each port flag with
  `br_set_port_flag(&set, &clear, tb, IFLA_BRPORT_*, BR_*)`: MODE, GUARD, FAST_LEAVE, PROTECT, LEARNING,
  UNICAST_FLOOD, MCAST_FLOOD, MCAST_TO_UCAST, BCAST_FLOOD, PROXYARP, PROXYARP_WIFI, VLAN_TUNNEL, NEIGH_SUPPRESS,
  ISOLATED, LOCKED, MAB, NEIGH_VLAN_SUPPRESS and NEIGH_FORWARD_GRAT. `IFLA_BRPORT_LEARNING_SYNC` is not among them,
  and no other line of br_netlink.c mentions it.
- **The policy does not name it,** and the parse is the lenient one: `br_setlink` parses PROTINFO with
  `nla_parse_nested_deprecated(tb, IFLA_BRPORT_MAX, protinfo, br_port_policy, NULL)` (br_netlink.c:1136). An
  attribute the policy leaves out is stored in `tb[]` unvalidated, and an attribute nobody reads from `tb[]` is
  dropped without a word.
- **The dump does not report it.** `br_port_fill_attrs` (br_netlink.c:234) puts the other flags; `LEARNING_SYNC`
  is put only by `ndo_dflt_bridge_getlink` (net/core/rtnetlink.c:5507), which serves a driver's `self` dump.
- **Where it does work.** `BR_LEARNING_SYNC` is set by the prestera and mlxsw switchdev drivers on their own ports,
  and the s390 qeth driver's `ndo_bridge_setlink` reads `IFLA_BRPORT_LEARNING_SYNC` with `self`, refusing it with
  "Operation not supported by HW" (EOPNOTSUPP) when the device cannot (drivers/s390/net/qeth_l2_main.c:1004-1010).
  So the attribute is meaningful only on the `self` path to a device that implements it.
- **History.** `efacacdaf7cb` ("bridge: add new brport flag LEARNING_SYNC", 2014-11-28) added the uapi value and
  `BR_LEARNING_SYNC`, and `2c3c031c8f89` added it to `ndo_dflt_bridge_getlink`. Neither, nor anything since, gave
  the software bridge's setter or dump an arm for it.

## Seen live

Rows `brlinkwrite/ec-011` (`bridge link set dev d1 learning_sync on`) and `ec-012` (`… off`), on br0 with dummy
ports:

- the captured request carries `IFLA_PROTINFO|NLA_F_NESTED` holding `IFLA_BRPORT_LEARNING_SYNC` 1 (or 0), with no
  `IFLA_AF_SPEC` flags, so it goes to the master;
- the kernel acks it, rc 0, nothing on stderr;
- the readback, `bridge -d link show` (`netlink_route_link.pcap`), has no `IFLA_BRPORT_LEARNING_SYNC` for d1, and
  every other attribute is as before.

`TestWsBrLinkWrite` (pkg/xtcpnl, `-tags gobridge_write`) pins this: for any accepted write that set it, the
attribute must be absent from the kernel's dump.

## What a fix could look like (for the user to judge, not sent)

- Refuse it on the master path: give `br_port_policy` an entry for `IFLA_BRPORT_LEARNING_SYNC` that `br_setport`
  rejects with an extack such as "learning_sync is only supported by devices, use self", or
- implement it as a port flag the software bridge stores and reports (it has nothing to sync, so storing it is of
  doubtful use), or
- on the iproute2 side, document in bridge.8 that `learning_sync` needs `self`.

## Question 1 (2026-12-29): would a maintainer take this as a bug?

**No, not as a kernel bug. Closed, not drafted.** Scott Feldman's `efacacdaf7cb` ("bridge: add new brport flag
LEARNING_SYNC", 2014) describes it as syncing entries "learned on bridge port device" to the bridge's FDB: a flag
for switch drivers (prestera, mlxsw, qeth), reached with `self`. The software bridge has nothing to sync, and the
lenient `nla_parse_nested_deprecated()` drop is the general behaviour of that parse, not specific to this flag;
changing it is the kind of strict-validation work the maintainers do themselves. bridge(8) says only "Controls
whether a given port will sync MAC addresses learned on device port to bridge FDB" (`man/man8/bridge.8:568` on
iproute2 `dd6815bf`); a sentence saying it needs a device that supports it, with `self`, is a possible small
iproute2 documentation patch. Not drafted.
