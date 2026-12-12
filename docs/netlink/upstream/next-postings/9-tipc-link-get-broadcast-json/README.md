# Posting 9: `tipc -j link get broadcast` SIGSEGV

Tier 1 row 9 in [summary.md](../../summary.md). Write-up:
[iproute2-tipc-print-paths.md](../../iproute2-tipc-print-paths.md), bug #1.
Build checked; reproduction pending. Hold until stock and patched runs are captured.

## The bug

`cmd_link_get_bcast_cb` (`tipc/link.c:219`) ends its switch on the broadcast
mode with `print_string(PRINT_ANY, NULL, "UNKNOWN\n", NULL)`. In text mode
that prints `UNKNOWN`; under `-j`, `print_color_string`
(`lib/json_print.c:157-171`) takes its last branch,
`jsonw_string_field(_jw, NULL, NULL)`, and `jsonw_name` runs `strlen` on the
NULL key.

On a fresh namespace with one eth bearer the kernel reports mode 0 by design
(`net/tipc/bcast.c:767-781`, bug #10 in the same write-up), so a default node
crashes: the workbench row `pw-022` exits 139 with empty stdout and stderr,
the buffered `[{` lost with the process.

## The fix

Give the unknown case a key and a value, e.g.:

```c
default:
	print_string(PRINT_ANY, "method", "%s\n", "UNKNOWN");
```

## Status (2026-11-23, `origin/main` `87cb3f41`)

Patch: `0001-tipc-fix-crash-in-link-get-broadcast-with-j.patch`. +1/-1: give the default case the `method` key. Cc Jon Maloy.

- [x] Repro (2026-11-23, `unshare -rn`, tipc module loaded, default node).
      Stock: `tipc link get broadcast` prints `UNKNOWN`; with `-j` it
      crashes (NULL read in `jsonw_puts`). Patched: `[{"method":"UNKNOWN"}]`,
      rc 0; text output unchanged.
- [x] Builds (ASan, -Wall -Wextra) with no new warnings.
- [x] checkpatch clean apart from the known noise (`Assisted-by`, `--no-tree`
      Fixes ids).
- [ ] On the day: `git fetch`; if `origin/main` moved, re-apply, re-run
      `format-patch`, re-read the diff. Then `git send-email` the file here.

## Send order

Ninth of the 13 planned postings. tipc is Jon Maloy's queue, but the posting
still goes to netdev with Stephen Cc'd, so count it against his two-open
slots. Posting 10 (the other tipc crash) waits until this one is applied.

**2026-11-24:** the `Assisted-by` trailer was removed from the patch (Stephen: the
kernel dropped the tag). Mentions of it above are history; checkpatch now shows
only the unknown-`Fixes:`-id message, where the patch has a `Fixes:` tag.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: `print_string()` with a NULL key and a NULL value in a JSON-capable context (`jsonw_string_field(_jw, NULL, NULL)`).
Search: `git grep -n -E 'print_[a-z0-9_]+\(\s*PRINT_ANY,\s*NULL' origin/main` (109 hits),
`git grep -n -E 'print_(color_)?string\(\s*PRINT_(ANY|JSON),.*NULL\s*\)\s*;' origin/main`, the multi-line form with `-A2`,
and a run of 52 tipc commands with no flag, `-h`, `-j` and `-j -p` on an `origin/main` build (tipc module loaded).

| Site | Verdict | How checked |
|---|---|---|
| tipc/link.c:219 | SAME BUG, fixed by this posting | ran |
| devlink/devlink.c:502 `print_string(PRINT_JSON, name, NULL, NULL)` | different semantics: key set, value NULL is the `jsonw_name()` branch | by reading (lib/json_print.c) |
| the other 108 NULL-key calls | already guarded: the value is a literal, a local array, or a lookup with a default | by reading (tipc/link.c:881, 908; devlink.c:4939; dpll.c:491 read in full, the rest by their arguments) |
| all other tipc commands in the sweep | no crash under `-j` | ran |

Result: none.
