# MO16: `monitor file` on a missing file ends a `-force` batch

Write-up: [iproute2-tc-monitor.md](../../../iproute2-tc-monitor.md), MO16.

## The bug

`do_tcmonitor()` calls `exit(-1)` when `fopen()` fails, but returns -1 for a
file it cannot parse. In `tc -force -batch` the second prints
`Command failed` and the batch goes on; the first stops the process.

Fix: `return -1` for the failed `fopen()`. +1/-1. `Fixes: 5bec34845bba`
(2006; that commit's subject is a whole paragraph, hence the long tag).

## Status (2026-11-27, origin/main 35033e47)

Patch: `0001-tc-monitor-return-on-a-missing-file-so-a-force-batch.patch`.

- [x] The message's example, run as written. Stock: `Cannot fopen: No such
      file or directory`, rc 255, the `qdisc show` line never runs. Patched
      (plain, ASan): the same error, `Command failed -:1`, then
      `qdisc noqueue 0: root refcnt 2`, rc 1.
- [x] Without `-force`: stock rc 255, patched `Command failed`, rc 1 (the
      batch's usual failure code).
- [x] Outside a batch: `tc monitor file /nonexistent` is rc 255 before and
      after.
- [x] checkpatch: clean.
- [ ] Not changed: usage and an unknown word still `exit(-1)` (MO14), and
      live mode still exits; a live monitor in a batch never returns anyway.

## Assessment

- Size: XS obvious
- Repro: command
- Output change: batch only: rc 255 becomes 1, plus the `Command failed` line
- Related: MO14

Unsent.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: `exit()` after a failed `fopen()` of a monitor file, which ends a `-force` batch.
Search: `git grep -nE 'Cannot fopen|fopen\(' origin/main -- ':!include/uapi'` and
`git grep -nE '\bexit\(' origin/main -- 'tc/*.c' 'ip/*.c' 'bridge/*.c'` (counts).

| Site | Verdict | How checked |
|---|---|---|
| ip/ipmonitor.c:319 | SAME BUG, other tool (ip) | ran: stock `printf 'monitor file /nonexistent\nlink show dev lo\n' \| ip -force -batch -` stops with rc 255; a failing `link show dev nosuch` in the same place lets the batch go on (rc 1) |
| ip/xfrm_monitor.c:391 | SAME BUG, other tool (ip xfrm) | ran: same with `xfrm monitor file /nonexistent`, rc 255 |
| bridge/monitor.c:139 | SAME BUG, other tool (bridge) | ran (origin/main build): `bridge -force -batch -` stops, rc 255 |
| ip/rtmon.c:154 | different semantics: its own `main()`, no batch | by reading |
| lib/bpf_legacy.c:242 | already returns an error | by reading |
| `exit()` in batchable commands in general: 26 in tc/*.c, 314 in ip/*.c, 42 in bridge/*.c (usage, unknown word, `invarg()`, `NEXT_ARG()`) | tree-wide: separate cleanup (MO14 says the same) | counted |

Result: follow-up: ip/ipmonitor.c:319, ip/xfrm_monitor.c:391,
bridge/monitor.c:139 (other tools, not widened); tree-wide (382 `exit()`
calls in tc, ip and bridge) for the general case.
