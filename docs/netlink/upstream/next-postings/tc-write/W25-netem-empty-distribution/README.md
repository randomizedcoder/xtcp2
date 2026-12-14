# W25: an empty netem distribution file fails with no message

Write-up: [iproute2-tc-write.md](../../../iproute2-tc-write.md), W25.

## The bug

get_distribution() (tc/q_netem.c:124) returns 0 for a file with no numbers, and
netem_parse_opt() fails on `dist_size <= 0` without printing. The other two
failures (no file, too much data) print.

Fix: `if (n == 0) fprintf(stderr, "%s: no data\n", name);` in
get_distribution(). +2/-0. No `Fixes:` (2004 code).

## Status (2026-11-27, origin/main 35033e47)

Patch: `0001-tc-netem-report-a-distribution-file-with-no-data.patch`.

- [x] Stock (`unshare -rnm`, lo, `TC_LIB_DIR=/mnt` bind-mounted to a directory
      with an empty `empty.dist`, a comment-only `comment.dist` and a four-number
      `ok.dist`): `tc qdisc add dev lo root netem delay 10ms 1ms distribution empty`
      and `... distribution comment`: no output, rc 1.
- [x] Patched: `/mnt/empty.dist: no data` and `/mnt/comment.dist: no data`,
      rc 1; also for `netem slot distribution empty 10ms 1ms`. Same under
      ASan/UBSan.
- [x] Regression: `distribution ok` installs; a missing file prints
      `No distribution data for missing (...)` as before.
- [x] checkpatch: clean.

## Assessment

- Size: S (the wording is new text)
- Repro: command (needs a crafted .dist file)
- Output change: text (a new stderr line)
- Related: W22, W23 (same file). Seen while testing, not addressed: `name[128]`
  truncates a long TC_LIB_DIR path silently.

Unsent.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: a loader returns "nothing read" with no message while its other failures print.
Search: `git grep -n -E '\bfopen\(|getline\(|fgets\(' origin/main -- 'tc/*.c' 'lib/*.c'` (30 hits) and
`git grep -n get_distribution origin/main` (the two callers, q_netem.c:421 and :485).

| Site | Verdict | How checked |
|---|---|---|
| tc/q_netem.c:485 (`slot distribution`) | same function, already covered by this patch | ran (see Status) |
| tc/q_netem.c:417, :482 (calloc failure, silent) | cannot tell: not reachable by a command | by reading |
| tc/m_ematch.c:54, :92 (ematch map lookup) | cannot tell: parse_tree() prints only for a missing map file (-ENOENT); a name absent from an existing map returns -EINVAL with no message at :238-241, callers above not traced | by reading, not run |
| lib/rt_names.c, lib/names.c, lib/utils.c:68/999, lib/fs.c (name tables, sysfs, /proc) | different semantics: an empty or missing table is valid | by reading |
| tc/tc_core.c:228 (/proc/net/psched) | different semantics (tc/tc.c ignores the result; the defaults stay) | by reading |

Result: none. The wider "exits with no message" class is covered in W14's sibling check.
