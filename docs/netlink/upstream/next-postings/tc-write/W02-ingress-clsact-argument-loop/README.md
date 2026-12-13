# W2: `ingress`/`clsact` replace an earlier `handle` and end the argument loop

Write-up: [iproute2-tc-write.md](../../../iproute2-tc-write.md), W2.

## The bug

tc/tc_qdisc.c:88-108: the `clsact` and `ingress` arms set `tcm_handle` to
ffff: over any earlier `handle`, then `break`, so later words go to the kind's
parser.

## No patch

Present on origin/main, but there is no small fix that is clearly right.

- `handle 5: ingress` sending ffff: is harmless: an ingress or clsact qdisc
  always gets the handle ffff: in the kernel (qdisc_create(), sch_api.c:1355).
  Rejecting another handle would break lines that work today.
- `qdisc add ingress dev d0` failing with `What is "dev"?` is the same rule
  as every kind: the kind word ends the generic options
  (`qdisc add pfifo dev d0` fails the same way).

Direction, if wanted: either document that the kind comes last, or make the
two arms `continue` the loop and reject a later kind word. That is a parsing
change and needs the maintainers' view.

## Status (2026-11-27, origin/main 35033e47)

- [x] Stock (`unshare -rn`, dummy d0): `tc qdisc add dev d0 handle 5: ingress`
      rc 0, shows `qdisc ingress ffff:`; `tc qdisc add ingress dev d0` prints
      `What is "dev"?`, rc 1.
- [ ] No patch, nothing else run.

## Assessment

- Size: needs discussion
- Repro: command
- Output change: none
- Related: W1, W3 (same loop)

Unsent.
