# Kernel posting 1: the uninitialized free and fattr leak in nfs4_try_migration() (C1)

Write-up: [the C1 finding record](../../kernel-try-migration-fattr-leak/). The first NFS-corpus kernel posting.

**Status (2026-12-19): drafted and machine-verified. Not sent, no review copy mailed.**
The user decides when a slot opens (the two-open-postings rule counts across
both corpora; the netlink queue currently holds threads too).

`[PATCH 0/1] NFSv4: fix an uninitialized free and a fattr leak in
nfs4_try_migration()`, base the pin (torvalds v7.4-rc4 `b6a9fa34ce41`).
To linux-nfs, Cc Trond Myklebust, Anna Schumaker, Benjamin Coddington
(the MAINTAINERS "NFS, SUNRPC, AND LOCKD CLIENTS" entry plus the author
of both defect-introducing commits).

| Patch | Finding | Change |
|---|---|---|
| 1/1 `NFSv4: Fix an uninitialized free and a fattr leak in nfs4_try_migration()` | [C1](../../kernel-try-migration-fattr-leak/) | `kfree(locations->fattr)` → `kfree(fattr)` at the `out:` label; +1/-2 in `fs/nfs/nfs4state.c` |

## Decisions for Dave

- **Two `Fixes:` tags**, one per defect: the uninitialized free came in with
  `c3ed222745d9` (2022, which added the `out:` kfree while the store stayed
  behind the check), the leak of a successful fattr with `37ffe06537af`
  (2024, which moved the allocation above the check). The cover letter offers
  to drop the second if one is preferred; if only one is kept, the older
  (the free) is the one `Cc: stable` should ride on.
- **`Cc: stable@vger.kernel.org`** is in the commit body (the free is memory
  corruption, and both commits are deep in stable ranges). It is not in the
  mail's Cc header; the stable team picks the tag up.
- **The minimal fix over restructuring**: the alternatives (kzalloc_obj, or
  storing before the check) cover the same paths with more lines; the cover
  letter names them as an option for the reviewers.
- **No test patch**: no NFS selftest covers `nfs4_try_migration()` that we
  could find; writing one means fault-injecting the page allocator under a
  migration trigger, which is the fuzz VM's job (the plan's N4/N5), not a
  selftest. The cover letter says so.
- **A live reproduction is deliberately absent**: the wild free needs an
  allocation failure at the right moment. The cover letter states this
  plainly, the corpus's discipline: what is not reproduced is not claimed.

## Checks (2026-12-19)

| Check | Result |
|---|---|
| `git apply --check` on the pin `b6a9fa34` | clean |
| `git am` on a fresh `b6a9fa34` worktree | the tree the verification below ran on (`4b79d66c6dad`) |
| `checkpatch.pl --no-tree --strict` (the pin's own) | 0 errors, 0 warnings ([log](verify/checkpatch.txt)) |
| The NFS trees compile, patched | yes — the LLVM=1 allmodconfig build of the five trees ran to completion with the patch applied |
| The borrIR scan on the patched tree | 170/170, `failed=0`, **the C1 row is gone**: review 11 → 10, findings 2,468 → 2,467, and the diff of the two queues is exactly the one row ([the diff](verify/review-diff.txt), [stock](verify/review-stock.txt) vs [patched](verify/review-patched.txt) queues, [stock](verify/coverage-stock.txt) vs [patched](verify/coverage-patched.txt) coverage) |
| [send.sh](send.sh) dry run, no server contacted ([log](verify/dry-run.txt)) | 2 mails, to linux-nfs@, Cc Trond, Anna, Benjamin |
| `git.kernel.org` log walk for `fs/nfs/nfs4state.c` on torvalds master | the newest commit touching the file's history past the pin are unrelated (state-owner pinning, lease period); no fix of this has landed; `Fixes:` target `37ffe06537af` is the newest change to this function |
| lore search (`nfs4_try_migration`, `locations->fattr`) | **blocked for this session** (lore's bot check refuses scripted queries). Repeat in a browser before sending; the git log walk above is the code-side duplicate check |

## Not covered

- A runtime reproduction of the uninitialized free (fault injection on the
  page allocator under an NFSv4 migration trigger): the fuzz kernel (N4-T01)
  is the vehicle; noted as the follow-up, not a sending gate.
- The fattr leak on the `locations == NULL` path is covered by the same line
  (`kfree(NULL)`), but only the report's queue row (the page-NULL path's
  leak) is machine-checked; the `locations == NULL` path's leak is by
  reading.

## Send-ready check. Not sent

Everything in the table above holds. Before sending: repeat the lore search
in a browser, then run the command in `send.sh` by hand without
`--dry-run`.
