# Posting 9: `tipc -j link get broadcast` SIGSEGV

Tier 1 row 9 in [summary.md](../../summary.md). Write-up:
[iproute2-tipc-print-paths.md](../../iproute2-tipc-print-paths.md), bug #1.
Build checked; reproduction pending. Hold until stock and patched runs are captured.

**Not sent. Critical review 2026-12-27: half done, blocked on a run.** The code was read and built; the command was
not run. `tipc` asks the kernel for the `TIPCv2` genetlink family when it starts, which makes the host load the
`tipc` module. It is not loaded today, and I did not load a kernel module on the host without Dave's word. To
finish: either Dave says the module may be loaded (`unshare -rn` is then enough, as on 2026-11-23), or a QEMU
kernel with `CONFIG_TIPC` is built.

| # | Question | Answer (2026-12-27) |
|---|---|---|
| 1 | A bug a maintainer will accept? | Likely: a crash on a plain command with `-j`, if the kernel reports mode 0. **Not shown today**; the 2026-11-23 run kept no log. |
| 2 | Tree and tag | `[PATCH iproute2]`, main (S1). **The draft has a `Fixes:` tag; take it out** (tool-found item) and name `5027f233e35b` (2019) in the text. |
| 3 | What else changes? | Text output: none (`UNKNOWN` and a newline, as before). JSON: `[{"method":"UNKNOWN"}]` where there was a crash. |
| 4 | One thing? | Yes, one line. |
| 5 | Does the code do what the message says? | Yes by reading main `dd6815bf`: the three other cases use the key `method`; the default case passes a NULL key and a NULL value. |
| 6 | Test fails for the right reason? | **No test and no captured run.** Needs stock and patched output of `tipc link get broadcast` and `tipc -j link get broadcast`, with ASan. |
| 7 | Could the run show a problem? | Build only: stock and patched `tipc` build with ASan and UBSan, 0 warnings in `tipc/`; binaries differ. |
| 8 | Not covered | When the kernel reports mode 0 on a real node (the write-up says a new node with one bearer; not rechecked). |
| 9 | Still current? | Applies to main `dd6815bf` and next `f12e5bf3`. Stephen's `4f2fe018` (2026-12-22) changed the attribute parsing in the same function; the default case is as it was. Lore search not done. |

To change when the patch is regenerated: base `dd6815bf`; no `Fixes:` tag; the command and its output in the
message; a dry-run-only `send.sh`.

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
