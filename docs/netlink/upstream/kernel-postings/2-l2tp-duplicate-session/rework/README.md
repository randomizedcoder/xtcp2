# Kernel 2 rework (2026-12-16): list walk tried, not adopted

**Not sent. Nothing here was mailed or pushed anywhere.**

Plan item 2: replace the draft fix with a walk of the tunnel's session list in `l2tp_session_register()`, as the code
did before `d18d3f0a24fc`. It works, but it is not smaller than the draft (+21/-2 against +20/-2) and it walks every
session of the tunnel where the draft walks only the sessions that share the ID. The rework stopped here (the plan's
stop rule). The demo, the before/after runs and the review findings are kept.

## What was run

[demo.sh](demo.sh) is a table: 4 rows for a second session with the same ID in one UDP tunnel, 6 control rows that
must pass on every kernel. Each row runs in a new network namespace.

| Kernel | Rows passing | Log |
|---|---|---|
| `39c469188b6d` (6.10-rc4, before the l2tp series) | 10 of 10 | [log](demo-before-series-39c469188b6d.txt) |
| `8c6245af4fc5` (the commit before `d18d3f0a24fc`, inside the series) | 7 of 10 | [log](demo-mid-series-8c6245af4fc5.txt) |
| `d18d3f0a24fc` | 6 of 10 | [log](demo-at-d18d3f0a24fc.txt) |
| net `57f37cc793dc` (stock) | 6 of 10 | [log](demo-stock.txt) |
| net + draft fix (+20/-2, collision list) | 10 of 10 | [log](demo-draft-fix.txt) |
| net + list walk (+21/-2, [diff](list-walk-wip.diff)) | 10 of 10 | [log](demo-list-walk.txt) |

A surprise worth keeping: on `8c6245af4fc5` the duplicate is refused, but session delete fails and a warning is
printed (`l2tp_core.c:1307`). That is a state inside the series, repaired by its last commit, and not our subject.
It means "the commit before" is not a clean before; the kernel before the series is.

`d18d3f0a24fc` is the commit that removed the per-tunnel walk; its message does not mention the check.

## Independent review of the list walk (a reviewer given the patch and the tree, not our conclusion)

| Finding | Answer |
|---|---|
| The walk covers every session of the tunnel under two spinlocks. The sessions sharing an ID are already on the collision list | Accepted. This is what the draft fix does |
| The result is functional only: the newer session hides the older one for receive, get, modify and delete; the older device sends but never receives. No leak or use after free found | Accepted. The mail must not claim more |
| Not the old behaviour exactly: only L2TPv3 over UDP, and deleted sessions are skipped (delete became a work item in v6.12) | True for both fixes. Must be said in the message |
| After a delete, an immediate add of the same ID works for UDP but can still be refused for L2TPv2 and IP encapsulation until the work runs | Existing behaviour, not changed. Mention it |
| An unprivileged user may reach it by racing two `pppol2tp` connects | Not tested. Do not claim it; ask |
| No MAINTAINERS entry for `l2tp_core.c`; James Chapman is listed for PPP over L2TP | Cc as in the draft |
| lore could not be read (HTTP 403) | Open: the duplicate search is not done |

## Result

- Keep the draft fix. The list walk is not smaller and is slower for a tunnel with many sessions.
- Take the demo and the three before/after logs into the draft; reword the message to the smaller claims above.
  Those rewrites are not done yet.
