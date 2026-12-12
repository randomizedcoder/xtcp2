# MO9: an action flush event reads `Flushed table  gact (1 entries)`

Write-up: [iproute2-tc-monitor.md](../../../iproute2-tc-monitor.md), MO9.

## The bug

MO9 lists four things about action events. Three are other findings seen
through the monitor and are not drafted here:

- `total acts 0` before every event: AC2/AC3 in
  [iproute2-tc-action.md](../../../iproute2-tc-action.md) (events, like a
  get's reply, carry no TCA_ROOT_COUNT);
- the event words are `fprintf`: AC4 (`../../tc-action/AC04-...`);
- TCA_FCNT read unchecked: AC5 (`../../tc-action/AC05-...`).

Monitor-specific and drafted: `print_action()` prints `Flushed table ` and
`tc_print_action_flush()` starts with a space too, so the line has two.

Fix: drop the leading space of the flush format. +1/-1.
`Fixes: 288abf513f5d` (2014).

## Status (2026-11-27, origin/main 35033e47)

Patch: `0001-tc-actions-drop-the-second-space-in-the-flush-line.patch`.

- [x] The message's example (a crafted 48-byte RTM_DELACTION flush record,
      three printf lines), run as written. Stock: `Flushed table  gact
      (1 entries)`, rc 0. Patched (plain, ASan): one space, rc 0.
- [x] checkpatch: clean.
- [ ] Not run: a live flush event or `tc -echo actions flush` (the test
      namespace may not create actions: EPERM). `1 entries` is left as is.

## Assessment

- Size: XS obvious
- Repro: crafted message (the kernel sends the same shape; not run live)
- Output change: text
- Related: AC5's patch adds lines just above this one (context may need a
  3-way merge); AC4 changes the `Flushed table ` call; AC2/AC3; MO15.

Unsent.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: an event word ending in a space followed by a callee whose format starts with a space.
Search: `git grep -nE '"(Flushed|Deleted|Added|Replaced|deleted|added|replaced)[^"]* "' origin/main -- ':!include/uapi'`
and `git grep -nE 'f?printf\((f|fp|stderr|stdout), " %s \(' origin/main`; then read what follows each word.

| Site | Verdict | How checked |
|---|---|---|
| tc/m_action.c:571, 578, 580 ("Deleted action ", "Added action ", "Replaced action ") | different: followed by a newline, so a trailing space, not a double one (AC4 changes these words) | by reading |
| ip/xfrm_monitor.c:105, 132 ("Flushed state ", "Flushed policy ") | already right (next word has no leading space) | by reading |
| tc_qdisc.c, tc_filter.c, tc_class.c, bridge and ip "deleted " words | already right | by reading |

Result: none.
