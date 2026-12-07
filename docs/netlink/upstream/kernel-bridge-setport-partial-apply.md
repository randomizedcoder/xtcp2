# Kernel: a refused bridge port write is partly applied (K25)

**Status:** recorded only. Not submitted to netdev.

**Found:** 2026-12-05, in the gobridge increment 26 capture (26C, `docs/netlink/gobridge-status.md` V116). Kernel
notes K18–K28 for bridge writes are in [iproute2-bridge-write.md](iproute2-bridge-write.md); this note is K25 there.

**Code checked:** linux v7.4-rc4 (`b6a9fa34ce41`), and torvalds `master` at `28a23309c8e4` (2026-12-05): since rc4,
`net/bridge/` has only `75dc1bad7897` (netfilter) and `da4a53461d46` (br_mdb.c, br_private.h's
`BR_SGRP_F_NEW`), and `net/core/rtnetlink.c` none. **Seen live:** workbench kernel 7.3.1, `bridge` 7.2.0.

## Summary

One RTM_SETLINK for a bridge port can carry port flags (hairpin, learning, flood, locked, …) beside the cost, the
priority, the STP state, the multicast router type and the backup port. `br_setport` commits every flag first, and
only then range-checks the rest, returning at the first error. So a request refused with ERANGE or EINVAL has
already changed the port's flags. The caller gets an error for the whole request and has no way to know that half
of it landed. The same shape sits one level up: `rtnl_bridge_setlink` runs the master's setlink, then the device's,
and a failure in the second leaves the first applied.

## Code (v7.4-rc4)

- **Flags first, committed.** `br_setport` (net/bridge/br_netlink.c:951) collects every flag attribute into
  set/clear masks, checks MAB's precondition, offers the change to switchdev (`br_switchdev_set_port_flag`, 1009),
  then commits it with `try_cmpxchg(&p->flags, …)` (1015) and runs `br_port_flags_change` (1020).
- **Then the checked values, each returning on error.** The cost (`br_stp_set_path_cost`, 1024: ERANGE outside
  1–65535), the priority (`br_stp_set_port_priority`, 1032: ERANGE above 63), the state (`br_set_port_state`, 1040:
  EINVAL above 4, EBUSY under kernel STP, ENETDOWN on a port that is not up), the multicast router type
  (`br_multicast_set_port_router`, 1053: EINVAL above 3) and the backup port (`nbp_backup_change`, 1096). A failure
  in one of these leaves the flags, and any earlier value in that list, as already set; the values after it (say
  the backup port, after a cost that failed) are not applied at all.
- **No rollback,** and no extack saying which attribute failed: the range checks return a bare errno.
- **One level up.** `rtnl_bridge_setlink` (net/core/rtnetlink.c:5695-5773) calls the master's
  `ndo_bridge_setlink` (5744) and clears `BRIDGE_FLAGS_MASTER` (5749) before calling the device's own (5756) for
  `BRIDGE_FLAGS_SELF`. When both flags are set and the device's call fails, the master's changes stay.

## Seen live

Row `brlinkwrite/ng-049`, `bridge -d -force -batch b.txt` with

```
link set dev d1 hairpin on cost 70000
link show dev d1
```

- The first line sends `IFLA_BRPORT_MODE` 1 and `IFLA_BRPORT_COST` 70000. The kernel answers ERANGE and bridge prints
  `RTNETLINK answers: Numerical result out of range` and `Command failed b.txt:1`.
- The second line's dump shows d1 with `hairpin on`: the refused request's flag was applied.

Row `brlinkwrite/ng-004` (`bridge link set dev d1 hwmode vepa master`) is the upper-level shape: FLAGS 3 makes
`rtnl_bridge_setlink` run the bridge's setlink, then the dummy's missing one, which fails with EOPNOTSUPP.

## What a fix could look like (for the user to judge, not sent)

- Validate every value before committing anything: check cost, priority, state, router type and backup port first,
  then commit the flags and values together. The range checks are pure, so they can move ahead of the commit.
- Or set an extack naming the failing attribute (`NL_SET_ERR_MSG_ATTR`), so the caller at least learns which one
  it was, and document that a failed setlink may be partly applied.

## Also in increment 27 (vlan writes)

The same shape, refused after part of the request landed, shows up in four more bridge paths. Each was seen live in
a `-force` batch whose second line reads the state back (gobridge 27C, `docs/netlink/gobridge-status.md` V121;
K31, K34, K36, K40 and K42 in [iproute2-bridge-write.md](iproute2-bridge-write.md)).

