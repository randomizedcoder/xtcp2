# Posting 10: `tipc -h node get identity` calls a NULL help function

Tier 1 row 10 in [summary.md](../../summary.md). Write-up:
[iproute2-tipc-print-paths.md](../../iproute2-tipc-print-paths.md), bug #2.
Build checked; reproduction pending. Hold until stock and patched runs are captured.

## The bug

Every entry in `cmd_node_get`'s table (`tipc/node.c:471-474`) has a NULL help
pointer, but `cmd_node_get_nodeid` and `cmd_node_get_netid`
(`tipc/node.c:331,367`) do `if (help_flag) (cmd->help)(cmdl);` anyway. So:

    tipc -h node get identity     # also netid, clusterid

jumps to address 0 and exits 139 (seen on the workbench). `address` does not
test `help_flag` at all, so it ignores `-h`.

## The fix

Point the six affected table entries at their parent command's help function,
so each existing help call prints usage.

## Status (2026-11-23, `origin/main` `87cb3f41`)

Patch: `0001-tipc-fix-crash-on-h-for-node-subcommands-without-hel.patch`. +6/-6: the six table entries with a NULL help now point at the parent's help (`cmd_node_get_help`, `cmd_node_set_help`, `cmd_node_flush_help`). It also covers set netid/clusterid and flush key, which crash the same way. Cc Jon Maloy.

- [x] Repro (2026-11-23, `unshare -rn`, tipc module loaded). Stock: SIGSEGV
      at address 0 for `tipc -h node get identity|netid|clusterid`,
      `-h node set netid|clusterid` and `-h node flush key`. Patched: each
      prints the parent's usage, rc 255. `-h node get address` is unchanged.
- [x] Builds with no new warnings.
- [x] checkpatch clean apart from the known noise (`Assisted-by`, `--no-tree`
      Fixes ids).
- [ ] On the day: `git fetch`; if `origin/main` moved, re-apply, re-run
      `format-patch`, re-read the diff. Then `git send-email` the file here.

## Send order

Tenth of the 13 planned postings. Same queue as posting 9: send once that one
is applied. Tier 1 row 14 (tipc #3, `parse_attrs` unbounded `tb[type]`) is the
next tipc item after it, unplanned here.

**2026-11-24:** the `Assisted-by` trailer was removed from the patch (Stephen: the
kernel dropped the tag). Mentions of it above are history; checkpatch now shows
only the unknown-`Fixes:`-id message, where the patch has a `Fixes:` tag.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: a command-table entry with a NULL help pointer whose handler calls `cmd->help` when `-h` is given.
Search: `git grep -n -E 'cmd->help|->help\)?\(' origin/main -- tipc` (24 calls),
`git grep -n -E '\{\s*"[a-z_-]+",\s*[a-z_0-9]+,\s*NULL\s*\}' origin/main -- tipc` (18 entries),
and a run of 52 tipc commands (every table entry, with and without their arguments) with no flag, `-h`, `-j` and `-j -p` on an `origin/main` build.

| Site | Verdict | How checked |
|---|---|---|
| tipc/node.c:424, 448, 449, 472, 473, 474 | SAME BUG, fixed by this posting | ran (SIGSEGV for each with `-h`) |
| tipc/node.c:446, 447, 471 (`set address`, `set identity`, `get address`) | already guarded: the handlers do not call `cmd->help` | ran |
| tipc/bearer.c:1128, tipc/link.c:1134, 1188, 1214, 1240, tipc/media.c:267, tipc/nametable.c:113, tipc/node.c:497, tipc/socket.c:141 | already guarded: no crash with `-h`; `run_cmd()` tests `caller->help` | ran |

Result: none. The six entries in the posting are the only ones that crash.
