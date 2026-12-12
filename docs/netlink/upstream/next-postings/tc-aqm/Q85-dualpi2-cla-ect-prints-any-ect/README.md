# Q85: dualpi2 prints ECN mask `CLA_ECT` (2) as `any_ect`

Write-up: [iproute2-tc-aqm.md](../../../iproute2-tc-aqm.md), Q85.

## The bug

`get_ecn_type()` / `get_ecn_type_json()` (tc/q_dualpi2.c:53-77) map
`TC_DUALPI2_ECN_MASK_CLA_ECT` (2) to the same name as `ANY_ECT` (3). The
kernel policy accepts 1-3 (sch_dualpi2.c:788-790), so a mask of 2 can be
set over netlink, though not by tc: the parser only knows `l4s_ect` (1) and
`any_ect` (3). A crafted dump with mask 2 prints `any_ect`.

## No patch

Printing a different word is easy, but which word is a design decision:
tc has no keyword for mask 2, so any new name (`cla_ect`? JSON `cla-ect`?)
either cannot be fed back to `tc qdisc add`, or needs a new parser keyword
and man page text. That is for the dualpi2 author to choose.

Proposed direction: add `cla_ect` to the parser, the two getters and
tc-dualpi2.8 in one patch, after asking Chia-Yu Chang whether mask 2 is
meant to be user-visible at all.

## Status (2026-11-27, origin/main 35033e47)

- [x] Crafted dualpi2 message with ECN_MASK 2, `tc monitor file`, stock
      build: `limit 10000p any_ect split_gso`, rc 0.
- [ ] Not set on a live kernel (tc cannot send mask 2). No patch, no
      checkpatch.

## Assessment

- Size: needs discussion
- Repro: crafted message
- Output change: text and JSON, if a new name were added
- Related: Q89 (the same getters; has a patch), Q83.

Unsent.
