# W20: sfq reports a bad `depth` as "flows" and a bad `quantum` as "limit"

Write-up: [iproute2-tc-write.md](../../../iproute2-tc-write.md), W20.

## The bug

tc/q_sfq.c:85 (`depth` arm) prints `Illegal "flows"`; line 46 (`quantum` arm)
prints `Illegal "limit"`. Both are copies of another arm's message.

Fix: name the right option in each. +2/-2. `Fixes: 6987ecf0832d` (2012) is
the `depth` one; the `quantum` message is from the 2004 import, so the tag
covers only half.

**2026-11-28: contained in W15's widened patch** (`tc: name the right option in
four error messages`: fq, sfq depth, sfq quantum, flow `and`). Send that one or
this one, not both. This patch is unchanged and still applies alone to
origin/main, but not on top of the widened W15.

## Status (2026-11-27, origin/main 35033e47)

Patch: `0001-tc-sfq-fix-the-depth-and-quantum-error-messages.patch`.

- [x] Stock (`unshare -rn`, lo): `tc qdisc add dev lo root sfq depth x` prints
      `Illegal "flows"`; `sfq quantum x` prints `Illegal "limit"`; rc 1.
- [x] Patched: `Illegal "depth"` and `Illegal "quantum"`, rc 1. Same under
      ASan/UBSan.
- [x] Regression: `sfq flows x` and `sfq limit x` unchanged;
      `sfq depth 16 quantum 3000` installs and shows both.
- [x] checkpatch: clean.

## Assessment

- Size: XS obvious
- Repro: command
- Output change: text (error messages)
- Related: W21 (same parser; the patches do not overlap)

Unsent.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: an option's error message names a different option (copied from another arm).
Search: as in W15's sibling check (script pairing each `(strcmp|matches)(*argv, "KEY")` arm
with the messages inside it, all `*.c` on origin/main).

| Site | Verdict | How checked |
|---|---|---|
| tc/q_fq.c:197 (`orphan_mask` -> "initial_quantum") | SAME BUG, drafted as W15 | cross-reference |
| tc/f_flow.c:161 (`and` -> "mask") | SAME BUG, now in W15's widened patch | ran stock and patched |
| everything else | see the table in W15 | |

Result: no change to this patch; its two sites were folded into W15 (widened, 4 sites),
which supersedes it if one tree-wide tc patch is preferred.
