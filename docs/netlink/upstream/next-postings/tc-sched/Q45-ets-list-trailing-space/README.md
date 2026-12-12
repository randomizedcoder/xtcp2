# Q45: the ets quanta and priomap lists end in a space

Write-up: [iproute2-tc-sched.md](../../../iproute2-tc-sched.md), Q45.

## The bug

Both arrays close with `close_json_array(PRINT_ANY, " ")` (q_ets.c:245, 274),
values printed `" %u"`:
`bands 3 strict 1 quanta 1500 3000 priomap 2 1 0 2 ... 2 $`.

## No patch

No visible defect on origin/main: the space after `quanta ...` is the
separator before `priomap`, and the one after the priomap is a trailing space
at end of line, which nearly every qdisc printer leaves. Nothing is glued or
doubled. Removing only the last one would be a cosmetic text change.

## Status (2026-11-27, `origin/main` `35033e47`)

- [x] Real kernel: `ets bands 3 strict 1 quanta 1500 3000 priomap 2 1 0`,
      `tc qdisc show | cat -A`: single spaces throughout, one trailing space.

## Assessment

- Size: XS if anyone wants it; not proposed
- Repro: command
- Output change: text
- Related: Q64 rewrites these two functions and keeps the same spacing

Unsent.
