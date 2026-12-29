# Series 17: tc: ematch — quoted strings in the lexer

**Not sent. Nothing here has been mailed or pushed anywhere.** Current drafts (2026-12-28):

- **Main posting**, this folder: `[RFC PATCH iproute2] tc: ematch: give each quoted string its own buffer`, one
  patch on main `dd6815bf` (v7.4.0). [send.sh](send.sh) is a dry run only.
- **Next cleanup**, [next-cleanup/](next-cleanup/): `[PATCH iproute2-next] tc: ematch: enlarge the string buffer by
  the length that is appended`, one patch on iproute2-next `f12e5bf3`. It does not depend on the main posting.
  [next-cleanup/send.sh](next-cleanup/send.sh) is a dry run only.

The two-patch draft of 2026-12-17 is in [old-v2/](old-v2/), the three-patch one of 2026-12-15 in [old-v1/](old-v1/).

## Reworked (2026-12-28). Not sent

The rules check of 2026-12-27 found three things that did not fit. What was done:

| Finding | Measured | Done |
|---|---|---|
| S2: old patch 1 needs a quoted string of more than 512 bytes, in a series for main | 513 bytes: nothing on a build without a sanitizer. **1025 or 2000 bytes, with no escape: `malloc(): invalid size`, abort**, on the plain and on the fortified gcc build. The old text knew the abort only for the form with an escape | moved to iproute2-next as its own patch, not called a fix; the message says what each length shows |
| Stale sentence: the ematch last-word change "is on the list" | applied on 2026-12-21 as `84a2db24` | the cover is gone (one patch per posting); the sentence with it |
| No AI sentence | - | one sentence below the `---` of each patch |

The code of both patches is unchanged from old-v2. The two touch different files (`tc/m_ematch.h`,
`tc/emp_ematch.l`) and each applies alone on main and on next ([git-am.txt](verify/v3/git-am.txt)).

| Posting | Patch | Change |
|---|---|---|
| main, RFC | [tc: ematch: give each quoted string its own buffer](0001-tc-ematch-give-each-quoted-string-its-own-buffer.patch) | old 2/2, `tc/m_ematch.h` +8/-2 |
| next | [tc: ematch: enlarge the string buffer by the length that is appended](next-cleanup/0001-tc-ematch-enlarge-the-string-buffer-by-the-length-th.patch) | old 1/2, `tc/emp_ematch.l` +5/-3 |

To netdev; Cc David Ahern, Stephen Hemminger and Jamal Hadi Salim.

### Evidence ([verify/v3/](verify/v3/))

Builds of main `dd6815bf` with and without the main patch, and of next `f12e5bf3` with and without the cleanup,
each three ways: gcc 16.2 with no hardening, gcc with `-D_FORTIFY_SOURCE=2 -fstack-protector-strong`, clang 21
with ASan and UBSan. The flags are in `EXTRA_CFLAGS` and each binary was checked with `nm`
([builds.txt](verify/v3/builds.txt), [build.sh](verify/v3/build.sh)).

| Table | Rows | Stock / before | Patched / after |
|---|---|---|---|
| [demo.sh](verify/v3/demo.sh), main posting, no hardening | 10 | [5 pass, 5 fail](verify/v3/demo-stock-gccplain.txt) | [10 pass](verify/v3/demo-patched-gccplain.txt) |
| same, fortified | 10 | [5 pass, 5 fail](verify/v3/demo-stock-gcchard.txt) | [10 pass](verify/v3/demo-patched-gcchard.txt) |
| same, ASan and UBSan | 10 | [5 pass, 5 fail](verify/v3/demo-stock-asan.txt), no report | [10 pass](verify/v3/demo-patched-asan.txt), no report |
| [demo-next.sh](verify/v3/demo-next.sh), cleanup, no hardening | 10 | [7 pass, 3 abort](verify/v3/next-before-gccplain.txt) | [10 pass](verify/v3/next-after-gccplain.txt) |
| same, fortified | 10 | [7 pass, 3 abort](verify/v3/next-before-gcchard.txt) | [10 pass](verify/v3/next-after-gcchard.txt) |
| same, ASan and UBSan | 10 | [5 pass, 5 reports](verify/v3/next-before-asan.txt) | [10 pass](verify/v3/next-after-asan.txt), no report |

