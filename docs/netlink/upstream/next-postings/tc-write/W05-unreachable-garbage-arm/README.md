# W5: "Garbage instead of arguments" is unreachable, and the class one has no newline

Write-up: [iproute2-tc-write.md](../../../iproute2-tc-write.md), W5.

## The bug

tc/tc_qdisc.c:165-172 and tc/tc_class.c:130-135: the `else` arm for `q == NULL`
with words left over. The class message lacks its `\n`.

## No patch

Confirmed by reading origin/main; nothing a user can see.

- `q` is NULL only when the loop ended with `argc == 0` (a kind word sets `q`
  and breaks), so `if (argc)` in that arm is never true.
- get_qdisc_kind() (tc/tc.c:104) returns a calloc'd util for an unknown name;
  NULL only if calloc fails.

Adding the newline changes nothing observable, and removing the arms is a
cleanup, not a fix. Direction, if wanted: one cleanup patch deleting both arms.

## Status (2026-11-27, origin/main 35033e47)

- [ ] By inspection. Nothing run.

## Assessment

- Size: XS obvious (as a cleanup)
- Repro: inspection only
- Output change: none
- Related: W4

Unsent.
