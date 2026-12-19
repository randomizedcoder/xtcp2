/* One function per row of expected.json. Declarations mirror the real
 * v7.4-rc4 shapes: include/linux/nfs_fs.h (nfs_alloc_fattr/fhandle and
 * the static inline nfs_free_fattr/nfs_free_fhandle/nfs4_label_free
 * wrappers), include/net/genetlink.h (the genlmsg_new chain and the
 * genlmsg_reply wrapper), net/sunrpc/{xprt,sched,clnt}.c,
 * fs/nfs/{write,pagelist,inode}.c, and include/linux/rcupdate.h's
 * kfree_rcu expansion (kvfree_call_rcu); the rule set is
 * rules/nfs.json.
 *
 * The static inline wrappers reproduce what the kernel headers do:
 * plain (non-always) static inline wrappers that at -O0 become internal
 * defines, which is why frees annotations on define lines matter here
 * (see ownership.py). */

#include <stddef.h>

struct nfs_server;
struct sk_buff;
struct genl_info;
struct net;

/* the members the free wrappers touch (include/linux/nfs_fs.h) */
struct nfs4_label {
	void *label;
};
struct nfs_fattr {
	struct nfs4_label *label;
};
struct nfs_fh {
	int size;
};
struct rcu_head {
	struct rcu_head *next;
	void (*func)(struct rcu_head *head);
};

struct rpc_xprt;
struct rpc_task;
struct rpc_task_setup;
struct nfs_commit_data;
struct nfs_pgio_header;
struct nfs_rw_ops;

/* ---- mm/ ---- */
extern void kfree(const void *objp);
extern void *__kmalloc_noprof(size_t size, unsigned int flags);

/* ---- include/linux/nfs_fs.h ---- */
extern struct nfs_fattr *nfs_alloc_fattr(void);
extern struct nfs_fattr *nfs_alloc_fattr_with_label(struct nfs_server *server);
extern struct nfs4_label *nfs4_label_alloc(struct nfs_server *server,
					    unsigned int flags);

static inline void nfs4_label_free(struct nfs4_label *label)
{
	if (label) {
		kfree(label->label);
		kfree(label);
	}
}

static inline void nfs_free_fattr(const struct nfs_fattr *fattr)
{
	if (fattr)
		nfs4_label_free(fattr->label);
	kfree(fattr);
}

extern struct nfs_fh *nfs_alloc_fhandle(void);

static inline void nfs_free_fhandle(const struct nfs_fh *fh)
{
	kfree(fh);
}

/* ---- include/net/genetlink.h / include/linux/netlink.h ---- */
extern struct sk_buff *nlmsg_new(size_t payload, unsigned int flags);

static inline struct sk_buff *genlmsg_new(size_t payload, unsigned int flags)
{
	return nlmsg_new(payload, flags);
}

extern int genlmsg_unicast(struct net *net, struct sk_buff *skb,
			   unsigned int portid);

static inline int genlmsg_reply(struct sk_buff *skb, struct genl_info *info)
{
	return genlmsg_unicast((struct net *)0, skb, 0);
}

extern int nla_put_u32(struct sk_buff *skb, int attrtype, unsigned int value);
extern void nlmsg_free(struct sk_buff *skb);

/* ---- net/sunrpc/xprt.c ---- */
extern struct rpc_xprt *xprt_alloc(struct net *net, size_t size,
				   unsigned int num_prealloc,
				   unsigned int max_alloc);
extern void xprt_free(struct rpc_xprt *xprt);

/* ---- fs/nfs/write.c ---- */
extern struct nfs_commit_data *nfs_commitdata_alloc(void);
extern void nfs_commit_free(struct nfs_commit_data *p);

/* ---- fs/nfs/pagelist.c ---- */
extern struct nfs_pgio_header *nfs_pgio_header_alloc(const struct nfs_rw_ops *ops);
extern void nfs_pgio_header_free(struct nfs_pgio_header *hdr);

/* ---- net/sunrpc/sched.c and clnt.c ---- */
extern struct rpc_task *rpc_new_task(const struct rpc_task_setup *setup);
extern struct rpc_task *rpc_run_task(const struct rpc_task_setup *setup);
extern void rpc_put_task(struct rpc_task *task);
extern void rpc_put_task_async(struct rpc_task *task);

/* ---- include/linux/rcupdate.h: every kfree_rcu expands to this ---- */
extern void kvfree_call_rcu(void *head, void *ptr);

/* ---- fattr: alloc (external) + static inline free wrapper ---- */
int fattr_ok(void)
{
	struct nfs_fattr *f = nfs_alloc_fattr();

	if (!f)
		return 1;
	nfs_free_fattr(f);
	return 0;
}
int fattr_leak(int bad)
{
	struct nfs_fattr *f = nfs_alloc_fattr();

	if (bad)
		return 1;
	nfs_free_fattr(f);
	return 0;
}
int fattr_double_free(void)
{
	struct nfs_fattr *f = nfs_alloc_fattr();

	if (!f)
		return 1;
	nfs_free_fattr(f);
	nfs_free_fattr(f);
	return 0;
}

/* ---- security label pair ---- */
int label_ok(struct nfs_server *server)
{
	struct nfs4_label *l = nfs4_label_alloc(server, 0);

	if (!l)
		return 1;
	nfs4_label_free(l);
	return 0;
}
int label_leak(int bad)
{
	struct nfs4_label *l = nfs4_label_alloc(0, 0);

	if (bad)
		return 1;
	nfs4_label_free(l);
	return 0;
}