| path | request | refusal | what landed | row |
|---|---|---|---|---|
| `rtnl_bridge_setlink`, master then self (rtnetlink.c:5736-5756) | `vlan add dev d1 vid 50 master self` | EOPNOTSUPP (the dummy has no `ndo_bridge_setlink`) | vid 50 on d1 | `brvlanwrite/ng-102` |
| `br_vlan_process_options`, a range (br_vlan_options.c:327-370) | `vlan set dev d1 vid 10-20 state 2`, vid 13 missing | ENOENT `Vlan in range doesn't exist, can't process options` | 10–12 `learning` | `brvlanwrite/ng-103` |
| `br_vlan_process_one_opts`, fixed order (br_vlan_options.c:213-298) | `vlan set dev br0 vid 10 state 2 neigh_suppress on` | EINVAL `Can't set neigh_suppress for non-port vlans` | br0 vid 10 `learning` | `brvlanwrite/ng-104` |
| `br_vlan_rtm_process_global_options`, a range (br_vlan_options.c:731-772) | `vlan global set dev br0 vid 10-20 mcast_snooping 0`, vid 13 missing | ENOENT `Vlan in range doesn't exist, can't process global options` | 10–12 `mcast_snooping 0` | `brvlanwrite/ng-106` |
| `br_vlan_process_global_one_opts`, fixed order (br_vlan_options.c:546-658) | `vlan global set dev br0 vid 10 mcast_snooping 0 mcast_igmp_version 4` | EINVAL (bare) | vid 10 `mcast_snooping 0` | `brvlanwrite/ng-105` |

The per-vid and global option walks do send a notification for the vids they changed before the failure
(`br_vlan_notify` and `br_vlan_global_opts_notify` after the loop, br_vlan_options.c:366-368 and 771-772), so a monitor sees the partial change, but the
requester gets only the error. Unchanged at torvalds `master` `8e5ca834ee39` (2026-12-05).

## Also in increment 28 (vni writes)

The vxlan vni filter has the same shape, and unlike the bridge it refuses a delete of a missing VNI, so both add and
delete can land part of a range (gobridge 28C, `docs/netlink/gobridge-status.md` V127; K47 in
[iproute2-bridge-write.md](iproute2-bridge-write.md)). `vxlan_vni_add_del` (vxlan_vnifilter.c:912-940) loops the
range and `goto out` on the first error, after `vxlan_process_vni_filter` has already notified each VNI it changed.

| path | request | refusal | what landed | row |
|---|---|---|---|---|
| `vxlan_vni_add_del`, add (vxlan_vnifilter.c:912-940) | `vni add dev vx0 vni 10-20`, 15 in use on vx1 | EEXIST `VNI in use` at 15 | 10–14 on vx0 | `brvniwrite/ng-017`, `ng-051` |
| `vxlan_vni_add_del`, delete | `vni del dev vx1 vni 20-25`, 23 absent | ENOENT at 23 | 20–22 deleted | `brvniwrite/ng-018`, `ng-052` |
| `vxlan_process_vni_filter`, a dropped item (vxlan_vnifilter.c:1076-1081) | a 84-item list bridge truncates (B110) | EINVAL `vni start nor end found in vni entry` on the empty nest | the first 83 VNIs | `brvniwrite/ng-023`, `ng-053` |

Contrast K30 in [kernel-bridge-vlan-del-missing-acked.md](kernel-bridge-vlan-del-missing-acked.md): the bridge acks a
delete of a missing vid, where vxlan refuses it (ENOENT) and stops. Unchanged at torvalds `master` `55b53566aca7`
(2026-12-06).

## Also in increment 29 (fdb writes)

The fdb writes add three cases (gobridge 29C, `docs/netlink/gobridge-status.md` V133; K54, K55 and K61 in
[iproute2-bridge-write.md](iproute2-bridge-write.md)). Each commits one step and then returns the next step's
error, with no rollback:

| path | request | refusal | what landed | row |
|---|---|---|---|---|
| `rtnl_fdb_add`, master then self (rtnetlink.c:4811-4893) | `fdb add M dev d1 master self static vlan 10` on a dummy port | the default handler's bare EINVAL (`static` is not PERMANENT, K65) | the bridge entry on vid 10 | `brfdbwrite/ng-095` |
| the same, on a vxlan port | `fdb add M dev vx0 master self static nhid 99` | `Nexthop id does not exist` from the vxlan | the bridge entry and its vid 0/1/10 copies | `brfdbwrite/ng-097` |
| `br_fdb_add`'s vid-0 copy loop (br_fdb.c:1432-1446) | `fdb add M dev d1 master static` with vid 10 already present | EEXIST at the vid 10 copy | vid 0 and the vid 1 copy | `brfdbwrite/ng-096` |
| `rtnl_fdb_del` bulk, master then self (rtnetlink.c:4922-5027) | `fdb flush dev vx0 master self vlan 10` | `Unsupported attribute` from the vxlan's bulk policy | the bridge flushed vid 10 (0f:10 gone) | `brfdbwrite/ng-098` |

Unchanged at torvalds `master` `292ac9b693fa` (2026-12-06), where the newest commits to `rtnetlink.c` and
`br_fdb.c` are already in v7.4-rc4.
