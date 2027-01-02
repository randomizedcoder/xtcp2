# NFS subsystem analysis status

Last updated: 2027-01-02.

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
| N4-T01 fuzz kernel | **done** | [the N4 log](#n4-log-fuzz-kernel), the decision log's trap entries 1-11, `nix/kernel/nfs-fuzz.nix` | kernel7 (torvalds v7.4-rc4, allmodconfig minus 11 evidence-pinned traps, KASAN/KCOV/full NFS on) boots in the microVM; the reproducer's splat is collected via serial; `vm-nfs-fuzz-boot` check green in the sandbox (5 sentinels; evidence run 20261222T114429Z) |
| N4-T02 crasher-collection loop | **done** | [the N4 log](#n4-log-fuzz-kernel), the decision log's 2026-12-31 entry, `nix/kernel/nfs-fuzz.nix`, `nix/checks/nfs-fuzz-loop-harness.nix` | the loop boots the guest once per row of its case table, classifies each run from its serial log (`kasan`, `oops`, `panic`, `timeout`, `ok`), records each crash signature once with a hit count and the kernel config's sha256, and boots the next run whatever the last did; KVM evidence run `20261231T021833Z` (7 runs, 5 crash runs into 4 records, the run after the panic booted, the hang cut off at its budget); the stub-guest harness check is 13 rows and needs no kernel; the sandboxed `vm-nfs-fuzz-loop` check is green |
| N5-T01..T03 capture corpus | **done** | [the N5 log](#n5-log-capture-vm), the decision log's 2026-12-31 and 2027-01-01 N5 entries, `nix/kernel/nfs-capture.nix`, `tools/nfsreplay`, [pkg/nfswire/testdata](../../pkg/nfswire/testdata/) | seven captures of the stock kernel's client (NFSv3, NFSv3 `nordirplus`, NFSv4.1 under AUTH_SYS, krb5i, krb5 and krb5p), 11 MB, with a manifest and a per-message index, checked into `pkg/nfswire/testdata/`; `tools/nfsreplay` replays `nfsv3` and `nfsv41-sys` to a client in a second guest, which mounts them and reads the capture workload's files back whole: every NFSv3 call is answered from its own record, 43 of 67 NFSv4.1 calls likewise and the rest from the record of the same file or from the bytes the capture's READ replies hold; evidence runs `20270101T030745Z` to `031350Z` on KVM (4 runs, 6 sentinels each, no failure), the sandboxed `vm-nfs-replay` and `test-nfswire` checks green |
| N6-T01 XDR field walker | **done** | [the N6 log](#n6-log-f2-harnesses), the decision log's 2027-01-01 N6 entry, `tools/nfsxdr`, `tools/nfsxdr/xdr/`, `tools/nfsreplay/walk_test.go` | the 1,964 program payloads of the seven captures walked to their last byte; `test-nfswire` runs the walker's unit rows and the corpus walk |
| N6-T02 raw RPC runner against nfsd | **done** | [the N6 log](#n6-log-f2-harnesses), the decision log's 2027-01-02 N6-T02 entry, `tools/nfsrpc`, `tools/nfsfuzz`, `tools/nfsreplay` `seeds`, `nix/kernel/nfsd-fuzz.nix` | the 13 hand-crafted shapes each answered as the kernel is known to answer them, 644 seeds each answered by a reply that parses, 2,000 seeded mutations with no memory error reported: evidence run `20270102T024622Z`, the `vm-nfsd-fuzz` check green with 5 sentinels |
| N6-T03 reply-side proxy | **done** | [the N6 log](#n6-log-f2-harnesses), the decision log's 2027-01-02 N6-T03 entry, `tools/nfsmutate`, `tools/nfsreplay/mutate.go`, `nix/kernel/nfs-client-fuzz.nix` | the fuzz kernel's client reading the capture's export from the replay server with its replies changed: the controls read without an error, `short-readdir` and `status-unknown` are clean refusals the same on two runs, 24 and 14 seeded changes in the first run, each failure an I/O error; no KASAN report or oops: evidence runs `20270102T122507Z` and `20270102T135851Z`, the `vm-nfs-client-fuzz` check |
| N6-T04 Go fuzz targets | not started | | |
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
## N4 log (fuzz kernel)

**N4-T01** — done 2026-12-22. Kernel7 = torvalds v7.4-rc4 `b6a9fa34ce41`
built from allmodconfig with 11 evidence-pinned traps disabled (all
in [the decision log](#decision-log); the deep dives are the
2026-12-20 through 2026-12-22 entries): MODULE_SIG and its
lockdown/IMA-modesig select-pin chain, SERIAL_8250=m's dead console,
FTRACE's boot livelock, KCOV_SELFTEST's guest panic, OF_UNITTEST's
boot BUG + KFENCE softlockup + DEBUG_TEST_DRIVER_REMOVE,
BINFMT_SCRIPT=m's ENOEXEC /init, KGDB and its boot test suite (the
kernel_clone breakpoint storm — four days of boot mysteries in one
config line), the allmodconfig LSM zoo, KALLSYMS_SELFTEST's 19-min
O(n²) grind, the crypto test manager's 60s-per-algorithm stalls.
KASAN (generic, inline), KCOV, BTF/DWARF5 and the full NFS set
(client+server+localio+krb5) stay on. The runtime fixes (not
cconfig): initrd closure laundering of the `.ko` via
`__structuredAttrs` + `unsafeDiscardReferences.out`, `ima_appraise=off`
in `-append` (IMA appraisal was the EPERM that survived the LSM purge
— `IMA_APPRAISE_REQUIRE_MODULE_SIGS`), a ring-wrap-tolerant dmesg
grep in the init, and `reboot -f` instead of `poweroff -f` (this
kernel's ACPI S5 path wedges QEMU 11.1.2 open past the check
timeout). Check green in the sandbox: 5 sentinels, ~23s per boot under
KVM; evidence run `20261222T114429Z`.

**N4-T02** — done 2026-12-31. The loop (`nfs-fuzz-loop`, in
[nix/kernel/nfs-fuzz.nix](../../nix/kernel/nfs-fuzz.nix)) is one shell
script around the boot guest's launcher: one boot per row of
[loop-cases.tsv](../../nix/kernel/nfs-fuzz-repro/loop-cases.tsv),
each cut off by a run budget (120s under KVM, 600s under TCG, where a
boot takes ~3 minutes), classified from its own serial log by the
severest line it printed — `panic`, then `oops`, then `kasan`; else
`ok` on the reproducer's pass marker; else `timeout` on the budget's
exit — and each crash signature recorded once under `crashes/<signature>/`
(the first run's serial log, an `info.txt` naming the case, the first
run and the kernel config's sha256, and a hit count). `runs/NN-<case>/`
keeps every run's log; `index.tsv` has one row per run. The synthetic
reproducer gained a `case=` parameter with one shape per outcome —
`uaf`, `oob`, `oops` (a NULL read: the oops kills insmod, the guest
keeps going), `panic`, `hang`, `clean` — so the table exercises every
path the loop owns, the row that must survive a panic included. On KVM
the table takes six minutes: evidence run `20261231T021833Z`, 7 runs,
5 crash runs into 4 records (the repeated `uaf` counted twice), the
run after the panic booted, the hang cut off at its budget. Under TCG
on this host (`--accel=tcg`) the same table takes 32 minutes, boots
of 170-285s: evidence run `20261231T032118Z`. Two
checks: `nfs-fuzz-loop-harness` drives the loop with a stub guest —
13 rows, no kernel to build — and `vm-nfs-fuzz-loop` is the same
script on the real guest, sandboxed. The decisions behind the shape
are in [the decision log](#decision-log), 2026-12-31.

## N5 log (capture VM)

**N5-T01** — done 2026-12-31. The capture guest
([nix/kernel/nfs-capture.nix](../../nix/kernel/nfs-capture.nix)) is a
stock kernel from the pin — tinyconfig plus the NFS client and server,
ext4, virtio and packet sockets — with one guest running nfsd and the
client on its own loopback, so the server's seeded files and the
client's mount share a tree. The export is ext4 on a virtio disk
(`rw,async,no_subtree_check,no_root_squash,fsid=0`), with a second,
tmpfs export at `/export/seed/other` (fsid=1). Three captures, each on
lo from before the mount to after the unmount: NFSv3 over AUTH_SYS,
NFSv4.1 over AUTH_SYS, and the NFSv3 mount again with `nordirplus`, the
option that makes the client send READDIR where its default is
READDIRPLUS. The workload
([workload.sh](../../nix/kernel/nfs-capture/workload.sh)) is 84 checked
steps in its full profile: uncached reads of server-seeded files (one
larger than a reply, a sparse one, a symlink, a directory of many
entries, a file the caller may not open), writes stable and unstable
with the COMMIT of the unstable ones, re-reads after a cache drop,
every metadata change, links and renames, removals, a FIFO, ACCESS as
an unprivileged caller, and record locks after a delegation recall.
Each step prints `ok` or a `NFS_WORKLOAD_FAIL` line, and a step whose
failure is the protocol's answer is checked to fail. The captures
were verified with tshark, not from the guest's own account: NFSv3
carries all 22 procedures across its two captures (READDIR only in the
`nordirplus` one), with 8 FILE_SYNC WRITEs, 2 UNSTABLE ones and the
COMMIT of those; NFSv4.1 carries SEQUENCE, PUTFH, GETATTR, ACCESS,
GETFH, OPEN, LOOKUP, READ, WRITE, COMMIT, DELEGRETURN, CLOSE, REMOVE,
RENAME, LINK, CREATE, SETATTR, READLINK, READDIR, LOCK, LOCKU,
FREE_STATEID, EXCHANGE_ID, CREATE_SESSION, DESTROY_SESSION,
DESTROY_CLIENTID, RECLAIM_COMPLETE and SECINFO_NO_NAME, and the
callback channel carries CB_SEQUENCE, CB_RECALL and CB_RECALL_ANY; the NLM and statd
programs are on the wire for the record locks. Evidence run
`20261231T111612Z` on KVM, about two minutes; the sandboxed
`vm-nfs-capture` check is green with 8 sentinels. The decisions are
in [the decision log](#decision-log), 2026-12-31.

**N5-T02** — done 2026-12-31. The same guest now takes three captures
under RPCSEC_GSS: NFSv4.1 with `sec=krb5i` (the whole workload), and
with `sec=krb5` and `sec=krb5p` (the directory steps only, about 45 KB
each). The decision the plan left open is settled as a keytab in the
guest: the guest runs its own KDC (`krb5kdc`, realm `NFSCAP.TEST`), the
server's keytab holds the machine principal `nfs/cap`, and the two
legacy daemons `rpc.svcgssd` (server) and `rpc.gssd` (client) do the
GSS work; no gssproxy is needed, and the capture kernel needed no
option added. The workload has a third profile, `gss`, in which two
steps have the other outcome from AUTH_SYS: a user with no ticket is
refused even a world-readable file, and a chown names a user that
exists, because owners travel as names. Verified with tshark: the krb5i
capture is 208 RPCSEC_GSS calls under the integrity service with the
operations readable by name (the same set as the AUTH_SYS walk); krb5
has 35 calls under the authentication-only service and krb5p has 33
under privacy, where no payload is readable; both carry the same 14
integrity-protected calls, the ones the protocol protects whatever the
mount's service. The AUTH_SYS NFSv4.1 capture changed shape with the
GSS export: the client now opens its session under krb5i, asks
`SECINFO_NO_NAME` and continues under AUTH_SYS (decision 7). Evidence
run `20261231T193649Z` on KVM, about two and a half minutes; the
sandboxed `vm-nfs-capture` check is green with 14 sentinels.

**N5-T03** — done 2027-01-01. The seven captures are checked into
[pkg/nfswire/testdata](../../pkg/nfswire/testdata/) (11 MB) with a
manifest — the kernel's commit, each capture's SHA-256, size, frames,
mount options, call and reply counts, procedures per program and
phases — and a JSON-lines index with one line per RPC message
([README](../../pkg/nfswire/testdata/README.md)). The replay server is
[tools/nfsreplay](../../tools/nfsreplay/), a Go program on the standard
library alone (about 2,500 lines, 36 tests): `nfsreplay index` writes
and checks the manifest and the indexes, and `nfsreplay serve` binds
the ports the capture's server used and answers a kernel client's calls
from the capture, so the mount needs nothing else. A call is answered
from its own record when its bytes, less the words that differ per call
or per boot, are the captured call's; otherwise a READ is answered from
the bytes the capture's READ replies hold for that file, since a read's
size is the client's timing, not the workload's; otherwise from the
next record of the same file. Every reply carries the call's transaction
id, session and slot. The replay guest
([nix/kernel/nfs-replay.nix](../../nix/kernel/nfs-replay.nix)) is the
capture guest with the replay server in place of nfsd; it mounts
`nfsv3` and `nfsv41-sys` and reads the capture workload's files back
whole: `table.txt` (938,895 bytes over many READs), the 1 MiB sparse
`hole.bin`, `small.txt`, the symlink and the 40 entries of `many`, each
checked by content. NFSv3 replays with every one of 61 calls answered
from its own record; `nfsv41-sys` with 43 of 67 so answered, 18 from
content and 6 from the same file's record, its session opened under
krb5i as the capture's was. The one failure of the first runs was a
request the capture never made — a directory delegation asked of
`many`, because the replay's shell listed it twice where the workload's
had listed it once — and it is now answered with the record of the same
GETATTR and a recorded grant (decision 4). Four runs on KVM from
`20270101T030745Z` to `031350Z`: PASS, 6 sentinels, no failure; the
sandboxed `vm-nfs-replay` and `test-nfswire` checks are green.

## N6 log (F2 harnesses)

- **2027-01-01, N6-T01 — the XDR field walker** is
  [`tools/nfsxdr`](../../tools/nfsxdr): a parser of the RPC language
  (RFC 4506 section 6) into type definitions, and a walker that decodes
  bytes by a type into a tree of fields, each naming where a value lies
  and how long it is. A walk that fails names the members down to the
  value and the byte where the bytes stop matching the type, and returns
  the tree walked so far. The definitions are in
  [`tools/nfsxdr/xdr/`](../../tools/nfsxdr/xdr/README.md), each from
  where its protocol's authors wrote it: RFC 5662 for NFSv4.1 and its
  callbacks, RFC 1813 for NFSv3 and its mount protocol, RFC 1833 for the
  port mapper, and the kernel's own `nlm4.x` and `fs/lockd/mon.c` for
  the lock manager and statd. What a file adds to its source is written
  in the file's header.

  The corpus is the check. `TestCorpusWalk` in `tools/nfsreplay` walks
  every program payload of the seven captures — 1,964 calls and replies,
  from the port mapper's GETPORT to NFSv4.1 compounds, clear and
  integrity-wrapped alike — to its last byte, and checks that the parts
  of every composite value tile it exactly. Not walked, because they are
  not program bytes: 64 payloads under the RPCSEC_GSS privacy service,
  which are encrypted, and 20 messages of a GSS context exchange, whose
  bytes are tokens. The unit rows are 41 for the parser, 41 for the
  walker, and 48 for the procedure tables and the constants, the latter
  checked against numbers known apart from the definitions.

  The corpus walk found four defects in the walker before a unit row
  existed for any of them, and the unit rows then found four more: a
  struct's members were all read at one offset, a variable array's
  elements at its count, an optional's value at its boolean, and
  `WalkAt` walked from byte 0 whatever offset it was given; a type used
  before its definition lost its name; a procedure listed by `Procs`
  came without its definitions; and the language's own types (`int`,
  `hyper`, ...) could not be walked by name. Each is fixed, with a row
  that holds it. The sandboxed `test-nfswire` check runs both packages'
  tests and is green.

  Running the repository's lint gate on the way in found it red on PR
  #548, and had been since that PR opened: 16 findings in the new replay
  tool, under `lint-baseline`, which is not one of the three sandboxed
  checks the N5 log names — unchecked errors, file modes looser than a
  scratch file needs, two spellings, a variable shadowing a builtin, and
  listeners without a context. None is in the baseline file: all are fixed
  in the tool. The walker package met the same gate before it was
  committed (15 findings of its own, among them one function doing every
  kind's decoding, now one method per kind), and the gate is green over
  the whole repository.

- **2027-01-02, after the merges — a false statement in the ledger, and
  a wrong constant it led to.** N5-T03 merged as `d5bd02e77` (PR #548)
  and N6-T01 as `6bbc52df3` (PR #555). PR #555 merged with a correction
  to this file, which is worth more than the lines it fixed. Its subject
  is three corrections: AUTH_SYS's credential is defined in RFC 1831's
  Appendix A, not its section 3.4; a definition file's header counts four
  size constants, not three; and — the one that matters — decision 2
  of the 2027-01-01 N6 entry, as first written, said the kernel numbers
  RPCSEC_GSS's DATA procedure and integrity service differently from RFC
  2203. It does not. RFC 2203 section 5 gives 0 and 2; Linux uses the
  same values. There was never a difference — it was written from memory,
  with the RFC not open.

  A citation wrong in one place is suspect in every other, so each one
  written for the walker and the replay was checked against its source
  (the RFCs' own text, and the kernel at the pin). Two more were wrong
  and are corrected: RPCSEC_GSS's flavour number is assigned in RFC 2203
  section 3, not 5.1; the mount protocol is RFC 1813's Appendix I, not
  its section 5.2. And one check found a wrong constant, not only a
  wrong citation. The replay tool took SEQUENCE's arguments to be 44
  bytes in minor version 2 — "minor version 1's, then the client id and
  the flags" — citing RFC 5661 section 2.10.1 and RFC 7862. RFC 5661
  section 18.46.1 defines `SEQUENCE4args` as the session id and four
  words, 32 bytes; RFC 7863 keeps that for minor version 2; the kernel's
  `encode_sequence` writes 32 bytes and has no branch on the minor
  version. No protocol or kernel has the longer form.

  Nothing could have found it. Every capture is minor version 1, so
  the corpus never took that branch; and the fixture `sequence42` built
  the longer form from the same belief, so the unit rows for minor
  version 2 passed — a fixture and the code agreeing on a number that
  came from nowhere. A replay of an NFSv4.2 capture would have read the
  operations of every compound twelve bytes on from where they begin:
  its keys, its content matching and its delegation matching alike.

  `seqArgsLen` is now 32 for every minor version; the fixture and the
  test row that asserted the longer form are gone; and a new test,
  `TestSequenceArgsLenAgainstDefinition`, walks a SEQUENCE through the
  walker by RFC 5662's NFSv4.1 definition and an excerpt of RFC 7863's
  NFSv4.2 definition, checking the tool's constant against both lengths.
  On the changed tree the sandboxed `test-nfswire`, `test-nfs-docs`,
  `lint-baseline` (no added finding in any gated tier) and `vm-nfs-replay`
  (6 sentinels) checks are green.

- **2027-01-02, N6-T02 — the raw RPC runner against the kernel's nfsd.**
  The server side of the wire mutation (the plan's F2): a raw ONC RPC
  client (`tools/nfsrpc`, the standard library alone, UDP and TCP with
  the record marking of RFC 5531 section 11) and the runner built on it
  (`tools/nfsfuzz`), run in a guest (`nix/kernel/nfsd-fuzz.nix`) whose
  kernel is the fuzz kernel — KASAN armed — with kernel nfsd serving a
  tmpfs export on the loopback under AUTH_SYS. The guest runs three cases
  and returns the runner's statistics on a disk: the hand-crafted
  requests (`shapes`), the capture corpus's own calls (`seeds`, written
  by `nfsreplay seeds`: 644 calls, the RPCSEC_GSS and wrapped ones
  left out), and a seeded run of mutations (`mutate`: one field changed
  at a time by the walker's reading of the arguments — a count put past
  what the bytes hold, a word at its largest, a bit flipped, a value cut
  off — or, one time in four, a byte changed with no regard to
  structure).

  What the kernel answered, on the first run (evidence run
  `20270102T024622Z`; the second run answered the same, which is what
  the seed is for). All 13 shapes got a reply that parses, and each is
  now recorded with the answer: the two NULL calls and an empty COMPOUND
  — a compound of zero operations, which RFC 5661 section 16.2.4
  contemplates — are `NFS4_OK`/`NFS3_OK`; a handle of four bytes is
  NFS3ERR_BADHANDLE; arguments that do not decode — a handle's length
  past the end of the call, an operation count past it, no arguments
  where a handle is due — are garbage-args refusals from the RPC layer,
  before NFS sees them; an undefined operation is NFS4ERR_OP_ILLEGAL,
  a compound that does not begin with SEQUENCE NFS4ERR_OP_NOT_IN_SESSION
  (RFC 5661 section 15.1.3.5), an unknown minor version
  NFS4ERR_MINOR_VERS_MISMATCH; and an unknown procedure or version is
  refused by the RPC layer. Every seed got a reply that parses: 8 ran
  and 636 are NFS errors — NFS3ERR_PERM, NFS3ERR_STALE and
  NFS4ERR_BADSESSION — because the capture's file handles and session
  ids were issued by another server, which is an answer and not a
  decoding failure. Of 2,000 mutations, 30 ran, 1,108 are NFS errors
  (NFS4ERR_BADXDR the most, 760) and 862 are garbage-args refusals; not
  one reply failed to parse, no connection was dropped, and the serial
  log holds no KASAN report, oops or panic. This is the plan's N6 done-when
  for this side: every known-bad shape is reproduced as a clean refusal,
  deterministically.

  Three things the work found on its way. The fuzz kernel has no virtio
  device until its modules are loaded — it is allmodconfig, in which
  virtio-pci and virtio-blk are modules — and it appraises modules by
  IMA without holding signatures for them; the guest now carries the four
  modules in its initrd and takes `ima_appraise=off` on its command line,
  as the boot guest does, rather than the kernel being rebuilt with them
  built in. The seed writer's first file names collided — one TCP frame
  can end a message and begin the next, so a frame's ordinal is not a
  message's — and `TestCorpusSeeds` caught it as 624 files for 644
  seeds; the names are the message's ordinal now. And the mutation
  generator offered a field no operator could change (a struct), which
  its test found as a division by zero; it offers the changeable fields
  alone now. The sandboxed lint gate found four more in the new code — a
  function left behind, a test server that made a context to ignore it,
  two slices to size ahead, and a switch over the walker's kinds that did
  not say which kinds it leaves alone — all fixed in the code; and it
  found that the local lint loop had reported the packages clean without
  linting them (decision 5 below).

  On the changed tree the sandboxed `test-nfswire` check (which runs the
  tests of all four packages, the runner's and the client's among them),
  `test-nfs-docs`, `lint-baseline` (no added finding in any gated tier)
  and `vm-nfsd-fuzz` (5 sentinels) are green.

- **2027-01-02, after the merges — three more statements wrong, and
  the evidence unaffected.** PR #559 merged as `c23405bdf` and PR #562
  as `3b06da565`, each with a correction commit.

  The first is the third citation of this ledger written from memory
  (the decision of 2027-01-02, item 1, says what to do about it, and was
  not followed). The entry above said RFC 8881 keeps `SEQUENCE4args` for
  minor version 2. RFC 8881's title is *NFS Version 4 Minor Version 1
  Protocol*; minor version 2's XDR is RFC 7863 — both checked against
  the documents' own title pages this time. The constant was right and
  the citation wrong; the test now reads an excerpt of RFC 7863's own
  definition (`tools/nfsreplay/testdata/rfc7863-sequence.x`) beside
  RFC 5662's, so the 32 bytes are checked against both minor versions'
  text.

  The second is a defect in the RPC client (`tools/nfsrpc`): the parser
  checked an opaque body's length against the bytes left but returned
  the body rounded up to a word, so a call or a reply whose last body
  lacked its one to three padding bytes was accepted, and the slice
  named for it ran past the message. The check is on the padded length
  now, with five test rows for it.

  The third is a class misnamed. The runner's own comment says a closed
  connection is the server's answer to a call whose header it cannot
  read, and the code put that answer in `malformed` — a reply that is
  not a reply — with a test row asserting it: the same shape as the
  `sequence42` fixture above, a test and the code agreeing on a belief
  neither had checked against the definition. A closed connection — EOF,
  a wrapped EOF, a reset, a broken pipe — is `dropped` now; a truncated
  reply record stays `malformed`; and `mutate` records a dropped
  connection as an outcome and still fails on a malformed reply.

  The N6-T02 evidence stands as recorded, for a reason worth writing:
  under the classification at the time a closed connection counted as
  `malformed`, and `malformed` was 0 in all three cases, so no
  connection was closed and no reply failed to parse. The counts mean
  what the entry says they mean.

- **2027-01-02, N6-T03 — the reply-side proxy for the client.**
  The client side of the wire mutation (the plan's F2): the replay server
  (`tools/nfsreplay serve`) now changes a reply on its way out, and a
  guest (`nix/kernel/nfs-client-fuzz.nix`) whose kernel is the fuzz
  kernel — KASAN armed — mounts the capture's export from it and reads.
  The mutation engine is shared with the server-side runner
  (`tools/nfsmutate`: the choice of a field, the operators, the seeded
  generator; `tools/nfsfuzz` now uses it too). The server offers two
  hand-crafted shapes — `short-readdir`, a directory reply cut inside
  its entries, and `status-unknown`, every status of a reply set to
  0x7fffffff, each operation's in a compound, since the client reads
  those and takes the compound's own only for a reply with no results
  (`fs/nfs/nfs4xdr.c`, `decode_compound_hdr`) — and a seeded run, one reply in
  four by the generator. The mutator arms at the client's first request
  naming a token, so the mount is never made against changed replies.
  On the corpus itself the seeded generator, applied to every reply,
  changes 617 of the 676 NFS replies the capture holds (212 shorter,
  56 longer), and `status-unknown` writes 2,459 statuses in 697
  compounds.

  What the client made of it (evidence run `20270102T122507Z`: PASS,
  18 sentinels, eight cases in 50 seconds of the guest). The controls
  read without an error on both versions — 10 of 10 operations each, 73
  calls answered on NFSv3 (60 from an exact record, 10 from the file
  store) and 55 on NFSv4.1 (35 exact, 8 of the same object, 10 from the
  store) — and the only NFS call refused in either is the arm probe,
  by design. `short-readdir` changes the three directory listings; the
  client's request for the next page carries a cookie no record has, is
  refused (`PROG_UNAVAIL`, which the client reports as `EPFNOSUPPORT`,
  "Protocol family not supported" — `net/sunrpc/clnt.c`,
  `rpc_prog_unavail`): 7 operations of 10 succeed, the same three fail,
  on NFSv3 and on NFSv4.1, and the same in a second kept run
  (`20270102T135851Z`). `status-unknown` changes 11 replies on NFSv3
  and 13 on NFSv4.1 and nothing succeeds: every operation ends in an
  I/O error or a stale handle, in both runs. The seeded run is fixed in
  what it does to a request and not in its totals: the generator's
  choice is a function of the request's own bytes (`TestMutatorSeeded`),
  and the client's requests are not the same from run to run — its
  NFSv4.1 compounds carry sequence numbers and slots that differ (54
  calls in the first run, 59 in the second). So the seeded run changed
  24 replies on NFSv3 in both runs, with 7 operations failing in both,
  and 14 on NFSv4.1 in the first run and 15 in the second, with 4 and 7
  operations failing. The serial log of each run holds no KASAN report,
  oops or panic. This is the plan's N6 done-when for this side: each
  known-bad shape is a clean refusal, the same on a second run.

  Two defects in the replay server were found by this guest, and both
  were in what the control did. The first: the server answered a call
  the capture never recorded with a record of another call — by the
  same file handle, else by the procedure — and for a LOOKUP that record
  is another file's. The client then found an inode whose file id was
  not the one its handle named (`fs/nfs/inode.c`, "fileid changed", once
  per reply: 306,779 times in run `20270102T074456Z`). A request whose
  arguments carry a name or a directory cookie is now answered from a
  record of itself alone or not at all; the selectors are read off the
  procedure's definition by the walker. The run after has one such line.

  The second took longer, because it looked like the first. With the rule
  in, the controls failed every read answered from a captured record
  (runs `20270102T093413Z` to `20270102T103318Z`) and passed every read
  answered from the file store, with nothing in the kernel's log. The
  replay guest on the stock kernel passed through the same server, so
  the replies were sound; the client's own tracepoints said what it
  objected to: `nfs_readpage_done: error=-5 ... res=0` for a captured
  reply, `error=65536 ... res=65536` for a generated one (run
  `20270102T115043Z`). The cause is in `fs/nfs/nfs3proc.c`: the client
  learns the size of a READ reply's head from the first one a server
  gives it (`read_hdrsize`) and sizes every later request from it. A
  captured READ3 reply carries post-operation attributes (a 128-byte
  head); the server's generated ones omitted them (44 bytes), as RFC
  1813 allows; a client that met a generated reply first could then
  take no data from a captured one. The generated replies carry the
  attributes the capture recorded for the file now, so every READ
  reply the server gives has the head a captured one has. NFSv4.1 was
  never affected: its READ result has no attributes on this wire, and
  generated and captured replies already agreed.

  What the work found besides. The first workload listed directories and
  read files the capture had not recorded, so the control itself was
  refused; the workload is the capture's own first-phase reads now,
  each in the shape the capture made it, and nothing else. The capture's
  later phases wrote files at the root and removed them: their records
  are of a state that no longer holds, and are not asked for. The guest
  ran its server silent, so its evidence could not say which call went
  unanswered: the server's log of every borrowed answer and every miss
  and a trace of each call and the reply it got (`-trace`) return with
  each case. Three runs ended on the check's failure pattern, and the
  next was launched each time with only the check's closing line read:
  its 40-line excerpt of the serial log holds the shutdown, not the
  match. The matching line, in each run's serial log, said a
  diagnostic added to the workload had ended it under its strict mode.
 A grep for `BUG:` in the serial log matches
  `ODEBUG:` too: the serial log holds five reports of the object-debug
  check in the eight cases — one at each control's unmount and three
  more — a `timer_list` object freed while active, its hint
  `kobject_delayed_cleanup`; it is not a memory error, the check's
  patterns name what they look for, and the guest's header says so.
 And the sandboxed `test-nfswire` check has
  been red on `main` since `7c95eb33e`: a test reads a definition from
  the tool's `testdata/`, which the check did not copy into the tree it
  tests. It copies it now.

  The sandboxed `vm-nfs-replay` guest passed on the changed server
  before the READ change (`20270102T100013Z`, 6 sentinels, 17 captured
  READ replies served to a stock client). On the final tree the sandboxed
  `test-nfswire`, `test-nfs-docs`, `lint-baseline` (no added finding
  in any gated tier) and `vm-nfsd-fuzz` (5 sentinels) are green, and so
  is `vm-nfs-replay` (6 sentinels), which proves the stock kernel's
  client reads the generated READ replies now. The sandboxed
  `vm-nfs-client-fuzz` check is green with 18 sentinels, its own run of
  the guest a third run of the eight cases.


## Decision log

- **2027-01-02, N6-T03 — one server, one shape; a control reads
  clean.**
  1. *A request that names an object is answered only from its own
     record.* The server borrows a reply by what a request is about: the
     same arguments, the same file handle, else the same procedure. A
     name or a directory cookie makes a request about something the
     handle alone does not identify, and a borrowed reply hands the
     client another file under that name. The rule rests on a selector
     the definitions find in the arguments; arguments they cannot read
     are matched as they were, and nothing else changed.
  2. *A generated reply keeps the shape of the captured ones.* To the
     client the replay server is one server, and it learns from the
     first READ reply how large every READ reply's head is
     (`fs/nfs/nfs3proc.c`, `read_hdrsize`). A reply that leaves out what
     the protocol makes optional is legal and still undecodable for that
     client once a reply with it has been met — or the other way round,
     which is how this was found. Every reply of a procedure the server
     gives has the capture's shape, whichever source answers. That the
     client takes one size for all is a fragility of its own, worth a
     note upstream; it is recorded here and not yet posted.
  3. *The control reads without an error.* A control that is refused
     says nothing about what a changed reply did, and three runs of
     failed reads were traced to the workload asking for records the
     capture never made before the server's own defect was seen. The
     workload asks for the capture's reads in the shapes the capture
     made them, and for nothing else.
  4. *The evidence says which call.* The counts say how many; they do
     not say which. The server's log of every borrowed answer and every
     refusal, and its trace of each call with the reply it got, return
     with each case, and the numbers in this ledger are read from them.
  5. *A failure is read to its matched line before the next run starts.*
     Three guest runs ended on the check's failure pattern, and the next
     was launched each time with only the check's closing line read; the
     excerpt it prints with a failure holds the shutdown, not the match,
     which is in the run's serial log.
  6. *A pattern names what it matches.* A grep for `BUG:` over the serial
     log reported six "splats" that were `ODEBUG:` lines: the object-debug
     check's report, printed at the controls' unmounts as well. The check's patterns
     name KASAN's report and the oops formats; the guest's header says
     the object-debug report is there and why it is not a failure.
- **2027-01-02, N6-T02 — the kernel's first answer is the reference,
  and a memory error is loud.**
  1. *A shape carries the kernel's answer, and later runs are checked
     against it.* The hand-crafted requests were written without knowing
     what nfsd would say; the first run against the kernel recorded it,
     and that recording is what the shapes hold now. A changed answer
     is a behaviour change to be explained before the shape is changed.
  2. *A KASAN report, an oops or a panic fails the check, with the log
     kept.* The crasher loop (N4-T02) records a crash as one outcome among
     others because it boots a hundred times; this guest boots once and
     is a regression check, so a memory error is never a quiet outcome of
     it. The finding it is for is the failure.
  3. *A missing device driver is loaded as a module, not built in.* One
     fuzz kernel config serves every fuzz guest; a guest needing a
     device the config has as a module carries the module in its initrd.
  4. *The seeds are the corpus's calls verbatim.* The runner does not
     mend a handle or a session id to suit its own server: nfsd's answer
     to another server's handle is a decoding and a lookup, which is
     what is being fuzzed, and the statistics say which it was.
  5. *A local lint loop fails loudly when the tool did not run.* The loop
     that lesson 5 (the N6-T01 entry) relied on reported the new packages
     clean on all three tiers, and the sandboxed gate found four findings
     in them. The loop had not linted anything: golangci-lint had failed
     to load the packages — the repository's vendor mode, which its
     config copy was meant to turn off and, by a misplaced edit, did not
     — and printed one error line, which the loop's filter for findings
     dropped. A filter that reads for findings must also read for the
     tool's own failure: the loop now passes `--modules-download-mode=mod`
     on the command line, prints any `level=error` line, and exits non-zero
     on one. The sandboxed `lint-baseline` is still the gate of record.
  6. *A class's test rows are written from the class's definition.* The
     row that called a closed connection malformed was copied from the
     code it tested, as the `sequence42` fixture was built from the
     constant it asserted. A row is written from what the class is said
     to mean — the comment above it — and reads the definition, not the
     implementation.
- **2027-01-02 — a citation is checked against its source, and a layout
  constant against its definition.**
  1. *A citation is written with its source open.* Three statements in
     PR #555 were wrong, and one of them — in a decision of this log —
     described a difference between the kernel and RFC 2203 that does
     not exist. Two more wrong citations, and a wrong constant cited to
     two RFCs, turned up in the replay and the walker when each was
     checked. The kernel is the authority on the wire; the RFCs are the
     authority on what they say; neither is quoted from memory.
  2. *A hand-written layout constant is checked against the protocol's
     definition by a test.* The replay holds constants the corpus
     cannot check (a capture of every minor version does not exist),
     and a fixture written beside the constant can only repeat it. The
     walker reads the RFC's definition; where the replay must hold a
     length by hand, a test compares the two.
- **2027-01-01, N6-T01 — the walker follows the protocols' own
  definitions.**
  1. *Definitions in the RPC language, from their authors, over a schema
     of our own.* XDR is not self-describing, so a walker needs a
     statement of every type. RFC 4506 section 6 is the language the
     protocols are written in, and RFC 5662 and RFC 1813 are complete
     in it. The files are kept as their sources wrote them, each with a
     header naming every addition, so that when the walker and the wire
     disagree the question is about one of the two, not about a
     hand-written schema.
  2. *RPCSEC_GSS numbering.* RFC 2203 section 5 assigns 0 to the DATA
     procedure and 2 to the integrity service. Linux uses the same values.
  3. *The corpus is the referee for the walker, as it was for the
     replay.* Every program payload in the captures has to walk to its
     last byte, with the parts of every composite value tiling it
     exactly. What is not program bytes is counted and left alone: a
     payload under the privacy service, and the tokens of a context
     exchange, which the kernel sends as the arguments of a NULL call.
  4. *A failed walk returns the tree walked so far.* One look at a
     partial tree named the optional-pointer defect — a value that began
     where its pointer's boolean lay — where reading the bytes by eye had
     not. The path of a list nested to its limit is abbreviated at the
     ends of names, not inside one.
  5. *The lint gate is run before a push, from here on.* A PR can be
     green on every sandboxed check that was run and still red in CI.
     `lint-baseline` costs minutes and names its findings by file and
     line; it is now among the checks a task's "done" names.

- **2027-01-01, N5-T03 — the corpus is the referee, and a reply must
  have the client's operation sequence.**
  1. *Wire-derived assertions over the committed corpus.* Two constants
     that were wrong in the tool passed their own unit fixtures — the
     SEQUENCE arguments' layout and the opcode of PUTFH — because the
     fixture and the code shared the mistake. The corpus tests check
     what the capture's bytes say: that the operation after every
     captured SEQUENCE is a valid opcode, that a PUTFH-led compound's
     key ends after its file handle, that the captured READ replies
     reassemble to the files' known digests, and that a captured grant
     of a directory delegation parses.
  2. *Three levels of matching.* Exact, on the request's bytes with the
     per-call words masked (SEQUENCE's sequence number, slot, highest
     slot and `sa_cache_this`; the per-boot tail of each open and lock
     owner string); content, for a READ whose size depends on readahead
     and free slots, answered from the bytes the capture's replies
     recorded for that file, with the end-of-file flag set where the
     capture set it; and object, the next record of the same file handle.
  3. *Diagnostics live on the disk, not the console.* The serial console
     splits userspace writes mid-word and garbles long hex; the server
     writes its counts and the first misses to the stats file every
     second, and the guest returns the whole captures directory on the
     virtio disk when it fails.
  4. *A request the capture never made is answered by the shape of
     one it did.* The client asks for a directory delegation in a
     directory's GETATTR after an ACCESS on it or a change to it; the
     replay's shell listed `many` twice, so its second listing carried
     `[SEQUENCE, PUTFH, GET_DIR_DELEGATION, GETATTR]`, which the capture
     holds no record of. The object fallback answered it with a plain
     GETATTR's three results, which the client cannot decode; a refusal
     fails the whole GETATTR. The request is now keyed as the compound
     without the delegation request and answered with that record's reply
     and a recorded grant as the extra result, which the client holds.
  5. *The replay guest mirrors the capture guest.* Hostname `cap` (the
     owner strings embed it), the same seeded files made the same way,
     and the mount options from the capture's `nfsstat -m`; the checks
     are reads the capture workload made, since a read of a shape the
     capture never made has no record to be answered from.

- **2026-12-31, N5-T02 — RPCSEC_GSS is brought up inside the guest, and
  its rules are learned from the wire.**
  1. *A keytab in the guest, not gssproxy and not injected tokens.* The
     kernel keeps its legacy upcall unless gssproxy's daemon asks for
     control, and nixpkgs' `krb5` ships the KDC, so the realm, the KDC
     and the machine principal's keytab all live in the guest: nothing
     leaves it, the run is deterministic, and no committed file holds a
     ticket that expires. The init writes the realm's configuration,
     creates the database, adds `nfs/cap` with a random key, starts the
     KDC and checks it with a `kinit` before either GSS daemon starts.
  2. *The mount names the server by hostname.* The client derives the
     server's principal from the name it mounts (nfs-utils 3.1.1 has no
     `servergss` option), so the guest's hostname is `cap` and the three
     mounts are `cap:/`. The path is `/` because the export is the
     pseudoroot (`fsid=0`); `cap:/export` is answered ENOENT.
  3. *The machine principal is root on the server.* libnfsidmap's nss
     plugin has no rule for `nfs/cap` and falls back to `nobody`, so at
     first every krb5i request ran unprivileged: root could not create
     a file. A `[Static]` entry, `nfs/cap@NFSCAP.TEST = root`, tried
     first through `GSS-Methods = static, nsswitch`, fixes it.
  4. *Every export lists all four flavours.* The second export took only
     AUTH_SYS at first, and the client was refused when it crossed into
     it under krb5i (`Operation not permitted`).
  5. *Under RPCSEC_GSS a user with no ticket gets nothing.* rpc.gssd
     starts a context with the caller's own credentials, or with the
     machine's for root; it has none for `nobody`, which is therefore
     refused even a world-readable file. The first `gss` profile assumed
     the opposite (that `nobody` would arrive as root); the run showed
     the truth, and the profile now flips the *allowed* step and leaves
     the two *denied* ones as they are.
  6. *Owners travel as names under GSS.* With AUTH_SYS alone the client
     sends numeric owners; under GSS it idmaps, which takes the client's
     keyring upcall (`/sbin/request-key` running
     `nfsidmap -t 600 %k %d`) and the server's `rpc.idmapd`, started
     before the krb5 captures only so the AUTH_SYS captures stay as they
     are. A chown target has to exist on the client, so the `gss` profile
     chowns to `nobody:nogroup`; uid 1234 has no name and the server
     answered EINVAL. Two traps: `request-key` does not skip leading
     whitespace in its rules, so a rule indented inside the Nix string
     matched nothing (`No matching action`); and `nfsidmap -c` *clears* a
     mapping, where the upcall needs `-t`.
  7. *The AUTH_SYS NFSv4.1 capture now opens its session under krb5i.*
     With the export listing the GSS flavours and rpc.gssd running, a
     mount with no `sec=` option sends `EXCHANGE_ID`,
     `CREATE_SESSION` and `RECLAIM_COMPLETE` under krb5i, asks
     `SECINFO_NO_NAME`, and continues under AUTH_SYS on the same
     session; its state and teardown operations (`FREE_STATEID`, `LOCKU`,
     `DESTROY_SESSION`, `DESTROY_CLIENTID`) are sent under krb5i. That is
     the pinned kernel's behaviour for an ordinary NFSv4 mount, so it
     stays, as a session that changes security flavour mid-flight.
  8. *Three services, two profiles.* The corpus needs the GSS wrappers
     in each service, not three full walks: krb5i carries the whole
     workload (integrity leaves the payload readable, so every operation
     can be checked), krb5 and krb5p the directory steps. Fourteen calls
     are integrity-protected in all three, whatever the mount's service.
  9. *Every line of the init is indented to the same level.* Nix strips
     the common indentation of the string; a heredoc body written at
     column 0 removed the strip for the whole script, the kernel found
     four spaces before `#!`, and the boot ended with
     `Failed to execute /init (error -8)`.
  10. *The `dirs` profile puts the tree back.* It now removes and
      rmdir's what it created, because the full walk runs after it on the
      same export and creates the same directory.

- **2026-12-31, N5-T01 — the capture guest is the stock kernel, every
  request is on the wire, and the export is a real filesystem.**
  1. *Stock kernel, no localio.* The capture deliberately uses the stock
     guest (the plan's rule), and the client is built without
     `NFS_LOCALIO`: with it, a client and a server in one guest read and
     write through nfsd without the RPC wire, and the capture would miss
     exactly what it exists to record. The option defaults to n in the
     pin; the init fails if `/sys/module/nfs/parameters/localio_enabled`
     exists, so a config change cannot bring it back silently.
  2. *The export is ext4, exported async.* A tmpfs export makes every
     WRITE reply already stable (there is nothing to lose), which removes
     the unstable WRITE and the COMMIT from the capture. On ext4 with
     `async` an unstable WRITE is answered UNSTABLE and committed later.
  3. *The conditions the protocol needs are made on the server.* Files
     seeded in the export before the mount are not in the client's
     cache, so their reads are on the wire; opening one on the server
     recalls the delegation the client holds; a 0600 file under
     `no_root_squash` stays denied to `nobody`. A cache drop
     (`/proc/sys/vm/drop_caches`) precedes each re-read of a file the
     client itself wrote.
  4. *Stable and unstable writes come from different paths.* A flush
     caused by `close()` or `fsync()` asks for FILE_SYNC and leaves
     nothing to commit; only the background flusher writes UNSTABLE,
     and commits afterwards. Busybox's `dd` fsyncs its output at exit,
     so writes through it are all stable (the first capture had no
     COMMIT and no unstable WRITE for exactly this reason). The step now
     shortens the flusher's timers, writes through a descriptor kept
     open, waits for `Dirty` to reach zero, and fsyncs the file: the
     flusher's WRITEs are UNSTABLE and the fsync is the COMMIT. A plain
     `sync` was not enough: it produced the COMMIT on the NFSv4.1 mount
     and not on the NFSv3 one (a sync reaches the commit through the
     inode's dirty-metadata path); `fsync` of the file always does.
  5. *READDIR needs a second mount.* The NFSv3 client asks for
     READDIRPLUS unless mounted `nordirplus`, so the mount is captured
     twice: fully with the default, and once more with `nordirplus`
     running only the directory steps (the workload's `dirs` profile,
     a 40 KB third pcap).
  6. *A `crossmnt` export is left out: rpc.mountd 3.1.1 crashes on it.*
     With `crossmnt` on `/export`, the mount is granted and the daemon
     segfaults on the client's first lookups (`rpc.mountd[96]: segfault
     at 0 ip 00007fc20a66aab3 ... error 4 in libc.so.6`, reproduced
     2026-12-31, run `20261231T105253Z`, stopped by hand at the
     client's hang); with `--no-netlink` it never answers the kernel's
     filehandle lookup instead. It is an nfs-utils bug, recorded as a
     [lead](upstream/summary.md#leads), and the export stays without
     `crossmnt`; the refused lookup itself is kept in the capture.
  7. *The captures come back on a raw disk.* The guest tars `/captures`
     onto a second virtio disk and the launcher unpacks it into the
     evidence directory; the check verifies each pcap by its magic
     number, so a capture that ended empty fails the check.
  8. *The verification is the decode.* A passing run is not evidence
     until the procedures are counted from the pcap (tshark, one call
     per XID): the first full pass had every WRITE stable and no COMMIT,
     which only the decode showed. NFSv3 procedure numbers are the
     RFC's (COMMIT is 21); the v4.1 dissector's opcode numbers are one
     off the RFC's from PUTFH on, so v4.1 operations are recorded by
     name.
  9. *The workload is a checked derivation.* It is packaged with
     `writeShellApplication` (shellcheck at build time, strict mode), as
     the repo's other shell scripts are, and runs in the guest by its
     store path: the initrd is cut from the same store, so the
     interpreter is there. The three findings shellcheck raised were
     fixed by removing the nested shells (`sh -c` bodies quoting their
     own positional parameters, and one step that needed a loop counter)
     rather than by quoting around them.
- **2026-12-31, N4-T02 — the crasher-collection loop: the loop owns the
  verdict, the guest's init records through `/dev/kmsg`, and the kernel's
  outputs are pinned.**
  1. *One launcher, one QEMU command line.* The loop is a script
     around the boot guest's existing launcher (which `mkVmCheck` now
     exports), taking its path from the environment the way it takes
     `QEMU_OPTS`. Its own closure is coreutils, grep and sed, so
     `nfs-fuzz-loop-harness` drives it with a stub guest — no kernel,
     no VM, 13 rows in seconds — and the sandboxed `vm-nfs-fuzz-loop`
     check is the same script on the real guest. The synthetic
     reproducer gained a `case=` parameter (`uaf`, `oob`, `oops`,
     `panic`, `hang`, `clean`), one shape per path the loop owns.
  2. *A panic is a recorded outcome, not a failed run.* The loop fails
     only when a run's outcome is not its table row's expectation
     (`NFS_FUZZ_LOOP_FAIL`, run, case, both outcomes) and boots the next
     run either way. Deduplication is reported (`crash_runs` against
     `unique`) and asserted by the harness on the repo's own table, not
     by the loop: a table without a repeated crash cannot exhibit it.
  3. *The run budget follows how the guest really runs.* 120s under
     KVM (~25s a boot), 600s under TCG (170-285s a boot on this host;
     the guest reaches the init at 177s). `mkVmCheck`'s `auto` accelerator is the
     literal `accel=kvm:tcg`, which QEMU resolves at run time, so that
     case is decided by `/dev/kvm`, not by the option text — matching
     the text would have given a sandbox without KVM a budget shorter
     than its boots. (The Nix sandbox does get the host's `/dev/kvm`:
     the sandboxed check runs under KVM here, which is why it passes
     in minutes.)
  4. *A userspace line on the serial console is not a line.* The first
     real run recorded `kernel_config_sha256=unknown` in every crash
     record although the init had printed it: the console sends a
     userspace write in FIFO-sized pieces and printk lands between them
     — the log held `NFS_FUZZ_CASE=oo[   43.017947][    T1] CPA
     protect ...` and `ps` on the next line, and the module loader's CPA
     flood (about a thousand lines a boot) makes it certain. The init's
     record lines now go through `/dev/kmsg`: one printk record each,
     timestamped and whole. This holds for any guest whose init prints
     something a host greps; the step markers only a human reads stay
     plain.
  5. *The kernel's `dev` output is the one a store GC takes first.*
     Mid-task the fuzz kernel's `dev` and `modules` outputs were gone
     — `dev` left behind as a half-deleted, unregistered directory — so
     every build needing the reproducer module wanted the kernel
     rebuilt. The derivation was unchanged and rebuilt in 64 minutes;
     all three outputs are now pinned by GC roots under
     `~/.cache/xtcp2-kernel-roots/` (`nix build .#nfs-fuzz-kernel^*
     --out-link` there). The earlier single out-link for `out` is what
     let `dev` and `modules` go: an output is kept only by a root of its
     own.
- **2026-12-22, out of band — the findings record completed: summary.md
  and the docs gate.** N3's adjudication made the scaffold's deferred
  items due: [summary.md](upstream/summary.md) now exists (the
  consolidated inventory — the one finding C1 with its posting state,
  the ten by-design rows, the fuzz-kernel ACPI WARN lead, the
  netlink-corpus debt, the report-number evolution), and the netlink
  corpus's docs gate is mirrored over docs/nfs as `test-nfs-docs`
  ([nix/checks/nfs-docs.nix](../../nix/checks/nfs-docs.nix)): every
  markdown link under docs/nfs resolves, no trailing whitespace, the
  index lists every artifact and every note is linked from a reader —
  the negative cases ride in the same
  [test_goip_docs.py](../../nix/tests/test_goip_docs.py). The README's
  "Location decision" stands as written: the separate record, one line
  to move if the netlink index is ever preferred.

- **2026-12-22, N4-T01 — the last three traps between kernel7's first
  boot and a green check: two init-script kills and one QEMU wedge.
  The check now passes in the sandbox (5 sentinels, evidence run
  20261222T114429Z).**
  9. **`dmesg` is not the serial console.** The init's own
     `dmesg | grep -F 'KernelAddressSanitizer initialized'` under
     `set -e` was the first of the two silent init deaths: the
     module loader's CPA lines (~600, ~70KB) plus the boot log wrap
     the default printk ring before /init runs, so the KASAN-init
     line from 0.8s had *rotated out of the ring* (it is still on
     the serial, which is what the check greps). `grep` exits 1,
     `set -e` kills the script, PID 1 dies with exitcode 0x100 —
     the panic printed mid-`uname -a` output was this all along.
     Fix: `|| echo 'kasan-init line already wrapped out of the
     ring'` — the sentinel reads the serial either way. The 2MB
     ring bump (`LOG_BUF_SHIFT`) stays abandoned: a KASAN report
     is ~2KB and nothing floods after the module loads, so it
     cannot wrap out; a `LOG_BUF_SHIFT = freeform "21"` also
     forces a full kernel rebuild for no check-visible gain.
  10. **IMA appraisal was the EPERM that survived the LSM-zoo
      purge.** The unsigned reproducer's insmod returned EPERM with
      no kernel-side reason; the audit trail names it (`audit:
      type=1800 ... op=appraise_data`): allmodconfig carries
      `IMA_APPRAISE=y` with `IMA_APPRAISE_REQUIRE_MODULE_SIGS=y` —
      my earlier `IMA_APPRAISE_MODSIG = no` only disabled the
      *modsig* signing option, not the appraisal gate. Fix:
      `ima_appraise=off` in `-append` (allmodconfig's
      `IMA_APPRAISE_BOOTPARAM=y` makes it effective; IMA
      measurement stays on). `IMA_APPRAISE = no` in the config rides
      the next natural rebuild — adding it now would cost a 2.5h
      kernel rebuild for a check that already passes.
  11. **This kernel's ACPI S5 path wedges QEMU open.** After the
      sentinels, `poweroff -f` put the guest cleanly into S5
      ("reboot: Power down") but the poweroff task exits with IRQs
      disabled (WARN at kernel/exit.c:906, `do_exit`) and QEMU
      11.1.2 never exits — the check would hang until its 20m
      timeout with a complete, passing serial log on disk (run
      20261222T113026Z: splat + all markers, QEMU still alive 12+
      minutes after the guest was down). Fix: `reboot -f` instead
      of `poweroff -f` — the reboot path exits QEMU instantly via
      `-no-reboot`, proven by every earlier panic boot.
  With 9-11 the boot chain is: ~21s to the splat, ~23s total
  wall-clock per run under KVM, all five sentinels in order
  (`NFS_FUZZ_BOOT`, `KernelAddressSanitizer initialized (generic)`,
  `BUG: KASAN: slab-use-after-free in nfs_fuzz_repro_init`,
  `NFS_FUZZ_REPRO_DONE`, `NFS_FUZZ_REPRO_PASS`), repro verdict
  `valid=5eed0f4d`, then reboot. The audit line (`op=appraise_data`)
  still prints with appraisal off — harmless, it is the measurement
  hook logging the module file.

- **2026-12-21, N4-T01 — three more allmodconfig traps, the last one
  explaining four days of boot mysteries at once.**
  6. **`KGDB = n` (with `KGDB_TESTS` implicit)** — allmodconfig boots
     KGDB's test suite, which single-steps the kernel 1000 times and
     then installs **100 breakpoints on `kernel_clone`** (serial:
     "kgdbts:RUN kernel_clone for 100 breakpoints"). Every fork in
     the guest then lands in `kgdb_breakpoint()` waiting for a
     debugger that is never attached. This one cost the most to
     find, because its failure modes look like four unrelated bugs:
     - the bash /init hung on its very first fork of busybox (PID 1
       sat with an mm allocated and `comm="init"` for 20 minutes,
       gdb+lx-ps showed it TASK_RUNNING, the serial silent);
     - a static-C /init (no fork, no dynamic loader — the bisect
       that found it) ran all the way to its last syscall;
     - any later BUG/oops/die path spammed "KGDB: waiting... or
       $3#33 for KDB" on every CPU until the run timeout (328k
       lines in one log) — the KASAN-report die notifier is one of
       those paths, so *every splat would have livelocked the
       guest*;
     - kgdbts also fights the QEMU gdbstub (the in-kernel kgdb
       client and the stub deadlock the vCPUs when both attach).
  7. **The allmodconfig LSM list boots the whole debug zoo with no
     policy behind it.** `CONFIG_LSM` = "landlock,lockdown,yama,
     loadpin,safesetid,selinux,smack,tomoyo,apparmor,ipe,bpf";
     the module load in the static-init boot came back **EPERM with
     no kernel-side reason printed** (MODULE_SIG off,
     `modules_disabled=0`, PID 1 `cap_effective` full — verified via
     QEMU gdbstub + lx-ps on the live guest). The zoo is now off
     (`SECURITY_SELINUX/SMACK/TOMOYO/APPARMOR/IPE/LOADPIN/SAFESETID
     = no`, `LSM = "landlock,lockdown,yama,integrity"`), matching
     what the inet-diag guests boot. Symptom that found it:
     `alg: self-tests for ccm(aes) ... failed (rc=-110)` — the
     crypto alg lookups stall 60s per algorithm because the
     allmodconfig crypto zoo is `=m` and the initramfs has no
     modprobe; `CRYPTO_MANAGER_DISABLE_TESTS = y` silences it.
  8. **`KALLSYMS_SELFTEST = n`** — the selftest walks all 385k
     symbols with `kallsyms_lookup_name` (O(n²) strcmp grind):
     1100s under KVM, 19 minutes of a *silent* serial line that
     mimicked a dead console (this is what made boots look wedged
     at ~40s when nothing was wrong).
  The kernel7 rebuild carries all of 6-8 plus `LOG_BUF_SHIFT`
  analysis: the 2MB-ring bump was abandoned (structuredExtraConfig
  takes no int options — `freeform` only for strings) because with
  KGDB off the 328k-line storm that overflowed the default ring is
  itself gone; the module loader's CPA lines (~600, one pair per
  module page) fit the default ring with the KASAN report intact.

- **2026-12-20, N4-T01 — the fuzz kernel's allmodconfig base needed
  three tristate takedowns to boot in the microVM.** Each is pinned by
  a failed boot and fixed in `nix/kernel/nfs-fuzz.nix`:
  1. **`SERIAL_8250 = m` (and `IKCONFIG = m`)** — allmodconfig makes the
     8250 console a module, and a module console can never attach to
     `console=ttyS0`: the first boot spent its whole 20m timeout with
     the kernel up and the serial dead (the QEMU monitor showed RIP in
     kernel text, RSP in the KASAN shadow). `IKCONFIG = m` would have
     killed the boot evidence the same way (`/proc/config.gz` absent
     for the init's `zcat`). Both forced `=y`, with
     `SERIAL_8250_CONSOLE`.
  2. **`FTRACE = n`** — with allmodconfig the tracer selftests run at
     boot ("Testing tracer wakeup_dl: PASSED"), and after the last one
     T1 livelocked in the ftrace trampoline region (monitor: RIP in
     `module_alloc`'d ftrace-ops memory) — every function call through
     the trampoline, KASAN_INLINE checks on each, hours of no progress.
     Nothing the guest needs (KASAN reports, KCOV, the module markers)
     touches ftrace; with `FTRACE = n` the whole tracer zoo disappears
     from the config on its own (naming `STACK_TRACER = no` explicitly
     would be an unused-option error — learned the hard way).
  3. **`KCOV_SELFTEST = n`** — KCOV's boot selftest panics when the
     timer tick's interrupt-entry code leaks coverage PCs (the log
     pinned `sched_clock` and the `CONFIG_DEBUG_PI_LIST` plist checks):
     "kcov: interrupt selftest detected spurious coverage", at 8.4s
     every boot. The selftest is a kcov-developer aid, not a
     correctness gate; KCOV itself stays `=y` (the N7 socket).
  4. **`OF_UNITTEST`, `KFENCE`, `DEBUG_TEST_DRIVER_REMOVE` = n** — the
     dt selftests' deliberate refcount underflow is *expected* to
     WARN, but `BUG_ON_DATA_CORRUPTION` (also allmodconfig) turns it
     into a BUG that oopses init at 150s; KFENCE's periodic
     allocation-gate text-poke soft-locked CPU#1 for 999s waiting
     for CPU#0's sync_core; and driver unbind/rebind of every
     built-in driver is minutes of boot churn serving nothing.
  5. **`BINFMT_SCRIPT = y`** — allmodconfig makes the script binary
     format a MODULE, which cannot be loaded before userspace exists,
     and /init is a bash script: every boot died at "Run /init as
     init process" with ENOEXEC (error -8). The same tristate trap
     class as SERIAL_8250/IKCONFIG, one level deeper in boot.
- **2026-12-20, N4-T01 — the initrd cannot ship the reproducer
  module's store path.** `makeInitrd` includes the closure of every
  contents object, and the module's derivation output references the
  kernel's whole 600MB build tree (`moduleBuildDependencies`): the
  guest tried to unpack a 617MB → 1.5GB initramfs, spent 231s at it
  under KASAN_INLINE, and silently lost files to unpack memory
  pressure until /init's interpreter was gone. The module is now a
  plain copy in the initrd (a 19KB .ko with
  `unsafeDiscardReferences` — its DWARF line strings embed the
  kernel `-dev` store path, so a plain copy still carried the
  reference) at a fixed path, insmoded from `/nfs_fuzz_repro.ko`;
  the initrd is back to busybox-sized (19MB).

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

C1 is upstream and awaiting review — posting 1 went to linux-nfs@
on 2026-12-22, and [the email log](upstream/email-log.md) tracks the
thread. On the engineering side **N4-T02 is done**: the crasher-collection
loop boots the fuzz kernel once per case-table row, classifies each run
from its serial log, records every crash signature once (with the
kernel config's sha256) and boots the next run whatever the last did,
a panic included — evidence run `20261231T021833Z` on KVM, the
`nfs-fuzz-loop-harness` check (13 rows, a stub for the guest) and the
sandboxed `vm-nfs-fuzz-loop` check green. **N5-T01 and N5-T02 are done**:
the capture VM brings up nfsd and a client in one stock-kernel guest,
runs the workload on an NFSv3 mount, an NFSv4.1 mount, an NFSv3
`nordirplus` mount and NFSv4.1 mounts under krb5i, krb5 and krb5p, and
returns six pcaps with every NFSv3 procedure and the NFSv4.1 client and
callback operations on the wire, the last three with the guest's own
KDC and GSS daemons (evidence run `20261231T193649Z`, the sandboxed
`vm-nfs-capture` check green with 14 sentinels). **N5-T03 is done**: the
seven captures are in `pkg/nfswire/testdata/` with a manifest and an
index, and `tools/nfsreplay` replays `nfsv3` and `nfsv41-sys` to a
second guest that mounts them and reads the capture workload's files
back whole (evidence run `20270101T031350Z`, the sandboxed
`vm-nfs-replay` check green with 6 sentinels). **N6-T01 is done**: the XDR field walker
(`tools/nfsxdr`) walks the 1,964 program payloads of the corpus to
their last byte by the protocols' own definitions. **N6-T02 is done**: the
raw RPC runner (`tools/nfsrpc`, `tools/nfsfuzz`) sends the corpus's 644
calls, 13 hand-crafted bad requests and 2,000 seeded mutations to the fuzz
kernel's nfsd, which answers every one of them by a reply that parses and
reports no memory error (evidence run `20270102T024622Z`, the sandboxed
`vm-nfsd-fuzz` check green with 5 sentinels). **N6-T03 is done**: the
replay server changes the corpus's replies on their way to the fuzz
kernel's client, which reads the controls without an error and takes
each known-bad shape as a clean refusal, the same on a second run
(evidence runs `20270102T122507Z` and `20270102T135851Z`, the sandboxed
`vm-nfs-client-fuzz` check green with 18 sentinels).
Next is **N6-T04**: the Go fuzz targets of both sides with the committed
seeds and a smoke-budget flake check. Open questions 1, 4 and
5 are still open; the netlink corpus owes itself the two kernel.json rule
fixes the N3 log flags (`kvfree_call_rcu`, `genlmsg_multicast_netns`)
plus the queued `kernel/inet-diag-all-netns` flake-check breakage on
`main` (its `nix/tests/inet-diag-stock-reuse.nix` references a patch
file that was never committed — see PR #482's notes).
