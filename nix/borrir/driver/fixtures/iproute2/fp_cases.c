/* postfilter fixtures: findings whose shapes are classified as known
 * false positives, plus the negatives that must stay in review.
 * Expected classifications in fp_expected.json.
 *
 * Functions are external (not static) so clang emits them even though
 * nothing calls them. The shapes are generic C; the allocators are the
 * ones rules/iproute2.json teaches (libc natively, jsonw_new via rules).
 */

#include <stdbool.h>
#include <stddef.h>
#include <stdio.h>
#include <string.h>

/* bare clang (the selftest runs it with no sysroot setup): the libc
 * allocators borrIR knows natively */
extern void *calloc(size_t nmemb, size_t size);
extern void free(void *ptr);
extern char *strdup(const char *s);

typedef struct json_writer json_writer_t;
json_writer_t *jsonw_new(FILE *f);
void jsonw_destroy(json_writer_t **self);

/* a defined callee taking plain char *: borrIR models the parameter as
 * mutable, so a string literal argument is an immutable borrow handed
 * to it (the dbg_name/printIfMin shape from the frr adjudication) */
static void dbg_name(int level, char *name, char *value)
{
	printf("%s %s", name, value);
}

/* ---- E0004: const string into a read-only sink ---- */
/* expect: E0004 fp "const string" */
void fp_string(void)
{
	dbg_name(0, "link-up", "carrier");
}

/* ---- E0007: the plain destroy(&w) idiom, unguarded ---- */
/* expect: fp "freed, escaped or NULL on every path" -- the dedicated
 * slot is handed to the frees-rule callee on every path from the
 * allocation; borrIR itself cannot model the passed-on slot */
void fp_destroy(FILE *f)
{
	json_writer_t *w = jsonw_new(f);

	jsonw_destroy(&w);
}

/* ---- E0007: correlated guard (destroy under the same guard) ---- */
/* expect: E0007 fp "freed, escaped or NULL on every path" */
void fp_correlated(FILE *f, bool uj)
{
	json_writer_t *w = NULL;

	if (uj)
		w = jsonw_new(f);
	else
		printf("text\n");

	if (uj)
		jsonw_destroy(&w);
}

/* ---- E0007: OOM guard -- the null path owns nothing, the rest destroy ---- */
/* expect: fp "freed, escaped or NULL on every path" */
void fp_oom(FILE *f)
{
	json_writer_t *w = jsonw_new(f);

	if (!w)
		return;
	jsonw_destroy(&w);
}

/* ---- E0007: a real leak path stays in review ---- */
/* expect: keep */
void keep_leak(FILE *f, bool bad)
{
	json_writer_t *w = jsonw_new(f);

	printf("x\n");
	if (bad)
		return;
	jsonw_destroy(&w);
}

/* ---- E0003: memmove overlap is defined by the standard ---- */
/* expect: fp "memmove" */
void fp_memmove(void)
{
	char buf[32] = "0123456789abcdef0123456789abcdef";

	memmove(buf, buf + 2, 16);
}

/* ---- E0007: allocation returned through a phi that also merges null
 * (null guard + consuming error path + success return): borrIR's
 * provenance of the merged value loses the root and flags the ret.
 * Returning the allocation is the hand-off -- a plain `return p` is
 * clean in borrIR -- so the live paths refute. */
/* expect: fp "allocation is returned to the caller" */
struct s12 { char *a; char *b; int i; char *c; };

void *fp_phi_return(const char *x)
{
	struct s12 *p = calloc(1, sizeof(*p));

	if (!p)
		return NULL;
	p->a = strdup(x);
	p->b = strdup(x);
	p->c = strdup(x);
	if (!p->a || !p->b || !p->c) {
		free(p);
		return NULL;
	}
	return p;
}

/* ---- E0007: hand-off through an embedded member (list_add_tail(&item
 * ->list, ...): borrIR's own provenance carries the root through the
 * getelementptr, so the callee escapes the object; storing into its
 * fields is a mutation, not a hand-off of the container) ---- */
/* expect: fp "freed, escaped, returned" */
struct lh {
	struct lh *next, *prev;
};

struct item {
	struct lh list;
	int payload;
};

/* the real list_add_tail/__list_add shape: the callee links the node
 * into the container (stores it through the head), which borrIR's
 * summary reads as a write, not a capture, so the item stays owned and
 * the ret leaks in borrIR's own model; ownership moved into the list
 */
static void lh_add(struct lh *n, struct lh *prev, struct lh *next)
{
	next->prev = n;
	n->next = next;
	n->prev = prev;
	prev->next = n;
}

static inline void list_add_tail(struct lh *n, struct lh *head)
{
	struct lh *prev = head->prev;

	lh_add(n, prev, head);
}

__attribute__((noinline)) static struct item *item_alloc(void)
{
	return calloc(1, sizeof(struct item));
}

void fp_embedded(struct lh *head, struct lh *head2, int pool_type)
{
	struct item *item = item_alloc();

	if (!item)
		return;
	item->payload = 1;
	if (pool_type == 0)
		list_add_tail(&item->list, head);
	else if (pool_type == 1)
		list_add_tail(&item->list, head2);
	else
		free(item);
}

/* ---- E0007: the negative for the phi-return refutation: live,
 * unconsumed, NOT returned -- a real leak that must stay in review ---- */
/* expect: keep */
void *keep_leak_ret(const char *x, bool bad)
{
	struct s12 *p = calloc(1, sizeof(*p));

	(void)x;
	if (!p)
		return NULL;
	if (bad)
		return NULL;
	return p;
}

/* ---- E0003/E0006: the C nested-aggregate idiom ---- */
/* parent + embedded-field access through the same pointer */
struct outer {
	struct inner { int a[4]; } in;
	int tail;
};

/* expect: none -- no finding at -O0; the aggregate-field classify path
 * itself is covered by selftest_fp's synthetic IR */
void fp_aggregate(struct outer *o, int i)
{
	o->in.a[i] = 1;
	o->tail = 2;
}
