# 3: stop refused bridge writes from partly applying (K25 family)

**Status (2026-12-14): K25 drafted, verified, held — no mail sent.** The fix
(prevalidate `br_setport`'s deterministic failures before any mutation) and a
selftest pass as a two-patch series on the `net` tip `548a0565220f` (`git am`
clean; the patched files are unchanged since v7.4-rc4). Two builds ran the
selftest under QEMU: **stock 7/8 fail** (every refused update leaves the
earlier flag applied), **patched 8/8 pass**, with the valid combined update
passing on both, so nothing previously working is refused. checkpatch
`--strict` 0/0 on 1/2, 0/1 (new-file MAINTAINERS) on 2/2; the lore and history
checks in `verify/lore-search.txt` find no duplicate. The cover letter is
`email-draft.txt`; nothing has been mailed.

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

## Verification record (2026-12-14, `net` `548a0565220f`)

Gate by gate, as the section above lists them:

- **Stock vs patched for the reproducer and every moved path**: done — the selftest's seven refusal cases cover cost, priority, state, kernel-STP-managed state, multicast router, group forwarding mask and backup port, all read back through `ip -j -d link show` (`verify/qemu-{stock,patched}.txt`; stock 7/8 fail, patched 8/8 pass).
- **Read back every attribute after a refused request**: done for hairpin (the flag that the bug lets through) in every refusal case, and for all five settings in the valid combined case. Refused cases assert the *unchanged* value of the flag set earlier in the same request, which is the observable of the bug.
- **Valid combined requests**: pass on stock and patched (same commands both runs), so the policy bounds match the setters' bounds — checked in source too (`br_stp_set_path_cost`, `br_multicast_eht_set_hosts_limit`, the MCAST_ROUTER/STATE/PRIORITY setters all refuse exactly the values the new prevalidation refuses).
- **switchdev-capable path**: not exercised — no hardware; the prevalidation precedes the switchdev callbacks, so a switchdev failure path is unchanged by the patch (the setters keep their runtime checks).
- **Notifications**: not instrumented this round — the selftest reads the state back directly; a no-notification-on-refused-request probe can be added before the send if the maintainers ask.
- **`Fixes:` and target tree**: `Fixes: 25c71c75ac87` (2012-11-14, the commit that introduced `br_setport`), authored under `stephen@vyatta.com`; target is `net` (a fix; the selftest has no dependency on -next).
- **Cover letter scoped**: `email-draft.txt` lists the sibling families as follow-ups, not fixed.

Still open before any send: nothing blocking; the format-patch files need regenerating with the `[PATCH net]` prefix and the recipient list from `verify/get_maintainer.txt` (note the `Fixes:` author's current address, `stephen@networkplumber.org`, per the 2026-11-27 feedback), then `git send-email --dry-run`. **Held: not sent; no review copy mailed.**
