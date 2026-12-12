# MO3: `Unknown message: length 00000020` is decimal, padded like the hex beside it

Write-up: [iproute2-tc-monitor.md](../../../iproute2-tc-monitor.md), MO3.

## The bug

`"Unknown message: length %08d type %08x flags %08x"`: the length is decimal
but zero-padded to eight digits, next to two hex fields, so a 20-byte message
reads `length 00000020 type 00000010`.

Fix: `%u` for the length (`nlmsg_len` is a `__u32`). +1/-1.
`Fixes: 5bec34845bba` (2006; that commit's subject is a whole paragraph, so
the tag is long; checkpatch accepts it).

## Status (2026-11-27, origin/main 35033e47)

Patch: `0001-tc-monitor-print-the-unknown-message-length-without-.patch`.

- [x] The message's example (a 20-byte RTM_NEWLINK in `unk.bin`), run as
      written. Stock: `length 00000020`, rc 0. Patched (plain, ASan):
      `length 20 type 00000010 flags 00000000`, rc 0.
- [x] checkpatch: clean.

## Assessment

- Size: XS obvious, but the choice is a matter of taste: the write-up
  suggests `%08x` was meant. `%u` keeps the number that is printed today and
  only drops the padding; `%08x` would change the value shown.
- Repro: command (a 20-byte file made with printf)
- Output change: text (stderr)
- Related: MO12 and MO10 remove most ways to reach this line from an rtmon file.

Unsent.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: a decimal message length printed with `%08d`.
Search: `git grep -nE 'Unknown message' origin/main -- ':!include/uapi'` and
`git grep -nE '%0[0-9]+d' origin/main -- ':!include/uapi'`

| Site | Verdict | How checked |
|---|---|---|
| ip/xfrm_monitor.c:314 `"Unknown message: %08d 0x%08x 0x%08x\n"` | SAME BUG, other tool (ip xfrm) | ran: stock `ip xfrm monitor file` on a 20-byte message of type 15 prints `Unknown message: 00000020 0x0000000f 0x00000000` |
| ip/ipmonitor.c:170 `len=0x%08x(%d)` | already right (hex is marked, decimal unpadded) | by reading |
| dpll/dpll.c:453 `%03d C`, misc/ss.c:1539 `%03d` | different semantics (fraction digits) | by reading |
| bridge/monitor.c | prints nothing for an unknown type | by reading |

Result: follow-up: ip/xfrm_monitor.c:314 (other tool, not widened).
