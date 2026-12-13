# 3: stop refused bridge writes from partly applying (K25 family)

**Status:** plan only; no patch and no mail sent.

Source report: [kernel-bridge-setport-partial-apply.md](../../../kernel-bridge-setport-partial-apply.md).

## First reviewable fix: K25

Start with `br_setport()`, where port flags are committed before later cost, priority, state, multicast-router or
backup-port validation can fail. The initial regression is:

```
bridge link set dev d1 hairpin on cost 70000
```

The request must fail and `hairpin` must remain off. Extend the test across each later attribute that has a pure
precondition, plus successful combined updates, so moving validation does not reject valid operations.

The implementation plan is:

1. Separate side-effect-free validation from mutation for the attributes in one `br_setport()` request.
2. Validate all attributes whose errors can be known up front before switchdev callbacks or flag mutation.
3. Apply the validated values in the existing order unless changing the order is required and justified.
4. Return an attribute-specific extack where the current helper returns only a bare errno.

Do not promise impossible atomicity: a driver callback or asynchronous hardware operation may still fail after a
preflight check. The patch message must state exactly which refusal paths can no longer leave software state
changed.

## Siblings are follow-ups, not one series

The report groups several transaction shapes, each needing a different design:

- K31/K34/K36/K40/K42: bridge VLAN option and global-option walks need a preflight pass or an explicit rollback
  model across a range.
- K47: VXLAN VNI add/delete ranges need preflight or rollback while respecting per-VNI notifications. K45/K52
  validation belongs to workstream 1 and does not make these ranges atomic.
- K54/K61: master-then-self calls cross independent handlers; changing their ordering or refusing combined
  requests has UAPI compatibility consequences.
- K55: the vid-0 FDB copy loop needs preflight or rollback across VLAN copies.

After K25 review, inventory which helpers are pure, which can sleep or invoke drivers, and what notifications are
already emitted. Draft one follow-up per transaction boundary. Use RFCs for any design that changes combined
master/self semantics or observable notification order.

## Test and posting gates

- Stock-versus-patched namespace test for the K25 reproducer and every moved validation path.
- Read back every attribute after a refused request; checking only the exit status is insufficient.
- Exercise valid combined requests and a switchdev-capable path if one is available.
- Check notifications so a failed request emits no notification for state that did not change.
- Determine the exact `Fixes:` history and target tree from a refreshed kernel checkout.
- Keep the cover letter scoped to K25; list the sibling families as known follow-up work, not fixed bugs.

## Deliverables

- `patches/0001-...patch`: K25 validation-before-mutation fix.
- `patches/0002-...patch`: focused regression test, if separate.
- `email-draft.txt`: concise K25 cover letter, finalized only after the code and tests exist.
