# Posting 9: `tipc -j link get broadcast` SIGSEGV

Tier 1 row 9 in [summary.md](../../summary.md). Write-up:
[iproute2-tipc-print-paths.md](../../iproute2-tipc-print-paths.md), bug #1.
Run captured 2026-12-27 in a microVM; see below.

**Not sent. Critical review finished 2026-12-27: ready for Dave to read.** The commands were run in a microVM
(`nix run .#microvm-x86_64-tipc-patch-check`, kernel 7.3.1, iproute2 v7.4.0 stock and patched), so the host
never loaded the `tipc` module. The patch was regenerated on main `dd6815bf` with the output in the message and
no `Fixes:` tag; the old file is in [old-main-1/](old-main-1/). Logs: [verify/2026-12-27/](verify/2026-12-27/);
dry run: [verify/dry-run.txt](verify/dry-run.txt).

**2026-12-29.** Released from the JSON hold (Dave: "let's work on the tipc stuff"). The code is unchanged. In the notes,
the `Fixes:` sentence is gone and an AI sentence is there instead. The VM check now also has ASan+UBSan builds: ASan
reports a NULL read in `jsonw_puts` on the `-j` rows of stock and nothing on patched, and the REPLICAST controls are
clean on both ([verify/2026-12-29/](verify/2026-12-29/)). That closes the sanitizer gap named below; the BROADCAST mode is
still not covered. `git am` clean on main and next, checkpatch 0/0/0, dry run done. Still not sent.

| Row | Stock | Patched |
|---|---|---|
| `tipc link get broadcast` (no bearer) | `UNKNOWN`, 0 | `UNKNOWN`, 0 |
| `tipc -j link get broadcast` (no bearer) | segfault, 139 | `[{"method":"UNKNOWN"}]`, 0 |
| `tipc -j -p link get broadcast` | segfault, 139 | pretty JSON, 0 |
| `-j`, one bearer on a dummy device | segfault, 139 | 0 |
| text and `-j` with REPLICAST set (control) | 0 | 0 |

What the run changed in the table below: rows 1, 6 and 7 are now answered by the run (the crash is shown on a
node with no bearer and with one bearer; 8 of 8 rows gave the predicted status). Row 2 is done (no `Fixes:`,
`5027f233e35b` named in the text). Still not covered: the BROADCAST and AUTOSELECT modes (the kernel refused
`link set broadcast BROADCAST` on a dummy bearer, "Protocol not available"); a sanitizer build (the VM binaries
are plain nixpkgs builds; the build of 2026-12-27 called "ASan" was not instrumented: the flags were in `CFLAGS_EXTRA`, which the Makefile does not read); a lore search. checkpatch: 0 errors,
0 warnings.

The table below is the half review written before the run.

| # | Question | Answer (2026-12-27) |
|---|---|---|
| 1 | A bug a maintainer will accept? | Likely: a crash on a plain command with `-j`, if the kernel reports mode 0. **Not shown today**; the 2026-11-23 run kept no log. |
| 2 | Tree and tag | `[PATCH iproute2]`, main (S1). **The draft has a `Fixes:` tag; take it out** (tool-found item) and name `5027f233e35b` (2019) in the text. |
| 3 | What else changes? | Text output: none (`UNKNOWN` and a newline, as before). JSON: `[{"method":"UNKNOWN"}]` where there was a crash. |
| 4 | One thing? | Yes, one line. |
| 5 | Does the code do what the message says? | Yes by reading main `dd6815bf`: the three other cases use the key `method`; the default case passes a NULL key and a NULL value. |
| 6 | Test fails for the right reason? | **No test and no captured run.** Needs stock and patched output of `tipc link get broadcast` and `tipc -j link get broadcast`, with ASan. |
| 7 | Could the run show a problem? | Build only: stock and patched `tipc` build with clang, 0 warnings in `tipc/`; binaries differ. (Corrected 2026-12-27: this build was not instrumented, the sanitizer flags were in a variable the Makefile does not read.) |
| 8 | Not covered | When the kernel reports mode 0 on a real node (the write-up says a new node with one bearer; not rechecked). |
| 9 | Still current? | Applies to main `dd6815bf` and next `f12e5bf3`. Stephen's `4f2fe018` (2026-12-22) changed the attribute parsing in the same function; the default case is as it was. Lore search not done. |

**Stephen's rules check (2026-12-27).** Fits S1-S8: a crash a user can hit, `[PATCH iproute2]`, "fix" in the
subject is right for that, no tag, no test, no comment. S6: this is the only site of its pattern I found on
`f12e5bf3`. Small: the note "I did not add a Fixes: tag; please say if you would like one" can go, since by
S3 he does not ask for them.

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