The five failing rows of the main table are every row with two or three quoted strings that differ; each installs
a filter with exit 0 and other bytes than typed (`"abc"` and `"xy"` give `"xyc"` and `"xy"`; `"ab"` and `"wxyz"`
give `"wx"` and `"wxyz"`). The same quoted string twice comes out right by accident and is a control.

Allocations not freed ([leaks.sh](verify/v3/leaks.sh), a batch of five filters with two needles each, ASan build
with leak detection on): quoted needles 72 on [stock](verify/v3/leaks-stock-asan.txt) and 80 with the
[patch](verify/v3/leaks-patched-asan.txt); needles without quotes 80 on both.

checkpatch `--strict` ([checkpatch.txt](verify/v3/checkpatch.txt)): the cleanup 0 errors, 0 warnings, 0 checks;
the main patch 0 errors, 0 warnings and one check, `Comparison to NULL could be written "!b->data"`. It is left
as it is because the line three above it in the same function is `if (b == NULL)`. Dry runs:
[dry-run.txt](verify/v3/dry-run.txt), [dry-run-next.txt](verify/v3/dry-run-next.txt); no server was contacted.

### Critical review (2026-12-28)

1. **A bug a maintainer will accept?** The main patch: a filter is installed with exit 0 and matches other bytes
   than typed. That needs two quoted strings in one expression, and whether that was meant to work is the first
   item of "What I may have wrong". The cleanup: only for strings above 512 bytes; the note asks if it is wanted.
2. **Tree and tag.** Main patch to iproute2 main as RFC; the cleanup to iproute2-next, not called a fix (S1, S2).
   No `Fixes:`: both pieces of code are from 2005 (`6a805a65`, `311b4145`), named below the line.
3. **What else changes?** Main patch: one more allocation per quoted string, not freed, as for a string without
   quotes; the message has the numbers. Cleanup: nothing for strings of up to 512 bytes.
4. **One thing per patch?** Yes, and now one patch per posting.
5. **Does the code do what the message says?** The example of each message is a row of its table.
6. **Does the test fail for the right reason?** Each row starts from a new ingress qdisc and reads the needles
   back with `tc filter show`; a sanitizer report is its own result, not a refusal.
7. **Was the run able to show a problem?** Three builds, flags checked with `nm`. The stock rows fail on each.
8. **Not covered.** Only `nbyte` was used; other ematches get their arguments through the same code and a quoted
   string was not tried in each (`em_text` is not loaded on this host and no module was loaded for this).
   `realloc()` in `strbuf_enlarge()` is not checked for NULL; not touched. arm64 or big-endian. A lore search for
   a duplicate was not done (lore refuses requests from here).
9. **Still current?** main is `dd6815bf` and next is `f12e5bf3` on 2026-12-28; both patches apply on both.
   next lacks `84a2db24`, so there a match must not be the last word of the command; the rows have `flowid` after.

Open for Dave: **whether the cleanup belongs in next at all.** A 1025-byte quoted string aborts a normal build,
which is a crash a user could see; it is in next because nobody types a needle of that length (S2). If you would
sooner have it on main as a second RFC patch, it is one subject-prefix change. Also the wording of the AI
sentence, and the checkpatch check above.

**Stephen's rules check (2026-12-28).** S1: the main patch is what a user sees. S2: the 512-byte case is the next
cleanup. S3, S4: no `Fixes:`; the 2005 commits are named below the line. S5: the main patch changes
`bstr_new()`, the shared helper. S6: `bstr_new()` has one caller and `strbuf` one lexer; `grep` over the tree
finds no second copy of either. S7: no trailer. S8: no tests or comments in the patches.

---

The sections below are the earlier record and describe the drafts in old-v2 and old-v1.


