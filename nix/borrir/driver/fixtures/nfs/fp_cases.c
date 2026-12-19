/* postfilter fixtures under rules/nfs.json: the generic engine shapes
 * re-pinned for this target (an NFS-specific FP shape gets its row
 * here when the N3 adjudication proves it -- until then the file
 * carries only shapes whose classification is target-independent).
 * Expected classifications in fp_expected.json.
 *
 * Functions are external (not static) so clang emits them even though
 * nothing calls them. The allocators are the ones rules/nfs.json
 * teaches.
 */

#include <stdbool.h>
#include <stddef.h>

extern void kfree(const void *objp);
extern void *__kmalloc_noprof(size_t size, unsigned int flags);

/* ---- E0007: correlated guard (free under the same guard) ---- */
/* expect: E0007 fp "freed, escaped or NULL on every path" */
void fp_correlated(bool uj)
{
	int *p = NULL;

	if (uj)
		p = __kmalloc_noprof(4, 0);
	else
		p = NULL;

	if (uj)
		kfree(p);
}

/* ---- E0007: a real leak stays in review ---- */
/* expect: keep */
void keep_leak(bool uj)
{
	int *p = __kmalloc_noprof(4, 0);

	if (uj)
		return;
	kfree(p);
}
