# 3: stop refused bridge writes from partly applying (K25 family)

**Not sent. Current draft (2026-12-17, rebased 2026-12-28): one `[RFC PATCH net-next]` in [patches/](patches/), on net-next
`52ea7895c537`.** A first small step (+11/-5): the bounds of path cost, port priority and `group_fwd_mask` move into
`br_port_policy`, so a request with one of them out of range changes nothing. Error codes do not change. The
2026-12-16 two-patch series (checks hoisted in front of `br_setport()`, +139/-11, and a 156-line selftest) is in
[old-v1/](old-v1/). [send.sh](send.sh) is a dry run only.

**2026-12-29:** two changes in the notes below the `---`, no code change. They name `599d0e97610f`, a recent commit that
uses the same method in vxlan (Dave: yes), and they now say that Claude helped; before, they only said "a tool" (my
addition, for Dave to check).
`git am` clean, checkpatch 0/0/0, dry run done ([verify/2026-12-29/](verify/2026-12-29/)).

What changed from old-v1:

- Three settings instead of all of them; the notes below the `---` say that the port state, multicast router
  type, EHT hosts limit and backup port can still fail late.
- No selftest patch; the 18-row [demo](rework/demo.sh) is offered as one if wanted.
- The notes say how it was found, that it may only be a cleanup, and end with one question: would the same be
  wanted for the state, multicast router type and EHT hosts limit, where `EINVAL` would become `ERANGE`?

Rebase check on 2026-12-28 ([verify/2026-12-28/](verify/2026-12-28/)): the patch applies with `git am` on net-next
`52ea7895c537` with no change to the diff (`net/bridge/br_netlink.c` has no commit since `da33363d4e38`). Only the
base named in the notes below the `---` changed. Kernels rebuilt with KASAN and lockdep:

| Check | Stock `52ea7895c537` | Patched |
|---|---|---|
| demo, 18 rows | 12 pass | 18 pass |
| `rtnetlink.sh` bridge cases | setup and promisc cases pass; parent_id skipped (no netdevsim) | the same |
| kernel log | no warning | no warning |
| `checkpatch --strict` ([log](verify/2026-12-28/checkpatch.txt)) | - | 0 errors, 0 warnings |
| `git send-email --dry-run` ([log](verify/2026-12-28/dry-run.txt)) | - | 1 mail, no server contacted |

Not rerun on 2026-12-28: the net tree row, and the `W=1` build.

Checks on 2026-12-17, kernels built with KASAN and lockdep ([verify/v2/](verify/v2/)):

| Check | Stock | Patched |
|---|---|---|
| demo, 18 rows, net-next `da33363d4e38` | 12 pass | 18 pass |
| demo, 18 rows, net `57f37cc793dc` | 12 pass | 18 pass |
| `rtnetlink.sh` bridge cases | promisc cases pass; "bridge setup" fails (VM kernel has no VLAN support); parent_id skipped | the same |
| error text, `ip link` path | `RTNETLINK answers: Numerical result out of range` / `Invalid argument` | `Error: integer out of range.` / `Error: reserved bit set.` (errno unchanged) |
| error text, `bridge link` path | `Numerical result out of range` | the same |
| kernel log | no warning | no warning |
| build, and `W=1` on `net/bridge/` | no warning | no warning |
| `checkpatch --strict` | - | 0 errors, 0 warnings |

Not tested: sysfs and ioctl paths beyond the two `rtnetlink.sh` promisc cases (the setters keep their checks).
Not done: the lore search for a duplicate (lore refuses automated requests; it needs a browser), a run on real
hardware or a switchdev driver, and any run outside QEMU on x86-64.

The sections below are the earlier record and describe old-v1 and old-v0.

**Status (2026-12-16): K25 reworked for net-next, verified, held. No mail sent.**

**Rework attempt (2026-12-16):** three bounds in the port policy, +11/-5, demo 12 of 18 rows on stock and 18 of 18
patched: [rework/](rework/README.md). It narrows the problem for three settings and does not remove it.

The series is two patches on net-next `0439aad66eaa` in [patches/](patches/): patch 1 runs the checks of the
setters before `br_setport()` changes anything, patch 2 is the selftest.

- **Result:** stock fails 9 of 10 selftest cases, patched fails none; dmesg has no warning
  ([verify/qemu-stock.txt](verify/qemu-stock.txt), [verify/qemu-patched.txt](verify/qemu-patched.txt)).
- **Build:** no compiler warning, including `W=1` on `net/bridge/` ([verify/build-warnings.txt](verify/build-warnings.txt)).
- **checkpatch `--strict`:** clean on 1/2; the new-file MAINTAINERS note on 2/2
  ([verify/checkpatch.txt](verify/checkpatch.txt)).
- **Not tested:** a switchdev driver; `IFLA_BRPORT_MCAST_EHT_HOSTS_LIMIT` of 0 (iproute2 has no option for it).

## Why the 2026-12-08 draft was replaced

The first draft ([old-v0/](old-v0/)) must not be sent:

- `NLA_POLICY_RANGE(NLA_U32, 1, 65535)` stores its bounds in `s16`, so the maximum became -1: no upper bound,
  and a `WARN_ON_ONCE` in `nla_get_range_unsigned()` on the first cost attribute. The run booted with `quiet`
  and did not read dmesg, so this was not seen.
- The policy bounds changed three errnos from `EINVAL` to `ERANGE` (state, multicast router type, EHT hosts
  limit) without saying so.
- It was `[PATCH net]` with a `Fixes:` from 2012. rtnetlink does not promise that a failed request changes
  nothing (`do_setlink()` warns about it), so this is net-next work with no `Fixes:` tag.
- Its selftest read back only `hairpin`.

What changed in the rework: no policy change and no errno change; the state check has its own extack messages;
the selftest compares every port setting before and after and resets the flags before each case; the cover
letter names the two cases left alone (a driver refusing the flags after the MAB flush, `IFLA_AF_SPEC` failing
after `IFLA_PROTINFO`).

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

**2026-12-29:** [question 1](../../../kernel-bridge-setport-partial-apply.md#question-1-2026-12-29-the-k25-siblings) is
answered for these. K31, K54 and K61 are closed (the ack says which half was done); K36 and K42 wait for the K25
answer; K34, K40, K47 and K55 are parked. The list below is the earlier plan.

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

## Verification record (2026-12-16, net-next `0439aad66eaa`)

- **Stock vs patched:** nine refusal cases (cost above and below range, priority, unknown state, state under
  kernel STP, multicast router type, group_fwd_mask, two bad backup ports) fail on stock and pass patched; the
  valid combined request passes on both.
- **Every setting read back:** the selftest compares all of `info_slave_data` (timers left out) before and after.
- **Error text:** [verify/qemu-patched.txt](verify/qemu-patched.txt) shows the extack message for each case.
- **dmesg:** no WARNING, BUG or call trace in either run.
- **Recipients:** [verify/get_maintainer.txt](verify/get_maintainer.txt); `git send-email --dry-run` passes.
- **Not done:** a switchdev path; a notification check (a refused request sends none before or after the
  patch, by reading `br_setlink()`).

The 2026-12-14 record for the withdrawn draft is in [old-v0/verify/](old-v0/verify/).

Still open before any send: Dave's approval; check that net-next is open; rebase if `net/bridge` moved.
