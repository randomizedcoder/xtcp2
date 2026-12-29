# Posting 10: `tipc -h node get identity` calls a NULL help function

Tier 1 row 10 in [summary.md](../../summary.md). Write-up:
[iproute2-tipc-print-paths.md](../../iproute2-tipc-print-paths.md), bug #2.
Run captured 2026-12-27 in a microVM; see below.

**Not sent. Critical review finished 2026-12-27: ready for Dave to read.** The commands were run in a microVM
(`nix run .#microvm-x86_64-tipc-patch-check`, kernel 7.3.1, iproute2 v7.4.0 stock and patched), so the host
never loaded the `tipc` module. The patch was regenerated on main `dd6815bf` with the output in the message and
no `Fixes:` tags; the old file is in [old-main-1/](old-main-1/). Logs: [verify/2026-12-27/](verify/2026-12-27/);
dry run: [verify/dry-run.txt](verify/dry-run.txt).

**2026-12-29.** The code is unchanged. In the notes, the `Fixes:` sentence is gone and an AI sentence is there instead.
The VM check now also has ASan+UBSan builds: a jump to a NULL address on all six rows of stock, nothing on patched, and
clean controls ([verify/2026-12-29/](verify/2026-12-29/)). That closes the sanitizer gap named below. The control `node
get identity` without `-h` showed a separate one-byte read, now [posting 34](../34-tipc-is-name-bound/). `git am` clean on
main and next, checkpatch 0/0/0, dry run done. Still not sent.

| Row | Stock | Patched |
|---|---|---|
| `tipc -h node get identity`, `netid`, `clusterid` | segfault, 139 | parent usage, 255 |
| `tipc -h node set netid`, `clusterid` | segfault, 139 | parent usage, 255 |
| `tipc -h node flush key` | segfault, 139 | parent usage, 255 |
| `tipc -h node get`, `-h node set key` (controls) | usage, 255 | usage, 255 |
| `tipc node get identity`, `netid` without `-h` (controls) | 0 | 0 |

What the run changed in the table below: rows 1, 6 and 7 are now answered by the run (10 of 10 rows gave the
predicted status). Row 2 is done (no `Fixes:`; the three commits are named in the text). Row 8 is in the notes
under `---`. Still not covered: a sanitizer build in the VM (plain nixpkgs builds); a lore search. checkpatch:
0 errors, 0 warnings.

The table below is the half review written before the run.

| # | Question | Answer (2026-12-27) |
|---|---|---|
| 1 | A bug a maintainer will accept? | Likely: `-h` is in the man page ("Show help about last valid command") and six subcommands call a NULL pointer for it. **Not shown today**; the 2026-11-23 run kept no log. |
| 2 | Tree and tag | `[PATCH iproute2]`, main (S1). **The draft has three `Fixes:` tags; take them out** (tool-found item); the oldest commit can be named in the text. |
| 3 | What else changes? | With `-h`, the six subcommands print the parent's usage and return `-EINVAL` (the 2026-11-23 note says exit 255). Without `-h` nothing changes: the pointer is only read under `help_flag`. |
| 4 | One thing? | Yes: six table entries, one pattern. |
| 5 | Does the code do what the message says? | Yes by reading main `dd6815bf`. A sweep of every command table in `tipc/` finds 16 entries with a NULL help; the handlers of exactly these six call `cmd->help` (get identity, netid, clusterid; set netid, clusterid; flush key). `run_cmd()` tests the pointer before it calls it. |
| 6 | Test fails for the right reason? | **No test and no captured run.** Needs stock and patched output of the six commands, with ASan. |
| 7 | Could the run show a problem? | Build only: stock and patched `tipc` build with clang, 0 warnings in `tipc/`; binaries differ. (Corrected 2026-12-27: this build was not instrumented, the sanitizer flags were in a variable the Makefile does not read.) |
| 8 | Not covered | The handlers of `node get address`, `node set address` and `node set identity` do not look at `-h` at all; not changed, and worth one line in the notes. |
| 9 | Still current? | Applies to main `dd6815bf` and next `f12e5bf3`; no commit since touches these tables. Lore search not done. |

**Stephen's rules check (2026-12-27).** Fits S1-S8: a crash a user can hit, `[PATCH iproute2]`, "fix" in the
subject is right for that, no tag, no test, no comment. S6: this is the only site of its pattern I found on
`f12e5bf3`. Small: the note "I did not add a Fixes: tag; please say if you would like one" can go, since by
S3 he does not ask for them.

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
