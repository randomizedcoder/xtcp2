# W33: an unknown mqprio word exits 255, every other mqprio error exits 1

Write-up: [iproute2-tc-write.md](../../../iproute2-tc-write.md), W33.

## The bug

tc/q_mqprio.c:204 ends the option loop with `invarg("unknown argument",
*argv)`, which exits(-1) from inside the parser. Every other mqprio error
returns -1, which tc_qdisc_modify() turns into exit 1. No other qdisc parser
calls invarg.

## No patch

Exit status convention, as W4: both are non-zero and scripts may test either
value. The direction is clear but it changes an exit status, so it waits for
the W4 decision.

Direction, if wanted: `fprintf(stderr, "What is \"%s\"?\n", *argv);
explain(); return -1;` as the other q_*.c parsers do.

## Status (2026-11-28, origin/main 35033e47)

- [x] Stock (`unshare -rn`, dummy d0): `mqprio num_tc 2 map 0 1 bogus`
      `Error: argument "bogus" is wrong: unknown argument`, rc 255;
      `mqprio num_tc x` `Illegal "num_tc"`, rc 1.
- [ ] No patch.

## Assessment

- Size: XS (after W4)
- Repro: command
- Output change: exit status and message
- Related: W4, W8, W50 (cake's duparg, rc 255), W31

Unsent.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: a qdisc parser exits through invarg()/duparg() instead of returning.
Search: `git grep -c -E 'invarg\(|duparg' -- 'tc/q_*.c'`.

| Site | Verdict | How checked |
|---|---|---|
| tc/q_mqprio.c:204 invarg | the lead | ran stock |
| tc/q_cake.c:141 duparg | SAME KIND, drafted as W50 | ran stock (rc 255) |

Result: no new sites (cake already a lead).
