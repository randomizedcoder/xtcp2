# AC3: a message with no action table still prints `total acts N`

Write-up: [iproute2-tc-action.md](../../../iproute2-tc-action.md), AC3.

## The bug

`print_action()` prints the count before it checks `tb[TCA_ACT_TAB]`, so a message with no table prints
`total acts N` and then `print_action: NULL kind`. The kernel always sends the table.

Fix: move the check above the print. 1 file(s), +6/-5.

Patch: `0001-tc-actions-do-not-print-the-count-of-a-message-with-.patch`.

## Status (2026-11-27, `origin/main` `35033e47`)

- Stock, crafted record read with `tc monitor file` (RTM_NEWACTION, TCA_ROOT_COUNT 5, no TCA_ACT_TAB): `print_action: NULL kind` and `total acts 5`, rc 0.
- Patched: `print_action: NULL kind` only, rc 0.
- Regression: flush and one-action records print as before; `actions ls` of 13 kinds in text, `-j`, `-o`, `-br`, `-s -d` and `filter show` are byte-identical to stock.
- checkpatch: clean. No `Fixes:`: the order predates the 2018 JSON conversion that blame points at.

## Assessment

- Size: XS obvious
- Repro: crafted message
- Output change: text (only for a message the kernel does not send)
- Related: AC1, AC2 (same block; AC2 has no patch). Conflicts textually with AC11 (adjacent lines); applies together with AC4.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: a printer writes output before checking that the message has its mandatory attribute.

Search: `git grep -n 'NULL kind\|NULL Action' origin/main -- '*.c'`, then the order of the check and the first print in each of the six functions it finds.

| Site | Verdict | How checked |
|---|---|---|
| tc/tc_qdisc.c:243 `print_qdisc` | already guarded (check, then `open_json_object`) | by reading |
| tc/tc_class.c:328 `print_class` | already guarded | by reading |
| tc/tc_filter.c:277 `print_filter` (also chains) | already guarded | by reading |
| tc/m_action.c:376, 477 (`tc_print_one_action`, `tc_print_action_flush`) | different semantics: the order line is printed by the caller on purpose | by reading |

Result: none. Only the tc message printers were looked at; the pattern has no greppable shape in `ip/` and `bridge/`, which were not swept.

Unsent.
