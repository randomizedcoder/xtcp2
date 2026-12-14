# Posting 2b: seg6local accepts lblen and nflen only in that order

Follow-up to [posting 2](../2-lwtunnel-next-csid/), suggested by Frank
Dressler in his review of it (2026-11-24). Not a summary.md finding of ours.

## The bug

`seg6local_parse_flavors()` checks for `lblen`, then `nflen`, once each. The
man page (`ATTRIBUTES := { KEY VALUE } [ ATTRIBUTES ]`, `KEY := { lblen |
nflen }`) allows either order, but `flavors next-csid nflen 16 lblen 32` fails
with `either "to" is duplicate, or "lblen" is garbage`.

Fix: parse both in a `while (NEXT_ARG_OK())` loop, +22/-19.
`Fixes: 04a6b456bf74`, `Suggested-by: Frank Dressler`,
`Assisted-by: Claude:claude-fable-5-2`.

## Status (2026-11-24, `origin/main` `6bee11c2`)

Patch: `0001-seg6local-accept-lblen-and-nflen-in-either-order.patch`. **Applies
on top of posting 2**, not on `origin/main`.

- [x] 15-case matrix (`unshare -rn`, dev lo; stock, posting 2, posting 2 + 2b).
      2b accepts `nflen 8 lblen 48` (route shows `lblen 48 nflen 8`) and
      `nflen 16 lblen 32 metric 5`. Still rejected: duplicates (now reported as
      `"lblen" is duplicate`), a missing value, `lblen x`, `nflen 300`. No
      option, one option, and a following `metric 5` behave as with posting 2.
- [x] checkpatch: the usual noise (`Assisted-by`; unknown Fixes id outside the tree) plus one
      "line length of 101" warning. The `nflen` error string is kept on one
      line so it stays greppable.
- [x] **Sent 2026-11-24** as a new thread: To netdev, Cc Stephen, David, Paolo
      Lungaroni, Frank Dressler. A note under `---` says it applies on top of
      posting 2. If reviewers ask for a single patch, squash 2 and 2b into a v2.

**2026-11-27:** Hangbin Liu replied on the list ([text](review-2026-11-27-hangbin.txt)):
no need for the `Assisted-by` tag; "Stephen may handle the order"; a patch that
depends on an unapplied one should be posted together with it as a series. No
reply needed. If a resend is asked for: one two-patch series (posting 2, then
this), without the tag.

## Sibling check (2026-11-28, origin/main 35033e47)

Pattern: optional keywords checked once each in a fixed sequence, so only one order is accepted.
Search: `git grep -n -A4 'NEXT_ARG_FWD()' origin/main -- ip tc lib`; read each run of consecutive `if (... strcmp(*argv, "x") == 0)`
blocks that is not inside a loop; ran the orders below on the stock build.

| Site | Verdict | How checked |
|---|---|---|
| ip/iproute_lwtunnel.c:1437-1455 (`lblen`, `nflen`) | SAME BUG, fixed by this posting | ran |
| tc/m_action.c:279-329 (`cookie`, `hw_stats`, `no_percpu`, `skip_sw`/`skip_hw`) | SAME BUG, other tool: `... index 5 no_percpu hw_stats immediate` is `Bad action type hw_stats`, although tc-actions(8) lists FLAGS before HWSTATSSPEC; `no_percpu cookie aa` and `skip_hw no_percpu` fail the same way | ran (stock, `tc filter add ... matchall action gact drop index 5 ...`) |
| ip/ipioam6.c:290-327 (`data` then `wide`) | different semantics: the usage text gives this order | by reading |
| lib/bpf_legacy.c:864-916 (`type`, `section`, `export`, `verbose`) | cannot tell: fixed order, and the usage text prints the same order | by reading |
| tc/m_ctinfo.c:66-110 (`dscp`, `cpmark`, `zone`) | different semantics: each is in its own `while`/`if` after the previous, usage gives the order | by reading |

Result: follow-up: tc/m_action.c:306-316 (documented order `no_percpu hw_stats` is rejected). Not in a drafted patch.
Sent posting: patch file not changed.

## Applied (2026-12-01)

On `origin/main` as `e7a9ce92` (patchwork-bot mail 2026-12-01; checked against `d7e038f9` on 2026-12-02). Done.
