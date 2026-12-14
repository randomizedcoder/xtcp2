/* One function per row of expected.json. Declarations mirror the real
 * signatures from include/json_writer.h, include/json_print.h and
 * include/libnetlink.h; the rule set is rules/iproute2.json. */

#include <stdio.h>
#include <stddef.h>

/* libc pairs borrIR knows natively. Declared rather than included so
 * the fixture is self-contained under --files' bare clang invocation
 * (no -I, no libc header paths), and so the same shape also works in
 * the kernel fixture, where stdlib.h does not exist at all. */
extern void *malloc(size_t);
extern void free(void *);
extern char *strdup(const char *);

typedef struct json_writer json_writer_t;
struct nlmsghdr;

/* lib/json_writer.c */
json_writer_t *jsonw_new(FILE *f);
void jsonw_destroy(json_writer_t **self);
void jsonw_string(json_writer_t *self, const char *s);
void jsonw_name(json_writer_t *self, const char *name);

/* lib/json_print.c */
void print_string(int type, const char *key, const char *fmt, const char *s);
void print_uint(int type, const char *key, const char *fmt, unsigned int v);

/* include/libnetlink.h */
struct rtnl_handle;
int addattr_l(struct nlmsghdr *n, int maxlen, int type, const void *data, int alen);
int rtnl_talk(struct rtnl_handle *rth, struct nlmsghdr *n, int timeout);
struct rtnl_handle { int fd; };

/* ---- libc pairs borrIR knows natively ---- */
int libc_use_after_free(void) { int *p = malloc(4); free(p); return *p; }
void libc_double_free(void) { int *p = malloc(4); free(p); free(p); }
int libc_leak(int bad) { int *p = malloc(4); if (bad) return 1; free(p); return 0; }
void libc_null_ok(const char *s) { char *d = strdup(s); if (!d) return; free(d); }

/* ---- json_writer: the alloc rule and the double-pointer destroyer ---- */
void jsonw_ok(FILE *f) { json_writer_t *w = jsonw_new(f); if (w) jsonw_destroy(&w); }
void jsonw_use_after_destroy(FILE *f)
{
	json_writer_t *w = jsonw_new(f);
	jsonw_destroy(&w);
	jsonw_string(w, "use");
}
void jsonw_leak(int bad, FILE *f)
{
	json_writer_t *w = jsonw_new(f);
	jsonw_name(w, "obj");
	if (bad) return;
	jsonw_destroy(&w);
}

/* ---- print_* only borrows: no leak, and the buffer is still usable ---- */
void print_keeps_nothing(int type, const char *s)
{
	char *d = strdup(s);
	print_string(type, "key", "%s", d);
	free(d);
}
void print_borrow_then_free_ok(int type, const char *s)
{
	char *d = strdup(s);
	print_string(type, "key", "%s", d);
	print_uint(type, "len", "%u", 4);
	free(d);
}
void print_only_then_leak(int type, const char *s)
{
	char *d = strdup(s);
	print_string(type, "key", "%s", d);
}

/* ---- netlink request building borrows the request buffer ---- */
void addattr_borrows(struct nlmsghdr *n, const char *s)
{
	addattr_l(n, 4096, 1, s, 4);
	addattr_l(n, 4096, 2, s, 4);
	rtnl_talk((struct rtnl_handle *)0, n, 0);
}
