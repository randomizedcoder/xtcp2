# Kernel: vlan changelink acks a new vlan id or protocol and ignores it; qos maps are masked to 3 bits (LW10)

**Status:** recorded only. Not submitted to netdev.

**Found:** 2026-12-14, in workbench breadth wave W11, by the bug-class sweep in
[iproute2-link-addr-write.md](iproute2-link-addr-write.md), where the ip side (no range check on the qos maps) is
LW10.

**Code checked:** linux v7.4-rc4 (`b6a9fa34ce41`). **Seen live:** workbench kernel 7.3.1, ip 7.2.0.

## Summary

- **The id and protocol are ignored.** `ip link set v10 type vlan id 20` on an existing vlan returns 0 and
  changes nothing: `vlan_changelink` never reads `IFLA_VLAN_ID` or `IFLA_VLAN_PROTOCOL`. Nothing tells the caller
  that the id cannot change.
- **The qos maps are masked.** An ingress-qos-map key, or an egress-qos-map value, above 7 is masked to its low 3
  bits and stored. So `9:1` becomes `1:1` and overwrites priority 1's mapping.

## Code (v7.4-rc4)

- **changelink reads three attributes.** `vlan_changelink` (net/8021q/vlan_netlink.c:104-136) handles only
  `IFLA_VLAN_FLAGS` (:113), `IFLA_VLAN_INGRESS_QOS` (:119) and `IFLA_VLAN_EGRESS_QOS` (:126). `IFLA_VLAN_ID` and
  `IFLA_VLAN_PROTOCOL` are validated by `vlan_validate` (:39-102) and then dropped. Only `vlan_newlink`
  (:138-) uses them.
- **The maps are not range-checked.** `vlan_validate` does not look inside the qos nests. Then:
  - `vlan_dev_set_ingress_priority` indexes `ingress_priority_map[vlan_prio & 0x7]` (net/8021q/vlan_dev.c:198);
  - `vlan_dev_set_egress_priority` stores `(vlan_prio << VLAN_PRIO_SHIFT) & VLAN_PRIO_MASK` (:218).
  Both take the wire's u32 `from`/`to` into a u16 `vlan_prio`.
- **History.** changelink has ignored the id since the rtnl_link conversion, 07b5b17e157b ("[VLAN]: Use rtnl_link
  API", 2007).

## Seen live

Rows under pkg/xtcpnl/testdata/7_3_1/ws/linkaddrx/ (module 8021q, on the `d0` dummy):

| row | command | rc | readback (`ip -d link show`) |
|---|---|---|---|
| `lw10-vlan-id-change` | pre `ip link add link d0 name v10 type vlan id 10`; `ip link set v10 type vlan id 20` | 0 | `vlan protocol 802.1Q id 10` |
| `lw10-qos-ingress-9` | `ip link add link d0 name v11 type vlan id 11 ingress-qos-map 9:1` | 0 | `ingress-qos-map { 1:1 }` |
| `lw10-qos-egress-9` | `… name v12 … id 12 egress-qos-map 1:9` | 0 | `egress-qos-map { 1:1 }` |
| `lw10-qos-7` | `… name v13 … id 13 ingress-qos-map 7:1` | 0 | `ingress-qos-map { 7:1 }` |

The id-change request is `getlink v10 | newlink #4 18{1="vlan" 2{1=1400}}`: IFLA_VLAN_ID 20, sent and acked
(TestWsLinkaddrxCorpus).

## Expected vs actual

- **id or protocol change:** EOPNOTSUPP with an extack ("vlan id cannot be changed"), or applied. Actual: 0 and
  nothing changes.
- **qos map out of range:** EINVAL for a key or value above 7. Actual: masked, and a different priority's mapping is
  overwritten.

## Possible fixes (kernel side, not proposed upstream)

1. In `vlan_changelink`, refuse `IFLA_VLAN_ID` or `IFLA_VLAN_PROTOCOL` that differ from the device's, with an
   extack.
2. In `vlan_validate`, walk the qos nests and refuse an ingress `from` or egress `to` above 7.
