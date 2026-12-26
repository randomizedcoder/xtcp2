/* One function per row of expected.json. Declarations mirror the kernel
 * allocator family (rules/kernel.json); borrIR knows none of them natively,
 * so every row proves a rule does what it claims. Simplified signatures: the
 * real kfree_rcu takes an rcu-head offset too, and nlmsg_put is variadic,
 * but the annotation only keys on the callee name. */
#include <stdbool.h>
#include <stddef.h>
#include <stdint.h>

struct sk_buff;
struct nlmsghdr;
struct net_device;

extern void *kmalloc(size_t, unsigned int);
extern void *kzalloc(size_t, unsigned int);
extern void *kmemdup(const void *, size_t, unsigned int);
extern char *kstrdup(const char *, unsigned int);
extern void *krealloc(void *, size_t, unsigned int);
extern void kfree(const void *);
extern void kfree_rcu(void *);
extern struct sk_buff *nlmsg_new(size_t, unsigned int);
extern void kfree_skb(struct sk_buff *);
extern struct nlmsghdr *nlmsg_put(struct sk_buff *, uint32_t, uint32_t, int, int, int);
extern struct net_device *alloc_netdev_mqs(int, const char *, unsigned char,
                                           int (*)(struct net_device *),
                                           int, int);
extern void free_netdev(struct net_device *);
struct ctl_table { const char *name; void *data; int maxlen; };
extern void tcp_get_available_ulp(void *, int);
extern int proc_dostring(struct ctl_table *, int, void *, size_t, int *);

int kmalloc_read_after_free(void) { int *p = kmalloc(4, 0); kfree(p); return *p; }
void kzalloc_double_free(void) { int *p = kzalloc(4, 0); kfree(p); kfree(p); }
void kmemdup_leak(int bad) { void *p = kmemdup("x", 1, 0); if (bad) return; kfree(p); }
void kstrdup_then_kfree(const char *s) { char *d = kstrdup(s, 0); kfree(d); }
int krealloc_old_read(void) { int *p = kmalloc(4, 0); int *q = krealloc(p, 8, 0); int r = *p; kfree(q); return r; }
int kfree_rcu_then_read(void) { int *p = kmalloc(4, 0); kfree_rcu(p); return *p; }
void nlmsg_leak(int bad) { struct sk_buff *skb = nlmsg_new(64, 0); if (bad) return; kfree_skb(skb); }
void nlmsg_build_safe(void) { struct sk_buff *skb = nlmsg_new(64, 0); nlmsg_put(skb, 0, 0, 20, 40, 0); kfree_skb(skb); }
void netdev_safe(struct net_device * (*ctor)(void)) { struct net_device *dev = ctor(); free_netdev(dev); }
int *stack_escape(void) { int x = 0; return &x; }

/* K5's stack-struct field slots: the sysctl handlers' shape — the buffer
 * goes into tbl.data through one getelementptr and comes back through a
 * fresh one per statement, with the table handed to a proc_do* callee in
 * between (which is what keeps the compiler from forwarding the store
 * into the loads). The hand-off row needs the fill call reading tbl.data
 * before proc_dostring: borrir only hands ownership to a capturing call,
 * and the kfree reload itself sits after proc_dostring, which may have
 * written the field. The leak row keeps the same shape minus the free. */
int sysctl_table_handoff(int write)
{
    struct ctl_table tbl = {0};
    int pos = 0;

    tbl.maxlen = 64;
    tbl.data = kmalloc(64, 0);
    if (!tbl.data)
        return -12;
    tcp_get_available_ulp(tbl.data, tbl.maxlen);
    proc_dostring(&tbl, write, 0, 0, &pos);
    kfree(tbl.data);
    return 0;
}

int sysctl_table_leak(int write)
{
    struct ctl_table tbl = {0};

    tbl.maxlen = 64;
    tbl.data = kmalloc(64, 0);
    if (!tbl.data)
        return -12;
    proc_dostring(&tbl, write, 0, 0, 0);
    return 0;
}

/* K5 mechanism 4's publish: the kernel's xchg() lowers to an asm whose
 * operand list carries elementtype, and the argument list must reach the
 * checker for --escape-on-call to see the hand-off. The cmpxchg sibling
 * runs under a NULL guard, so its skip edge joins the publish edge and
 * the allocation still leaks; the severity of that maybe is borrir's
 * own fixture suite's shape. */
void asm_xchg_publish(void **slot)
{
    void *p = kmalloc(64, 0);
    asm volatile("xchgq %0, %1"
                 : "+r"(p), "+m"(*slot)
                 :
                 : "memory");
}

