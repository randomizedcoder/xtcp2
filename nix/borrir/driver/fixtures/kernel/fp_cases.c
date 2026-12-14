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

/* ---- E0007: allocation returned through a phi that also merges null
 * (null guard + consuming error path + success return): borrIR's
 * provenance of the merged value loses the root and flags the ret.
 * Returning the allocation is the hand-off -- a plain `return p` is
 * clean in borrIR -- so the live paths refute. */
/* expect: fp "allocation is returned to the caller" */
struct s12 { char *a; char *b; int i; char *c; };

void *fp_phi_return(const char *x)
{
	struct s12 *p = __kmalloc_noprof(sizeof(*p), 0);

	if (!p)
		return NULL;
	p->a = strdup(x);
	p->b = strdup(x);
	p->c = strdup(x);
	if (!p->a || !p->b || !p->c) {
		kfree(p);
		return NULL;
	}
	return p;
}

/* ---- E0007: hand-off through an embedded member (list_add_tail(&item
 * ->list, ...): borrIR's own provenance carries the root through the
 * getelementptr, so the callee escapes the object; storing into its
 * fields is a mutation, not a hand-off of the container) ---- */
/* expect: fp "freed, escaped, returned" */
struct list_head {
	struct list_head *next, *prev;
};

struct ln {
	struct list_head list;
	int payload;
};

/* the real list_add_tail/__list_add shape: the callee links the node
 * into the container (stores it through the head), which borrIR's
 * summary reads as a write, not a capture, so the item stays owned and
 * the ret leaks in borrIR's own model; ownership moved into the list
 */
static void __list_add(struct list_head *new, struct list_head *prev,
		       struct list_head *next)
{
	next->prev = new;
	new->next = next;
	new->prev = prev;
	prev->next = new;
}

static inline void list_add_tail(struct list_head *new, struct list_head *head)
{
	struct list_head *prev = head->prev;

	__list_add(new, prev, head);
}

void fp_embedded(struct list_head *head, struct list_head *head2, int pool_type)
{
	struct ln *item = __kmalloc_noprof(sizeof(*item), 0);

	if (!item)
		return;
	item->payload = 1;
	if (pool_type == 0)
		list_add_tail(&item->list, head);
	else if (pool_type == 1)
		list_add_tail(&item->list, head2);
	else
		kfree(item);
}

/* ---- E0007: the negative for the phi-return refutation: live,
 * unconsumed, NOT returned -- a real leak that must stay in review ---- */
/* expect: keep */
void *keep_leak_ret(const char *x, bool bad)
{
	struct s12 *p = __kmalloc_noprof(sizeof(*p), 0);

	(void)x;
	if (!p)
		return NULL;
	if (bad)
		return NULL;
	return p;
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
