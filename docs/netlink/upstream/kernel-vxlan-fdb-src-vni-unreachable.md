# Kernel: a vxlan fdb entry added with `src_vni` on a non-metadata device can't be found again (K69)

**Update 2026-12-16 (critical review):** this is a regression from `1f763fa808e9` (v6.16); before it the lookup on such a device compared the MAC only. The fix in [kernel posting 4](kernel-postings/4-vxlan-fdb-updates/) `net/` uses the device's VNI as the key and refuses nothing.

**Status:** **closed 2026-12-25.** Sent as an RFC on 2026-12-21
([kernel posting 4](kernel-postings/4-vxlan-fdb-updates/README.md#reply-of-2026-12-25)); the vxlan maintainer prefers no
change unless someone is actually affected, and Dave agreed. First drafted 2026-12-16 as the refusal form of the
sketch below.

**Found:** 2026-12-06, in the gobridge increment 29 capture (29C, `docs/netlink/gobridge-status.md` V133). The
kernel notes for the `bridge fdb` writes, K54–K69, are in [iproute2-bridge-write.md](iproute2-bridge-write.md);
this one is K69. The source survey (29X) missed it. It showed up because rows predicted to hit the fixture's
entry missed it instead.

**Code checked:** linux v7.4-rc4 (`b6a9fa34ce41`), and torvalds `master` at `292ac9b693fa` (2026-12-06). On master,
`drivers/net/vxlan/vxlan_core.c`'s newest commit is `7308ef8b4a67` ("vxlan: Stop rejecting dynamic FDB entries
with a nexthop ID"), and `vxlan_find_mac_rcu` and `vxlan_fdb_alloc` are unchanged there. **Seen live:** workbench
kernel 7.3.1, `bridge` 7.2.0.

## Summary

On a vxlan device without `external` (no `VXLAN_F_COLLECT_METADATA`), the fdb is keyed on {MAC, VNI}. The two
sides of that key disagree:

- **Lookups** (add, append, replace, del, and TX) always use the **device's own VNI**, whatever the request says.
- **Inserts** store the entry under the request's **`NDA_SRC_VNI`**, which defaults to the device's VNI but can be
  set to anything.

`bridge fdb add 02:00:00:00:0b:01 dev vx0 dst 192.0.2.3 src_vni 300` on a device with `id 100` is acked. It stores
an entry under {MAC, 300} that no later lookup reaches:

- **del** gets ENOENT, with or without `src_vni 300`. The lookup is for {MAC, 100}.
- **append and replace** with `src_vni 300` also miss, fall through to create, and collide with the stuck entry in
  the rhashtable: EEXIST. "File exists" for an entry the same message can't update.
- **An EXCL add without `src_vni`** succeeds, and the device now holds two entries for one MAC.
- **TX** looks up {MAC, 100} too, so the stuck entry never forwards a frame.
- **The dump hides it.** `NDA_SRC_VNI` is reported only on metadata devices, so `bridge fdb show` prints both
  entries as the same line.

Only a bulk flush that names `src_vni 300` removes the entry (the flush walks the table and compares `f->key.vni`
directly), or deleting the device.

## Code (v7.4-rc4, `drivers/net/vxlan/vxlan_core.c`)

- **The lookup key**, `vxlan_find_mac_rcu` (383-397):
  ```c
  if (!(cfg->flags & VXLAN_F_COLLECT_METADATA))
          key.vni = cfg->vni;
  else
          key.vni = vni;
  ```
  The update path (`vxlan_fdb_update`, 1125) and the delete path (`__vxlan_fdb_delete`, 1297) pass the request's
  `src_vni`, which this ignores on a non-metadata device.
- **The insert key**, `vxlan_fdb_alloc` (793): `f->key.vni = src_vni;`, with no check of the device's mode.
- **The parse**, `vxlan_fdb_parse` (1210-1218): it accepts `NDA_SRC_VNI` on any device. Without it, `*src_vni =
  cfg->vni`, which is why the ordinary case works.
- **The dump**, `vxlan_fdb_info` (234-236): `NDA_SRC_VNI` only `if ((cfg->flags & VXLAN_F_COLLECT_METADATA) &&
  fdb->key.vni)`.
- **The flush**, `vxlan_fdb_flush_matches` (3109): `if (desc->src_vni && f->key.vni !=
  desc->src_vni)`. This compares the stored key directly, so it is the one path that can see the entry.

## Seen live

The fixture is `fdbVxFix` (`tools/nlcapgen/matrix_bridgefdb.go`): vx0 `id 100 local 192.0.2.10 nolearning`, with
`bridge fdb add 02:00:00:00:0b:01 dev vx0 dst 192.0.2.3 src_vni 300` among its entries.

| row | command | result |
|---|---|---|
| `brfdbwrite/ng-018` | `fdb del 02:00:00:00:0b:01 dev vx0` | `RTNETLINK answers: No such file or directory`, rc 255 |
| `brfdbwrite/ng-019` | `fdb del 02:00:00:00:0b:01 dev vx0 src_vni 300` | the same ENOENT |
| `brfdbwrite/ng-020` | `fdb append 02:00:00:00:0b:01 dev vx0 dst 192.0.2.7 src_vni 300` | `RTNETLINK answers: File exists`, rc 255 |
| `brfdbwrite/ng-021` | `fdb replace 02:00:00:00:0b:01 dev vx0 dst 192.0.2.8 src_vni 300` | the same EEXIST |
| `brfdbwrite/ec-069` | `fdb add 02:00:00:00:0b:01 dev vx0 dst 192.0.2.3` (EXCL) | acked; `bridge -d fdb show dev vx0` prints `02:00:00:00:0b:01 dst 192.0.2.3 self permanent` **twice** |
| `brfdbwrite/ec-132` | `fdb flush dev vx0 src_vni 300` | acked; the entry is gone |

Two batches on one boot gave identical results.

## Fix sketch

- Refuse `NDA_SRC_VNI` on a non-metadata device in `vxlan_fdb_parse`, with an extack, unless it equals
  `cfg->vni`. This is the smallest change, and it matches what the dump already assumes.
  **Done** (posting 4, `Fixes: 3ad7a4b141eb`).
- Or make `vxlan_fdb_alloc` use the same key rule as `vxlan_find_mac_rcu`, so the insert and the lookup can't
  disagree.

## Bug-class candidates (for the user; `bug-classes.md` is untouched)

- An object stored under one key and looked up under another, so it can be neither found, updated nor deleted
  except by a walk (K69).
- A dump that leaves out the field that distinguishes two stored objects (K69's hidden `src_vni`).
