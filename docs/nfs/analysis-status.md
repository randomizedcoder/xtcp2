# NFS subsystem analysis status

Last updated: 2026-12-19.

The design and plan live in [analysis-plan.md](analysis-plan.md). This file
records where each task stands, the evidence for what is done, and the
decisions made while executing the plan. Task IDs are the plan's `Nnn-Tmm`
and are never renumbered; a task is done when its "done when" passes as
run, with the evidence ID recorded here.

## Task ledger

| task | state | evidence | notes |
|---|---|---|---|
| N0-T01 plan document | **done** | this repo, [analysis-plan.md](analysis-plan.md) | written 2026-12-18 against the local tree (linux v7.4-rc4 `b6a9fa34ce41` — the same commit the flake's `linux-src` input pins) and reworked to the canonical borrIR layout on `main` before the PR (see the decision log) |
| N0-T02 attack-surface verification | **done** | [the verification log](#n0-t02-verification-log) below | one plan correction landed (nfsd netlink handler file); open question 3 resolved early, see [decision log](#decision-log) |
| N1-T01 compile DB extension | not started | | |
| N1-T02 roots + generated exclusion | not started | | |
| N1-T03 derivation rename + aliases | not started | | |
| N2-T01 rules enumeration | not started | | |
| N2-T02 fixtures + expected.json | not started | | |
| N2-T03 first full report | not started | | |
| N3-T01..T03 adjudication | **done** | [the N3 log](#n3-log-adjudication), the postfilter + selftest diffs, [upstream/kernel-try-migration-fattr-leak](upstream/kernel-try-migration-fattr-leak/) | queue 73 → 11: 1 real finding (C1, the corpus's first), 10 documented-by-design rows; 13 proven FP shapes added to the shared postfilter + 1 rules fix, every shape pinned by a synthetic fixture row, all three corpora's selftests green |
| N4-T01 fuzz kernel | not started | | |
| N4-T02 crasher-collection loop | not started | | |
| N5-T01..T03 capture corpus | not started | | |
| N6-T01..T04 F2 harnesses | not started | | |
| N7-T01..T03 syzkaller | not started | | N7-T02 partially answered out of order by N0-T02 |
| N8-T01..T02 decoder harness | not started | | |
| N9-T01 first posting | not started | | |

## N0-T02 verification log

Every row of the plan's trust table, checked against v7.4-rc4
(`b6a9fa34ce41`) — the same commit the flake's `linux-src` input pins —
so every line number below is the pin's.

| surface | entry point(s), verified | result |
|---|---|---|
| Client RPC replies | `call_decode` (net/sunrpc/clnt.c:2674) → `rpc_decode_header` (:2772); per-op decoders `nfs2_xdr_dec_*` (fs/nfs/nfs2xdr.c:797), `nfs3_decode_dirent` (nfs3xdr.c:1964), `nfs4_xdr_dec_*` (nfs4xdr.c:6298, e.g. `nfs4_xdr_dec_layoutreturn` :7504), `decode_read_plus` (nfs42xdr.c:1081), `filelayout_decode_layout` (fs/nfs/filelayout/filelayout.c:643) | verified; plan's file list correct |
| Server RPC requests | `svcxdr_init_decode` (net/sunrpc/svc.c:1732, :1803) → `nfsd_dispatch` (fs/nfsd/nfssvc.c:1025) → `nfs3svc_decode_*` (fs/nfsd/nfs3xdr.c:535) / `nfsd4_proc_compound` (fs/nfsd/nfs4proc.c:3284) | verified |
| GSS token parsing | `svcauth_gss_accept` (net/sunrpc/auth_gss/svcauth_gss.c:1642), `gss_verify_mic` call sites (:734, :905), `gssx_dec_*` (net/sunrpc/auth_gss/gss_rpc_xdr.c:62) | verified |
| Mount option parsing | `nfs_init_fs_context` (fs/nfs/fs_context.c:1692), `nfs_fs_context_parse_param` (:588), `nfs_get_root` (fs/nfs/getroot.c:38); nfsd's control fs: `nfsd_init_fs_context` (fs/nfsd/nfsctl.c:1374) — added to the trust table | verified; `nfs_parse_mount_options` no longer exists — the fs_context conversion removed it, so the legacy `mount(2)` path arrives through `nfs_fs_context_parse_param` too (nothing to correct in the plan, recorded here because the legacy name still appears in older CVE writeups) |
| NFSv4 idmap / DNS | `nfs_idmap_request_key` (fs/nfs/nfs4idmap.c:279), `dns_query` call (fs/nfs/dns_resolve.c:28) | verified |
| rpc cache upcalls | `qword_get` (net/sunrpc/cache.c:1279), `cache_parse` callback dispatch (cache.c:922), genl `sunrpc_nl_ip_map_set_reqs_doit` (net/sunrpc/netlink.c:56) | verified |
| nfsd netlink admin | `nfsd_nl_threads_set_doit` (fs/nfsd/nfsctl.c:1703) and the other handlers — **in nfsctl.c, not nfssvc.c** | plan corrected (the plan's trust table cited "handlers in nfssvc.c") |
| sysctls and procfs | `nfs_cb_sysctls` (fs/nfs/sysctl.c:17), `write_threads` (fs/nfsd/nfsctl.c:424) and the `nfsdfs_files` table | verified |

Corrections applied to the plan by this pass:

- the nfsd netlink handlers' file (nfssvc.c → nfsctl.c);
- a tenth trust-table row for the nfsd control filesystem itself
  (`fsopen("nfsd")` → `nfsd_init_fs_context`), absent from the first
  draft;
- the fsopen description question (open question 3) resolved — see the
  decision log.

The plan's Kconfig assert list was also verified against v7.4-rc4, since
N1-T01 turns it into build assertions: `NFS_FS`, `NFS_V2`, `NFS_V3`,
`NFS_V3_ACL`, `NFS_V4`, `NFS_V4_2`, `PNFS_FILE_LAYOUT`,
`PNFS_FLEXFILE_LAYOUT`, `NFSD`, `NFSD_V2`, `NFSD_V4`, `NFSD_PNFS`,
`NFS_LOCALIO` (bool, fs/Kconfig:386), `LOCKD` (fs/Kconfig:358 — there is
no `fs/lockd/Kconfig`; the symbol lives in the top-level file, alongside
`LOCKD_V4`), `SUNRPC`, `SUNRPC_GSS` (net/sunrpc/Kconfig:6),
`RPCSEC_GSS_KRB5` (net/sunrpc/Kconfig:19). All present as named. N1-T01
should add `NFS_V4_0` (fs/nfs/Kconfig:100) to the list — it gates the
NFSv4.0-specific client code and the plan's first draft omitted it.

## N1 log (compile database)

Built 2026-12-19 from the flake's `linux-src` pin (v7.4-rc4
`b6a9fa34`), `make -s LLVM=1 allmodconfig` → `olddefconfig` → the
symbol assert pass → `make -j24 fs/nfs/ fs/nfsd/ fs/nfs_common/
fs/lockd/ net/sunrpc/` → `gen_compile_commands.py`. BuildPhase 49 s,
fixup 31 s, `compile_commands.json entries: 174`.

The N1-T02 verification (`load_units` logic replayed over the DB,
against `find` over the local pin tree):

- **174 entries, all inside the five trees** (0 outside — the regex
  composes to `(?:fs/nfs|fs/nfsd|fs/nfs_common|fs/lockd|net/sunrpc)/.*\.c$`).
- minus the four xdrgen files caught by the `_gen.c` regex
  (`fs/nfsd/nfs{2,4}xdr_gen.c`, `fs/lockd/nlm{3,4}xdr_gen.c`):
  **170 units**, which is what the report checked.
- The pin tree has 172 non-generated `.c` files in the five trees; two
  have no compilation unit of their own, both explained:
  - `fs/nfs/nfs42xdr.c` is `#include`d by `fs/nfs/nfs4xdr.c:7700` — a
    source include, so its functions are compiled (and scanned) inside
    the nfs4xdr.c TU. No coverage loss.
  - `fs/nfs/nfsroot.c` is gated on `CONFIG_ROOT_NFS`, which
    `depends on NFS_FS=y && IP_PNP` (fs/nfs/Kconfig:177-179) — not
    satisfiable under allmodconfig (NFS_FS=m). The `nfsroot=` boot
    cmdline parser is the only loss; it is a boot-time surface, and
    the mount-option surface (`nfs_init_fs_context`) covers the
    same parser family. Recorded, accepted.

## N2 log (rules, fixtures, first report)

The rules were enumerated by reading the tree, not from the plan's
candidate table — which the reading disproved in one place (see
the decision log). [rules/nfs.json](../../nix/borrir/driver/rules/nfs.json)
carries 19 rows: the shared allocator core copied from kernel.json
(kmalloc/kmemdup/vmalloc/kfree/krealloc/kmem_cache_free), the genl
reply chain this scope actually uses (`genlmsg_new`→`nlmsg_new`→
`alloc_skb`→`__alloc_skb`, `genlmsg_reply`, `genlmsg_unicast`), and
nine NFS pairs, each cited in its row:

| pair / annotation | site (v7.4-rc4) | call sites in scope |
|---|---|---|
| `xprt_alloc` → alloc / `xprt_free` → frees 0 | net/sunrpc/xprt.c:1911 / :1945 | 6 / 19 |
| `nfs_commitdata_alloc` → alloc / `nfs_commit_free` → frees 0 | fs/nfs/write.c:72 / :86 | 4 / 2 |
| `nfs_pgio_header_alloc` → alloc / `nfs_pgio_header_free` → frees 0 | fs/nfs/pagelist.c:681 / :713 | 4 / 3 |
| `nfs_alloc_fattr\w*` → alloc / `nfs_free_fattr` → frees 0 | fs/nfs/inode.c:1805 / include/linux/nfs_fs.h:482 (static inline) | 27 / 30 |
| `nfs4_label_alloc` → alloc / `nfs4_label_free` → frees 0 | fs/nfs/inode.c:364 / nfs_fs.h:472 (static inline) | 5 / 5 |
| `nfs_alloc_fhandle` → alloc / `nfs_free_fhandle` → frees 0 | fs/nfs/inode.c:1835 / nfs_fs.h:487 (static inline) | 9 / 7 |
| `rpc_new_task`/`rpc_run_task` → alloc / `rpc_put_task(_async)?` → frees 0 | net/sunrpc/sched.c:1140, clnt.c:1314 / sched.c:1227,:1233 | 3+29 / 35 |
| `kvfree_call_rcu` → frees 1 | include/linux/rcupdate.h:1084→:1117 (the `kfree_rcu` expansion) | 22 (`kfree_rcu` sites) |
| `genlmsg_new` chain → alloc | include/net/genetlink.h:611 | 8 (fs/nfsd/nfsctl.c) |

Deliberately **not** annotated, with the reasons in the rules file:
`rpc_malloc`/`rpc_free` (task-indirected — the buffer is stored in
`task->tk_rqstp->rq_buffer`, so neither the return nor parameter 0 is
the buffer), `svc_create`/`svc_destroy` (`svc_destroy` takes the
`&serv` slot and NULLs it — the destroy(&w) shape, an N3 adjudication
question), the refcount get/put pairs (`svc_xprt_get/put`,
`gss_mech_get/put`, `xprt_put`, `put_nfs_open_context`) — the plan's
decision, the queue adjudicates — and `mempool_alloc`/`mempool_free`
(all 10 sites are inside wrapper bodies that are either annotated
wholesale or left alone).

Zero-site shared rows from kernel.json were dropped rather than
carried dead (the N2-T01 gate is per row): `sock_kmalloc`,
`sock_kfree_s`, `skb_free_datagram`, `netlink_unicast`/`broadcast`/
`dump_start`, `nlmsg_unicast`/`multicast`, `rtnl_unicast`, `nla_strdup`,
`neigh_lookup`/`neigh_release`, `fib_create_info`/`free_fib_info`.
One subtlety the enumeration surfaced: "zero sites" greps undercount
static-inline header functions, which expand inside every calling TU —
`genlmsg_unicast` has no `.c` call site but is called from the inlined
`genlmsg_reply` bodies (6 sites), and the `genlmsg_new` chain is all
inline. Those rows were kept for the names the chains actually call.

**The first report** (`nix build .#borrir-nfs`, 2026-12-19):

```
files=170 checked=170 failed=0 functions=17597
findings=2470 review=73 fp-classified=2397
     5 E0002   111 E0003   161 E0004    16 E0005
   192 E0006   907 E0007     3 E0008  1075 W0001
```

17,597 functions — inside the plan's 15,000–20,000 budget. The queue
shape matches the plan's prediction: the E0007 share is the largest of
any check (907; the async task hand-off — `rpc_run_task` tasks freed
in callbacks — plus the blocklayout read/write paths), the 16 E0005s
are the stack-`calldata`-into-`rpc_task_setup` idiom, and the 5 E0002s
include the lockd `*_find_lockowner` refcount shapes the plan said
would land in review by design. The 73 review rows are N3's input.

## N3 log (adjudication)

Every row of the 73-row queue read against the tree (the local pin
checkout at v7.4-rc4), sunrpc → nfsd → nfs, with the -O0 IR of every
affected unit reproduced locally for the shapes that needed it. The
outcome: **one real finding** — [C1, `nfs4_try_migration` kfree()s
uninitialized memory and leaks the fattr on allocation failure](upstream/kernel-try-migration-fattr-leak/)
(the queue's `nfs4state.c:2168` E0007 row) — and 62 rows classified as
proven FP shapes, leaving **11 rows**: the finding plus the 10-row
by-design residue below.

The 62 rows landed in 14 new postfilter shapes plus one rules fix
(each keyed on IR-observable features, each pinned by a synthetic
fixture row in `selftest_fp.py` — 17 new rows; the shared selftests of
all three corpora — iproute2, kernel, nfs — pass with 0 failures, so
the netlink corpora inherit the engine changes without a single
regression; several rows needed a *combination* of shapes, noted
where it happens — the row totals come from coverage.txt, the
authoritative count):

| shape | refutes (rows) | the proof |
|---|---|---|
| `genlmsg_multicast_netns` `frees: 2` (rules/nfs.json, before the nla_/genlmsg_ borrows row) | sunrpc_cache_notify, nfsd_cache_notify (2) | the netns variant takes the family pointer first, so the skb is param 2; kernel.json's single multicast row has param 1 — the same wrong-parameter class as its `kvfree_call_rcu`, **flagged to the netlink corpus, not fixed here** |
| IS_ERR error-range guard (E0007) | tls_probe, rpc_call_sync, rpc_call_async, rpc_ping_noreply, nfs4_run_open_task, _nfs4_proc_open_confirm, nfs4_do_close, _nfs4_proc_delegreturn, _nfs4_do_setlk, nfs41_free_stateid, nfs4_proc_layoutreturn, nfs4_call_sync_custom, nfs42_proc_layoutstats_generic, nfs42_proc_layouterror, nfs_initiate_commit, nfs_do_call_unlink (16) | the `uge (ptrtoint chainval), -4095` branch: on the error edge an alloc-rule callee returned an ERR_PTR — nothing was allocated |
| ZERO_OR_NULL_PTR guard (E0007) | part of the svcauth_gss_legacy_init refute (the in_token failure edge) | the `ule ..., 16` branch: NULL and the zero-size sentinel band are not allocations either; combined with the same-module consumer below, the row's every path refutes |
| same-module aggregate consumer (E0007) | svcauth_gss_legacy_init ×6, rsc_parse (7) | the callee (rsi_free; rsc_free → free_svc_cred, transitively) loads the slot's field and passes it to a frees rule on every path — the gep paths compared zero-stripped, because a chained `&a->b->c` spells one more leading 0 per hop than a flat gep |
| re-tested-equality facts (E0007) | cache_do_upcall ×6 (together with the phi value-facts below) | `ret != -EAGAIN` then `ret == -EAGAIN` are the same comparison under different SSA names; only comparisons tested at 2+ branches carry facts, or the DFS state cap blows |
| phi constant-incoming value facts (E0007) | cache_do_upcall ×6 (the else-arm's stored `-11` feeding the merged phi) | entering the phi's block on an edge, the phi's value is that edge's incoming constant, which decides the branch outright |
| inline-asm xchg hand-off (E0007) | nfs_netns_identifier_store (1) | `xchg(&c->identifier, p)` is an asm at -O0; the value swaps into memory — the same hand-off as a store |
| intrusive-list backlink (E0005) | the list.h:174 cluster: nfs4_laundromat, nfsd4_async_copy_reaper, __destroy_client, cache_clean_deferred, nfs4_state_shutdown_net, cache_revisit_request, pnfs_layout_collect_deviceid_refs_byserver, xprt_setup_bc (8) | `list_add(new, &stack_head)` writes the head's address into the added node's prev/next — keyed on the `__list_add_valid_or_report(new, prev, next)` debug call's arguments; the node leaves the list before either dies, the list discipline's own invariant |
| container hand-off (E0005) | rpcb_register_call, nfsd, _nfs42_proc_fallocate ×2, _nfs42_proc_clone ×2, _nfs4_proc_symlink, nfs3_proc_symlink (8) | the stack address is stored into an aggregate (a caller parameter, a stack local, or a heap object such as nfs3's createdata) that the same function then hands to a callee — borrIR already grants direct call arguments this treatment (--escape-on-call); the shape extends it to addresses riding inside a passed container |
| parent + embedded through a phi selector (E0003) | rpc_new_client (1) | `timeout = args->timeout ? : &clnt->cl_timeout_default` selects into the other argument's base on one edge; borrIR proved the alias on the reported path |
| same const global twice (E0003) | xs_format_peer_addresses ×5 | `.str.N` and `.str.N` both alias `.str.N` — the same-pointer rule's @-global spelling, immutable globals verified against their definition |
| same whole object through phis/loads (E0003) | nfs3_set_acl (1) | dfacl == acl through the retry/error phis — `setacls(inode, acl, acl)` is the deliberate same-pointer call |
| memcpy self-assignment (E0006) | cache_wait_req (1) | COMPLETION_INITIALIZER_ONSTACK materialises as memcpy(&c, &c, sizeof(c)) after init_completion |
| swap group (E0006) | sort_pacl_range (1) | the compiler-generated swap()'s array-for-array leg, between a fill and a drain through one stack temp |
| `readnone` spelling (E0004) | kmap_local_folio (1) | the forwarded-readonly shape's regex only knew `readonly`; clang 22 spells kmap_local_folio's folio parameter `readnone` |

The 10-row by-design residue (each re-read before accepting):

| row | why it stays |
|---|---|
| clntproc.c:123, svclock.c:369 [E0002] | the lockowner publish-or-free idiom — the refcount borrIR cannot see; the plan's predicted residue, the `neigh_delete`/`nlmsg_notify` precedent |
| inode.c:1184 [E0002] | nfs_get_lock_context — the same publish-or-free shape |
| blocklayout.c:320, :440 [E0007] | `bl_submit_bio(bio)` returns its param or ERR_PTR and the callers discard it; the annotation grammar has no "returns its argument", and borrIR defaults unannotated pointer returns to owned allocations — recorded as a modeling boundary |
| nfs4file.c:181, :184 [E0008+E0002] | the `goto retry` loop: the freed value flows around the back-edge as a phi input, but the re-allocation precedes every use; borrIR's slot tracking is not loop-carried |
| nfs4xdr.c:3020 ×2, :3021 [E0008×2+E0002] | `krealloc` is modeled `frees: 0` + `returns: alloc`, but on failure krealloc leaves the original untouched — the null-check-and-reuse pattern reads as a double-free. The rule is kernel.json's verbatim (the same boundary is latent there); no annotation can express "frees param 0 only on success" |

Two engine gaps were found and fixed on the way (found by the queue,
fixed in the shared postfilter, pinned by fixtures): the E0007 DFS
state cap blew on any function with a few dozen branches — facts are
now carried only for re-tested conditions, a pure state bound, never a
widening — and mixed fact keys needed a repr-stable sort. The
iproute2/kernel selftests passing unchanged is the no-regression
evidence for both.

### N3 notes for the netlink corpus

Two latent rule bugs in `rules/kernel.json` surfaced through the NFS
adjudication and are **flagged there, deliberately not fixed here**
(the netlink corpus's queue owns them): `kvfree_call_rcu` frees
parameter 1, not 0 (its `kvfree\w*` row claims the name first — every
`kfree_rcu` free is invisible to that scan), and
`genlmsg_multicast_netns` consumes parameter 2, not 1. The NFS
postfilter engine changes also mean the kernel and iproute2 reports
will classify more on their next rebuild — an improvement, but their
frozen queue numbers are pre-engine-change by construction.

## Decision log

- **2026-12-19, N2-T01 — the plan's rpc_malloc/rpc_free candidate is
  not a rule.** The candidate table said "task buffer pair" — the tree
  says `rpc_malloc(struct rpc_task *task)` returns `int` and stores the
  buffer in `task->tk_rqstp->rq_buffer` (net/sunrpc/sched.c:1053), and
  `rpc_free(struct rpc_task *task)` frees that field (:1083) — the
  hand-off goes through a struct field, invisible to borrIR's
  parameter/return model, and annotating `rpc_free` `frees: 0` would
  falsely mark the *task* freed. No rule; the plan's table is corrected.
  The plan's second candidate, `xprt_alloc_bc_request`/
  `xprt_free_bc_request`, does not exist under those names (the lookup
  is `xprt_lookup_bc_request`, net/sunrpc/backchannel_rqst.c:365, and
  the release is `xprt_free_bc_request` → an indirect `ops->bc_free_rqst`
  — a pool put-back, not a free). Also no rule.
- **2026-12-19, N2-T01 — `kvfree_call_rcu` is `frees: 1`, and
  kernel.json shadows it with the wrong parameter.** Every `kfree_rcu(p, rhf)`
  expands to `kvfree_call_rcu(&p->rhf, p)` — the freed pointer is
  parameter 1. rules/kernel.json's kfree row (`kvfree\w*`) claims the
  name first with `frees: 0`, so the netlink scan models every
  `kfree_rcu` as freeing the *head*: real `kfree_rcu` frees are
  invisible and the head being marked freed can only produce spurious
  E0002s on its later uses. nfs.json lists the dedicated row before
  the kfree family (rule order is first-match-wins). **Flagged to the
  netlink corpus** — kernel.json + its fixtures want the same fix;
  that change belongs to that corpus's own queue, not this PR.
- **2026-12-19, N1 — open question 2 resolved by the default.** `nfs.nix`
  builds its own compile database (a second `LLVM=1` build of the same
  pin, 49 s buildPhase — the shared-build alternative would have saved
  less than a minute and coupled two corpora's cache keys), keeping
  kernel.nix byte-stable. The one-scan-one-module shape stands.

- **2026-12-18, out of band — the findings record scaffolded.** The
  netlink corpus
  ([docs/netlink/upstream](../netlink/upstream/README.md)) is the model
  for NFS findings writeups, so its conventions were absorbed and the
  mirror created ahead of the first finding:
  [docs/nfs/upstream/README.md](upstream/README.md) (index anatomy,
  finding-doc shape, C/S/P family IDs, posting discipline, the
  linux-nfs@ CC lists from MAINTAINERS, the "when a note is owed"
  rules) and a stub [email-log.md](upstream/email-log.md). It is empty
  by design — the first finding's row replaces the placeholder — and
  its "Location decision" section records the open choice between this
  directory and `kernel-nfs-*` rows in the netlink index (the plan and
  the scaffold both default to the separate record; the flip is cheap
  until the first finding is filed). A `summary.md` is deliberately not
  created: the netlink one exists because the corpus had tiers to
  prioritize; one is owed here when N3's first adjudicated findings
  exist.

- **2026-12-18, before the PR — the plan was reworked to `main`'s
  canonical borrIR layout.** The session's working checkout turned out to
  be 195 commits behind `origin/main` (branch `gobridge/fdb-write`, based
  at `f51b5caad`) and carried a staged, never-pushed borrIR restructure
  (`borrir.nix`/`compile-db-*.nix`/`roots.nix`) that `main` had since
  superseded with a different evolution
  (`nix/borrir/{iproute2,kernel}.nix`, adjudication rounds `0e8b93c58`,
  `abcec5d63`, `24913bda4`, `09fdb946c`, and
  [borrir-scope.md](../netlink/borrir-scope.md) — the kernel queue at 25
  review rows). The plan and this ledger were therefore re-referenced to
  `main`'s real state: the flake's `linux-src` pin (torvalds/linux
  v7.4-rc4 `b6a9fa34` — the same commit the local tree and every line
  number here are from) instead of a `kernel/…/source.json` that exists
  only in the stale checkout; `nix/borrir/kernel.nix`'s `rootDirs`/
  `rootFiles` instead of the staged `roots.nix`; `driver/rules/` and
  `driver/fixtures/` paths; the `borrir-nfs` target name (main's
  `borrir-kernel` family) instead of `borrir-kernel-nfs`; and the
  adjudicated-postfilter reality instead of the staged tree's
  unadjudicated run numbers. The staged restructure stays untouched in
  the user's tree; it is not part of this PR.
- **2026-12-18, N0-T02 — open question 3 resolved early.** syzkaller's
  `sys/linux/filesystem.txt` (master, checked 2026-12-18) answers it
  completely:
  - `fsopen(type ptr[in, string[filesystem]], ...)` — the fs name comes
    from the `filesystem` string group, and that group contains `"nfs"`,
    `"nfs4"` and `"nfsd"`. NFS option parsing is therefore reachable
    through the existing generic description, no syzkaller patch needed.
  - `fsconfig$FSCONFIG_SET_STRING(fd fd_fscontext, ..., key ptr[in,
    string], value ptr[in, string], ...)` — key and value are free
    strings, so arbitrary key/value pairs reach `nfs_fs_context_parse_param`.
  - `mount$nfs` / `mount$nfs4` legacy descriptions exist, with `opts
    ptr[in, fs_options[stringnoz]]`; syzkaller's own TODO (filesystem.txt
    lines 39-41) acknowledges the source shape and missing server
    setup, so these exercise option parsing and nothing after it.
  Consequence recorded for N7: the option-parsing surface needs no
  description work; the *mounted-NFS* surface does (or an in-guest server
  that mounts survive), which stays N7-T02's real question. The plan's
  open question 3 and F1 section are updated to say this.
- **2026-12-18, N0-T01 — plan recorded the deferred decisions as open
  questions** (1-5 in the plan). Open question 3 is since resolved; the
  others remain open as written.

## Next action

The user decides on C1 (recorded, not sent — the corpus's ground rule
6): post it to linux-nfs@ as the first NFS-corpus series, or hold it.
On the engineering side the next plan task is **N4-T01** (the
KASAN+KCOV fuzz kernel that boots in a microVM) — nothing between N3
and N4 remains open. Open questions 1, 4 and 5 are still open; the
netlink corpus owes itself the two kernel.json rule fixes the N3 log
flags (`kvfree_call_rcu`, `genlmsg_multicast_netns`) plus the queued
`kernel/inet-diag-all-netns` flake-check breakage on `main` (its
`nix/tests/inet-diag-stock-reuse.nix` references a patch file that was
never committed — see PR #482's notes).
