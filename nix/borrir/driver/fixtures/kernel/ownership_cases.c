/* One function per row of expected.json. Declarations mirror the real
 * v7.4-rc4 shapes from include/linux/{slab,skbuff,netlink}.h,
 * include/net/{netlink,genetlink,neighbour,ip_fib}.h; the rule set is
 * rules/kernel.json.
 *
 * The point of the static inline wrappers is to reproduce exactly what
 * the kernel headers do: plain (non-always) static inline wrappers that
 * at -O0 become internal defines, which is why frees/alloc annotations
 * on define lines matter here (see ownership.py). */

#include <stddef.h>

/* libc pair borrIR knows natively, for contrast with the kernel
 * allocators. Declared rather than included: the kernel tree has no
 * libc headers, and --files invokes bare clang with no -I flags. */
extern void *malloc(size_t);
extern void free(void *);

struct sk_buff;
struct sock;
struct net;
struct genl_info;
struct fib_info;
struct neighbour;
struct nlattr;
typedef unsigned int __u32;

/* ---- mm/, the __always_inline kmalloc wrappers collapse to these ---- */
void *__kmalloc_noprof(size_t size, unsigned int flags);
void *krealloc_noprof(void *p, size_t size, unsigned int flags);
char *kstrdup(const char *s, unsigned int flags);
void *kmemdup_noprof(const void *src, size_t len, unsigned int flags);
void kfree(const void *objp);

/* ---- include/linux/skbuff.h: plain static inline wrappers ---- */
void __kfree_skb(struct sk_buff *skb);
static inline void kfree_skb(struct sk_buff *skb)
{
	__kfree_skb(skb);
}

struct sk_buff *__alloc_skb(unsigned int size, unsigned int flags, int flags2, int node);
static inline struct sk_buff *alloc_skb(unsigned int size, unsigned int flags)
{
	return __alloc_skb(size, flags, 0, -1);
}

/* ---- include/net/netlink.h: nlmsg_new over alloc_skb ---- */
static inline struct sk_buff *nlmsg_new(size_t payload, unsigned int flags)
{
	return alloc_skb(payload, flags);
}

/* ---- include/linux/netlink.h ---- */
int netlink_unicast(struct sock *ssk, struct sk_buff *skb,
		    unsigned int portid, int nonblock);
static inline int nlmsg_unicast(struct sock *sk, struct sk_buff *skb,
			       unsigned int portid)
{
	return netlink_unicast(sk, skb, portid, 4096);
}
static inline void nlmsg_free(struct sk_buff *skb)
{
	kfree_skb(skb);
}

/* ---- include/net/genetlink.h ---- */
int genlmsg_unicast(struct net *net, struct sk_buff *skb, unsigned int portid);
static inline int genlmsg_reply(struct sk_buff *skb, struct genl_info *info)
{
	return genlmsg_unicast((struct net *)0, skb, 0);
}
int nlmsg_multicast(struct sock *ssk, struct sk_buff *skb, __u32 portid,
		    unsigned int group, unsigned int flags);

/* ---- include/net/neighbour.h ---- */
struct neighbour *neigh_lookup(void *tbl, const void *pkey, void *dev);
void __neigh_destroy(struct neighbour *neigh);
static inline void neigh_release(struct neighbour *neigh)
{
	__neigh_destroy(neigh);
}

/* ---- include/net/ip_fib.h ---- */
struct fib_info *fib_create_info(void *cfg);
void free_fib_info(struct fib_info *fi);
static inline void fib_info_put(struct fib_info *fi)
{
	free_fib_info(fi);
}

/* ---- libc pairs borrIR knows natively, for contrast ---- */
int libc_use_after_free(void) { int *p = malloc(4); free(p); return *p; }

