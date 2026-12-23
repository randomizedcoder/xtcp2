# Kernel: nfs4_try_migration() mishandles fattr cleanup on allocation failure (C1)

**Sent 2026-12-22** ([thread](https://lore.kernel.org/linux-nfs/20261222234024.3373473-1-dave.seddon.ca@gmail.com/)). [Kernel posting 1](../kernel-postings/1-try-migration-fattr-leak/)
was drafted on 2026-12-19 and revised as a single `[PATCH]` on 2026-12-22.
Its [verification records](../kernel-postings/1-try-migration-fattr-leak/verify/)
include the before and after queues and the dry run.

**Found on 2026-12-19.** The N3 review of borrIR's E0007 report for
allocation `%342` at `fs/nfs/nfs4state.c:2168` identified the leak.
Code inspection also showed that cleanup can read an uninitialized field.

## Code checked

- The flake pins torvalds/linux v7.4-rc4 (`b6a9fa34ce41`).
- In 2022, `c3ed222745d9` added `kfree(locations->fattr)` at `out:`.
  A failed page allocation could skip the assignment to that field.
- In 2024, `37ffe06537af` moved the fattr allocation ahead of the combined
  check. This introduced the leak and a second path to the uninitialized
  read. Older trees lack the local `fattr` and need a different backport.
- The original `kmalloc()` in `c9fdeb280b8c` (2013) became `kmalloc_obj()`
  in `69050f8d6d07` (2026). Neither requests zeroed memory.

## Summary

1. If the page or locations allocation fails and `nfs_alloc_fattr()`
   succeeds, the function loses the allocated fattr.
2. If locations was allocated but the page or fattr allocation failed,
   cleanup reads `locations->fattr` before the function has assigned it.
   Both problems occur when only the page allocation fails.

The code establishes these conditions. Their frequency in production is
unknown. Even small `GFP_KERNEL` allocations can fail, as documented in
`Documentation/core-api/memory-allocation.rst:120-124` at the pin.

## Code

All lines against v7.4-rc4:

```c
fs/nfs/nfs4state.c:2112	 page = alloc_page(GFP_KERNEL);
fs/nfs/nfs4state.c:2113	 locations = kmalloc_obj(struct nfs4_fs_locations);
fs/nfs/nfs4state.c:2114	 fattr = nfs_alloc_fattr();
fs/nfs/nfs4state.c:2115	 if (page == NULL || locations == NULL || fattr == NULL) {
...
fs/nfs/nfs4state.c:2117		 result = 0;
fs/nfs/nfs4state.c:2118		 goto out;
fs/nfs/nfs4state.c:2119	 }
fs/nfs/nfs4state.c:2121	 locations->fattr = fattr;                    // stored only here
...
fs/nfs/nfs4state.c:2157 out:
fs/nfs/nfs4state.c:2158	 if (page != NULL)
fs/nfs/nfs4state.c:2159		 __free_page(page);
fs/nfs/nfs4state.c:2160	 if (locations != NULL)
fs/nfs/nfs4state.c:2161		 kfree(locations->fattr);                // may be uninitialized
fs/nfs/nfs4state.c:2162	 kfree(locations);
```

The first field of `struct nfs4_fs_locations` is a pointer
(`include/linux/nfs_xdr.h:1276`). The `kmalloc_obj()` macro uses
`kmalloc()` without requesting zeroed memory (`include/linux/slab.h:1124`).
If the page allocation fails, the function skips the assignment at line
2121. Even a zeroed field would leave a successful fattr allocation unfreed.

## Seen live

Neither failure has been reproduced in a running kernel. The
[queue comparison](../kernel-postings/1-try-migration-fattr-leak/verify/review-diff.txt)
shows the E0007 leak diagnostic at line 2168 disappearing after the change.
The uninitialized read was identified by following the source paths.
The [posting checks](../kernel-postings/1-try-migration-fattr-leak/README.md#checks)
also cover the build and a userspace check with mocked helpers.

## Fix sketch

Free the local at `out:`. The assignment to `fattr` at line 2114 precedes
every jump to that label.

```c
 out:
 	if (page != NULL)
 		__free_page(page);
-	if (locations != NULL)
-		kfree(locations->fattr);
+	kfree(fattr);
 	kfree(locations);
```

`kfree(NULL)` is a no-op. On success both pointers refer to the same
object. The v4.0 and v4.1 operations initialize that object in place
(`fs/nfs/nfs40proc.c:199`, `fs/nfs/nfs4proc.c:8246`). The allocator sets
`fattr->label` to NULL (`fs/nfs/inode.c:1812`) and the decoder uses the
existing label pointer (`fs/nfs/nfs4xdr.c:4868`). No label needs freeing.

## Bug-class candidates

- cleanup-path reads of a field the success path stores (the `out:`
  label predates the field's initialization — every early `goto
  out` is a latent reader).
- non-zeroing container allocation plus a store behind the null
  check that guards the cleanup's use of the container's field.
