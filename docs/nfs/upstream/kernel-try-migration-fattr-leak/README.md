# Kernel: nfs4_try_migration kfree()s uninitialized memory and leaks the fattr on allocation failure (C1)

**Status:** drafted as [kernel posting 1](../kernel-postings/1-try-migration-fattr-leak/)
on 2026-12-19 — machine-verified (the fix makes this queue row vanish;
the posting's verify/ has the evidence), **unsent**. Not submitted to
linux-nfs; the posting's send-ready gate is the user's decision.

**Found:** 2026-12-19, by the borrIR scan's N3 adjudication: the
review queue's `fs/nfs/nfs4state.c:2168:2: error: owned allocation
`%342` leaks at function return (in nfs4_try_migration) [E0007]`,
traced to an ownership defect borrIR itself cannot see (the wild
kfree is of an untracked value, so no E0002/E0008 fires for it — the
leak led the read to it).

## Code checked

- The pin revision the code was read against: torvalds/linux
  v7.4-rc4 `b6a9fa34ce41` (the flake's `linux-src` input).
- Introduced: `c3ed222745d9` "NFSv4: Fix free of uninitialized
  nfs4_label on referral lookup" (2022-05-14) added
  `kfree(locations->fattr)` to the `out:` label while the store
  still sat behind the allocation check; `37ffe06537af` "NFSv4:
  Fixup smatch warning for ambiguous return" (2024-04-17) moved the
  fattr allocation **above** the null check, adding the leak and a
  second wild-free path. The allocation has never been zeroing:
  `kmalloc(sizeof(struct nfs4_fs_locations), GFP_KERNEL)` since
  `c9fdeb280b8c` (2013), mechanically `kmalloc_obj(...)` since
  `69050f8d6d07` (2026-02-20).

## Summary

1. On an allocation-failure path in `nfs4_try_migration()` — `page
   == NULL` or `fattr == NULL` with `locations != NULL` — the
   `out:` cleanup calls `kfree()` on `locations->fattr`, a field of
   a **non-zeroing** `kmalloc_obj` allocation that the function only
   stores **after** all three allocations succeed. The freed pointer
   is uninitialized heap memory: whatever the slab page happened to
   hold. Under memory pressure this is a wild free — slab
   corruption or an immediate fault, not a graceful failure.
2. On the same paths the `fattr` (a successful `nfs_alloc_fattr()`)
   is never freed: the `out:` label only frees it through the
   uninitialized field, so `page == NULL` or `locations == NULL`
   leaks the fattr.

The trigger needs `alloc_page()` to fail while `kmalloc_obj()`
succeeds (or `fattr` to fail), i.e. memory pressure — the recovery
path a migration attempt is most likely to hit exactly when the
server is failing over and pressure is high.

## Code

All lines against v7.4-rc4:

```c
fs/nfs/nfs4state.c:2112	 page = alloc_page(GFP_KERNEL);
fs/nfs/nfs4state.c:2113	 locations = kmalloc_obj(struct nfs4_fs_locations);   // NOT zeroed
fs/nfs/nfs4state.c:2114	 fattr = nfs_alloc_fattr();
fs/nfs/nfs4state.c:2115	 if (page == NULL || locations == NULL || fattr == NULL) {
...
fs/nfs/nfs4state.c:2120		 goto out;
fs/nfs/nfs4state.c:2121	 }
fs/nfs/nfs4state.c:2123	 locations->fattr = fattr;                    // stored only here
...
fs/nfs/nfs4state.c:2157 out:
fs/nfs/nfs4state.c:2158	 if (page != NULL)
fs/nfs/nfs4state.c:2159		 __free_page(page);
fs/nfs/nfs4state.c:2160	 if (locations != NULL)
fs/nfs/nfs4state.c:2161		 kfree(locations->fattr);                // may be uninitialized
fs/nfs/nfs4state.c:2162	 kfree(locations);
```

`struct nfs4_fs_locations.fattr` is a plain pointer member
(include/linux/nfs_xdr.h:1276), first field, never zeroed by the
allocation. `kmalloc_obj` is documented non-zeroing
(include/linux/slab.h:1124); the zeroing spell is `kzalloc_obj`
(include/linux/slab.h:1155).

The paths:

- `page == NULL`, `locations != NULL` (fattr either way): the store
  at :2123 never ran, so :2161 frees uninitialized memory. If
  `fattr != NULL` it also leaks — nothing else frees it.
- `fattr == NULL`, `locations != NULL`: same wild kfree at :2161
  (reading the field, not the local).
- `locations == NULL`: :2161 is guarded away, but the successful
  `fattr` leaks.

## Seen live

Not observed in a live kernel; this is a static-analysis finding
adjudicated true by reading the tree. The evidence is the borrIR
queue row (the E0007 for `%342` = the `nfs_alloc_fattr()` at :2114,
reported at the function return :2168): on the early-return paths
the allocation reaches `ret` neither freed nor handed off — exactly
the paths enumerated above. The wild kfree is outside borrIR's
model (the freed value is an uninitialized load, not a tracked
allocation); the leak was the thread that unraveled the rest.

## Fix sketch

Free the local, not the field — the `out:` cleanup should not read
`locations->fattr` at all:

```c
 out:
 	if (page != NULL)
 		__free_page(page);
-	if (locations != NULL)
-		kfree(locations->fattr);
+	kfree(fattr);
 	kfree(locations);
```

`kfree(NULL)` is a no-op, so the failure paths are covered by the
same line that covers the success path; the field (still needed for
`nfs4_proc_get_locations`'s decode target) keeps its store at
:2123, which the surviving callers reach only after all three
allocations succeeded.

## Bug-class candidates

- cleanup-path reads of a field the success path stores (the `out:`
  label predates the field's initialization — every early `goto
  out` is a latent reader).
- non-zeroing container allocation plus a store behind the null
  check that guards the cleanup's use of the container's field.
