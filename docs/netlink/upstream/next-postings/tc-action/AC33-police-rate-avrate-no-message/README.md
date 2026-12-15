New draft on iproute2-next: [series 15](../../series-15-tc-action-errors/) (2026-12-11).

# AC33: police with `rate` and `avrate` fails with no reason given

Write-up: [iproute2-tc-action.md](../../../iproute2-tc-action.md), AC33.

## The bug

`act_parse_police()` returns -1 for `rate` together with `avrate` and prints nothing; the checks beside it
all print a line. tc says only `bad action parsing`.

Fix: print `'rate' and 'avrate' are not allowed in same action.` (the wording of the pps check below it). 1 file(s), +3/-1. `Fixes:` 45c68379112a (2016).

Patch: `0001-tc-police-say-why-rate-with-avrate-is-refused.patch`.

## Status (2026-11-27, `origin/main` `35033e47`)

- Stock: `tc actions add action police rate 1mbit burst 10k avrate 1mbit` -> `bad action parsing` / `parse_action: bad value (7:police)!` / `Illegal "action"`, rc 255 (rc 1 through `tc filter add`).
- Patched: the new line first, then the same three, same rc. `police rate 1mbit burst 10k` still installs.
- The message's example was run as written. checkpatch: clean.

## Assessment

- Size: XS obvious
- Repro: command
- Output change: text (one stderr line more)
- Related: AC14, AC16. The write-up says "tc can't build it": correct, the refusal is deliberate (the man page lists `rate` and `avrate` as separate forms); only the silence is fixed.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: an action parser rejects its input with `return -1` and no message of its own.

Search: a script over `tc/m_*.c` for a brace-less `if (...)` followed by `return -1;` or `goto bad_val;` (69 lines); the police, mirred and nat ones were run on the stock build.

| Site | Verdict | How checked |
|---|---|---|
| tc/m_police.c:168 | this patch | ran |
| tc/m_police.c:165 `if (!ok)`, m_mirred.c:211 | already guarded: `Command line is not complete` comes first | ran: `action police`, `action mirred`, `action mirred egress` |
| tc/m_nat.c:50, 55, 63 | already guarded: the caller prints `Illegal nat construct` and the usage | ran |
| tc/m_ct.c:87-179, m_pedit.c:287-577, m_tunnel_key.c:75-307, m_mpls.c:100-116 | helpers whose callers print the message | by reading (ran the ct nat range and a pedit name) |
| the remaining lines (argc checks, kind-name checks, m_ematch.c) | cannot tell: not run one by one | - |

Result: none found. The bare `return -1` is tree-wide (69 lines in tc/m_*.c alone), nearly always under a caller that prints.

Unsent.
