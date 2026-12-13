# Kernel: an fdb bulk flush with no flag filter deletes the bridge's own local entries; its match never masks the wanted flags (K60)

**Status:** closed as intentional/documented bulk-flush semantics. No patch or mail was sent.

**Found:** 2026-12-06, in the gobridge increment 29 capture (29C, `docs/netlink/gobridge-status.md` V133). The
kernel notes for the `bridge fdb` writes, K54–K69, are in [iproute2-bridge-write.md](iproute2-bridge-write.md);
this one is K60. 29X planned it as `kernel-fdb-flush-unmasked-match.md`. The capture showed the unmasked match is
unreachable from iproute2, and that what a user hits is the first point below, so the doc is named for that.

**Code checked:** linux v7.4-rc4 (`b6a9fa34ce41`), and torvalds `master` at `292ac9b693fa` (2026-12-06), where
`net/bridge/br_fdb.c`'s newest commit is `8f8a20dc7bf0` (already in rc4), so the code below is unchanged.
**Seen live:** workbench kernel 7.3.1, `bridge` 7.2.0.

## Resolution (2026-12-08)

Do not submit the proposed filterless-default change. The 2022 design history makes the broad operation
intentional: `1f78ee14eeac` introduced fine-grained flush descriptions and explicitly noted that this path can
delete permanent entries even when ports use them; `564445fb4f0f` then changed the bulk descriptor's default
from dynamic-only to an empty filter while adding explicit state/flag masks. Current `bridge(8)` says the command
flushes matching entries, offers `[no]permanent`, and defines local entries as permanent. An empty set of match
criteria therefore means all entries, including local/permanent entries.

The unmasked wanted-flags comparison remains a source-level hardening lead, but iproute2 always masks each value
it requests and no user-visible failure was found. It is not a reason to change the established filterless ABI or
to keep K60 in the urgent bug queue.

## Summary

`RTM_DELNEIGH` with `NLM_F_BULK` (`bridge fdb flush dev br0`, iproute2 ≥ 6.0) runs `br_fdb_delete_bulk`, which builds
a `net_bridge_fdb_flush_desc` and calls `br_fdb_flush`:

1. **No flag filter means every entry, local ones included.** With no state or flag word, `flags_mask` is 0, and
   `__fdb_flush_matches` keeps nothing back. The flush deletes the bridge's own MAC entry and every port's own MAC
   entry (BR_FDB_LOCAL) along with the learned and user ones. The bridge's two older flush paths never touch them:
   sysfs `flush` and `IFLA_BR_FDB_FLUSH` (`ip link set br0 type bridge fdb_flush`) both pass
   `flags_mask = BIT(BR_FDB_STATIC)` with flags 0, so they flush dynamic entries only. The man page's flush text
   reads as if it were the same operation.
   - **Seen:** `fdb flush dev br0` (ec-096) takes the readback from 34 lines to the two `self` entries, which are
     not bridge fdb entries: `02:00:00:00:01:00 dev br0 master br0 permanent` (br0's own MAC) and each port's
     `permanent` entry are gone.
   - **Predicted, not captured:** with br0's local entry gone, `br_handle_frame_finish` finds no destination for
     a frame to br0's MAC and floods it, passing it up only if br0 is promiscuous. So traffic to the bridge's own
     address stops until the entry comes back (an address change or re-enslaving a port).
2. **The match never masks the wanted flags.** `(f->flags & desc->flags_mask) != desc->flags` compares against
   the unmasked `desc->flags`, so a state or flag bit sent without its mask bit makes the filter match nothing:
   acked, nothing deleted. iproute2 can't send this (each flush word masks its own bit), so it is source only.
3. **A mask that maps to nothing is no filter.** `__ndm_flags_to_fdb_flags` drops bits it does not know. On a
   bridge `norouter`'s mask (NTF_ROUTER) becomes 0, so the flush is filterless and behaves as point 1 (ec-113).
   That is arguably right, since bridge entries never carry ROUTER, but nothing tells the user the filter was
   dropped. `router` itself is refused (`Unsupported fdb flush ndm flag bits set`, ng-041).
4. **0 means "any".** `desc->vlan_id` and `desc->port_ifindex` of 0 match everything, so vid-0 entries can't be
   flushed alone; the policy refuses VLAN 0 anyway (`integer out of range`, ng-039).

Two iproute2 leads meet this code. B118's `permanent dynamic` sends flags LOCAL with mask LOCAL|STATIC. The bridge
sets STATIC on every PERMANENT entry (`fdb_add_entry`, br_fdb.c:1274-1277), so no entry is LOCAL without STATIC
and the flush is always a no-op (ec-118, ec-119). B115 and B116 send no port or VLAN filter at all, so they reach
point 1 with a static-only mask (ec-095, ec-123).

## Code (v7.4-rc4, `net/bridge/br_fdb.c`)

- `__fdb_flush_matches` (695-711):
  ```c
  if (desc->vlan_id && desc->vlan_id != f->key.vlan_id)
          return false;
  if (desc->port_ifindex && desc->port_ifindex != port_ifidx)
          return false;
  if (desc->flags_mask && (f->flags & desc->flags_mask) != desc->flags)
          return false;
  return true;
  ```
- `__ndm_state_to_fdb_flags` and `__ndm_flags_to_fdb_flags` (731-757) map PERMANENT, NOARP, USE, EXT_LEARNED,
  OFFLOADED and STICKY; any other bit is dropped.
- `br_fdb_delete_bulk` (798-869) ORs the request's state and flags into `desc.flags` and the masks into
  `desc.flags_mask` separately (839-849); nothing ANDs the two.
- The other flush paths: `br_sysfs_br.c:348-352` and `br_netlink.c:1430-1434` (`IFLA_BR_FDB_FLUSH`), each
  `.flags_mask = BIT(BR_FDB_STATIC)`.

## Seen live

| row | command | readback |
|---|---|---|
| `brfdbwrite/ec-096` | `fdb flush dev br0` | only the two `self` lines remain; br0's and the ports' `permanent` entries are gone |
| `brfdbwrite/ec-113` | `fdb flush dev br0 norouter` | the same as ec-096 |
| `brfdbwrite/ec-099` | `fdb flush dev br0 static` | the user static entries go; the `permanent` locals and the dynamic entries stay |
| `brfdbwrite/ec-118`, `ec-119` | `fdb flush dev br0 permanent dynamic` / `dynamic permanent` | nothing flushed |

Two batches on one boot gave identical results.

## Rejected fix sketch

The following ideas predate the history review above and should not be posted as K60 fixes:

- Give the filterless bulk flush the same default the bridge's other flush paths use: spare BR_FDB_LOCAL (or
  require an explicit state filter to touch it).
- Compare `(f->flags & mask) != (desc->flags & mask)`, or refuse a request whose flags fall outside its mask, with
  an extack.
- Refuse, with an extack, a mask that maps to no bridge flag.

## Bug-class candidates (for the user; `bug-classes.md` is untouched)

- A match filter whose wanted value is not masked (point 2).
- Two kernel paths with the same user-facing name ("flush") and different scopes, the newer one wider (point 1).
