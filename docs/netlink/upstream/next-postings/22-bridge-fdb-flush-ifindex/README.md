# 22: bridge fdb flush of a port with a large ifindex (B115)

**2026-12-08 17:00 PST: SENT** (log in `sent.txt`). `[PATCH iproute2-next]`, single, on next `06b62d17`.
Cc David, Stephen, Ido Schimmel, Nikolay Aleksandrov, `bridge@lists.linux.dev`.

Dave chose the conservative form (2026-12-08): iproute2-next, no `Fixes:` tag, no "fix" in the subject, after Stephen's
reply on series 2. If asked, the tag would be `bb9e453c1406`. Probe re-run on next: 0 of 13 fail.

Was 1/3 of [FDB flush safety](../../kernel-postings/next-3/2-fdb-flush-safety/). Its `Fixes:` there named a variable rename
(`c1904631`); the `short` came in with `bb9e453c`. 2/3 and 3/3 (B116, B117) are held: they need odd input. 3/3's `Fixes:`
should be `6e1ca489`, not `f1160a0f`.

| Check | Stock | Patched |
|---|---|---|
| `verify/probe.sh TREE`, 13 rows | 7 fail | 0 fail |
| flake `static` on `bridge/fdb.c` | 88 findings | 85; the three sign/width notes on the `short` are gone, none new |

The first draft made the local an `int`. That still dropped the port for `brport if2147483648`: `ll_name_to_index()`
returns unsigned and parses `ifN` names, so the value went negative and every port was flushed (found in review,
2026-12-08). Now `unsigned int`, sent whenever `brport` is given, and refused above `INT_MAX`. The review copy mailed to
Dave is the first draft.

Siblings: a grep for other narrow ifindex locals found none. `ip/link_vti.c:104` and `link_vti6.c:106` read a link ifindex
as u8, a different bug: separate posting, not drafted.

## v2 (2026-12-09), SENT 10:29 PST

Nikolay Aleksandrov replied to v1 on 2026-12-09: "you should keep the reverse xmas tree ordering".

- v2 only moves the two declarations: `brport_ifidx` after `char *d`, `vid` after `dst_ok`. No other change.
- Message: "With 32768" now reads "With pa at ifindex 32768" (review, 2026-12-09); otherwise unchanged. Changelog below `---` thanks Nikolay.
- Base iproute2-next `06b62d17`. Build 0 warnings, probe stock 7 of 13 fail, v2 0, same output as v1.
  checkpatch clean, `git am` gives the same tree.
- v1 kept as `old/v1-0001.patch`. Sent on Dave's approval; log in `sent-v2.txt` (Result 250, Message-ID `20261209182919.3045778-1-…`).
- Dave, 2026-12-09: no separate reply to Nikolay; the thanks go in the v2 changelog (`old/reply-nikolay.eml` is not to be sent).

## Review of v2 (2026-12-09)

Stephen, 12:04 PST, quoting the "Reject a value above INT_MAX" paragraph: "Maybe better to fix ll_idx_n2a to
validate the result." `ll_idx_n2a()` prints `if%u`; the parser is `ll_idx_a2n()` (`sscanf(name, "if%u", &idx)`),
called only from `ll_name_to_index()` (119 uses in the tree). v3 not drafted yet.

## v3 (2026-12-09), SENT 16:42 PST

Two patches on iproute2-next `06b62d17`, with a cover letter (`v3-000[0-2]-*.patch`; v2 moved to `old/`).

1. `ll_map: parse "ifN" interface indices strictly` (new). `ll_idx_a2n()` used
   `sscanf("if%u")`, which stops at the first non-number character, takes a sign and white space, and does not
   check the range. Now: `strncmp` for `if`, first character a digit, `strtoul()` base 10 with `errno` cleared,
   whole name consumed, value at most `INT_MAX`.
2. `bridge: fdb:` as v2 without the `> INT_MAX` test.

| Check | Result |
|---|---|
| `verify/a2n_test.c`, 29 rows, 64-bit and 32-bit x86 | stock 14 and 15 fail, v3 0 |
| `verify/ifn.sh` (`ip link set dev NAME up`, interface at index 5) | stock: `if5x`, `if 5`, `if+5`, `if5.9`, `if4294967301`, `if-4294967291` bring up index 5; v3 refuses all |
| `verify/probe.sh` (fdb flush, 13 rows) | stock 7 fail, patch 1 only 5, v3 0 |
| build, each patch | 0 warnings |
| static analysers on both files | 0 new in all four (clang, clang-tidy, cppcheck, gcc -fanalyzer) |
| checkpatch `--strict`, `git am` | clean, same tree |

Open: behaviour change in all callers of `ll_name_to_index()` for names such as `if5x` (noted below `---`);
`Suggested-by:` removed 2026-12-09 (Dave: it may annoy Stephen); he is credited in prose in the cover letter and the changelog only. Review copies mailed to Dave only.

Review of the v3 draft (2026-12-09), all applied and every check rerun: cover letter `From:` was the repo
`user.name`, now Dave Seddon (pass `-c user.name` to `format-patch --cover-letter`); `return (unsigned int)idx`;
new subject for patch 1; "each brings"; test note reworded. Second review copy mailed to Dave only.

Sent on Dave's approval 2026-12-09 16:42 PST: three mails, Result 250 each, cover Message-ID
`20261210004230.600248-1-…`; log in `sent-v3.txt`.
