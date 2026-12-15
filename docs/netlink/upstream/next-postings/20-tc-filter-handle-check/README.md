# Posting 20: basic, cgroup and matchall accept a non-numeric handle

**Superseded 2026-12-11 by [series 14](../series-14-tc-filter-pref-handle/) (rebased onto iproute2-next `4ee530ba`, new messages, tests). The text below is history.**

Tier 2 row 48 in [summary.md](../../summary.md) (the F5 half). Write-up:
[iproute2-tc-filter.md](../../iproute2-tc-filter.md), F5.

## The bug

`f_basic.c`, `f_cgroup.c` and `f_matchall.c` parse the handle with
`strtol(handle, NULL, 0)` and test only for `LONG_MIN`/`LONG_MAX`. Trailing
junk, non-numbers and values above 32 bits pass: `1junk` is 1, `foo` is 0
(the kernel then picks 0x1), `4294967297` is 1.

Fix: `get_u32(&t->tcm_handle, handle, 0)`, as flower, bpf, flow, fw and route
do; the `long h` local goes. The error text is unchanged. +3/-13.
No `Fixes:` tag: the pattern starts in a 2005 CVS import commit
(`c428e91b5ef4`) and was copied into cgroup (`ff213c4bf2df`) and matchall
(`d5cbf3ff0561`). `Assisted-by: Claude:claude-fable-5-2`.

## Status (2026-11-24, `origin/main` `5d131225`)

Patch: `0001-tc-reject-an-invalid-handle-for-basic-cgroup-and-mat.patch`.

- [x] Repro (`unshare -rn`, htb). Stock: `handle 1junk`, `foo` and
      `4294967297` are rc 0 and the filter gets handle 0x1, for basic and
      matchall; cgroup the same except `foo`, which the kernel refuses.
      Patched: `Illegal handle "...", must be numeric.`, rc 1, for all nine.
      `handle 0x10` still works for all three kinds.
- [x] The message's example was run as written on `dev lo`.
- [x] checkpatch: only the usual `Assisted-by` diagnostics.
- [ ] Behaviour change to note if asked: a negative handle (`-1`) was accepted
      by `strtol()` and is now rejected. Not tested.
- [ ] `limits.h` may now be unused in the three files; left alone.
- [ ] F6 (u32's `get_u32_handle`) is a separate parser and is not touched.
- [ ] Unsent. To netdev; Cc Stephen, David, Jamal.

**2026-11-24:** the `Assisted-by` trailer was removed from the patch (Stephen: the
kernel dropped the tag). Mentions of it above are history; checkpatch now shows
only the unknown-`Fixes:`-id message, where the patch has a `Fixes:` tag.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: a number parsed with `strtol()`/`strtoul()` and no end-pointer check, so trailing junk and non-numbers pass.
Search: `git grep -n -E 'strto(u?l+|d|imax|umax)\([^;]*,\s*NULL\s*,' origin/main -- '*.c' '*.y' '*.l'`,
`git grep -n -E 'LONG_MIN|LONG_MAX|ULONG_MAX' origin/main -- '*.c'`, `git grep -n -A6 -E 'if \(handle\)' origin/main -- 'tc/f_*.c'`.

| Site | Verdict | How checked |
|---|---|---|
| tc/f_basic.c:43, tc/f_cgroup.c:28, tc/f_matchall.c:43 | SAME BUG, fixed by this posting | ran |
| tc/f_bpf.c:88, tc/f_flow.c:140, tc/f_flower.c:1660, tc/f_fw.c:44, tc/f_route.c:41 | already guarded (`get_u32()`) | by reading |
| tc/f_u32.c:41 `get_u32_handle()` | separate parser (F6 in the write-up) | not checked here |
| tc/m_ematch.c:549 `bstrtoul()` (used by em_cmp, em_nbyte, em_meta, em_u32) | SAME BUG, different fix: only `inv == buf` is tested. `cmp(u8 at 0junk eq 7zz)` installs `at 0 ... eq 7`; `u32(u8 0x11junk 0xffq at nexthdr+4x)` is accepted; `cmp(u8 at 4294967297 eq 1)` installs `at 1` | ran (stock, basic filter) |
| tc/em_u32.c:84 `strtoul(buf, NULL, 0)` | SAME BUG, different fix: `at nexthdr+foo` installs `nexthdr+0` | ran (stock) |
| misc/lnstat.c:275 (`-c`), 320 (`-w`) | SAME BUG, other tool: option values, junk reads as 0 | by reading |
| bridge/fdb.c:511-853, bridge/mdb.c:671 | already guarded: end pointer tested | by reading |

Result: follow-up: tc/m_ematch.c:549 and tc/em_u32.c:84 (ematch numbers; one fix in `bstrtoul()` would cover four
ematch kinds), misc/lnstat.c:275, 320. Not widened: a different parser, and the subject is the classifier handle. Not in a drafted patch.
