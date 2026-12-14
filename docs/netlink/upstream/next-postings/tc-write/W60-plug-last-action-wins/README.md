# W60: plug `limit 100 block` sends BUFFER and the limit is ignored

Write-up: [iproute2-tc-write.md](../../../iproute2-tc-write.md), W60.

## The bug

tc/q_plug.c:32-48: every keyword sets `opt.action`, `limit` included
(TCQ_PLUG_LIMIT), so the last one wins. `limit 100 block` sends action
TCQ_PLUG_BUFFER (0) with limit 100 in the struct; the kernel's plug_change
ignores `limit` for BUFFER, so the limit the user typed has no effect and
no message says so. `block limit 100` sends action LIMIT and the block is
lost instead.

## No patch

The kernel takes one action per message, so tc cannot honour both words in
one request. The fix is an error for more than one action, which would
refuse commands that install today (with one word ignored). A maintainer
call, and simple once made.

Direction, if wanted: `if (ok) { fprintf(stderr, "plug: only one action per
command\n"); return -1; }` at the top of each action branch.

## Status (2026-11-28, origin/main 35033e47)

- [x] Stock (`unshare -rn`, dummy d0, strace on sendmsg), TCA_OPTIONS
      payload `action, limit`:
      - `plug limit 100 block`: `00000000 64000000` (BUFFER, 100), rc 0.
      - `plug block limit 100`: `03000000 64000000` (LIMIT, 100), rc 0.
      - `plug limit 100`: `03000000 64000000`, rc 0.
      The readback (`qdisc plug ...`) prints no options, so strace is the
      evidence.
- [ ] No patch.

## Assessment

- Size: XS, needs discussion
- Repro: command (strace to see the payload)
- Output change: none
- Related: W48 (last word wins)

Unsent.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: several keywords write one "action" field, last wins.
Search: `git grep -n -E 'opt\.action = ' -- 'tc/q_*.c'`.

| Site | Verdict | How checked |
|---|---|---|
| tc/q_plug.c:33-43 | the lead | ran stock with strace |
| other tc/q_*.c | no hits | grep |

Result: no new sites.