void asm_cmpxchg_maybe(void **slot, int go)
{
    void *old;
    void *p = kmalloc(64, 0);

    if (p && go) {
        asm volatile("lock cmpxchgq %2, %1"
                     : "+a"(old), "+m"(*slot)
                     : "r"(p)
                     : "memory");
    }
}

/* K5 mechanism 1: the post-free publish (netdev_rx_queue_set_rps_mask).
 * The empty-map arm frees the fresh allocation and nulls the local, and
 * the merge's phi is then published into the container's field: the freed
 * path feeds the phi NULL, so the hand-off is judged through the phi's
 * entry and the null test is a not-freed guard — nothing leaks. */
void postfree_publish(void **slot, int empty)
{
    void *map = kzalloc(64, 0);

    if (!map)
        return;
    if (empty) {
        kfree(map);
        map = NULL;
    }
    if (!map)
        return;
    *slot = map;        /* rcu_assign_pointer(queue->rps_map, map) */
}

struct pmap { int len; };

/* The same publish with the root's own register used after it: the stale
 * alias is freed memory on the empty arm, so the hand-off through the phi
 * must not speak for the root — the use stays a use of possibly-freed
 * memory and the allocation stays live at return. */
long postfree_stale_alias(void **slot, int empty)
{
    struct pmap *map = kzalloc(64, 0);
    struct pmap *q = map;
    long r;

    if (!map)
        return -12;
    if (empty) {
        kfree(map);
        map = NULL;
    }
    *slot = map;        /* publish (NULL on the empty arm) */
    r = q->len;         /* stale alias: freed on the empty arm */
    return r;
}

/* K4's gate: both inttoptr sites keep their W0001 (a borrir bump must not
 * drop or reclassify either); the warning/note severity split between them
 * is borrir's own fixture suite's job. */
void *w0001_never_dereferenced(unsigned long x) { return (void *)(x | 1); }
long w0001_loaded_through(unsigned long x) { return *(long *)(x + 0xffff888000000000UL); }

/* free_percpu: the alloc side needs no rule — the real kernel callee
 * (pcpu_alloc_noprof) returns noalias, which the checker infers as an
 * allocation, so the fixture declares the alloc with (malloc) for the same
 * attribute and only the free side is a rule. */
extern __attribute__((malloc)) void *alloc_percpu(size_t, size_t, unsigned int);
extern void free_percpu(const void *);

/* percpu allocation, freed on the exit path: frees parameter 0 */
int percpu_freed(void)
{
    void *p = alloc_percpu(4, 4, 0);
    int r;

    if (!p)
        return -12;
    r = *(int *)p;
    free_percpu(p);
    return r;
}

/* the same allocation with no free_percpu: the leak row stays, so the rule
 * frees without publishing */
int percpu_leak(void)
{
    void *p = alloc_percpu(4, 4, 0);

    if (!p)
        return -12;
    return *(int *)p;
}

/* __list_add_valid_or_report (include/linux/list.h): the guard that wraps
 * every list_add under CONFIG_DEBUG_LIST reports corruption and skips the
 * insert on its false arm, so upstream policy treats it as always-true.
 * The rules fact says that. The guard takes the foreign list pointers,
 * not the item: a root-carrying guard argument is itself a may-capture
 * call under --escape-on_call and the escape machinery — not the fold —
 * decides it. The crossed publish around the two if-arms (cls_api.c
 * tcf_chain0_head_change_cb_add) is the E0007 shape the folded edge
 * alone does not clear; borrir's tests/ir/crossed-publish.ll pins that
 * side, this one the rules side. */
struct list_head {
    struct list_head *next;
    struct list_head *prev;
};

extern __attribute__((pure)) bool __list_add_valid_or_report(struct list_head *,
                                      struct list_head *,
                                      struct list_head *);
extern __attribute__((pure)) bool list_item_guard(struct list_head *, struct list_head *,
                           struct list_head *);
extern __attribute__((malloc)) void *list_item_alloc(size_t);

/* the guarded publish: the report path is folded, so the insert is taken
 * and the hand-off discharges the allocation */
int guard_publish(struct list_head *head)
{
    struct list_head *item = list_item_alloc(sizeof(*item));
    struct list_head *node;

    if (!item)
        return -12;
    node = &item->next;
    if (__list_add_valid_or_report(head, head, head)) {
        head->next = node;
        return 0;
    }
    return -22;
}

/* the same guard shape on a callee the rules do not know: the skip edge
 * is a real path the checker cannot decide, so the row stays */
int guard_publish_unknown(struct list_head *head)
{
    struct list_head *item = list_item_alloc(sizeof(*item));
    struct list_head *node;

    if (!item)
        return -12;
    node = &item->next;
    if (list_item_guard(head, head, head)) {
        head->next = node;
        return 0;
    }
    return -22;
}
