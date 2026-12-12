# FL3: `classid 1:ffe0` reads back as `hw_tc 0`

Write-up: [iproute2-tc-flower.md](../../../iproute2-tc-flower.md), FL3.

## The bug

`flower_print_opt()` prints TCA_FLOWER_CLASSID as `hw_tc N` whenever its minor
is in ffe0..ffef, whatever the major. `hw_tc N` is stored as
`TC_H_MAKE(TC_H_MAJ(parent), ffe0 + N)`, so on the wire it is only a classid.

## Status (2026-11-27, `origin/main` `35033e47`)

- [x] Stock (`unshare -rn`, `dev lo`, clsact ingress): `classid 1:ffe0`,
      `classid ffff:ffe0` and `hw_tc 0` all show `hw_tc 0` (text and
      `"hw_tc":0`), rc 0.
- [x] By inspection: the kernel's `tc_classid_to_hwtc()` also uses only the
      minor, so a driver treats `1:ffe0` as traffic class 0 too.

## No patch

No small, safe fix; it needs a design decision. The printer cannot tell the
two apart: `print_fopt()` gets no `tcmsg`, so it cannot compare the major with
the filter's parent, and `classid ffff:ffe0` on ingress is bit-for-bit
`hw_tc 0`. Possible directions: (a) pass the parent to the printers and print
`hw_tc` only when the major matches it (touches every filter kind's
`print_fopt`); (b) print `classid` always and `hw_tc` as well when the minor is
in range (adds a field to existing output); (c) reject `classid X:ffeN` at
parse time. Since the kernel reads it as a traffic class anyway, (b) or
leaving it and documenting the range in the man page look safest.

## Assessment

- Size: needs discussion.
- Repro: command.
- Output change: text and JSON, whichever direction is taken.
- Related: none.

Unsent.
