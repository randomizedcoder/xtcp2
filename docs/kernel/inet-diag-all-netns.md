# One inet_diag dump for every network namespace

Draft design and local RFC implementation; no upstream submission is claimed. The kernel walk was redesigned on 2026-12-07 (cursor walk replacing the admission snapshot) and the rework was implemented on 2026-12-08 as the six-patch series in `kernel/inet-diag-all-netns/net-next/`; the snapshot prototype is kept in `net-next-snapshot/` for comparison. Reviewed on 2026-12-06 against the local Linux 7.4-rc4 tree (`b6a9fa34ce41`) and iproute2 `d7e038f9` (`v7.3.0-63-gd7e038f9`). The measurements below are historical Linux 7.3.1 results, not a benchmark of the proposed change. Kernel paths below are relative to the Linux tree.

## Objective

The [bounded six-patch candidate](../../kernel/inet-diag-all-netns/net-next-bounded/README.md)
revises the cursor algorithm below. Its private-table pass stops at the
largest published namespace cookie at admission. Private tables with
higher cookies wait for the next poll. A namespace assigned a lower
cookie can still finish publication during the walk. Patch 5 carries the default-off policy and can be dropped independently.

A host-authorized process should be able to dump TCP sockets across network namespaces through one `NETLINK_SOCK_DIAG` socket, with every record tagged with its namespace. Keep ordinary namespace-local diagnostics unchanged. Start with one dump per address family: two sequential requests on the same socket cover IPv4 and IPv6.

The proposed operation lets a host collector read TCP records without first finding and entering each namespace. The collector can miss a namespace with no visible PID or mount, and namespaces can disappear between discovery and opening a namespace fd. A shared TCP table needs one walk per requested address family. Socket membership can change during the walk.

The [patch workspace and module feasibility notes](../../kernel/inet-diag-all-netns/README.md)
and [paired-VM test plan](../../kernel/inet-diag-all-netns/TESTING.md) live in
`kernel/inet-diag-all-netns/`. A draft implementation, in-tree selftest and paired Nix guest targets are now
present. See the [validation status](../../kernel/inet-diag-all-netns/STATUS.md)
for executed sanitizer, churn and xtcp2 checks, and the
[benchmark procedure](../../kernel/inet-diag-all-netns/BENCHMARKING.md) for
matched workloads, raw sample fields and performance-evidence limits.

Today xtcp2 performs these steps for each namespace it discovers:

1. find it (`listns(2)` on Linux ≥ 6.19; before that, scan `/proc/<pid>/ns/net` and the bind mounts under `/run/netns`);
2. `setns()` a locked thread into it and open a `NETLINK_SOCK_DIAG` socket there;
3. send a dump request on that socket every poll.

`ip -all netns exec ss` does the same for named namespaces, one namespace at a time. On a host with thousands of containers, that is thousands of collection sockets and dumps per poll. A collector such as xtcp2 also needs namespace discovery and thread handling for `setns()`. These are userspace implementation costs, not requirements for one persistent thread per namespace in every collector.

The target tree already supports an indexed userspace collector. With the appropriate permissions, it can enumerate visible active namespace IDs using `listns()` filtered to `CLONE_NEWNET`, open an nsfs handle by ID with `open_by_handle_at(FD_NSFS_ROOT, ...)`, then use `setns()` and ordinary TCP diagnostics. This also finds active namespaces without a visible PID or named mount. Enumeration and opening are separate operations, so collectors still reconcile departures and issue one dump per namespace and family. The kernel exercises listing network namespaces and opening their handles in `tools/testing/selftests/namespaces/listns_test.c`.

There is a deliberate limit to the index. `listns()` uses `ns_get_unless_inactive()`. A socket can keep a network namespace alive after its last active namespace reference is gone. A holder of a suitable socket fd can obtain the namespace via `SIOCGSKNS` with the required authority (`fs/nsfs.c`, `net/socket.c`). An independent collector cannot assume it has such an fd. The RFC's private-table walk uses `maybe_get_net()`, and its shared-table walk can emit matching sockets directly. Whether a host diagnostic reader should see those records is an explicit policy question.

The cost is the smaller problem. The monitor has to keep its own copy of the kernel's set of namespaces, with no notification of changes and with handles (pid, path, inode number) that can come to name a different namespace. When the copy is wrong nothing fails: sockets are missed, or reported under the wrong namespace. [How xtcp2 collects TCP sockets from every namespace today](netns-collection-today.md#what-makes-this-hard) lists the eight ways this goes wrong and the defects xtcp2 had from them.

## How a dump works today

### Every dump walks the shared table

`tcp_diag_dump()` (`net/ipv4/tcp_diag.c:314`) reads the table from the requester's namespace:

```c
hashinfo = net->ipv4.tcp_death_row.hashinfo;        /* tcp_diag.c:325 */
```

That is the global `tcp_hashinfo` by default. A namespace can receive a private established table if the creating task's current network namespace has `net.ipv4.tcp_child_ehash_entries` set (`tcp_set_hashinfo()`, `net/ipv4/tcp_ipv4.c`; default 0). Network namespaces do not form a parent/child hierarchy. Even with this setting, only `ehash` is private: `inet_pernet_hashinfo_alloc()` copies the global `inet_hashinfo` (`net/ipv4/inet_hashtables.c`) and allocates a new `ehash` and its locks, so `lhash2` and `bhash2` stay host-wide. Allocation failure falls back to the global table.

