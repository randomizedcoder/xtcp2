# Kernel: deleting a VLAN a bridge port does not have is acked (K30)

**Status:** recorded only. Not submitted to netdev.

**Found:** 2026-12-05, in the gobridge increment 27 capture (27C, `docs/netlink/gobridge-status.md` V121). Kernel
notes K29–K44 for bridge vlan writes are in [iproute2-bridge-write.md](iproute2-bridge-write.md); this note is K30
there.

**Code checked:** linux v7.4-rc4 (`b6a9fa34ce41`), and torvalds `master` at `8e5ca834ee39` (2026-12-05), where
`net/bridge/br_netlink.c` and `br_vlan.c` have no commits since rc4. **Seen live:** workbench kernel 7.3.1, `bridge`
7.2.0.

## Summary

`bridge vlan del dev d1 vid 50`, on a port that has no vid 50, succeeds: the kernel acks the RTM_DELLINK, bridge
exits 0, and nothing changes. The same holds for a range none of which is on the port. `nbp_vlan_delete` does return
ENOENT for a missing vid, but `br_vlan_info` only uses the result to decide whether to send a notification, and
never returns it. A caller cannot tell a delete that removed something from one that matched nothing, which matters
to a script that deletes the wrong vid or the wrong port by mistake. The RTM_DELVLAN path for the same operation is
not reachable from `bridge`, so `vlan del` is the only way to delete, and it never fails on a missing vid.

## Code (v7.4-rc4)

- **The error is computed.** `nbp_vlan_delete` (net/bridge/br_vlan.c:1378) looks the vid up and returns `-ENOENT`
  when the port has no such vlan; `br_vlan_delete` (847) does the same for the bridge's own entry.
- **And thrown away.** `br_vlan_info`'s RTM_DELLINK arm (net/bridge/br_netlink.c:724-731) is
  `if (!nbp_vlan_delete(p, vinfo->vid)) *changed = true;`, the same for the MASTER flag's `br_vlan_delete`, and the
  bridge's own `br_vlan_delete`. `err` stays 0, so `br_process_vlan_info` and `br_afspec` return 0, and `br_dellink`
  acks.
- **Compare the add path,** where `nbp_vlan_add`'s errors (`Vlan id is invalid`, EINVAL; ENOMEM) are returned.

## Seen live

| row | command | stderr | rc | readback |
|---|---|---|---|---|
| `brvlanwrite/ec-024` | `bridge vlan del dev d1 vid 50` | (none) | 0 | d1 unchanged (1, 10, 20, 30–40) |
| `brvlanwrite/ec-025` | `bridge vlan del dev d1 vid 25-28` | (none) | 0 | d1 unchanged |
| `brvlanwrite/ec-119` | batch: `vlan del dev d1 vid 50`, then `vlan show dev d1` | (none) | 0 | the show lists d1 without 50 |

Each request is a well-formed RTM_DELLINK, acked with error 0 (each row's `ip.pcap`).

## What a fix could look like (for the user to judge, not sent)

- Return ENOENT from `br_vlan_info` when nothing was deleted, with an extack (`Vlan doesn't exist`), at least when
  no vid of the request matched. A range that is partly present needs a choice: delete what exists and report it,
  or refuse the whole range first.
- This changes behaviour scripts may rely on ("delete if present"), so it may need to stay as it is and be
  documented in bridge(8) instead.

## Question 1 (2026-12-29): would a maintainer take this as a bug?

**No. Closed, not drafted.** The behaviour was chosen. Nikolay Aleksandrov's `e19b42a1a066` ("bridge: netlink:
make setlink/dellink notifications more accurate", 2017, acked by Stephen Hemminger) is the commit that added the
`if (!nbp_vlan_delete(...)) *changed = true;` lines, and its message says the error is dropped "to keep backwards
compatibility with the opportunistic vlan delete, where one could specify a vlan range that has missing vlans
inside and still everything in that range will be cleared, this is mostly used to clear the whole vlan config with
a single call, i.e. range 1-4094". Lines blamed on net-next `52ea7895c537`. The only follow-up that might be
wanted is one sentence in bridge(8) under `bridge vlan delete`; not drafted.
