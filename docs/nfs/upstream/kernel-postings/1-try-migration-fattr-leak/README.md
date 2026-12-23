# Kernel posting 1 — NFSv4 migration cleanup (C1)

**Sent 2026-12-22 15:40 PST** to linux-nfs and the five Cc recipients
([thread](https://lore.kernel.org/linux-nfs/20261222234024.3373473-1-dave.seddon.ca@gmail.com/), [send log](verify/send-log.txt)). The [single patch](0001-NFSv4-Fix-fattr-cleanup-on-allocation-failure-in-nfs.patch)
passed the local checks below. A review copy went to Dave's own address only on
2026-12-22, with the To and Cc headers stripped. Dave reviewed it and
approved the send. It counts against the two-open-postings limit across
NFS and netlink; Dave accepted that because linux-nfs is a different team.

**Subject** `[PATCH] NFSv4: Fix fattr cleanup on allocation failure in nfs4_try_migration()`

The [C1 finding](../../kernel-try-migration-fattr-leak/) covers two problems
in `fs/nfs/nfs4state.c`. Freeing the local `fattr` at `out:` releases the
allocation even if the page or locations allocation failed. It also avoids
reading `locations->fattr` before the assignment.

## Recipients

To `linux-nfs@vger.kernel.org`, with Trond Myklebust, Anna Schumaker,
Benjamin Coddington, Chuck Lever and Dan Carpenter on Cc. This matches the
people and list from `scripts/get_maintainer.pl --no-keywords` on v7.4-rc4.
Benjamin's address is `bcodding@hammerspace.com`, as listed in the
[linux-next NFS client entry](https://www.kernel.org/doc/html/next/process/maintainers.html#nfs-sunrpc-and-lockd-clients).
The older commits use his Red Hat address.

## Decisions on 2026-12-22

- Use one regular patch. The changelog names borrIR with its URL and
  describes the allocation outcomes. Dave asked later on 2026-12-22 for one
  cautious paragraph on reachability: the locations structure is 91,904
  bytes, so it is the allocation most likely to fail, and that path only
  leaks; the uninitialized `kfree()` is not expected outside fault
  injection. The changelog also says which commit added which problem and
  carries a `Link:` to the Smatch discussion. Testing,
  the backport note and the roles of Claude and Codex follow `---`.
- Include both `Fixes:` trailers. Commit `c3ed222745d9` introduced the
  uninitialized read on page allocation failure. Commit `37ffe06537af`
  introduced the local variable and the leak. A backport to the earlier
  code needs adjustment even though the hunk applies cleanly. There is no
  stable Cc or request for a backport.
- Keep `kfree(fattr)`. The allocator sets the label to NULL and the
  migration decoder leaves it alone. Allocation failure still returns
  zero, as explained in `37ffe06537af` and the
  [Smatch discussion](https://lore.kernel.org/linux-nfs/4f6f3f08-3d46-42ae-ad8d-175e3ae4b4af@moroto.mountain/).

## Checks

The patch is based on torvalds/linux v7.4-rc4 (`b6a9fa34ce41`). The mail
is exported from `c1-fix` (`041b4590a967`), so the branch and the patch
file carry the same subject and message; only the notes after `---` are
added to the file by hand. The diff is unchanged from the build and
scan of `4b79d66c6dad`.

| Check | Result |
|---|---|
| `git apply --check` and `git am` on the pin, 2026-12-22 | Both passed. Applying the revised mail produced the same Git tree as both kernel commits (`77394e31c90e`). |
| `scripts/checkpatch.pl --no-tree --strict` from the kernel checkout, 2026-12-22 | [0 errors, 0 warnings, 0 checks](verify/checkpatch.txt) |
| Patched NFS build, 2026-12-19 | The five trees compiled with LLVM=1 allmodconfig. |
| borrIR | Both scans checked 170/170 files with zero failures. The [queue diff](verify/review-diff.txt) removes just the E0007 leak diagnostic. The full reports retain an unrelated informational W0001. Compare [stock](verify/review-stock.txt) and [patched](verify/review-patched.txt) queues and [stock](verify/coverage-stock.txt) and [patched](verify/coverage-patched.txt) coverage. |
| Local userspace check, 2026-12-22 | The patched function passed all seven combinations with at least one allocation failure and six outcomes after successful allocation with mocked helpers. Neither failure has been reproduced in a running kernel. |
| [send.sh](send.sh), 2026-12-22 | [Dry run passed](verify/dry-run.txt) for one mail to linux-nfs and five Cc recipients. Rerun just before the send. The script always uses `--dry-run` and contacts no mail server. |
| `git.kernel.org` log walk for `fs/nfs/nfs4state.c` on torvalds master | The 2026-12-22 check found no matching fix. The state-owner and lease-period changes did not affect this cleanup. |
| linux-next `fs/nfs/nfs4state.c` (2026-12-22) | byte-identical to the pin; the patch applies clean |
| lore search, by hand in a browser (2026-12-22) | **no duplicate.** Searched `nfs4_try_migration` (all, +leak, +uninitialized), `"kfree(locations->fattr)"`, the `37ffe06537af` subject, and `dfn:fs/nfs/nfs4state.c` since 2025. Read: Dan Carpenter's 2024-04-15 smatch `[bug report]` thread (about `result = 0`, judged intentional by Ben; nobody raised the free, though Dan's quote shows the path); Li kunyu 2022-09-06 "Clear pointer locations initialize assignment" (an initialiser cleanup, never landed); Cheng Yongkang "NFS: pin the superblock across migration recovery" v2 + Trond's 2026-11-29 review (edits the caller `nfs4_handle_migration()`, no hunk overlap) |
