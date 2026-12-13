# AC11: a flush notification of an unexpected shape makes the next message print as a flush

Write-up: [iproute2-tc-action.md](../../../iproute2-tc-action.md), AC11.

## The bug

The static `tab_flush` is set for a flush notification and cleared only in `tc_print_action_flush()`, which
runs only for a table holding order 0 and nothing at order 1. Otherwise it stays set, and the next message
with that shape is printed as a flush and its absent `TCA_FCNT` is dereferenced (AC5).

Fix: clear the flag in `print_action()` before the message type is looked at. 1 file(s), +1/-0.

Patch: `0001-tc-actions-do-not-carry-the-flush-state-to-the-next-.patch`.

## Status (2026-11-27, `origin/main` `35033e47`)

- Stock, two crafted record read with `tc monitor file` records (a flush whose table has only order 1; then RTM_NEWACTION with one entry at order 0): SIGSEGV, rc 139; ASan: SEGV at m_action.c:486.
- Patched (plain and ASan): the second message prints as an action (`action order 0: mirred`), rc 0. A well-formed flush record still prints `Flushed table  gact (4 entries)`.
- Not run: a live flush (EPERM in a user namespace).
- checkpatch: clean. No `Fixes:`: 2004 import.

## Assessment

- Size: XS obvious
- Repro: crafted message
- Output change: none
- Related: AC5 (independent; either alone stops this crash; the two apply together). Conflicts textually with AC3 and AC4 (adjacent lines in `print_action`).

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: a static flag set while printing one message and read while printing the next.

Search: `git grep -nE '^static (bool|int|unsigned|__u32|__u16|char \*?|const char \*)\s*[a-z_0-9]+( = [^;{]+)?;' origin/main -- tc bridge ip/ipmonitor.c ip/ipnexthop.c ip/iproute.c ip/ipaddress.c ip/ipneigh.c ip/xfrm_monitor.c`; `git grep -nE '^\s+static (bool|int|unsigned int|__u32|__u8|__u16) [a-z_0-9]+' origin/main -- '*.c'`.

| Site | Verdict | How checked |
|---|---|---|
| tc/m_action.c:31 `tab_flush` | this patch | ran (crafted) |
| tc/tc_filter.c:239-245, tc_qdisc.c:208-210, tc_class.c:152-154 `filter_*` | different semantics: the command's own filter, set once per command | by reading |
| bridge/vlan.c:22 `vlan_rtm_cur_ifidx` | different semantics: groups the lines of one dump on purpose | by reading |
| `hz`, `initialized`, `icache`, `notfirst`, `prefix_banner` (12 sites) | different semantics: caches and settings | by reading |
| ip/iplink_netkit.c:51 `static bool seen_mode, seen_peer` (and `data`) in the parser | related bug, another tool and a parser, not a printer: the second netkit line of an `ip -batch` file fails | ran: `ip -force -batch` with two `link add ... type netkit mode l3` lines -> `Error: duplicate "mode": "l3" is the second value.` |

Result: none for printers. Follow-up: ip/iplink_netkit.c:51.

Unsent.
