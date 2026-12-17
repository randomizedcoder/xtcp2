# Posting 18: an ematch that ends the command line is rejected

> **Superseded 2026-12-15** by [series 17](../series-17-tc-ematch-lexer/) patch 3: the same
> `ematch_char > 0` guard (the diff is unchanged), merged with the nothing-consumed case the
> guard alone does not cover (W127's endless loop), and retargeted `[PATCH iproute2]` on
> main `ee771593` (fixes go through iproute2, per Stephen 2026-12-14). Do not send this
> posting; send the series.

Tier 2 row 50 in [summary.md](../../summary.md). Write-up:
[iproute2-tc-filter.md](../../iproute2-tc-filter.md), F25.

## The bug

`parse_ematch()` (`tc/m_ematch.c`) always steps `argv` back by one after the
bison parser returns, to undo its look-ahead. When the expression is the last
thing on the line there is no look-ahead word, so the step lands on the
expression's own last word. The caller reads it again:
`What is "cmp(u8 at 0 eq 1)"?`.

Fix: step back only when the parser stopped on a token (`ematch_char > 0`;
it is 0 at end of input). The declaration goes in `m_ematch.h`, because
checkpatch warns about an `extern` in a `.c` file. +5/-2.
No `Fixes:` tag: the lines come from a 2005 CVS import commit
(`7a473c77e613`, "Overlooked one more file."). `Assisted-by: Claude:claude-fable-5-2`.

## Status (2026-11-24, `origin/main` `5d131225`)

Patch: `0001-tc-ematch-fix-parse-error-when-the-match-ends-the-co.patch`.

- [x] Repro (`unshare -rnm`, an `ematch_map` copied to
      `/usr/share/iproute2`, htb on a dummy device), plain builds.

      | Command tail after `basic match` | Stock | Patched |
      |---|---|---|
      | `'cmp(u8 at 0 eq 1)'` | `What is "cmp(u8 at 0 eq 1)"?`, rc 1 | rc 0 |
      | `'cmp(u8' at 0 eq '1)'` | `What is "1)"?`, rc 1 | rc 0 |
      | `'cmp(...)' and 'cmp(...)'` | `What is "cmp(u8 at 1 eq 2)"?`, rc 1 | rc 0 |
      | `'cmp(...)' classid 1:1` | rc 0 | rc 0 |
      | `'cmp(...)' action drop` | rc 0 | rc 0 |
      | `'cmp(...)' bogus` | `What is "bogus"?`, rc 1 | same |
      | `'cmp(...)' and` | parse error, rc 1 | same |

      The patched filters show the expected `cmp(u8 at 0 layer 1 eq 1)`.
- [x] The message's example was run as written on `dev lo`.
- [x] checkpatch: only the usual `Assisted-by` diagnostics.
- [ ] Not built with byacc. `yychar` is standard yacc, and the Makefile's
      `-p ematch_` prefix names it `ematch_char`, but only bison was tried.
- [ ] Unsent. To netdev; Cc Stephen, David, Jamal.

**2026-11-24:** the `Assisted-by` trailer was removed from the patch (Stephen: the
kernel dropped the tag). Mentions of it above are history; checkpatch now shows
only the unknown-`Fixes:`-id message, where the patch has a `Fixes:` tag.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: `argv` stepped back by one after a sub-parser, without checking that the sub-parser stopped on a word.
Search: `git grep -n -i -E 'look.?ahead|argv--|argc\+\+' origin/main -- '*.c' '*.y' '*.l'`,
`git grep -n -B5 -A2 'PREV_ARG()' origin/main -- '*.c'` (37 sites read), `git grep -n 'parse_ematch(' origin/main`.

| Site | Verdict | How checked |
|---|---|---|
| tc/m_ematch.c:364 `parse_ematch()` | SAME BUG, fixed by this posting; its three callers (tc/f_basic.c:61, tc/f_cgroup.c:44, tc/f_flow.c:230) are fixed with it | ran (basic) |
| 30 `PREV_ARG()` after a word that was read and did not match (ip/iplink.c, ip/ipxfrm.c, ip/xfrm_*.c, tc/q_mqprio.c, tc/q_taprio.c, tc/m_gate.c, ip/iplink_macvlan.c) | different semantics: a word was consumed first | by reading |
| ip/iproute.c:1405 (after `parse_features()`) | already guarded: `... features ecn` at the end of the line works | ran |
| ip/ipxfrm.c:668 (`mark`), ip/xfrm_state.c:447 (`output-mark`) | already guarded: `argc > 1` tested before stepping forward | ran |
| ip/iproute_lwtunnel.c `*argcp = argc + 1; *argvp = argv - 1` (10 encap parsers), lib/bpf_legacy.c:919 | different semantics: the caller steps forward again; end-of-line cases covered by the posting 2 sweep | ran |

Result: none.

## 2026-12-08: re-triaged, rebased to iproute2-next, ready, not sent

Rule check ("fix only if a user can see it"): a user can see it (a valid command is refused), but it is 20 years old, has
no `Fixes:` target, and Dave is being conservative after Stephen's reply on series 2. So: `[PATCH iproute2-next]`, subject
`tc: ematch: accept a match that ends the command line` (no "fix"), no tag. Cc David, Stephen, Jamal. Code unchanged.
The earlier draft is in `old/`. Review copy mailed to Dave.

On next `06b62d17`:

| Check | Stock | Patched |
|---|---|---|
| `verify/probe.sh TREE`, 11 rows (basic, cgroup, flow; needs `unshare -rnm`) | 5 fail | 0 fail |
| flake `static` on `tc/m_ematch.c` | same findings | 0 new |
| checkpatch, applies alone to next | | clean, yes |

byacc (the open box above): `make YACC=byacc` builds, and `ematch_char` is byacc's `yychar` too. But with byacc a match
followed by any word (`classid 1:1`, `action drop`) is `Parse error: syntax error` on **stock and patched** alike, so
byacc-built tc cannot use ematch with a classid at all. Not caused by this patch; a separate finding, not written up.
With the patch, the match-last rows pass under byacc.

## Send-ready check (2026-12-13). Not sent

| Check | Result |
|---|---|
| `git am` on iproute2-next `69369c5c` | clean |
| Build | no new warnings (35, as stock) |
| `checkpatch.pl --no-tree --strict` | as before (test patches: execute bit and MAINTAINERS note only) |
| [send.sh](send.sh) dry run, no server contacted ([log](verify/dry-run.txt)) | 1 mails, each to: netdev@vger.kernel.org dsahern@kernel.org stephen@networkplumber.org jhs@mojatatu.com |

To send after Dave approves: run the command in `send.sh` by hand without `--dry-run`.
