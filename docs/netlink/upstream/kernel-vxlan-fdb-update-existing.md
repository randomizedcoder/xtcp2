# Kernel: updating an existing vxlan fdb entry ignores APPEND, half-applies a refused REPLACE, and no-ops REPLACE on a nexthop entry (K63)

**Status:** recorded only. Not submitted to netdev.

**Found:** 2026-12-06, in the gobridge increment 29 capture (29C, `docs/netlink/gobridge-status.md` V133). The
kernel notes for the `bridge fdb` writes, K54–K69, are in [iproute2-bridge-write.md](iproute2-bridge-write.md);
this one is K63. The first rows written for it targeted an entry that K69 makes unreachable, so it is pinned by
batches that first add a reachable entry.

**Code checked:** linux v7.4-rc4 (`b6a9fa34ce41`), and torvalds `master` at `292ac9b693fa` (2026-12-06), where
`drivers/net/vxlan/vxlan_core.c`'s newest commit is `7308ef8b4a67` (already in rc4), so the code below is
unchanged. **Seen live:** workbench kernel 7.3.1, `bridge` 7.2.0.

## Summary

`bridge fdb append` (NLM_F_CREATE|NLM_F_APPEND) and `bridge fdb replace` (NLM_F_CREATE|NLM_F_REPLACE) on a vxlan
MAC that already exists go to `vxlan_fdb_update_existing`. It has three results the caller can't see:

1. **APPEND on a unicast MAC is ignored.** The remote is appended only for a multicast or all-zero MAC. On a
   unicast MAC the request is acked, the new remote is dropped, and only the state and flags change. The man
   page says append is for multicast, but the kernel accepts it here and does nothing.
2. **A refused REPLACE has already written the state and flags.** REPLACE on a multicast or all-zero MAC is
   refused (`Cannot replace non-unicast fdb entries`, EOPNOTSUPP). By then `f->state` and `f->flags` have been
   overwritten, and the error path does not restore them, so a failed command still changes the entry.
3. **REPLACE on a nexthop entry without `nhid` is a no-op that succeeds.** `vxlan_fdb_replace` finds no remote to
   replace (a nexthop entry has none) and returns 0, so the request is acked and the entry keeps its nexthop.

## Code (v7.4-rc4, `drivers/net/vxlan/vxlan_core.c`)

- `vxlan_fdb_update_existing` (980-1077):
  - **The state and flags are written first** (1010-1021), for any request whose `fdb_flags` lack
    EXT_LEARNED or whose entry was not added by the user.
  - **REPLACE** (1023-1040): it changes only unicast entries; otherwise it returns `-EOPNOTSUPP` with nothing
    restored.
  - **APPEND** (1041-1048): `vxlan_fdb_append` runs only for a multicast or zero MAC. There is no else branch.
- `vxlan_fdb_replace` (553-575): `rd = list_first_entry_or_null(&f->remotes, …); if (!rd) return 0;`.

## Seen live

| row | command | result |
|---|---|---|
| `brfdbwrite/ec-142` | batch: `fdb add 02:00:00:00:0d:30 dev vx0 dst 192.0.2.3`, then `fdb append 02:00:00:00:0d:30 dev vx0 dst 192.0.2.7` | both acked; the readback has `dst 192.0.2.3` only |
| `brfdbwrite/ec-143` | batch: the same add, then `fdb replace 02:00:00:00:0d:31 dev vx0 dst 192.0.2.8` | the remote becomes 192.0.2.8 (the working case) |
| `brfdbwrite/ec-071` | `fdb replace 02:00:00:00:0b:02 dev vx0 dst 192.0.2.9` (a `nhid 10` entry) | acked; the entry still reads `nhid 10` |
| `brfdbwrite/ng-031` | `fdb replace 00:00:00:00:00:00 dev vx0 dst 192.0.2.9` | `Error: Cannot replace non-unicast fdb entries.` The state and flags are unchanged here only because the request's default state equals the entry's; the overwrite is read from source |

Two batches on one boot gave identical results.

## Fix sketch

- Refuse APPEND on a unicast MAC with an extack, as REPLACE on a non-unicast one is refused.
- Do the REPLACE eligibility check before touching `f->state` and `f->flags`.
- Refuse REPLACE without `nhid` on a nexthop entry, or report that nothing changed.

## Bug-class candidates (for the user; `bug-classes.md` is untouched)

- A kernel append that reports success while doing nothing.
- A refused update that has already written part of the object.
