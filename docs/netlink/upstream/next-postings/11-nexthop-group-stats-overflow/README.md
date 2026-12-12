# Posting 11: `parse_nh_group_stats_rta` heap overflow

Tier 1 row 11 in [summary.md](../../summary.md). Write-up:
[iproute2-nexthop-rpl-readback-overreads.md](../../iproute2-nexthop-rpl-readback-overreads.md),
bug #2. Drafted and tested; effort XS.

## The bug

`ipnh_parse_nhmsg` (`ip/ipnexthop.c:519`) sizes `nhe->nh_grp_stats` by
`NHA_GROUP`'s member count, but `parse_nh_group_stats_rta`
(`ip/ipnexthop.c:328`) writes one `nh_grp_stats` per `NHA_GROUP_STATS` entry
it finds, with no bound:

```c
rtattr_for_each_nested(pos, grp_stats_attr) {
	struct nh_grp_stats *nh_grp_stats = &nhe->nh_grp_stats[i++];
```

More stats entries than group members, or `NHA_GROUP` omitted entirely
(`calloc(0, …)`, the first entry already overflows), writes past the heap
array. Each entry writes a `__u32` id and two `__u64` counters. Introduced by
`529ada74` (2024-03-14). A trusted kernel sends one entry per member, so this
is reachable only from crafted bytes — e.g. `ip -s monitor file`, where
`rtnl_from_file` replays raw messages unvalidated.

## The fix

Bound the loop by the array: stop at `nhe->nh_groups_cnt` entries (drop
extras), ~3 lines.

## Status (2026-11-23, `origin/main` `87cb3f41`)

Patch: `0001-ip-nexthop-bound-group-stats-by-the-group-size.patch`. +4/-1: stop once `i` reaches `nh_groups_cnt`.

- [x] Repro with a crafted RTM_NEWNEXTHOP (group of 1, three stats entries)
      through `ip -s monitor file`. ASan stock: heap-buffer-overflow WRITE in
      `parse_nh_group_stats_rta`. Patched prints `id 10 group 1`.
- [x] checkpatch clean apart from the known noise (`Assisted-by`, `--no-tree`
      Fixes ids).
- [ ] On the day: `git fetch`; if `origin/main` moved, re-apply, re-run
      `format-patch`, re-read the diff. Then `git send-email` the file here.

## Send order

Eleventh of the 13 planned postings. Like posting 12, this fixes parsing of
malformed replay input. Independent file (`ip/ipnexthop.c`), so
it can fill a Stephen slot whenever one is free.

**2026-11-24:** the `Assisted-by` trailer was removed from the patch (Stephen: the
kernel dropped the tag). Mentions of it above are history; checkpatch now shows
only the unknown-`Fixes:`-id message, where the patch has a `Fixes:` tag.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: an array sized from one attribute is filled by walking another attribute's entries with no bound.
Search: `git grep -n -E '\[[a-z_]+\+\+\]' origin/main -- '*.c'` (13 hits read),
`git grep -n -A16 -E 'rtattr_for_each_nested|mnl_attr_for_each_nested|RTA_OK\(' origin/main -- '*.c'` filtered for array writes.

| Site | Verdict | How checked |
|---|---|---|
| ip/ipnexthop.c:335 | SAME BUG, fixed by this posting | ran (crafted message) |
| devlink/devlink.c:7951 `dpipe_header_fields_get()` | already guarded: the array is sized by counting the same nested attribute | by reading |
| dcb/dcb_app.c:142, 187; ip/ipstats.c:1057; tc/q_ets.c:121, 134; tc/q_prio.c:74; tc/q_netem.c:160 | different semantics: command-line or same-array loops with their own bounds | by reading |
| tipc/msg.c:24 (`tb[type] = attr`, no bound on `type`) | related, different idiom: already [summary.md](../../summary.md) Tier 1 row 14 | cross-reference |

Result: none.
