# W19: tbf says `"limit" and "/latency"`

Write-up: [iproute2-tc-write.md](../../../iproute2-tc-write.md), W19.

## The bug

tc/q_tbf.c:69: a stray slash in the message for `latency` given after `limit`.
The message for the other order (line 55) is right.

Fix: drop the slash. The line was 116 columns, so the string moves to its own
line to keep checkpatch quiet. +2/-1. `Fixes: 3bed7bb7e738` (2013).

## Status (2026-11-27, origin/main 35033e47)

Patch: `0001-tc-tbf-drop-a-stray-slash-from-an-error-message.patch`.

- [x] Stock (`unshare -rn`, lo):
      `tc qdisc add dev lo root tbf rate 1mbit burst 10k limit 10k latency 1ms`
      prints `tbf: specifying both "limit" and "/latency" is not allowed`, rc 1.
- [x] Patched: `... "limit" and "latency" is not allowed`, rc 1. Same under
      ASan/UBSan.
- [x] Regression: the other order prints its message unchanged.
- [x] checkpatch: clean (it warned about the 115-column line before the wrap).

## Assessment

- Size: XS obvious
- Repro: command
- Output change: text (error message)
- Related: none

Unsent.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: stray punctuation inside a quoted option name in an error message.
Search: `git grep -n -E '\\"/[a-z]|[a-z]/\\" |\\"[a-z_]+\\"/\\"|\\" and \\"|specifying both|[Bb]oth \\"' origin/main -- '*.c'`
(13 hits) and `git grep -n -E '\\"[/.,;:\\ ][a-zA-Z_]+\\"|\\"[a-zA-Z_]+[/,;: ]\\"' origin/main -- '*.c'` (2 hits).

| Site | Verdict | How checked |
|---|---|---|
| tc/q_tbf.c:69 | this patch | ran |
| tc/q_tbf.c:55, tc/tc_filter.c:90/99/419/428, ip/iplink.c:1387, ip/ipxfrm.c:1177/1389/1400/1488 | already right | by reading |
| ip/iprule.c:817, :1107 (`"iif"/"dev" not a valid ifname`) | different semantics (two aliases, slash intended) | by reading |
| ip/iplink_ipoib.c:36 (`must be "datagram"or "connected"`: missing space) | different typo, other tool | by reading |

Result: none. Follow-up: ip/iplink_ipoib.c:36, a missing space in the `mode` error.
