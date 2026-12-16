# Series 17: tc: ematch — three lexer fixes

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
