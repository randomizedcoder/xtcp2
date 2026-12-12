# Posting 15: a second `class show` in `tc -g -batch` is a double free

Tier 1 row 43 in [summary.md](../../summary.md). Write-up:
[iproute2-tc-qdisc-class.md](../../iproute2-tc-qdisc-class.md), Q34.

## The bug

`graph_cls_show()` frees every node but leaves it linked on the static
`root_cls_list`. The next `class show` in the same process adds nodes in front
of the freed ones, walks them and frees them again. glibc aborts: `free():
double free detected in tcache 2`, rc 134.

Fix: `hlist_del()` the node before freeing it. +1.
`Fixes: d954b34a1f8d`, `Assisted-by: Claude:claude-fable-5-2`.

## Status (2026-11-24, `origin/main` `6bee11c2`)

Patch: `0001-tc-fix-double-free-on-a-second-class-show-g-in-a-bat.patch`.

- [x] Repro (`unshare -rn`, dummy device, htb, two-line batch). Stock plain:
      abort, rc 134. Patched plain: both graphs print, rc 0.
- [x] Clean together with posting 14 under ASan; independent of it in code.
- [x] checkpatch: only the usual `Assisted-by` and out-of-tree `Fixes:`-id
      diagnostics.
- [x] Message carries a paste-able example.
- [ ] Unsent. To netdev; Cc Stephen, David, Jamal Hadi Salim.

Not covered: classes whose parent is not in the dump stay on `cls_list`
across batch lines. That is a wrong-output follow-up, not a memory bug.

**2026-11-24:** the `Assisted-by` trailer was removed from the patch (Stephen: the
kernel dropped the tag). Mentions of it above are history; checkpatch now shows
only the unknown-`Fixes:`-id message, where the patch has a `Fixes:` tag.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: a node is freed but left linked on a static list that the next batch command walks again.
Search: `git grep -n -E '^static (struct )?(hlist_head|list_head)|^static (LIST_HEAD|HLIST_HEAD)\(' origin/main -- '*.c'` (static lists),
`git grep -n -B6 -E '^\s*free\((c|nsc|nhe|im|n|entry|e)\);' origin/main -- ip/ipnetns.c ip/ipnexthop.c lib/ll_map.c lib/cg_map.c`,
`git grep -n -A12 -E 'hlist_for_each_safe\(|list_for_each_entry_safe\(' origin/main -- '*.c'`.

| Site | Verdict | How checked |
|---|---|---|
| tc/tc_class.c:291 (`root_cls_list`) | SAME BUG, fixed by this posting | ran |
| ip/ipnetns.c:193-195, lib/ll_map.c:108-113, 382-385, ip/ipnexthop.c:741-745 | already guarded: `hlist_del()` before `free()` | by reading |
| ip/ipnexthop.c:736 | already guarded: the entry is freed before it is linked | by reading |
| lib/cg_map.c | different semantics: entries are never freed | by reading |
| rdma/utils.c:126, 391, tc/m_gate.c:132 | already guarded: `list_del()` before `free()` | by reading |

Result: none. (The `cls_list` leftovers noted above are wrong output, not a double free.)

**2026-12-06:** sent as part of [series 5](../series-5-tc-class-graph/README.md).
