# Next three priority workstreams

**Status (2026-12-08): execution in progress. Nothing has been sent.**

This directory stages the first three entries in the P0 kernel/destructive-state queue in
[summary.md](../../summary.md). The order is based on operational damage and on whether the first reviewable fix
can be kept narrow.

| Order | Workstream | First deliverable | Why it is here |
|---|---|---|---|
| 1 | [VXLAN VNI bounds](1-vxlan-vni-bounds/) (K45/K52) | **closed: fixed independently** by net-next `4d00df6019f8` | The upstream patch bounds both endpoints and makes the loop counter `u32`. |
| 2 | [FDB flush safety](2-fdb-flush-safety/) (B115-B117/K60) | **iproute2 series ready locally; K60 closed** | Three selector-loss fixes pass the namespace matrix; kernel history confirms filterless flush semantics are intentional. |
| 3 | [Bridge partial apply](3-bridge-partial-apply/) (K25 family) | **K25 reworked for net-next, verified, held** (2026-12-16: 2-patch series on net-next `0439aad66eaa`, selftest 9/10 fail stock → 10/10 pass patched; the 12-08 draft is withdrawn) | A refused request can already have changed bridge state. The sibling paths need separate designs. |

The second row no longer has a kernel submission. B115-B117 form one iproute2 series; the K60 draft is retained
only as a do-not-send record of the rejected semantics change.

## Execution order

1. Refresh a clean Linux `net`/`net-next` worktree and the iproute2 `main` worktree. Recheck that each finding is
   still present before editing. Record the exact base commits in the workstream README.
2. K45/K52 is complete upstream; do not duplicate `4d00df6019f8`.
3. B115-B117 is implemented and locally validated. K60 is closed after the compatibility/history review.
4. Finish and test the narrow K25 case. Do not claim that it fixes the VLAN-range, VNI-range, FDB copy-loop,
   or master-then-self siblings. Split those by transaction boundary after the K25 approach is reviewed.
5. Keep generated `format-patch` files, exact results and the final draft cover letter together. No mail is sent
   without an explicit user decision.

## Gate before any posting

- Search current upstream history and mailing-list state for an existing fix.
- Use `git blame`/history to justify every `Fixes:` tag and whether the target is `net` or `net-next`.
- Run the smallest stock-versus-patched reproducer, the relevant selftest group, a focused build, and
  `scripts/checkpatch.pl --strict`.
- Run the kernel's current `scripts/get_maintainer.pl` on the final patches; do not copy a stale recipient list
  from these notes.
- Check every subject, symptom, test result, base commit and recipient against the generated mail.
- Run `git send-email --dry-run`. Keep the emails short: effect, cause, fix, test.
- Do not add an `Assisted-by` or other LLM trailer.

## Directory contract

`patches/` holds only generated, reviewable patches or its placeholder README. `email-draft.txt` is planning text
until its placeholders have been replaced with facts from the completed patch and test run. Test logs and helper
scripts may be added beside the workstream README, but generated build trees do not belong here.