/* ---- fhandle pair ---- */
int fhandle_ok(void)
{
	struct nfs_fh *fh = nfs_alloc_fhandle();

	if (!fh)
		return 1;
	nfs_free_fhandle(fh);
	return 0;
}
int fhandle_leak(int bad)
{
	struct nfs_fh *fh = nfs_alloc_fhandle();

	if (bad)
		return 1;
	nfs_free_fhandle(fh);
	return 0;
}
int fhandle_double_free(void)
{
	struct nfs_fh *fh = nfs_alloc_fhandle();

	if (!fh)
		return 1;
	nfs_free_fhandle(fh);
	nfs_free_fhandle(fh);
	return 0;
}

/* ---- transport pair (net/sunrpc/xprt.c) ---- */
int xprt_ok(void)
{
	struct rpc_xprt *x = xprt_alloc(0, 128, 0, 0);

	if (!x)
		return 1;
	xprt_free(x);
	return 0;
}
int xprt_leak(int bad)
{
	struct rpc_xprt *x = xprt_alloc(0, 128, 0, 0);

	if (bad)
		return 1;
	xprt_free(x);
	return 0;
}
int xprt_double_free(void)
{
	struct rpc_xprt *x = xprt_alloc(0, 128, 0, 0);

	if (!x)
		return 1;
	xprt_free(x);
	xprt_free(x);
	return 0;
}

/* ---- commit-data pair (fs/nfs/write.c) ---- */
int commit_ok(void)
{
	struct nfs_commit_data *p = nfs_commitdata_alloc();

	if (!p)
		return 1;
	nfs_commit_free(p);
	return 0;
}
int commit_leak(int bad)
{
	struct nfs_commit_data *p = nfs_commitdata_alloc();

	if (bad)
		return 1;
	nfs_commit_free(p);
	return 0;
}

/* ---- pgio header pair (fs/nfs/pagelist.c) ---- */
int pgio_ok(void)
{
	struct nfs_pgio_header *h = nfs_pgio_header_alloc(0);

	if (!h)
		return 1;
	nfs_pgio_header_free(h);
	return 0;
}
int pgio_leak(int bad)
{
	struct nfs_pgio_header *h = nfs_pgio_header_alloc(0);

	if (bad)
		return 1;
	nfs_pgio_header_free(h);
	return 0;
}

/* ---- the RPC task currency ---- */
int task_ok(const struct rpc_task_setup *setup)
{
	struct rpc_task *t = rpc_run_task(setup);

	if (!t)
		return 1;
	rpc_put_task(t);
	return 0;
}
int task_leak(int bad, const struct rpc_task_setup *setup)
{
	struct rpc_task *t = rpc_run_task(setup);

	if (bad)
		return 1;
	rpc_put_task(t);
	return 0;
}
int task_double_put(const struct rpc_task_setup *setup)
{
	struct rpc_task *t = rpc_run_task(setup);

	if (!t)
		return 1;
	rpc_put_task(t);
	rpc_put_task(t);
	return 0;
}

/* ---- the genl reply: alloc-on-define chain + consuming sender ---- */
int reply_ok(struct genl_info *info)
{
	struct sk_buff *skb = genlmsg_new(64, 0);

	if (!skb)
		return -12;
	return genlmsg_reply(skb, info);
}
int reply_consume_then_kfree(struct genl_info *info)
{
	struct sk_buff *skb = genlmsg_new(64, 0);
	int err = genlmsg_reply(skb, info);

	kfree(skb);
	return err;
}
/* the borrows row: nla_put_ writes into the skb it is handed (the
 * error path frees it, as fs/nfsd/nfsctl.c's doit handlers do) */
int reply_borrow_ok(struct genl_info *info)
{
	struct sk_buff *skb = genlmsg_new(64, 0);
	int err;

	if (!skb)
		return -12;
	err = nla_put_u32(skb, 1, 42);
	if (err) {
		nlmsg_free(skb);
		return err;
	}
	return genlmsg_reply(skb, info);
}

/* ---- kfree_rcu's callee frees parameter 1, not 0 ---- */
int kvfree_rcu_ok(void)
{
	struct rcu_head head;
	int *p = __kmalloc_noprof(4, 0);

	if (!p)
		return 1;
	kvfree_call_rcu(&head, p);
	return 0;
}
int kvfree_rcu_use_after(void)
{
	struct rcu_head head;
	int *p = __kmalloc_noprof(4, 0);

	if (!p)
		return 1;
	kvfree_call_rcu(&head, p);
	return *p;
}
/* the head itself (parameter 0) is never freed: the wrong-parameter
 * shadowing this row exists to prevent would flag this */
int kvfree_rcu_head_alive(void)
{
	struct rcu_head head;
	int *p = __kmalloc_noprof(4, 0);

	if (!p)
		return 1;
	kvfree_call_rcu(&head, p);
	return head.next != 0;
}

/* ---- genlmsg_multicast_netns consumes the skb, parameter 2 ---- */
struct genl_family { int id; };
extern int genlmsg_multicast_netns(const struct genl_family *family,
				    struct net *net, struct sk_buff *skb,
				    int portid, unsigned int group, unsigned int flags);
int multicast_netns_ok(struct genl_family *family, struct net *net)
{
	struct sk_buff *skb = genlmsg_new(16, 0);

	if (!skb)
		return -1;
	return genlmsg_multicast_netns(family, net, skb, 0, 1, 0);
}