**Recheck (2026-12-27) on iproute2 7.4.0, main `dd6815bf`. Not sent.** Both patches apply with `git am` (patch 1
adds four lines with a space before a tab, which is how the lines around them in `emp_ematch.l` are written).
The six-row demo, gcc 16.2 plain build: stock 3 of 6 as expected, patched 6 of 6, line for line the same as the
kept logs ([stock](verify/2026-12-27/demo-stock.txt), [patched](verify/2026-12-27/demo-patched.txt)). The same
demo on clang ASan and UBSan builds ([build-san.sh](verify/2026-12-27/build-san.sh)): stock 2 of 6 with a
heap-buffer-overflow report on the 513-byte row and on the escape row, patched 6 of 6 with no report
([stock](verify/2026-12-27/demo-stock-asan.txt), [patched](verify/2026-12-27/demo-patched-asan.txt)). The tool
has to find `etc/iproute2/ematch_map`, so the builds set `CONF_USR_DIR` to the tree. Not done: a lore search,
a fresh read of the messages.

**Not sent. Current draft (2026-12-17): `[RFC PATCH iproute2 0/2]` in this folder, on main `fee3e27e`.** The 2026-12-15
three-patch draft is in [old-v1/](old-v1/). [send.sh](old-v2/send.sh) is a dry run only.

**Claims lowered (Dave, 2026-12-17, later the same day).** The draft is now an RFC: the subject prefix is
`[RFC PATCH iproute2]`, there is no `Fixes:` tag (there was none: the code came
with the 2005 import), and the text ends with a "What I may have wrong" list and one question. The code is the
same; the patches were applied again on `fee3e27e` with `git am` and the dry run was repeated. The demo
logs in `verify/v2/` are from the same code and were not rerun.

## Critical review (2026-12-17)

**Stephen's rules check (2026-12-27).** Three things do not fit:

- **S2, patch 1.** It needs a quoted string of more than 512 bytes, which is the "absurd input" case: by S2
  it belongs in iproute2-next, and the series is `[RFC PATCH iproute2]`. Patch 2 (a wrong filter is
  installed, exit 0) is what a user can meet and fits main. Choices: send patch 2 alone to main and patch 1
  to next, or drop patch 1 (the cover already says it may not be worth having).
- **Stale sentence.** The cover says the ematch last-word change "is on the list". It was applied on
  2026-12-21 as `84a2db24`.
- **Disclosure.** The cover says "found with a tool that sends unusual requests" and does not say an AI
  tool was used. Dave's rule for tool-found RFCs asks for one such sentence (S7 only forbids the trailer).

S5 fits (patch 2 changes `bstr_new()`, the shared helper). S3, S7, S8 fit.

