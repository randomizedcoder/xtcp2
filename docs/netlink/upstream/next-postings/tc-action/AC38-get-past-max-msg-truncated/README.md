# AC38: a get that overflows the request is sent truncated and exits 0

Write-up: [iproute2-tc-action.md](../../../iproute2-tc-action.md), AC38.

## The bug

`tc_action_gd()` builds into `MAX_MSG` (16384) and ignores the return values of `addattr_l()` and
`addattr32()`. Past the bound each failed attribute prints `addattr_l ERROR: message exceeded bound of
16384`, the loop goes on, and the request is sent with whatever fit.

Fix: check both calls; on failure return -1 before anything is sent. 1 file(s), +5/-3.

Patch: `0001-tc-actions-fail-a-get-or-delete-that-does-not-fit-th.patch`.

## Status (2026-11-27, `origin/main` `35033e47`)

- Setup: 704 gact actions through 22 filters. Stock: a get of 681 actions fits (rc 0); 682 -> one `addattr_l ERROR` line (the last INDEX), rc 0; 700 -> 55 lines, rc 0. Each prints 32 actions (the kernel's own limit per request).
- Patched: 681 -> rc 0 as before; 682 and 700 -> one `addattr_l ERROR` line, nothing sent, rc 255. ASan build: same, no report. A 3-action get is unchanged.
- Not run: delete (EPERM in a user namespace); it shares the code.
- checkpatch: clean. No `Fixes:`: the unchecked calls are import era.

## Assessment

- Size: S
- Repro: command (long: 682 actions on one command line)
- Output change: none (exit status; fewer stderr lines)
- Related: AC8, AC9, AC10 (same function; the four patches apply together). Note the kernel answers at most 32 actions per get, so everything past the 32nd was already ignored.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: the return value of `addattr_l()` / `addattr32()` is ignored, so a full request buffer is sent truncated.

Search: `git grep -nE '^\s+(addattr(8|16|32|64|_l|str|strz|raw_l)?|rta_addattr(8|16|32|64|_l)?)\(' origin/main -- '*.c' ':!lib/libnetlink.c'`: 1196 unchecked statements of 1449 calls (ip 650, tc 415, bridge 99, netshaper 20).

| Site | Verdict | How checked |
|---|---|---|
| tc/m_action.c:677-679 | this patch | ran |
| tc/m_action.c:267-268 `parse_action()` (add, replace, filters) | same idiom; a truncated request there carries more than the 32 actions the kernel accepts, so it is refused | by reading |
| tc/m_action.c:811-828 list and flush | same idiom, one kind only: cannot fill the buffer | by reading |
| the other 1190 statements | tree-wide idiom, not read | - |

Result: tree-wide (1196 sites): separate cleanup. Examples: tc/m_action.c:268, ip/iproute.c:1203, ip/iproute.c:2137.

Unsent.
