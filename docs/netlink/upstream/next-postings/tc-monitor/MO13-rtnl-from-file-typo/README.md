# MO13: `rtnl-from_file: truncated message`

Write-up: [iproute2-tc-monitor.md](../../../iproute2-tc-monitor.md), MO13.

## The bug

Two messages in `rtnl_from_file()` spell the function `rtnl-from_file`; the
`perror()` two lines above each says `rtnl_from_file`.

Fix: `"%s: truncated message\n", __func__` in both places (checkpatch asks
for `__func__` when a function's name is in a string). +2/-2, lib/.
`Fixes: eca51239480d` (2019).

## Status (2026-11-27, origin/main 35033e47)

Patch: `0001-lib-libnetlink-fix-the-rtnl_from_file-name-in-an-err.patch`.

- [x] The message's example (an 8-byte file), run as written. Stock:
      `rtnl-from_file: truncated message`, rc 255. Patched (plain, ASan):
      `rtnl_from_file: truncated message`, rc 255.
- [x] Second site (a capture cut mid-record): same change.
- [x] `ip monitor file short.bin`: same text change, rc 1 before and after.
- [x] checkpatch: clean.
- [ ] Not changed (write-up's other two points): `@%lu` is the offset after
      the header, and a bad length exits 255 from a file but 1 live. Both
      are judgment calls and left alone.

## Assessment

- Size: XS obvious
- Repro: command (an 8-byte file made with printf)
- Output change: text (stderr)
- Related: none

Unsent.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: an error message prefixed with a misspelt function name.
Search: `git grep -nE 'rtnl-|truncated message' origin/main -- ':!include/uapi'`, and a script over
`git grep -nE '(perror|fprintf|printf|error)\s*\(.*"[A-Za-z0-9]+[-_][A-Za-z0-9_-]+(\(\))?: ' origin/main -- '*.c'`
that reports a prefix which is not a function or macro in the tree.

| Site | Verdict | How checked |
|---|---|---|
| lib/libnetlink.c:1334, 1353 | SAME BUG: both already in the patch | ran |
| ip/iplink_bridge_slave.c:473 "bridge_slave:", tc/m_tunnel_key.c:451 "tunnel_key:" | different semantics: link and action kind names, not function names | by reading |

Result: none. Only prefixes with a `-` or `_` in them were compared.
