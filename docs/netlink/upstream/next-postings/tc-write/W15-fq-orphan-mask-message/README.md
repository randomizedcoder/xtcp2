# W15: a bad fq `orphan_mask` is reported as `Illegal "initial_quantum"` (and three more like it)

Write-up: [iproute2-tc-write.md](../../../iproute2-tc-write.md), W15.

## The bug

tc/q_fq.c:197: the `orphan_mask` arm prints the message of the arm above.

Widened 2026-11-28 to every such message found in tc: tc/q_sfq.c:46
(`quantum` says "limit") and :85 (`depth` says "flows"), which are W20's two
hunks, and tc/f_flow.c:161 (`and` says "mask"; flow has no `mask` option, and
the `or`/`xor`/`rshift` arms beside it name themselves).

Fix: name the option that was given, in all four. +4/-4 (tc/q_fq.c,
tc/q_sfq.c, tc/f_flow.c). `Fixes: 8d5bd8c30295` (2015, fq), `6987ecf0832d`
(2012, sfq depth), `9932abb498ca` (2008, flow); the sfq `quantum` line is from
the 2004 import.

This patch now contains W20. Send this one OR W20 (+ a flow one-liner), not
both: W20's patch no longer applies on top of it.

## Status (2026-11-27, origin/main 35033e47)

Patch: `0001-tc-name-the-right-option-in-four-error-messages.patch`
(subject: `tc: name the right option in four error messages`).

- [x] Stock (`unshare -rn`, lo): `tc qdisc add dev lo root fq orphan_mask x`
      prints `Illegal "initial_quantum"`, rc 1.
- [x] Patched: `Illegal "orphan_mask"`, rc 1. Same under ASan/UBSan.
- [x] Regression: `fq initial_quantum x` still names initial_quantum;
      `fq orphan_mask 255` installs and shows `orphan_mask 255`.
- [x] 2026-11-28, widened patch (`unshare -rn`, lo; plain and ASan/UBSan):
      - fq: as above, re-run.
      - stock `tc qdisc add dev lo root sfq depth x` prints `Illegal "flows"`,
        `sfq quantum x` prints `Illegal "limit"`; patched `Illegal "depth"`,
        `Illegal "quantum"`; rc 1. `sfq flows x`, `sfq limit x` unchanged;
        `sfq depth 16 quantum 3000` installs.
      - stock `tc filter add dev lo ingress protocol ip pref 9 handle 1 flow map
        key src and x` (after `qdisc add dev lo clsact`) prints `Illegal "mask"`;
        patched `Illegal "and"`; rc 1. `... or x` prints `Illegal "or"` on both.
        A valid flow filter could not be installed here (cls_flow is not
        available: `Operation not supported`, stock and patched alike), so only
        the error path was run.
      - `git am` alone on origin/main: ok. W21 still applies on top.
- [x] checkpatch: clean.

## Assessment

- Size: XS obvious
- Repro: command
- Output change: text (error message)
- Related: W16 (same parser); W20 (contained in this patch, see above)

Unsent.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: an option's error message names a different option (copied from another arm).
Search: a script over every `*.c` on origin/main that pairs each
`strcmp/matches/strcasecmp(*argv, "KEY")` arm with the `Illegal "X"`, `explain1("X")`,
`illegal value for "X"`, `invarg("X ...")`, `"X" is invalid` and `Invalid "X"` messages
inside it and reports X != KEY (1024 messages paired, 388 reported, all read for tc/, the
`Illegal`/`explain1` ones read tree-wide); plus
`git grep -n -o -E '(Illegal|[Ii]llegal value for|[Ii]nvalid) \\"[^\\]+\\"|explain1\(...\)|invarg\("[^"]+"' origin/main -- '*.c'`
grouped by file to find a message that appears under two arms.

| Site | Verdict | How checked |
|---|---|---|
| tc/q_sfq.c:46 (`quantum` -> "limit"), :85 (`depth` -> "flows") | SAME BUG, widened (was W20) | ran stock and patched |
| tc/f_flow.c:161 (`and` -> "mask") | SAME BUG, widened | ran stock and patched (error path only) |
| tc/f_flower.c:1612 ("cfm md level" for `mdl`), tc/m_tunnel_key.c:385 ("dst port" for `dst_port`), tc/tc_util.c:427 ("jump count") | different semantics (a description, not another option) | by reading |
| tc/q_netem.c:250-305, 492, 497 ("loss p13", "slot delay", ...) | different semantics (positional values of the arm) | by reading |
| tc/q_ets.c:127 | script false positive (the arm is `priomap`) | by reading |
| tc/q_choke.c:55/59, tc/f_fw.c:45/50, tc/f_u32.c:671-683, tc/m_mirred.c:133/238, tc/f_flower.c:473/492 (same text twice) | already right (same option both times) | by reading |
| the remaining 370 reports (mostly ip/: `invarg("... is invalid")` wording that does not repeat the keyword) | not examined one by one outside tc/ beyond the `Illegal`/`explain1` forms | script only |

Result: widened (+3 sites: tc/q_sfq.c:46, :85, tc/f_flow.c:161). The script reports no other
`Illegal`/`explain1` mismatch in the tree; `invarg()` wording in ip/ was not read line by line.
