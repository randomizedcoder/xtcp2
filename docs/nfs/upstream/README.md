# The NFS findings record

Status: one finding recorded — C1, adjudicated 2026-12-19, sent to
linux-nfs on 2026-12-22. This directory is the place the [NFS analysis plan](../analysis-plan.md)
files its findings in; the conventions were written down once, before
the first one landed, instead of improvised per finding. The model is
the netlink corpus
([docs/netlink/upstream/README.md](../../netlink/upstream/README.md));
where a rule below names no NFS exception, the netlink corpus's rule is
the rule. The consolidated inventory and prioritisation is
[summary.md](summary.md); what left the repo and what happened to it on
the list goes in the [email log](email-log.md) once a thread exists.
Nothing is sent upstream until the user decides — the plan's ground
rule 5 and ground rule 6.

**Location decision (open):** this directory vs filing NFS kernel
findings as `kernel-nfs-*` rows in the netlink corpus's index. The plan
chose a separate record because the NFS findings' evidence (borrIR report
lines, fuzz crashers, capture frames) and its upstream audience
(linux-nfs@, not netdev) are both disjoint from the netlink corpus's.
Flip this cheaply now, expensively later: a finding filed here is one
line to move; the whole corpus is not.

One directory per finding, one line per finding in the index below,
and every claim cited.

## The index

| artifact | the finding | affected | fixed upstream | evidence | sent |
|---|---|---|---|---|---|
| [kernel-try-migration-fattr-leak](kernel-try-migration-fattr-leak/) | `nfs4_try_migration()` mishandles fattr cleanup on allocation failure (C1) | v7.4-rc4 pin `b6a9fa34ce41`; introduced by `c3ed222745d9` (2022), widened by `37ffe06537af` (2024) | no | the borrIR queue row fs/nfs/nfs4state.c:2168 [E0007], adjudicated 2026-12-19 | drafted 2026-12-19 as [kernel posting 1](kernel-postings/1-try-migration-fattr-leak/); verified on the C1-patched tree 2026-12-21 (2,468/11/2,457 → 2,467/10/2,457, the queue diff exactly this row); 2026-12-22 lore search found no duplicate. The [single-patch dry run](kernel-postings/1-try-migration-fattr-leak/verify/dry-run.txt) passed. **Sent 2026-12-22 15:40 PST** ([thread](https://lore.kernel.org/linux-nfs/20261222234024.3373473-1-dave.seddon.ca@gmail.com/)); no reply yet. |

Columns follow the netlink index: *affected* names the kernel version
observed live and the pin revision the code was read against; *evidence*
names the borrIR report line, the crasher row or the capture frame that
shows it; *sent* is the thread's state, with the posting folder's
number.

## Finding-family IDs

Per-family prefixes, the netlink corpus's shape (B, W, Q, K …). The three
families the plan's [trust table](../analysis-plan.md#trust-boundaries-and-attack-surfaces)
partitions into:

| prefix | family | trees |
|---|---|---|
| `C` | NFS client (`fs/nfs`, `fs/lockd` client side) | decoding server replies, mount options, idmap/DNS |
| `S` | NFS server (`fs/nfsd`, `fs/nfs_common`) | request parsing, state and cache machinery, the genl admin ops |
| `P` | transport (`net/sunrpc`) | xdr buffers, tasks and xprts, gss token parsing |

An ID is assigned when a finding is adjudicated (the plan's N3), not
when it is first noticed; a dropped lead's ID is retired, never reused.

## How a finding is written

The netlink anatomy, unchanged (the model is
[kernel-vxlan-fdb-update-existing.md](../../netlink/upstream/kernel-vxlan-fdb-update-existing.md)):

1. **Title**: `Kernel: <one-line description> (family#n)`.
2. **Status**: `recorded only. Not submitted to linux-nfs.` — or the
   thread's state, later.
3. **Found**: date, and which run found it — the borrIR report and line,
   the fuzz crasher's row, or the capture frame.
4. **Code checked**: the exact revisions — the live kernel observed, the
   pin revision (the flake's `linux-src` input, torvalds/linux v7.4-rc4
   `b6a9fa34`), and net-next/torvalds HEAD at the check date, with each
   file's newest commit named so a later reader knows how stale the
   citation is.
5. **Summary**: the behaviors, numbered, each visible to a user or a
   peer.
6. **Code**: the walkthrough, `file:line` against the checked revision.
7. **Seen live** (or **Reproduced**): the evidence table — for borrIR
   findings, the IR line and the adjudication; for fuzz findings, the
   crasher frame and the KASAN report excerpt.
8. **Fix sketch**: what a fix would look like, not a patch.
9. **Bug-class candidates**: one line each, for the future
   `bug-classes.md` — the netlink corpus's working-checklist habit.

Every kernel claim is at `file:line` against a pinned revision. A
finding already fixed upstream is still recorded: the note is how the
corpus's tolerance for it is justified.

## How a posting is sent

Same discipline as [next-postings](../../netlink/upstream/next-postings/README.md):
a folder per posting with the patches, a README (status, decisions for
the reviewers, the checks table, test rows), a `send.sh` that dry-runs by
default and contacts no server, and a `verify/` of logs. LLM use is
disclosed in the cover letter, or below the `---` line of a single patch.

- **List:** `linux-nfs@vger.kernel.org` (both families' MAINTAINERS
  entries carry it). nfsv4@lists.linux-nfs.com is the legacy v4 list; not
  used unless a reviewer asks.
- **CC, client findings:** Trond Myklebust <trondmy@kernel.org>, Anna
  Schumaker <anna@kernel.org>.
- **CC, server findings:** Chuck Lever <cel@kernel.org>, Jeff Layton
  <jlayton@kernel.org>; reviewers NeilBrown, Olga Kornievskaia, Dai Ngo,
  Tom Talpey where the file is theirs. Block/SCSI layout additionally
  Christoph Hellwig.
- **Trees to rebase on:** `git://git.kernel.org/pub/scm/linux/kernel/git/cel/linux.git`
  `nfsd-testing` (server), `git://git.linux-nfs.org/projects/trondmy/linux-nfs.git`
  (client). The netlink corpus's netdev/net trees do not apply.
- Two open postings at a time, the netlink queue's rule, counted across
  both corpora (a linux-nfs thread and a netdev thread are both reviews
  someone owes).

## When a note is owed

The netlink corpus's rule, restated for the NFS analyses:

- A borrIR review finding adjudicated true, or a fuzz crasher that
  reproduces on the fuzz kernel, obligates a note in the same task that
  adjudicates it — before any postfilter rule or FP classifier is
  changed to hide it.
- A crasher that does not reproduce is recorded as dropped, with the
  reason, in the analysis status ledger, not here.
- An input the kernel cannot produce — a mutated reply a correct server
  would never send — is still a finding if the kernel parses it, and
  the note says which trust boundary it crossed.
- Nothing here goes upstream until the user decides, exactly as the
  netlink corpus's rule; the index's "sent" column records the state.

## What gates this directory

[`test-nfs-docs`](../../../nix/checks/nfs-docs.nix), mirrored 2026-12-22
from the netlink corpus's
[`test-goip-docs`](../../../nix/checks/goip-docs.nix) once the first
finding landed: every markdown link under docs/nfs resolves (relative
path and anchor), no trailing whitespace or conflict markers, the index
lists every artifact under this directory, and every note is linked from
a reader outside it — so a row that rots fails the check instead. The
negative cases live in the same `nix/tests/test_goip_docs.py`. The
NFS corpus has no committed-blob rule (the netlink gate's monitor
blobs): its fixtures are pinned by the borrIR selftests, not by
documents.
