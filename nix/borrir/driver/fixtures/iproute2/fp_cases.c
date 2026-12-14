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