The case against the old draft (Dave's review), and what was done:

| Objection | Checked here | Result |
|---|---|---|
| Patch 3 is the same diff as bundle B 1/9, which is on netdev | confirmed: the hunks are identical apart from line offsets | dropped; the cover says the third ematch correction is already on the list |
| Reachability: a quoted string above 512 bytes has no realistic use; two quoted strings in one expression is the real case | plain build: the 513-byte string shows nothing, only the escape form aborts; two quoted strings install `"xyc"` for `"abc"` with exit 0 | the cover says patch 2 is the one a user can meet and that I know no real use for patch 1 |
| Patch 2 adds an allocation that is never freed and the old runs had leak detection off | measured with ASan, a batch of five filters: 72 unfreed allocations before, 80 after, and 80 for the same five filters written without quotes on both trees | the message states this |
| No `Fixes:` and no word why | - | the cover says the code came with the 2005 import |

The code of the two patches is unchanged from old-v1; the messages and the cover are new.

Evidence ([verify/v2/](verify/v2/)), plain build, six rows: main `fee3e27e` 3 of 6 as expected (two quoted strings,
three quoted strings, the abort), this draft 6 of 6. The old ASan logs in [verify/](verify/) are from the same code
on main `ee771593`; rerun on `fee3e27e`: main reports the 513-byte heap write, the draft reports nothing.

Seen on the way, not part of this series: `tc -j filter show` prints the ematch expression as plain text inside
the JSON object. Not looked into.

Not done: the optional reply on bundle B 1/9 (nothing is mailed), a lore search.

The sections below are the earlier record and describe the draft in old-v1.

Drafted 2026-12-15. **NOT SENT.** Found by the goip capture port of tc; the
corpus rows are tcematch ec-102/ec-103/ec-104/ng-100 (W123), ec-105/ec-106/
ec-126/ec-144/ng-098/ng-099/ng-101 (W124) and ng-096/ng-097 (W127) in the
recorded workbench. Write-up: [iproute2-tc-ematch-write.md](../../iproute2-tc-ematch-write.md),
P0 row. Patch 3 merges and supersedes
[posting 18](../18-tc-ematch-last-word/) (same guard, plus the nothing-consumed
case posting 18 did not cover).

## The bugs

1. **W123 — `0001-tc-ematch-bound-the-run-append-by-the-run-length.patch`.**
   `strbuf_append_charp()` in `tc/emp_ematch.l` enlarged `strbuf` only while
   `strbuf_index` was at or past the end, then `memcpy`'d the whole run: a
   quoted run past the 512 bytes wrote past the heap block (ASan: WRITE of
   size 513 into a 40-byte block), and a run following an escape aborted
   tc with a malloc error. Enlarge until the whole run fits.
2. **W124 — `0002-tc-ematch-give-each-quoted-token-its-own-buffer.patch`.**
   `bstr_new()` in `tc/m_ematch.h` kept a pointer into the lexer's single
   shared `strbuf`, which every quoted token restarts at index 0: the second
   string overwrote the first before the tree was built (`nbyte("abc" ...) or
   nbyte("xy" ...)` sent `xyc`), and growing `strbuf` moved it under the
   tokens. Copy into the token's own allocation (as the unquoted path already
   did).
3. **W127 + posting 18 — `0003-tc-ematch-undo-the-look-ahead-only-when-one-was-read.patch`.**
   `parse_ematch()` in `tc/m_ematch.c` always stepped `argv` back by one to
   undo the parser's look-ahead. A first word too long for flex's buffer was
   refused without being consumed, the undo put `argv` back on `match`, and
   the kind's option loop called `parse_ematch()` for the same word forever
   (stock: ~2 million `match argument too long.` lines in 5 seconds, no
   exit). A match ending the command line had no look-ahead to undo, so the
   expression was handed back to the caller (`What is "..."?`, posting 18's
   F25). Step back only when the parser stopped on a token
   (`ematch_char > 0`, 0 at end of input).

## Status (2026-12-15, iproute2 `origin/main` `ee771593`)

- [x] Based on `main` `ee771593` (the tip when drafted; all three files
      unchanged since `83bb5632`, which is in it).
- [x] Target `[PATCH iproute2]`: these are user-visible bug fixes, and
      Stephen takes fixes through iproute2, not -next (2026-12-14). This also
      supersedes posting 18's `[PATCH iproute2-next]` choice.
- [x] Recipients: `netdev@vger.kernel.org`, Cc David Ahern, Stephen
      Hemminger, Jamal Hadi Salim.
- [x] No `Fixes:` tags: the lines come from the 2005 CVS import
      (`7a473c77e613`, "Overlooked one more file.").
- [x] Stock vs fixed: [verify/asan-stock.txt](verify/asan-stock.txt),
      [verify/asan-fixed.txt](verify/asan-fixed.txt) — five cases
      ([verify/repro.sh](verify/repro.sh)): the two heap writes, the shared
      `strbuf`, the endless loop, the last-word form.
- [x] checkpatch `--strict`: only 0002's `== NULL` CHECK, kept — the tree
      and Stephen's applied commits use that form here
      ([verify/checkpatch.txt](verify/checkpatch.txt)).
- [x] `git send-email --dry-run` ([verify/dry-run.txt](verify/dry-run.txt)).
- [ ] Not built with byacc; `yychar` is standard yacc, and the Makefile's
      `-p ematch_` prefix names it `ematch_char` either way (posting 18's
      note, unchanged).
- **NOT SENT.** `send.sh` is a dry run by construction; sending is a
  by-hand step for Dave.