The dump makes three walks over the table, resumable across `recvmsg()` calls through `cb->args[0]` (phase), `cb->args[1]` (bucket) and `cb->args[2]` (position in bucket) (`tcp_diag.c:328-331`, `:557-558`):

| Phase | Table | Skips other namespaces' sockets at |
|---|---|---|
| 0 | listening hash `lhash2` | `tcp_diag.c:350` `net_eq(sock_net(sk), net)` |
| 1 | bound-inactive `bhash2` | `tcp_diag.c:416` `net_eq(ib2_net(tb2), net)` |
| 2 | established hash `ehash` (incl. TIME_WAIT, request sockets) | `tcp_diag.c:501` `net_eq(sock_net(sk), net)` |

Empty `ehash` buckets are skipped without taking the lock (`tcp_diag.c:488`). Every non-empty bucket is locked and its chain walked, and other namespaces' sockets are skipped one by one.

With shared tables, each namespace's dump scans the relevant host-wide buckets and chains before applying namespace filtering. Polling N namespaces repeats that work N times. A namespace holding a large shared socket table slows other namespaces' dumps, even if they have no matching sockets. This cost depends on the requested states and hash bucket counts too; private `ehash` tables remove the shared established-table scan, but not shared listener/bind scans.

### Measured

`microvm-x86_64-socket-scale` (Linux 7.3.1 guest, 4 vCPUs, 8 GiB): the median wall time of `ss -tan` (15 runs, including `ss`'s own start-up) in a namespace B holding 21 sockets, while another namespace A holds loopback connections:

| A's sockets | A's table | B's `ss -tan` |
|---|---|---|
| 0 | shared | 34 ms |
| 100,001 | shared | 64 ms |
| 500,005 | shared | 159 ms |
| 500,005 | own (`tcp_child_ehash_entries=65536`) | 54 ms |

On the shared table B pays about 0.25 µs for each of A's sockets. With A on its own `ehash` most of that goes; the 20 ms left is consistent with phase 1 still walking the shared `bhash2`, which holds the bind buckets of A's 250k connected client sockets: `ss -a` asks for every state including `TCP_BOUND_INACTIVE` (iproute2 7.2.0 `misc/ss.c:251,6024`), and so does a request with `idiag_states` `0x3fff`.

### Filters run before a record is built

For each socket of the requester's namespace:

- the state filter (`tcp_diag.c:507`), where SYN_RECV implies NEW_SYN_RECV (`:326`);
- the family filter (`:509`);
- the bytecode filter, `inet_diag_bc_sk()` (`:520`, `net/ipv4/inet_diag.c:599`).

Bytecode is audited when the dump starts (`inet_diag_bc_audit()`, `inet_diag.c:728`). Only `INET_DIAG_BC_MARK_COND` needs `CAP_NET_ADMIN` (`inet_diag.c:769`; `net_admin = netlink_net_capable(skb, CAP_NET_ADMIN)` at `:742`).

### Dumps are paced by the reader

`netlink_recvmsg()` continues a running dump only once the socket's receive queue has drained to half of `sk_rcvbuf` (`net/netlink/af_netlink.c:2000`). The kernel builds the dump only as fast as userspace reads it.

### Other interfaces are per-namespace too

- The BPF `iter/tcp` iterator binds to the namespace of the task that creates it (`bpf_iter_init_seq_net()`, `fs/proc/proc_net.c:95`) and filters with `net_eq` (`seq_sk_match()`, `net/ipv4/tcp_ipv4.c:2478`).
- `/proc/net/sockstat` is per namespace for `inuse` and `tw` (`sockstat_seq_show()`, `net/ipv4/proc.c:51`).

## Namespace boundary and authorization

The case for this interface is host-wide observability with explicit host authority. A network-namespace administrator must not gain visibility into siblings or the host. Initial-user-namespace `CAP_NET_ADMIN` already grants network administration authority over descendant user namespaces; the proposed read operation should require that authority explicitly rather than deriving it from where a collection socket happens to live.

This is still a policy expansion: reading every namespace without opening a namespace fd or entering it can bypass discovery limits and checks associated with those operations. Do not claim it is identical to `setns()` access, which has different capability and LSM checks. Explain the authority being granted and ask maintainers whether this capability is appropriate for it.

Proposed admission rules, checked synchronously at dump start before any walk:

```c
if (!net_eq(sock_net(cb->skb->sk), &init_net) ||
    !netlink_capable(cb->skb, CAP_NET_ADMIN))
        return -EPERM;
```

Use `netlink_capable()`, not bare `capable()`: it applies the netlink message credential rules in `init_user_ns`, including the socket-file credential check where required. `netlink_net_capable()` checks authority over the sending socket's owning user namespace and is insufficient as a global authorization rule. See `__netlink_ns_capable()` and its wrappers in `net/netlink/af_netlink.c`.

The `init_net` condition is an additional deployment restriction, not proof of privilege: a container using host networking can have a socket there. Conversely, a host-authorized process in a private network namespace is refused in v1. Document that tradeoff instead of treating `init_net` as a security hierarchy.

Authorize the operation once at admission and store that decision in the dump state. Resumed callbacks may run in another reader's context; do not repeat a bare current-task check there. Use the authorized state consistently for privileged record fields. Existing namespace-local dumps retain their current rules. An admitted dump fd can be read or passed to another process; specify this delegation behavior and test it.

Audit the contents as well as the namespace gate. In this tree, requesting `INET_DIAG_INFO` also invokes `tcp_diag_get_aux()`, which can return **TCP-MD5 key bytes** when `net_admin` is true (`tcp_diag_md5sig_fill()` copies `key->key`). A proposal for TCP statistics should not silently expand into a host-wide key export. For v1, suppress `INET_DIAG_MD5SIG` in the new mode and review privileged ULP auxiliary fields individually. Carry the mode into auxiliary fill and sizing rather than clearing `net_admin` indiscriminately, which would also change unrelated fields such as marks. This restriction is specific to the new mode.

### Host opt-in and build configuration

The first implementation adds `net.core.sock_diag_all_netns`, visible only in
`init_net`, accepting 0/1 and defaulting to 0. Writing it requires initial-userns
CAP_NET_ADMIN; every global request still needs the socket-location and netlink
capability checks above. Disabled requests fail with EACCES, authorization
failures with EPERM. Changing the sysctl to 0 blocks new admissions; already
admitted dumps retain their cached authority until completion or close.
This is an admission policy, not immediate revocation.

Decided 2026-12-07: keep the sysctl, as a separate patch (5 of 6) so it can
be dropped without touching the rest if maintainers object. The argument
against it stands and goes in the cover letter as a question:
`IFLA_TARGET_NETNSID` already lets a sufficiently privileged caller read
another namespace with no global switch.

Use the existing CONFIG_INET_DIAG / CONFIG_INET_TCP_DIAG build options. A new
feature-specific Kconfig boolean is not needed for the initial RFC: it adds
build combinations and deployment negotiation without replacing authorization.
Without CONFIG_SYSCTL, the default-off global operation remains unavailable.
A separate compile-time option can be added if maintainers or distributors
require code exclusion, with enabled/disabled configuration tests.

Start with no per-network-namespace opt-out. If maintainers require one, define whether refusal aborts the dump or produces explicit coverage information; silently skipping live namespaces would make an apparently successful host-wide dump misleading. Review the existing netlink/LSM path with maintainers rather than assuming host capabilities bypass MAC policy.

### History to address in the RFC

[`51d7cccf0723`, "net: make sock diag per-namespace"](https://git.kernel.org/pub/scm/linux/kernel/git/torvalds/linux.git/commit/?id=51d7cccf0723) introduced namespace filtering in 2012. The [original v2 posting](https://lists.openwall.net/netdev/2012/07/16/59) describes the earlier init-net-only interface as reporting sockets across namespaces. Later, [`0f5da659d8f1`](https://git.kernel.org/pub/scm/linux/kernel/git/torvalds/linux.git/commit/?id=0f5da659d8f1810f44de14acf2c80cd6499623a0) fixed a cross-namespace UNIX exact-lookup leak. These are reasons to preserve the local default and make global access separately authorized, not precedents for removing the filters unconditionally.

Related interfaces support narrower arguments:

- `IFLA_TARGET_NETNSID` and `rtnl_get_net_ns_capable()` show explicit targeting with target-namespace authorization.
- `NETLINK_LISTEN_ALL_NSID` permits cross-namespace notification delivery for namespaces with assigned nsids; its `CAP_NET_BROADCAST` check is not authorization for a global TCP dump. It does not broaden unicast dump replies.
- `SO_NETNS_COOKIE` supplies an existing namespace identity suitable for record tagging.

## Request and reply contract

### Initial scope

Support TCP dumps for `AF_INET` and `AF_INET6` only. Reject other protocols, exact lookups, legacy requests and destroy operations in the new mode. Resolve `INET_DIAG_REQ_PROTOCOL` before checking the protocol, so an override cannot reach an unsupported handler. Do not silently interpret a global request as local.

Use the existing state mask, extension bits and supported bytecode filters. Addresses, ports and device indices retain their existing meanings; an ifindex is local to each socket's network namespace, not a host-wide device identity. Keep UID translation in the collection socket file's user namespace, as ordinary inet_diag does. TIME_WAIT and SYN request records keep their existing limited field sets; requesting TCP_INFO does not make those full TCP sockets.

### Choose an encoding that detects unsupported kernels

The original proposal appended an `INET_DIAG_REQ_ALL_NETNS` flag attribute to `inet_diag_req_v2`. That is small, but **old kernels silently ignore unknown request attributes** in `inet_diag_parse_attrs()`. A successful local dump, including an empty one, could be mistaken for a complete global dump. `NLM_F_ACK`, `NLM_F_DUMP_FILTERED` and enabling `NETLINK_GET_STRICT_CHK` do not establish that inet_diag understood this attribute.

Two options for the RFC:

| Encoding | Request size without filters | Compatibility requirement |
|---|---:|---|
| Existing `SOCK_DIAG_BY_FAMILY` + flag TLV | 76 bytes | Add explicit feature discovery or a machine-readable scope confirmation that works even for an empty dump. Per-record cookies alone do not solve the empty case. |
| New dump command, tentatively `SOCK_DIAG_BY_FAMILY_ALL_NETNS` | 72 bytes | Old `sock_diag_rcv_msg()` rejects the unknown message type (`EINVAL` in this tree), so it cannot return a successful local dump. |

**Working preference: the new command**, reusing `inet_diag_req_v2` and the existing reply layout. The name and number are proposals, not allocated UAPI. It requires changes in `include/uapi/linux/sock_diag.h`, `sock_diag_rcv_msg()`, `__sock_diag_cmd()` and `inet_diag_handler_cmd()`, not just in TCP's walker. Use the new command type on data replies as the current fill functions echo the request type. Retain the TLV alternative if maintainers prefer it, but resolve its empty-dump negotiation before implementing it. Avoid an implementation-specific warning string as feature discovery.

For the TLV alternative, specify zero payload (`nla_len(attr) == 0`, with header field `attr->nla_len == NLA_HDRLEN`), reject duplicate flags and malformed attribute tails, and handle the flag explicitly in exact/legacy/unsupported-protocol paths. The existing parser's permissive behavior is not sufficient validation for this new mode.

### Concrete exchange

For the proposed new command, no namespace list, namespace fds, nsid assignments or per-namespace requests are sent:

```text
socket(AF_NETLINK, SOCK_RAW | SOCK_CLOEXEC, NETLINK_SOCK_DIAG)
bind(sockaddr_nl { nl_family = AF_NETLINK, nl_pid = 0, nl_groups = 0 })

sendmsg(to kernel portid 0):
  nlmsghdr                         // 16 bytes
    nlmsg_len   = 72
    nlmsg_type  = SOCK_DIAG_BY_FAMILY_ALL_NETNS  // proposed
    nlmsg_flags = NLM_F_REQUEST | NLM_F_DUMP
    nlmsg_seq   = seq4
    nlmsg_pid   = 0
  inet_diag_req_v2                  // 56 bytes
    sdiag_family   = AF_INET
    sdiag_protocol = IPPROTO_TCP
    idiag_ext      = 0x4e           // INFO, VEGASINFO, CONG, SKMEMINFO
    pad            = 0
    idiag_states   = 0x3fff         // broad state mask used by this draft
    id             = zeroed        // no address/port/device restriction
    id.idiag_cookie = { INET_DIAG_NOCOOKIE, INET_DIAG_NOCOOKIE }

recvmsg loop, matching seq4 and kernel sender:
  [nlmsghdr(NLM_F_MULTI), inet_diag_msg, attributes ...] repeated
    every record includes INET_DIAG_NETNS_COOKIE (proposed u64)
    requested statistics use their existing inet_diag attributes
  NLMSG_DONE(status = 0)            // completion, including an empty dump

repeat with AF_INET6 and a fresh seq6, after seq4 completes
```

The state mask is illustrative, not a new ABI constant; userspace selects the states it needs. Netlink headers, state masks and these scalar attributes use native byte order; address/port fields retain their defined network byte order. Optional bytecode TLVs follow the fixed request with normal netlink alignment. With the flag alternative, the additional TLV is just `{ nla_len = 4, nla_type = INET_DIAG_REQ_ALL_NETNS }` with no payload.

Enable `NETLINK_EXT_ACK` for diagnostics. Read every netlink message in each datagram until DONE, checking its signed status as well as `NLMSG_ERROR`. Reject truncated/lost data (`MSG_TRUNC`, `ENOBUFS`, overrun), malformed records or missing namespace tags. Honor `NLM_F_DUMP_INTR` if reported, but its absence does not certify a snapshot. On an unsupported mode, userspace may deliberately fall back to the current per-namespace collector and report that mode; a permission error must remain an error rather than masquerade as lack of kernel support.

Only one dump can be active on a netlink socket; overlapping requests can return `EBUSY`. A single socket is compatible with two sequential family dumps. Supporting a genuinely combined `AF_UNSPEC` request requires additional core family dispatch work: the ordinary SOCK_DIAG path dispatches by family before it reaches TCP, even though TCP's walker itself understands AF_UNSPEC. Leave that out of v1.

For N namespaces, collection normally goes from roughly 2N dump requests to two. Reply records remain O(matching sockets), spread over many datagrams and `recvmsg()` calls; there is no single giant message. The 4-byte flag cost is negligible. Measure saved kernel scans and userspace collection overhead rather than selling the change as response compression.

### Namespace identity in every record

Append `INET_DIAG_NETNS_COOKIE` to the response attribute enum, carrying `sock_net(sk)->net_cookie`. Require it on **every record in the new mode**, including host sockets, bound-inactive sockets, TIME_WAIT and SYN request sockets. Emit it only for the new mode initially; ordinary replies remain unchanged. It is mandatory metadata, independent of the 8-bit `idiag_ext` field.

Use `nla_put_u64_64bit(..., INET_DIAG_PAD)` and include worst-case alignment padding in size estimates: 12 bytes for header plus u64, with a possible additional 4-byte pad attribute. Add the tag before `nlmsg_end()` in the full-socket path and both short-socket fill paths, with ordinary cancel/retry behavior on insufficient space. `inet_diag_msg_attrs_fill()` currently lacks dump context; either pass the mode explicitly or add the tag in its caller, `inet_sk_diag_fill()`. Update `inet_diag_msg_attrs_size()`/TCP sizing as appropriate. Do not append an attribute after the record has already ended.

Prefer a cookie over an inode or nsid. Cookies are opaque identities within a running kernel, not across reboots; nsids are relative to an observing namespace and may be unassigned; nsfs inodes can be reused. Userspace joins the cookie to namespace/container metadata separately via accessible namespace fds and `SO_NETNS_COOKIE`. In this source tree `setup_net()` assigns `net_cookie = ns.ns_id`, also exposed by `NS_GET_ID`; that relationship needs checking for any older target kernel. A dump must remain useful when friendly names are unavailable. Empty namespaces produce no records, so this interface is not a namespace inventory.

## Kernel walk and lifetime

This section was rewritten on 2026-12-07 after review of the first prototype. The first approach is kept below, with the reasons it was dropped, because the reasoning is part of the proposal. The current design is implemented in `kernel/inet-diag-all-netns/net-next/`; the first approach survives in `net-next-snapshot/` and in the original 7.4-rc4 series. New source references in this section are to net-next `d61ae230f2f0` (7.4-rc5).

### Table order (common to both approaches)

1. Walk global `tcp_hashinfo.lhash2` for listeners across namespaces.
2. Walk global `tcp_hashinfo.bhash2` for bound-inactive sockets across namespaces.
3. Walk global `tcp_hashinfo.ehash` across namespaces using it.
4. Walk each live namespace's private `ehash` once. Do not revisit its shared `lhash2` or `bhash2`.

Keep the existing family/state/port/bytecode filters and locking. Supporting private tables is part of correctness, not an optional optimization: a shared-only dump would omit valid sockets. Cover mixed shared/private hosts, including allocation fallback to the shared table.

The traversal visits the buckets and entries of the global tables plus every private ehash once per family. It is not O(number of returned records): sparse tables and restrictive filters still cost scan time. Preserve scheduling points and review lock hold times, particularly the listener walk.

### First approach: admission snapshot (implemented, then rejected)

**What it did.** At dump start, under `net_rwsem` for reading, count the published namespace list, allocate a pointer array, and take a `maybe_get_net()` reference on every live namespace. Sort the pointers. While walking shared tables, binary-search each socket's `struct net *` in the array and skip non-members. Walk the private `ehash` of each array entry by index. Drop all references in `.done`, including when userspace closes an unfinished dump.

**Why it looked right.** It made every hard question go away at once. A referenced namespace cannot be freed, so reading `net_cookie` from any socket in a shared bucket is trivially safe. A fixed array bounds enumeration under creation/deletion churn. An array index is a simple resume cursor. It needed no new core API.

**What validation showed.** It works as designed: the prototype passed stable parity against per-namespace dumps, KASAN, lockdep, modular and churn/cancellation guests (see [STATUS.md](../../kernel/inet-diag-all-netns/STATUS.md)). It was not rejected for a memory-safety bug.

**Why it was rejected.**

1. **One reader stalls teardown of every namespace on the host.** A `get_net()` reference blocks `cleanup_net()`. After `ip netns del`, the namespace's devices are not unregistered: veth peers stay visible in the host and moved physical NICs do not return to `init_net` until the dump completes or its socket closes. The reader controls how long that is. The prototype's own selftest demonstrates this: its veth "teardown oracle" asserts that a stalled dump keeps the peer device alive. That is a test asserting the defect.
2. **O(N) allocation at admission, under `net_rwsem`.** The array is allocated with `GFP_KERNEL` while the semaphore is held, so memory reclaim blocks namespace creation and destruction. The memory is unaccounted and scales with namespace count, not with what the reader asked for.
3. **O(log N) work per visited socket under the bucket lock.** The membership test runs for every socket in every shared bucket, including sockets a filter rejects a moment later.
4. **Long-lived, untracked references.** The references carry no `netns_tracker`, so a leak would be undiagnosable with the existing refcount tracker.
5. **Stale coverage.** Namespaces published after admission are invisible for the rest of the dump. With a slow reader that window is unbounded.
6. **It pinned far more than it needed.** In shared tables the references served one purpose: making a cookie read safe. Only the private-table walk needs a namespace to stay alive, and only one at a time.

**Intermediate step considered.** Keep the array but hold passive references (`net_passive_inc()`), which keep `struct net` memory valid without blocking teardown, and take an active reference only on the single private-table namespace being walked. This fixes (1) but keeps (2), (3) and (5). It is retained as the fallback if assumption A below does not hold.

### Current design: cursor walk, nothing held across `recvmsg()`

**Shared tables.** Do not filter by namespace in global mode. Capture `sock_net(sk)->net_cookie` while the bucket lock is still held, into a `cookie_arr[SKARR_SZ]` beside the existing `sk_arr`. The minisocket fill emits the saved value after unlocking. Full kernel sockets take a temporary active namespace reference across the fill. The dump is serialised by the netlink socket's `nl_cb_mutex`, so the captured cookie can be passed through dump state without changing the exported `inet_sk_diag_fill()` signature.

```c
if (!all_netns && !net_eq(sock_net(sk), net))
	continue;
...
sk_arr[accum]     = sk;
cookie_arr[accum] = sock_net(sk)->net_cookie;	/* under bucket lock */
```

**Private tables.** Replace the array with a u64 exclusive lower bound for the next successor lookup. In this tree `net_cookie` is the namespace ID (`setup_net()`, `net/core/net_namespace.c`), and the per-type namespace tree is ordered by that ID (`ns_tree_node_add()`, `kernel/nstree.c`). Each dump callback asks for the first live namespace after the cursor, takes a reference, walks its `ehash` until the skb fills, and drops the reference before returning to userspace.

```c
while ((net = get_net_ns_after(data->net_cursor, data->net_limit))) {	/* ref held */
	struct inet_hashinfo *h = net->ipv4.tcp_death_row.hashinfo;
	u64 cookie = net->net_cookie;
	bool done = true;

	if (h->ehash != shared->ehash) {
		if (data->net_partial != cookie)	/* previous one died mid-walk */
			cb->args[1] = cb->args[2] = 0;
		data->net_partial = cookie;
		done = tcp_diag_dump_table(skb, cb, r, h);
	}
	put_net(net);
	if (!done) {
		data->net_cursor = cookie - 1;	/* resume even after late publication */
		return;
	}
	data->net_cursor = cookie;
	cb->args[1] = cb->args[2] = 0;
	cond_resched();
}
```

On resume the same lookup returns the same namespace if it is still alive, and the saved bucket/position cursor applies. If it died in between, the lookup returns the next one; `net_partial` no longer matches, so the bucket cursor is reset and the walk moves on. The u64 cursors live in `inet_diag_dump_data`, not in the 32-bit-on-some-arches `cb->args[]`.

**Comparison.**

| Property | Admission snapshot | Cursor walk |
|---|---|---|
| References held while reader is idle | every live namespace | none |
| Longest teardown delay a reader can cause | unbounded, all namespaces | one private-table namespace, for one kernel callback |
| Memory at admission | O(N) pointers, allocated under `net_rwsem` | fixed |
| Per-socket cost in shared tables | O(log N) search under bucket lock | one load under bucket lock |
| Per-dump namespace enumeration | one list walk | N ordered lookups, O(N log N) |
| Namespaces created mid-dump | never visible | visible if not yet passed |
| New core API | none | one lookup helper |

### Assumptions to confirm with maintainers

- **A. Reading `sock_net(sk)->net_cookie` under the bucket lock is safe for every socket found in a TCP hash table.** Full sockets created by userspace hold a namespace reference. TIME_WAIT sockets, request sockets and kernel sockets do not; the argument is that namespace exit removes them from the tables (`inet_twsk_purge()` for the first two, called through `tcp_twsk_purge()` from `tcp_sk_exit_batch()`) before `struct net` is freed, and removal takes the same bucket lock. The comments in `tcp_sk_exit_batch()` describe a timewait socket the purge can miss, but only after it has been unhashed, where this walk cannot find it. This is reasoned from the source and tested, not proven: the selftest deletes namespaces holding TIME_WAIT and request sockets while a dump is open, and the KASAN and KCSAN guests ran it (KCSAN with 128 churn generations) without a report in this code. The cover letter asks the TCP maintainers. If it is wrong, fall back to passive references as described above.
- **B. A new helper is needed**: `struct net *get_net_ns_after(u64 cookie)`, patch 1. It makes the static lookup available as `ns_tree_lookup_after_rcu()` and exports only the netns wrapper from `net/core/net_namespace.c`. `ns_tree_lookup_rcu()` is exact-match only. The ordered "first ID after" lookup exists as `lookup_ns_id_after()` in `kernel/nstree.c` but is static, and none of the lookup functions are exported, so modular `tcp_diag` cannot use them. `net_namespace_list` is not a substitute: `setup_net()` runs concurrently under a read lock, so list order is not cookie order. This touches the namespace-tree code and needs its maintainer on CC.
- **C. Without `CONFIG_NET_NS`**, `init_net` is not added to the namespace tree. The helper then returns nothing and only the shared tables are walked, which is complete because no private table can exist.
- **D. Sockets of a dying namespace** that are still hashed in a shared table are now reported; the snapshot skipped them. Decide whether that is acceptable or whether to skip namespaces whose reference count has reached zero.

### Notes from the implementation

- The cookie is read only for sockets that pass the state, family, port and bytecode filters, at the point the walk already takes its socket reference. A filtered dump therefore pays nothing per rejected socket; the snapshot searched its array for every socket visited.
- Shared tables are walked before private ones, so a namespace created mid-dump can have its private established sockets reported and its listeners missed. This is within the consistency contract below.
- A namespace is in the tree only between the end of `setup_net()` and the start of `cleanup_net()`, so while the walk holds its reference the per-netns `hashinfo` is initialised and cannot be freed.
- `INET_DIAG_BC_DEV_COND` is rejected in global mode: an ifindex names a different device in each namespace.
- Extended-ack messages cover the checks made in `sock_diag_rcv_msg()`. The protocol and bytecode checks run in the dump `.start` callback, which `sock_diag_handler->dump()` gives no extack; they return a bare errno.

### Measured (2026-12-08)

KVM guest, 4 vCPUs, reader CPU time per dump, median of 10; full table in `kernel/inet-diag-all-netns/STATUS.md`.

| Claim in this document | Measured |
|---|---|
| Local dumps are unaffected | 500,000 sockets: 339-344 ms unpatched, 342-357 ms with the series |
| One global dump replaces N local ones | 100,000 sockets, 1,000 namespaces: 75 ms against about 19 s |
| The cursor walk is no slower than the snapshot | 7-15% cheaper; 510,000 sockets over 10,000 namespaces 372-375 ms against 425-449 ms |
| A stalled reader does not delay teardown | veth gone in 17-26 ms; with the snapshot it stays for as long as the reader stalls |
| Walking the namespace tree is cheap | 10,000 namespaces with nothing to report: 2.1-2.9 ms |
| Polling does not disturb the data path | connection p50 and p99 unchanged under flat-out global polling |

The benchmark also caught a mistake: a second block-scope array next to `sk_arr[]` slowed every empty-bucket walk by about 1.5x, because `CONFIG_INIT_STACK_ALL_ZERO` zeroes it on each loop iteration. The earlier unbounded series used `__uninitialized`. The bounded revision puts the cookie array at function scope with normal initialization.

### Cost a tenant controls (2026-12-10)

A private established table costs time per bucket, and the namespace owner
picks its size: `net.ipv4.tcp_child_ehash_entries` is per-namespace, capped at
16M, and writable from an unprivileged user namespace. With array reuse an
empty bucket costs about 1.6 ns, so one empty 16M-bucket table adds 28 ms per
poll (394 ms without reuse) and costs the tenant about 130 MB of accounted
memory. That memory charge is the only bound. The walk runs in the collector's
task and is preemptible outside bucket locks; on lazy-preemption kernels
`cond_resched()` is a no-op, so no extra yield point helps. Numbers are in
`kernel/inet-diag-all-netns/net-next-bounded/STATUS.md`.

### Concurrency and ordering

Records from different namespaces may interleave. The only ordering requirements are netlink's: every part carries the request's sequence number, `NLMSG_DONE` comes last, and the cursor resumes deterministically. The shared-table walk already emits in hash order, mixing namespaces.

Kernel worker threads are not used. A netlink dump is pull-driven: the callback runs in the reader's `recvmsg()` under `nl_cb_mutex`, fills one skb, and the socket receive buffer is the only backpressure. Workers would need somewhere to buffer output, which reintroduces a slow-reader resource problem, and would move the reader's CPU cost onto kworkers.

Parallelism belongs in userspace: several diag sockets, each running its own dump. Today that splits by address family. A "shard i of n" request attribute over the bucket range is a possible later extension and is out of scope for the RFC.

### Consistency contract

This is a live dump, like existing inet_diag dumps. Socket creation, closure and state transitions can cause omissions or duplicates; records do not describe one instant. No namespace is pinned between `recvmsg()` calls. A private-table namespace that is destroyed while partly dumped yields a partial set of its sockets and the dump continues with the next namespace. A namespace created during the dump may or may not appear. Define coverage as the live traversal, not "every namespace that existed at any time during the dump".

Stable workloads must produce the same namespace/socket-cookie set as equivalent per-namespace dumps, with no duplicates introduced by the traversal. Under churn, require memory safety, cursor progress, completion and that the dump never delays namespace teardown. `NLM_F_DUMP_INTR` requires an actual detected consistency change; it cannot be promised as universal churn detection without new tracking.

### Scenarios the rework must be tested against

"Existing" means the current selftest already has the fixture; "changed" means its assertion must be rewritten; "new" has no coverage yet.

| Scenario | Expected | Selftest |
|---|---|---|
| Reader stalls mid-dump, then a namespace is deleted | teardown completes promptly; veth peer disappears while the dump is still open | changed: the oracle's assertion inverts |
| Reader closes an unfinished dump | only dump state is freed; no namespace references to release | existing, simplified |
| Private-table namespace deleted while partly dumped | dump resumes at the next namespace with a reset bucket cursor; no crash, no duplicates | new; needs enough sockets in one private table to fill an skb |
| Private-table namespace created mid-dump | may appear; never duplicated | changed: the old test asserted exclusion |
| Namespace kept alive only by transferred sockets | its sockets are reported | existing |
| TIME_WAIT and request sockets whose namespace is deleted during the dump, under KASAN and KCSAN | no use-after-free; record carries a valid cookie or is absent | new; targets assumption A |
| Many namespaces sharing one `ehash`, several per bucket chunk | every record carries its own namespace's cookie | new; targets `cookie_arr` indexing |
| Record does not fit and is retried in the next skb | re-emitted once with the correct cookie | existing multipart parity |
| Thousands of mostly shared-table namespaces | completes within a deadline; enumeration cost measured | new |
| Mixed shared/private tables, including allocation fallback | parity with per-namespace dumps | existing |
| Two dumps running concurrently on separate sockets | both complete with full parity | new |
| Modular `inet_diag`/`tcp_diag` | loads; the new helper is reachable | existing guest |
| `CONFIG_NET_NS=n` build | builds; global dump covers `init_net` | new build coverage |
| Authorization, protocol and field checks | unchanged from the first prototype | existing |

## Alternatives and upstream argument

| Alternative | What it buys | What remains |
|---|---|---|
| Existing per-namespace sockets, possibly multiplexed with epoll/io_uring | Works on deployed kernels; explicit namespace access | Discovery and N repeated shared-table scans |
| Better discovery with listns/nsfs | Reduces dependence on visible PIDs/bind mounts on newer kernels | Per-namespace collection and repeated scans |
| Per-target-netns diag request | One collection socket with target-by-target authorization | N requests and repeated shared-table walks; worthwhile if targeting, rather than bulk host collection, is the requirement |
| Private `tcp_child_ehash_entries` | Reduces established-table contention/scanning between namespaces | Must be configured at creation; extra memory; shared listener/bind scans remain |
| Host-wide BPF TCP iterator | Could reuse traversal machinery with explicit global authorization | A new cross-namespace mode is still required; different deployment/tooling requirements and output contract |

### Lock contention and the indexed alternative

In a stock shared established table, a local dump locks each nonempty bucket before filtering its sockets by namespace. Two local dumps can therefore contend for the same lock even when their replies contain disjoint sockets. A private established table has its own bucket locks. The RFC lets an authorized host reader acquire those private locks as it visits each table. A collector entering every listed namespace also reaches those locks through its local dumps, but can choose which namespaces to skip or poll less often.

Fewer shared-table passes may reduce total lock acquisitions. Peak hold time and workload latency are separate questions. In particular, the listener walk fills replies under the bucket lock, and more listeners in that bucket can match a global request. Compare indexed local polling with the host dump at equal cadence and socket coverage, with shared and private established tables. Record bucket-lock wait and hold times together with application p99 connect latency. The existing [paired measurements](../../kernel/inet-diag-all-netns/net-next-bounded/STATUS.md) time already-open local sockets and include short connect-latency runs. They do not isolate lock contention or time indexed discovery.

Lead the RFC with the completeness and ergonomics case and a host monitoring workload; treat repeated-walk cost as supporting evidence. Explain why the existing TCP_INFO/inet_diag ABI is useful to tools such as xtcp2 and `ss`, and compare BPF on implementation size and privileges rather than dismissing it. Neither interface should acquire cross-namespace authority accidentally.

## Validation and patch plan

The local RFC series contains the authorized TCP dump with namespace tags and host opt-in, followed by an in-tree networking selftest. Discuss the capability choice, distinct command, sysctl policy, the namespace-lookup helper and the socket-lifetime assumption with netdev before treating the ABI as settled. Follow with iproute2 support: tentative `ss --all-netns`, incompatible with `-N` and `-K`, cookie display in text/JSON, explicit errors when unsupported, and correct handling of the new reply type. The option name is not committed.

Required selftests should cover:

- **Authorization:** initial-userns capability present/absent, child-userns root, a child-userns process using host networking, host-authorized code on a non-init-net socket, and socket-fd transfer/credential changes. Verify refusal before any records and unchanged local dumps.
- **Coverage:** IPv4/IPv6, listeners, established, bound-inactive, TIME_WAIT and SYN requests; shared/private/mixed tables; namespace and socket cookies matched against per-namespace dumps in a stable workload. Include a namespace retained only by a transferred TCP socket. Verify mandatory tags and no table-induced duplicates.
- **Protocol and fields:** unsupported kernels or an unpatched guest, empty successful dumps, unsupported protocols, protocol overrides, exact/legacy/destroy paths, malformed/duplicate attributes if using TLVs, extension/bytecode filters, UID mapping and 32-bit u64 cursor handling. Configure a TCP-MD5 socket and assert that the global mode returns TCP_INFO without key material, while ordinary local behavior remains unchanged.
- **Lifecycle:** see the scenario table under "Kernel walk and lifetime". Force multiple callbacks with small receive buffers; create/delete namespaces with private tables during a dump; delay reads, transfer fds and close mid-dump. Assert that an open dump never delays namespace teardown. Run with lockdep and memory/race diagnostics to detect sleeping under RCU, use-after-free and leaked references. Set a completion deadline under bounded churn.

Benchmark the same workload through per-namespace dumps and the proposed global mode: vary namespace count independently of total socket count, include many empty namespaces and mixed/private tables, and exercise a production-sized sparse ehash. Use a direct netlink client to separate kernel scan cost from `ss` startup/formatting. Report CPU time, elapsed time, requests, datagrams, response bytes, collection fds/threads, and effects on connection latency while polling. Include listener-only and bound-inactive-heavy cases and an existing-local-dump regression measurement. Preserve workload scripts, kernel config/commit and raw results. The historical table above establishes motivation; it does not establish the proposed speedup.

A preliminary archive search found the 2012 namespace-isolation work and later leak fixes, but did not establish that no global-dump RFC exists. Search lore/netdev more thoroughly before posting, rebase the prototype onto the intended net-next tree, rerun the tests and refresh source references.
