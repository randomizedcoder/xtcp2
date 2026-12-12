# MO10a: the link name cache keeps the old name after a rename (`ip monitor` too)

Write-up: [iproute2-tc-monitor.md](../../../iproute2-tc-monitor.md), MO10. Not in the write-up: found while testing MO10's fix.

## The bug

For a link already in the cache, `ll_remember_index()` calls
`ll_entry_update()`, which moves the entry to the new name's hash chain but
never changes `im->name`. `ll_index_to_name()` keeps returning the old name,
so `ip monitor` prints later address, route and netconf events with it.

Fix: `name[]` is a flexible array sized for the first name, so when the name
differs destroy the entry and create it again; `ll_entry_update()` goes away.
+9/-16, lib/ll_map.c. `Fixes: 0025e5d63d5d` (2013; before it the name was
copied on every update).

## Status (2026-11-27, origin/main 35033e47)

Patch: `0001-lib-ll_map-store-the-new-name-when-a-link-is-renamed.patch`.

- [x] The message's example, run as written (`ip monitor link route`, rename
      d0 to d1, add a route). Stock: `192.0.2.0/24 dev d0 scope link`.
      Patched (plain, ASan): `dev d1`.
- [x] `ip -o monitor` over a longer sequence: stock prints `4: d1    inet
      192.0.2.1/24 scope global d2` and `Deleted inet d1` after the rename to
      d2; patched prints d2 in those 10 lines, the other 26 are identical.
- [x] `ip -batch` with two renames, an address and a route: same output and
      rc 0, stock and patched; no ASan report.
- [x] checkpatch: clean. No new compiler warnings.
- [ ] Not run: altnames (`ip link property add`), bridge/tc batch users.

## Assessment

- Size: S
- Repro: command
- Output change: text (the current name instead of the old one)
- Related: MO10 needs this for the rename case. Outside the MO range; the
  write-up does not have it.

Unsent.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: a cache entry moved to the hash chain of a new key without storing the new key.
Search: `git grep -nE 'hlist_del\(|hlist_add_head\(' origin/main -- ':!include'` and reading lib/ll_map.c.

| Site | Verdict | How checked |
|---|---|---|
| ip/ipnetns.c:166-195 (nsid cache) | already right: entries are deleted and added, never rehashed | by reading |
| ip/ipnexthop.c:665-670, lib/cg_map.c:60, tc/tc_class.c:171-231 | already right (no rename path) | by reading |
| lib/ll_map.c `ll_altname_entries_update()` | different bug, not this pattern: `list_first_entry()` and `list_next_entry()` never return NULL, so the `!im` and "list longer" tests do not do what they say; the alternative names are recreated more often than needed. No wrong output seen | by reading |

Result: none (one unrelated oddity in `ll_altname_entries_update()` noted).
