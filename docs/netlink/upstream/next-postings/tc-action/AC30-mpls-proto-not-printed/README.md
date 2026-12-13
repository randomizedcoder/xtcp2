# AC30: mpls prints PROTO only for pop, push and mac_push

Write-up: [iproute2-tc-action.md](../../../iproute2-tc-action.md), AC30.

## The bug

The kernel always sends `TCA_MPLS_PROTO`; `print_mpls()` shows it only for the three actions that use it.

## No patch

Arguably correct: for modify and dec_ttl tc's parser refuses a protocol (`only valid for push, mac_push
and pop`), so printing it would show a value the user never gave and could not give back. Whether a dump
should show everything the kernel sent is a policy question. Recorded only.

## Status (2026-11-27, `origin/main` `35033e47`)

- Stock: `mpls  pop protocol ip pipe`, `mpls  dec_ttl pipe`, `mpls  modify label 200 pipe`.

## Assessment

- Size: needs discussion
- Repro: command
- Output change: text and JSON, if ever changed
- Related: AC20, AC35.

Unsent.
