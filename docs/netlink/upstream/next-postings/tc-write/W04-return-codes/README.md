# W4: a kind parser failure exits 1, other failures exit 255

Write-up: [iproute2-tc-write.md](../../../iproute2-tc-write.md), W4.

## The bug

tc/tc_qdisc.c:160 and tc/tc_class.c:124-128 `return 1` when the kind's parser
fails (and for "is classless"); every other failure in the two functions is
`return -1`, exit status 255.

## No patch

Present on origin/main, but it is a convention question, not a defect: both
are non-zero, and scripts may test for either value. tc_filter.c has the same
mix. Changing an exit status needs a decision on which value is right for all
of tc.

Direction, if wanted: pick one (1 would match the parser path, which is the
common one) and change the `return -1` sites in tc_qdisc_modify() and
tc_class_modify() together, in one patch per file.

## Status (2026-11-27, origin/main 35033e47)

- [x] Stock (`unshare -rn`): `tc qdisc add dev d0 root pfifo limit x` rc 1;
      `tc qdisc add dev d0 root pfifo_fast limit 5` rc 255.
- [ ] No patch, nothing else run.

## Assessment

- Size: needs discussion
- Repro: command
- Output change: none (exit status only)
- Related: W8 (the rc 255 case)

Unsent.
