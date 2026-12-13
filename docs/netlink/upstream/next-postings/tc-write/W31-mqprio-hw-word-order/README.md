# W31: mqprio `mode`/`shaper` are keywords only after a nonzero `hw`

Write-up: [iproute2-tc-write.md](../../../iproute2-tc-write.md), W31.

## The bug

tc/q_mqprio.c:138,152 test `opt.hw && strcmp(*argv, "mode")`: the value of
`hw` parsed so far (default 1), not the final one. `hw 0 mode channel` is
therefore `unknown argument` (rc 255), while `mode channel hw 0` is parsed and
sent with hw 0, and the kernel refuses it. :171,186 gate `min_rate`/`max_rate`
on the shaper seen so far in the same way.

## No patch

Both orders end in an error, so no valid command is affected; the question is
which error and where. Moving the check after the loop (`if (!opt.hw &&
(flags & (TC_MQPRIO_F_MODE|TC_MQPRIO_F_SHAPER)))`) gives one tc message for
both orders but makes `mode`/`shaper` keywords regardless of `hw`, a parse
change for the maintainer to accept. The same applies to `min_rate` before
`shaper bw_rlimit`.

Direction, if wanted: parse `mode`, `shaper`, `min_rate`, `max_rate`
unconditionally, and after the loop refuse mode/shaper with hw 0 and rates
without `shaper bw_rlimit`, by name.

## Status (2026-11-28, origin/main 35033e47)

- [x] Stock (`unshare -rn`, dummy d0):
      - `mqprio num_tc 2 map 0 1 queues 4@0 4@4 hw 0 mode channel`:
        `Error: argument "mode" is wrong: unknown argument`, rc 255.
      - `... mode channel hw 0`: kernel `Error: mqprio TCA_OPTIONS can only
        contain netlink attributes in hardware mode.`, rc 2.
      - `... hw 1 mode channel min_rate 1mbit 1mbit shaper bw_rlimit`:
        `argument "min_rate" is wrong: unknown argument`, rc 255.
- [ ] No patch.

## Assessment

- Size: S, needs discussion
- Repro: command
- Output change: none (error text and exit status only)
- Related: W33 (the rc 255 comes from invarg), W32

Unsent.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: a keyword is recognised only if an earlier option already has some
value. Search: `git grep -n -E '\} else if \(.*&&.*strcmp\(\*argv' -- tc`.

| Site | Verdict | How checked |
|---|---|---|
| tc/q_mqprio.c:138,152 `mode`, `shaper` on `opt.hw` | the lead | ran stock |
| tc/q_mqprio.c:171,186 `min_rate`, `max_rate` on `shaper` | SAME KIND, folded in | ran stock |
| tc/q_gred.c:66 `default` before `vqs` | different: explicit message (`"default" must be defined after "vqs"`) | ran stock |
| tc/m_action.c:325 `*argv && strcmp(... "skip_hw")` | different: NULL guard | by reading |

Result: widened within the file (+2: min_rate, max_rate).
