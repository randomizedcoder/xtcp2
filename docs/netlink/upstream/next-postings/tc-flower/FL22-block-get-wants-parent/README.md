# FL22: `tc filter get block N ...` fails with "Must specify filter parent"

**Superseded 2026-12-11:** rebased onto iproute2-next `4ee530ba` with a short message and a test in [series 16](../../series-16-tc-filter-block-get-pfcp/). The patch file here is the old one.

Write-up: [iproute2-tc-flower.md](../../../iproute2-tc-flower.md), FL22.

## The bug

`tc_filter_get()` requires `tcm_parent` even for a block. The usage text for
a block get has no parent, add/del/show on a block need none, and
`tcm_block_index` is an alias of `tcm_parent`, so the parent given to pass the
check is overwritten by the block index a few lines later.

Fix: skip the check when `block_index` is set. +1/-1.
`Fixes: 0c7cef9669a8` (2018).

## Status (2026-11-27, `origin/main` `35033e47`)

Patch: `0001-tc-filter-do-not-ask-for-a-parent-in-get-on-a-block.patch`.

- [x] Stock (`unshare -rn`, `dev lo`, `ingress_block 20 clsact`, cls_flower
      loaded): the message's three commands as written:
      `Must specify filter parent`, rc 255. With `parent 1:` it works, rc 0.
- [x] Patched (plain and ASan): prints the filter, rc 0. A missing handle on
      the block now reaches the kernel: `Error: Specified filter handle not
      found.`, rc 2.
- [x] Unchanged: `get dev lo` with no parent is still `Must specify filter
      parent`, rc 255; `get block 20 parent 1:`, `show block 20` and
      `del block 20` as before.
- [x] checkpatch: clean. No compiler warnings.

## Assessment

- Size: XS obvious.
- Repro: command.
- Output change: none (a refused command now works).
- Related: FL21 (same function, no patch); postings 19 and 20 touch
  tc_filter.c / the handle parsers but not this line.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: a "must specify" check on the request that does not allow for a block.
Search: `git grep -n -E 'block_index|tcm_parent == TC_H_UNSPEC|Must specify|TCM_IFINDEX_MAGIC_BLOCK' origin/main -- tc/tc_filter.c tc/tc_qdisc.c tc/tc_class.c tc/tc_util.h`.

| Site | Verdict | How checked |
|---|---|---|
| tc/tc_filter.c:527 via `tc filter get block` | SAME BUG: this patch | ran |
| tc/tc_filter.c:527 via `tc chain get block 20 chain 5` (same line, `RTM_GETCHAIN`) | SAME BUG, same line: already fixed by this patch; now named in the message | ran: stock `Must specify filter parent` rc 255; patched prints `chain chain 5`, rc 0; an absent chain gives the kernel's `Cannot find specified filter chain`, rc 2 |
| tc/tc_filter.c:198, 546, 712 (modify, get, list: dev or block) | already guarded | by reading; add/del/show on a block ran |
| tc/tc_filter.c:512, 517, 536, 560 (protocol, priority, type, handle) | different semantics (needed on a block too) | by reading |
| tc/tc_qdisc.c:470-531 (`tc_qdisc_block_exists`), tc/tc_class.c (no hit) | different semantics (a lookup; no request check) | by reading |

Result: none new; the commit message now also names `tc chain get block` (code unchanged, +1/-1). `get dev lo` with no
parent is still refused for both filter and chain (ran).

Unsent.
