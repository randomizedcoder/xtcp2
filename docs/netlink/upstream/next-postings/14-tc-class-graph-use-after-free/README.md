# Posting 14: `tc -g class show` reads freed nodes

Tier 1 row 42 in [summary.md](../../summary.md). Write-up:
[iproute2-tc-qdisc-class.md](../../iproute2-tc-qdisc-class.md), Q36.

## The bug

`graph_cls_show()` frees a class's children, but the class's `right_node`
still points at the last child. `graph_indent()` follows it when drawing the
closing line and reads the freed node's `hlist.next`.

Fix: clear `right_node` after the children are printed. +1.
`Fixes: d954b34a1f8d`, `Assisted-by: Claude:claude-fable-5-2`.

## Status (2026-11-24, `origin/main` `6bee11c2`)

Patch: `0001-tc-fix-use-after-free-in-class-show-g.patch`.

- [x] Repro (`unshare -rn`, dummy device, htb 1:1 → 1:2 → 1:3). Stock ASan:
      heap-use-after-free in `graph_indent` (`tc_class.c:185`). Stock plain: a
      stray `|` on the last line. Patched ASan: clean, no stray `|`.
- [x] Clean together with posting 15 under ASan; the two apply in either order.
- [x] checkpatch: only the usual `Assisted-by` and out-of-tree `Fixes:`-id
      diagnostics.
- [x] Message carries the paste-able example above.
- [ ] Unsent. To netdev; Cc Stephen, David, Jamal Hadi Salim (tc maintainer).

**2026-11-24:** the `Assisted-by` trailer was removed from the patch (Stephen: the
kernel dropped the tag). Mentions of it above are history; checkpatch now shows
only the unknown-`Fixes:`-id message, where the patch has a `Fixes:` tag.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: a node is freed while another node still points at it, and the pointer is followed later.
Search: `git grep -n -E 'right_node' origin/main`, `git grep -n -A12 -E 'hlist_for_each_safe\(|list_for_each_entry_safe\(|hlist_for_each\(' origin/main -- '*.c'` filtered for `free(`/`_del`.

| Site | Verdict | How checked |
|---|---|---|
| tc/tc_class.c:283 (`right_node`) | SAME BUG, fixed by this posting | ran |
| tc/tc_class.c:225-230 (children moved to a local list) | already guarded: `hlist_del()` before the move | by reading |
| devlink/devlink.c:6859-7789, rdma/utils.c:126, 391, tc/m_gate.c:132, lib/ll_map.c:150 | different semantics: whole lists freed together, nothing refers to the nodes afterwards | by reading |

Result: none. `right_node` is the only such back pointer; the graph code is only in tc/tc_class.c.

**2026-12-06:** sent as part of [series 5](../series-5-tc-class-graph/README.md).
