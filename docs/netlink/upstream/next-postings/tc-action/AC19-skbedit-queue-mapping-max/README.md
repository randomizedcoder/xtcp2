# AC19: skbedit does not print `QUEUE_MAPPING_MAX` or the skbhash flag

Write-up: [iproute2-tc-action.md](../../../iproute2-tc-action.md), AC19.

## The bug

`print_skbedit()` prints `TCA_SKBEDIT_QUEUE_MAPPING` only. The kernel also has `TCA_SKBEDIT_QUEUE_MAPPING_MAX`
and `SKBEDIT_F_TXQ_SKBHASH`, so a hash range reads back as its low end.

## No patch

tc has no parser for it either (`grep -c hash tc/m_skbedit.c` is 0; `queue_mapping hash-type skbhash 0 3`
is `Illegal queue_mapping`). Printing it means choosing the syntax and JSON keys of a feature tc does not
have yet: a small feature patch (parser, printer, man page), not a bug fix.

## Status (2026-11-27, `origin/main` `35033e47`)

- Stock: the parser refuses `hash-type`. The readback was not reproduced (nothing here can install such an action).

## Assessment

- Size: needs discussion
- Repro: inspection only
- Output change: text and JSON (additions)
- Related: AC17.

Unsent.
