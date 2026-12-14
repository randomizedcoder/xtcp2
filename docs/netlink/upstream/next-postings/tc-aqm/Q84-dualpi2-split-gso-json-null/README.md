# Q84: dualpi2 split_gso is `"split-gso": null` when on and absent when off

Write-up: [iproute2-tc-aqm.md](../../../iproute2-tc-aqm.md), Q84.

## The bug

`dualpi2_print_opt()` (tc/q_dualpi2.c:484-486): text prints `split_gso` or
`no_split_gso`; JSON prints `"split-gso":null` when on (`print_null`) and
no key when off. Confirmed live: `dualpi2` gives `..."ecn-mask":"l4s-ect",
"split-gso":null}`, `dualpi2 no_split_gso` gives no key.

## No patch

A null-valued key as a presence flag is an existing iproute2 idiom
(`print_null` is used for flags elsewhere), so this is consistent in its
own way; cake prints the same setting as `"split_gso":true/false`. Moving
to a bool changes the JSON type, and the key name is part of Q83.

Proposed direction: fold into the Q83 discussion; if the keys are renamed,
make it `print_bool(PRINT_JSON, "split_gso", NULL, split_gso)` like cake
(a one-line change: replace the `if (split_gso) print_null(...)`).

## Status (2026-11-27, origin/main 35033e47)

- [x] Live `tc -j qdisc show` of `dualpi2` and `dualpi2 no_split_gso`
      (stock build) match the description.
- [ ] Nothing else run; no patch, no checkpatch.

## Assessment

- Size: needs discussion
- Repro: command
- Output change: JSON (scripts could notice), if anything were changed
- Related: Q83 (key names), same function as Q85/Q89.

Unsent.
