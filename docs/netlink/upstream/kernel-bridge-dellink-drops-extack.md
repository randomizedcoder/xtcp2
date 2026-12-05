# Kernel: a bridge VLAN delete drops the extack its add path sets (K29)

**Status:** recorded only. Not submitted to netdev.

**Found:** 2026-12-05, in the gobridge increment 27 capture (27C, `docs/netlink/gobridge-status.md` V121). Kernel
notes K29–K44 for bridge vlan writes are in [iproute2-bridge-write.md](iproute2-bridge-write.md); this note is K29
there.

**Code checked:** linux v7.4-rc4 (`b6a9fa34ce41`), and torvalds `master` at `8e5ca834ee39` (2026-12-05), where
`net/bridge/br_netlink.c`, `br_vlan.c` and `net/core/rtnetlink.c` have no commits since rc4. **Seen live:**
workbench kernel 7.3.1, `bridge` 7.2.0.

## Summary

`bridge vlan add` and `bridge vlan del` send the same `IFLA_AF_SPEC` (one `IFLA_BRIDGE_VLAN_INFO`) in RTM_SETLINK and
RTM_DELLINK. The kernel validates both with the same helpers, and both refuse vid 0 and vid 4095 with EINVAL. The
add path passes its `netlink_ext_ack` down, so the caller is told `Vlan id is invalid`. The delete path passes NULL,
so the same mistake on a delete comes back as a bare EINVAL: `RTNETLINK answers: Invalid argument`, with nothing to
say which attribute, or which check, failed.

## Code (v7.4-rc4)

- **The add path keeps it.** `br_setlink` (net/bridge/br_netlink.c:1111) calls `br_afspec(br, p, afspec,
  RTM_SETLINK, &changed, extack)`, and `br_process_vlan_info` checks `br_vlan_valid_id(vinfo_curr->vid, extack)`,
  which sets `NL_SET_ERR_MSG_MOD(extack, "Vlan id is invalid")` (br_private.h:840-848). The range checks
  (`br_vlan_valid_range`) and the tunnel path use the same extack.
- **The delete path drops it.** `br_dellink` (br_netlink.c:1168) is called by `rtnl_bridge_dellink` with no extack
  parameter at all (`ndo_bridge_dellink(dev, nlh, flags)`), and calls `br_afspec(br, p, afspec, RTM_DELLINK,
  &changed, NULL)` (line 1185). Every message `br_afspec` and its callees would set is lost.
- **The rest of the path agrees:** `ndo_bridge_dellink` has no `extack` argument in `struct net_device_ops`, unlike
  `ndo_bridge_setlink`, which gained one. So the fix is one level up as well as in the bridge.

## Seen live

| row | command | stderr | rc |
|---|---|---|---|
| `brvlanwrite/ng-002` | `bridge vlan add dev d1 vid 4095` | `Error: bridge: Vlan id is invalid.` | 255 |
| `brvlanwrite/ng-008` | `bridge vlan del dev d1 vid 4095` | `RTNETLINK answers: Invalid argument` | 255 |
| `brvlanwrite/ng-001` | `bridge vlan add dev d1 vid 0` | `Error: bridge: Vlan id is invalid.` | 255 |
| `brvlanwrite/ng-009` | `bridge vlan del dev d1 vid 0` | `RTNETLINK answers: Invalid argument` | 255 |

Both requests are the same apart from the message type (each row's `ip.pcap`). The add's NLMSG_ERROR has
`NLM_F_ACK_TLVS` and `NLMSGERR_ATTR_MSG` "bridge: Vlan id is invalid"; the delete's has flags 0 and only the echoed
request.

## What a fix could look like (for the user to judge, not sent)

- Give `ndo_bridge_dellink` an `extack` argument, as `ndo_bridge_setlink` has, pass `rtnl_bridge_dellink`'s extack
  through, and hand it to `br_afspec` in `br_dellink`.
- The drivers implementing `ndo_bridge_dellink` would take the new argument and could ignore it.
