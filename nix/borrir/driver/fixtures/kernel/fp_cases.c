/* postfilter fixtures: findings whose shapes are classified as known
 * false positives, plus the negatives that must stay in review.
 * Expected classifications in fp_expected.json.
 *
 * Functions are external (not static) so clang emits them even though
 * nothing calls them. The shapes are generic C; the allocators are the
 * ones rules/kernel.json teaches.
 */

#include <stdbool.h>
#include <stddef.h>
#include <string.h>

struct sk_buff;
void kfree(const void *objp);
void *__kmalloc_noprof(size_t size, unsigned int flags);
struct sk_buff *nlmsg_new(size_t payload, unsigned int flags);
void kfree_skb(struct sk_buff *skb);
int netlink_unicast(void *ssk, struct sk_buff *skb, unsigned int portid, int nonblock);

/* a defined callee taking plain char *: borrIR models the parameter as
 * mutable, so a string literal argument is an immutable borrow handed
 * to it (the dbg_name/printIfMin shape from the frr adjudication) */
static void dbg_name(int level, char *name, char *value)
{
	(void)level;
	strcat(name, value);
}

/* ---- E0004: const string into a read-only sink ---- */
/* expect: E0004 fp "const string" */
void fp_string(void)
{
	dbg_name(0, "link-up", "carrier");
}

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

/* ---- E0007: OOM guard -- borrIR's own analysis handles this ---- */
/* expect: none -- the direct-argument kfree is linked by borrIR, and
 * it knows the null path owns nothing (contrast the iproute2 fixture,
 * where destroy(&w) passes the slot and needs the postfilter) */
void fp_oom(void)
{
	int *p = __kmalloc_noprof(4, 0);

	if (!p)
		return;
	kfree(p);
}

/* ---- E0007: a real leak path stays in review ---- */
/* expect: keep */
void keep_leak(bool bad)
{
	int *p = __kmalloc_noprof(4, 0);

	if (bad)
		return;
	kfree(p);
}

/* ---- E0003: memmove overlap is defined by the standard ---- */
/* expect: fp "memmove" */
void fp_memmove(void)
{
	char buf[32] = "0123456789abcdef0123456789abcdef";

	memmove(buf, buf + 2, 16);
}

/* ---- E0003/E0006: the C nested-aggregate idiom ---- */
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

/* ---- E0002 must never be filtered: the consuming-sender rules are
 * load-bearing for the kernel, so their findings stay in review ---- */
/* expect: keep */
void keep_consume(void *sk, unsigned int portid)
{
	struct sk_buff *skb = nlmsg_new(64, 0);

	netlink_unicast(sk, skb, portid, 0);
	kfree_skb(skb);
}