/* ---- kmem ---- */
int k_use_after_free(void)
{
	int *p = __kmalloc_noprof(4, 0);
	kfree(p);
	return *p;
}
int k_leak(int bad)
{
	int *p = __kmalloc_noprof(4, 0);
	if (bad)
		return 1;
	kfree(p);
	return 0;
}
int k_double_free(void)
{
	int *p = __kmalloc_noprof(4, 0);
	kfree(p);
	kfree(p);
	return 0;
}
int k_realloc_old(void)
{
	int *p = __kmalloc_noprof(4, 0);
	int *q = krealloc_noprof(p, 8, 0);
	int r = *p;
	kfree(q);
	return r;
}
int k_strdup_null(const char *s)
{
	char *d = kstrdup(s, 0);
	if (!d)
		return 1;
	kfree(d);
	return 0;
}

/* ---- skbs: alloc-on-define (nlmsg_new/alloc_skb inline) ---- */
void skb_leak(int bad)
{
	struct sk_buff *skb = nlmsg_new(64, 0);

	if (bad)
		return;
	kfree_skb(skb);
}
void skb_double_kfree(void)
{
	struct sk_buff *skb = alloc_skb(64, 0);

	kfree_skb(skb);
	kfree_skb(skb);
}
void skb_handoff_ok(void)
{
	struct sk_buff *skb = nlmsg_new(64, 0);

	if (!skb)
		return;
	nlmsg_free(skb);
}

/* ---- consuming senders ---- */
int consume_unicast_then_kfree(struct sock *sk, unsigned int portid)
{
	struct sk_buff *skb = nlmsg_new(64, 0);
	int err = nlmsg_unicast(sk, skb, portid);

	kfree_skb(skb);
	return err;
}
int consume_reply_then_kfree(struct genl_info *info)
{
	struct sk_buff *skb = nlmsg_new(64, 0);
	int err = genlmsg_reply(skb, info);

	kfree_skb(skb);
	return err;
}
int consume_ok(struct sock *sk, unsigned int portid)
{
	struct sk_buff *skb = nlmsg_new(64, 0);
	int err;

	if (!skb)
		return -12;
	err = netlink_unicast(sk, skb, portid, 0);
	return err;
}
int use_after_unicast(struct sock *sk, unsigned int portid)
{
	struct sk_buff *skb = nlmsg_new(64, 0);
	int err = netlink_unicast(sk, skb, portid, 0);

	kfree_skb(skb);
	return err;
}

int consume_multicast_ok(struct sock *ssk, __u32 portid)
{
	struct sk_buff *skb = nlmsg_new(64, 0);
	int err;

	if (!skb)
		return -12;
	err = nlmsg_multicast(ssk, skb, portid, 1, 0);
	return err;
}

/* ---- refcounted lookup pairs ---- */
int neigh_use_after_release(void *tbl, const void *pkey)
{
	struct neighbour *n = neigh_lookup(tbl, pkey, 0);

	neigh_release(n);
	neigh_release(n);
	return 0;
}
int neigh_ok(void *tbl, const void *pkey)
{
	struct neighbour *n = neigh_lookup(tbl, pkey, 0);

	if (!n)
		return 1;
	neigh_release(n);
	return 0;
}
int fib_use_after_put(void)
{
	struct fib_info *fi = fib_create_info(0);

	fib_info_put(fi);
	fib_info_put(fi);
	return 0;
}
int fib_ok(void)
{
	struct fib_info *fi = fib_create_info(0);

	if (!fi)
		return -22;
	free_fib_info(fi);
	return 0;
}

/* ---- nla copies return owned memory (include/net/netlink.h) ---- */
char *nla_strdup(const struct nlattr *nla, unsigned int flags);
int nla_strdup_ok(const struct nlattr *nla)
{
	char *s = nla_strdup(nla, 0);

	if (!s)
		return 1;
	kfree(s);
	return 0;
}
int nla_strdup_leak(const struct nlattr *nla)
{
	char *s = nla_strdup(nla, 0);

	if (!s)
		return 1;
	return 0;
}
