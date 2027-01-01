# NFS subsystem analysis: borrIR and fuzzing plan

Status: proposal — not yet executed. This document designs the expansion of
the upstream analysis corpus from netlink to the NFS kernel subsystem: what
the [NFS subsystem](#scope-what-the-nfs-subsystem-is) covers, the [trust
boundaries](#trust-boundaries-and-attack-surfaces) the analysis targets, how
[borrIR](#the-borrir-expansion) reaches the new trees, how
[fuzzing](#fuzzing) is run against them, and the [phased
roadmap](#phased-roadmap-and-tasks) with gates. It follows the netlink
corpus's workflow ([docs/netlink/upstream/README.md](../netlink/upstream/README.md)):
findings are recorded, adjudicated, and only then posted upstream.

The trees the analysis would run over are already local:
`~/Downloads/linux` (v7.4-rc4, `b6a9fa34ce41`) for reading, and the repo's
own pin for the reports: the flake's `linux-src` input —
torvalds/linux at v7.4-rc4, `b6a9fa34ce4187cb69d3c588a4bbffc31ce5db8f` —
the same rev the inet-diag series builds
([nix/kernel/inet-diag-all-netns.nix](../../nix/kernel/inet-diag-all-netns.nix))
and the existing borrIR kernel scan
([nix/borrir/kernel.nix](../../nix/borrir/kernel.nix)) read. There is
exactly one kernel pin in the flake; NFS does not add a second.

## Contents

- [Purpose and ground rules](#purpose-and-ground-rules)
- [Scope: what the NFS subsystem is](#scope-what-the-nfs-subsystem-is)
- [Trust boundaries and attack surfaces](#trust-boundaries-and-attack-surfaces)
- [Why this subsystem](#why-this-subsystem)
- [The borrIR expansion](#the-borrir-expansion)
  - [Compile database](#compile-database)
  - [Roots and generated sources](#roots-and-generated-sources)
  - [Ownership rules](#ownership-rules)
  - [Fixtures and selftests](#fixtures-and-selftests)
  - [Flake wiring](#flake-wiring)
  - [Expected scale and adjudication budget](#expected-scale-and-adjudication-budget)
- [Fuzzing](#fuzzing)
  - [The fuzz kernel](#the-fuzz-kernel)
  - [F1: syzkaller over the syscall surface](#f1-syzkaller-over-the-syscall-surface)
  - [F2: wire mutation, the corpus move](#f2-wire-mutation-the-corpus-move)
  - [F3: in-kernel decoder harness](#f3-in-kernel-decoder-harness)
  - [Crashers and evidence](#crashers-and-evidence)
- [Findings record and upstream workflow](#findings-record-and-upstream-workflow)
- [Phased roadmap and tasks](#phased-roadmap-and-tasks)
- [Costs and risks](#costs-and-risks)
- [Open questions](#open-questions)
- [Out of scope](#out-of-scope)

## Purpose and ground rules

1. **Extend, do not fork, the netlink corpus machinery.** nix/borrir, the
   driver pipeline, the postfilter workflow and the findings-record format
   are the product of an adjudicated netlink run (see
   [borrir-scope.md](../netlink/borrir-scope.md)); NFS gets new roots, rules
   and fixtures, not a new harness.
2. **One kernel revision in the repo.** All NFS reports, like the netlink
   ones, are filed against the pin above. Findings are re-checked
   against net-next/torvalds HEAD before any posting (the netlink corpus's
   "7.4-rc4 and torvalds <sha> checked" columns do this).
3. **Local trees are for reading and iteration.** The pinned inputs
   (the flake's `iproute2-src` and `linux-src`) define what is built.
   Iterating on the local trees means overriding the input
   (borrir-scope.md's "Iterating" commands), never pointing the reports
   at a moving checkout silently.
4. **Reports never fail on findings.** The report targets are packages; the
   rules, the pipeline and the FP classifiers are pinned per fixture row and
   run as flake checks, exactly as `borrir-selftest-*` does today.
5. **Every fuzz crasher and every borrIR review finding gets adjudicated
   against source before it leaves the repo**, the way the netlink corpus's
   review.txt workflow does. Nothing is posted upstream without a
   reproduction and a `file:line` citation.
6. **The NFS surface is upstream, not xtcp2.** Nothing here changes
   xtcp2's runtime behavior; the deliverables are corpus documents, nix
   targets and findings.

## Scope: what the NFS subsystem is

The NFS kernel subsystem per `MAINTAINERS` is split across two entries whose
file lists overlap in the middle layer:

| tree | what it is | .c files | lines (v7.4-rc4) | MAINTAINERS entry |
|---|---|---|---|---|
| `fs/nfs` | NFS client: mount context, RPC marshalling, NFSv2/3/4.0/4.1/4.2, pNFS layout drivers (`filelayout`, `blocklayout`, `flexfilelayout`), fscache, localio | 66 | 77,582 | NFS, SUNRPC, AND LOCKD CLIENTS (Trond Myklebust, Anna Schumaker) |
| `fs/nfsd` | NFS server: request decoders, export/cache machinery, NFSv4 state, netlink admin (YNL-generated) | 34 | 51,190 | NETWORK FILE SYSTEM SERVER (Chuck Lever, Jeff Layton, …) |
| `fs/nfs_common` | shared client/server helpers: `nfsacl`, grace, SSC, localio | 6 | 1,356 | both (via `NFS_COMMON`, fs/Kconfig:374) |
| `fs/lockd` | NLM locking protocol, both sides; `nlm3xdr_gen.c`/`nlm4xdr_gen.c` are xdrgen-generated | 17 | 10,727 | both |
| `net/sunrpc` | the transport: xdr buffers, client tasks, server xprts, rpcbind, pipefs, GSS/KRB5 (auth_gss, 11 files, 7,479 lines) | 53 | 48,364 | both |
| **total** | | **176** | **189,219** | |

Both entries carry `linux-nfs@vger.kernel.org`; the server entry's trees are
`git://git.kernel.org/pub/scm/linux/kernel/git/cel/linux.git` (`nfsd-testing`,
`nfsd-next`), the client entry's is
`git://git.linux-nfs.org/projects/trondmy/linux-nfs.git` — the posting
workflow needs all three.

The two YNL-generated netlink families that already exist in this surface —
`fs/nfsd/netlink.c` (from
`Documentation/netlink/specs/nfsd.yaml`: threads, version, listener,
pool_mode, rpc_status) and `net/sunrpc/netlink.c` (from
`Documentation/netlink/specs/sunrpc_cache.yaml`: ip_map, unix_gid) — are the
direct bridge from the existing netlink corpus to NFS. `nfsd-netlink` has an
upstream kselftest already (`tools/testing/selftests/nfsd/nfsd_netlink_listener.c`),
which becomes the first parity anchor.

## Trust boundaries and attack surfaces

The borrIR run is memory-safety-shaped; the fuzzing targets are the trust
boundaries. Both are enumerated here because the same table drives the
capture corpus and the mutation harness's seeds.

| surface | input it parses | code (entry point, v7.4-rc4) | who is the attacker |
|---|---|---|---|
| Client RPC replies | XDR from the server: RPC header, NFSv2/3/4 replies, layout returns, attributes | `call_decode` (net/sunrpc/clnt.c:2674) → per-op decoders: `nfs2_xdr_dec_*` (fs/nfs/nfs2xdr.c:797), `nfs3_decode_dirent` (nfs3xdr.c:1964), `nfs4_xdr_dec_*` (nfs4xdr.c:6298, e.g. `nfs4_xdr_dec_layoutreturn` :7504), `decode_read_plus` (nfs42xdr.c:1081), `filelayout_decode_layout` (fs/nfs/filelayout/filelayout.c:643) | a malicious or broken NFS *server* (or an on-path MITM; AUTH_SYS has no integrity) |
| Server RPC requests | XDR from clients: RPC calls, NFSv2/3/4 ops, GSS tokens, callback requests (backchannel) | `svcxdr_init_decode` (net/sunrpc/svc.c:1732) → `nfsd_dispatch` (fs/nfsd/nfssvc.c:1025) → `nfs3svc_decode_*` (fs/nfsd/nfs3xdr.c:535) / `nfsd4_proc_compound` (fs/nfsd/nfs4proc.c:3284) | any network client that can reach port 2049 (the classic kernel attack surface) |
| GSS token parsing | krb5 wrap tokens, context tokens (gssproxy upcall protocol) | `svcauth_gss_accept` (net/sunrpc/auth_gss/svcauth_gss.c:1642), `gss_verify_mic` call sites (:734, :905), `gssx_dec_*` (gss_rpc_xdr.c:62), `gss_krb5_*.c` | same as above, post-auth |
| Mount option parsing | strings from userspace: `mount(2)` data, fsopen/fsconfig keys and values | `nfs_init_fs_context` (fs/nfs/fs_context.c:1692), `nfs_fs_context_parse_param` (:588), `nfs_get_root` (fs/nfs/getroot.c:38), `nfsroot.c` (root mount) | an unprivileged user who can call `fsopen("nfs")`/`mount(8)`; every crafted key/value reaches a string parser |
| nfsd control filesystem | fsopen/fsconfig options for the control mount | `nfsd_init_fs_context` (fs/nfsd/nfsctl.c:1374) | privileged local users; reachable from syzkaller's generic `fsopen("nfsd")` |
| NFSv4 idmap / DNS | string replies from the keyring upcall and the kernel DNS resolver | `nfs_idmap_request_key` (fs/nfs/nfs4idmap.c:279), `dns_query` call (fs/nfs/dns_resolve.c:28) | controls the upcall responder (config-time threat; fuzz via crafted replies) |
| rpc cache upcalls | `net/sunrpc/cache.c` text protocol over `/proc` (and the new genl set_reqs ops) | `qword_get` (net/sunrpc/cache.c:1279), `cache_parse` dispatch (:922), `sunrpc_nl_ip_map_set_reqs_doit` (net/sunrpc/netlink.c:56), `svcauth_unix.c` | privileged local users (root in a container/netns) |
| nfsd netlink admin | genl doit/dumpit: threads, version, listener, pool_mode, rpc_status | `fs/nfsd/netlink.c` (ops) + handlers in `nfsctl.c` (`nfsd_nl_threads_set_doit` at :1703 and siblings) | privileged local users, netns-scoped |
| sysctls and procfs | integer and string writes | `nfs_cb_sysctls` (fs/nfs/sysctl.c:17), `write_threads` (fs/nfsd/nfsctl.c:424) and the `nfsdfs_files` table | privileged local users |

Every entry point above was verified against v7.4-rc4 during N0-T02; the
log with the exact revisions checked lives in the status ledger
([analysis-status.md](analysis-status.md)).

The client-side reply decoders are the highest-value target: the kernel
parses untrusted network data with no authentication guarantee under
AUTH_SYS, and NFSv4 adds compound-op replies whose shape depends on the
sequence of calls sent. The server side is the classic one and has the
largest single parsers (`fs/nfsd/nfs4xdr_gen.c`).

## Why this subsystem

- It is the next-largest network parser family after netlink in the kernel,
  and it is the one the repo's tooling is shaped for: wire formats, capture
  corpora, parity checks and an existing borrow-check harness for exactly
  this kind of C.
- NFS history is rich in exactly the bug classes the two analyses find: use
  after free/double free in state and request lifetimes (borrow checking),
  and length-checked-by-eye XDR loops (fuzzing).
- The repo already has the two trees local, the kernel pin shared, and a
  microVM harness that can boot a root guest and drive it over serial with
  expect — the same shape as the sanctioned netlink fixture captures.

## The borrIR expansion

The existing scans (nix/borrir) cover iproute2 main and the kernel's
netlink surface. The design adds a third target, `nfs`, over the trees
above, without touching the two existing ones.

### Compile database

[nix/borrir/kernel.nix](../../nix/borrir/kernel.nix) scopes its scan
through two lists — `rootDirs` and `rootFiles` — that drive the Kbuild
goals, the compile-DB generation and the report roots at once; growing
the scope means editing the lists and nothing else
([borrir-scope.md](../netlink/borrir-scope.md)). The build is
`LLVM=1 allmodconfig` with debug info, sanitizers, LTO, module signing
and `-march=native` switched off, then only the scoped directory goals
are compiled, so no vmlinux is ever linked. The NFS scan is a sibling
module, `nix/borrir/nfs.nix`, following kernel.nix's shape:

- `rootDirs = [ "fs/nfs" "fs/nfsd" "fs/nfs_common" "fs/lockd"
  "net/sunrpc" ]`. kernel.nix appends the trailing slash when it maps
  `rootDirs` to Kbuild goals — the slash is what makes a directory goal
  (`make fs/nfs/` builds every object below, `make fs/nfs` does
  nothing), so `nfs.nix` keeps the bare form and the same list drives
  the compile-DB generation and the roots regex.
- The Kconfig assert pass is an NFS addition — kernel.nix has none
  (its roots are selected by default in allmodconfig): after
  `olddefconfig`, `nfs.nix` asserts `CONFIG_<sym>=[ym]` for
  `NFS_FS`, `NFS_V2`, `NFS_V3`, `NFS_V3_ACL`, `NFS_V4`, `NFS_V4_0`,
  `NFS_V4_2`, `PNFS_FILE_LAYOUT`, `PNFS_FLEXFILE_LAYOUT`, `NFSD`,
  `NFSD_V2`, `NFSD_V4`, `NFSD_PNFS`, `NFS_LOCALIO` (bool at
  fs/Kconfig:386), `LOCKD` (fs/Kconfig:358, not `fs/lockd/Kconfig`),
  `SUNRPC`, `SUNRPC_GSS` (net/sunrpc/Kconfig:6), `RPCSEC_GSS_KRB5`
  (net/sunrpc/Kconfig:19) — every symbol verified against v7.4-rc4 by
  N0-T02 — so a Kconfig dependency silently dropping a root fails the
  build instead of producing an empty scan over it.
  `PNFS_BLOCK_LAYOUT`/`PNFS_SCSI_LAYOUT` are optional roots (see
  [open questions](#open-questions)).
- Cost: a second `LLVM=1` kernel build for the NFS scope (see
  [open questions](#open-questions) for sharing kernel.nix's database
  instead). The five trees are ~176 files of C; the first run measured
  49 s of buildPhase on 24 cores for 174 entries (recorded in the
  [status ledger's N1 log](analysis-status.md#n1-log-compile-database)).

### Roots and generated sources

kernel.nix's roots regex for a `rootDirs` entry is `<dir>/.*\.c$` — any
depth, so the layout drivers (`fs/nfs/filelayout/...`) and
`net/sunrpc/auth_gss/...` are covered by the plain five-entry
`rootDirs`; no extra regex work is needed for them.

What nfs.nix adds is the generated-source exclusion. kernel.nix pins
`generatedRegex = "(?!)"` ("no generated C in this scope"), and the NFS
trees are the scope where that stops being true: `fs/nfsd/nfs2xdr_gen.c`,
`fs/nfsd/nfs4xdr_gen.c`, `fs/lockd/nlm3xdr_gen.c`, `fs/lockd/nlm4xdr_gen.c`
are generated by xdrgen from `Documentation/sunrpc/xdr/*.x`. Analyzing
generated parsers would file findings against code no human edits; the
specification is the right target, out of scope here. nfs.nix sets
`generatedRegex = "(^|/)[a-z0-9_]+_gen\\.c$"` — name-shaped rather than
an explicit list, so future xdrgen files (NFSv3 is an obvious candidate)
are covered without an edit. The hand written decoders
(`fs/nfs/nfs3xdr.c`, `fs/nfsd/nfs3xdr.c`) remain in.

### Ownership rules

`driver/rules/kernel.json` already teaches borrIR the slab/vmalloc/kvmalloc
families, `kfree`/`kfree_rcu`/`krealloc`, named slab caches, the netlink
skb pair, and the frees-index conventions the netlink scan audited
(borrir-scope.md's "annotation placement" section: `frees` and
`returns: alloc` are valid on declare *and* define lines, `borrows` on
declares and calls only). The NFS surface is mostly that same allocator
core — the shared rules carry over, and the NFS additions go in a sibling
`driver/rules/nfs.json` (or extend kernel.json; the split is decided by
whether a rule is meaningful outside the NFS scope — kernel.nix passes
`driver/rules/kernel.json` to check.py per target, so a third rules file
is the natural third target's). First candidates, each to be confirmed
by reading the tree before landing (a rule that does not match its
function is worse than no rule — it silently widens the FP queue, and
per borrir-scope.md a wrong `frees` index shows up immediately as a
missing E0002):

| pair / annotation | site (v7.4-rc4) | note |
|---|---|---|
| `rpc_malloc` → alloc, `rpc_free` → frees 0 | net/sunrpc/sched.c:1053, :1083 | **disproven by N2-T01's tree read** — `rpc_malloc(struct rpc_task *task)` returns `int` and stores the buffer in `task->tk_rqstp->rq_buffer`; `rpc_free(struct rpc_task *task)` frees that field through the task. The hand-off goes through a struct field, invisible to borrIR's parameter/return model, and `frees: 0` would falsely mark the task itself freed. No rule. The verified replacement pairs are in the [status ledger's N2 log](analysis-status.md#n2-log-rules-fixtures-first-report) |
| `xprt_alloc_bc_request`/`xprt_free_bc_request` | net/sunrpc/backchannel_rqst.c | backchannel requests; borrows from the transport's pool — likely a `borrows` rule, not alloc/free |
| `gss_mech_get`/`gss_mech_put`, `svc_xprt_get`/`svc_xprt_put` | auth_gss, svc_xprt.c | refcount pairs: borrIR has no refcount model; `get` should be annotated **alloc** and `put` **frees** only if the tree's convention makes the last put the free — it does not. Leave unannotated and let the queue adjudicate; documenting this decision in the rules file's comment. |
| `nfs_free_fattr` family | fs/nfs/client.c:1010 | free-side of `nfs_fattr_alloc` wrappers — needs the alloc side enumerated first |

`kfree_rcu` (16 sites across the three trees — 22 in the five-tree
scope as run) had no correct rule to inherit: every `kfree_rcu(p, rhf)`
expands to `kvfree_call_rcu(&p->rhf, p)` — the freed pointer is
parameter 1 — but kernel.json's kfree row (`kvfree\w*`) claims the name
with `frees: 0`, the wrong parameter, so the netlink scan cannot see
`kfree_rcu` frees at all. nfs.json adds the dedicated row (listed
before the kfree family; rule order is first-match-wins) and flags the
kernel.json shadowing to the netlink corpus.

The honest expectation, stated now so it is not a surprise later: the NFS
client's lifetime is *asynchronous* — allocations that outlive the function
(kicked off via `rpc_call_setup` and freed in callbacks) will report as
E0007 leaks at a higher rate than netlink's, where the SKB pairs are
intra-procedural. That is a shape, not a wall: the adjudicated postfilter
is exactly this (the E0007 refutation engine's dedicated slots, hand-offs
and phi-merged returns, per borrir-scope.md), and the refcount pairs above
have netlink precedent in the kernel scan's own review queue —
`neigh_delete` and `nlmsg_notify` stay in review *by design*, "two E0002
refcount shapes that need the refcount borrIR cannot see". Expect the NFS
refcount pairs (`gss_mech_get/put`, `svc_xprt_get/put`) to land in the same
row of the queue, not in a rule.

### Fixtures and selftests

[nix/borrir/driver/fixtures/nfs/](../../nix/borrir/driver/) mirrors the
two-file design of the existing fixtures: `ownership_cases.c` (+
`expected.json`) pins the raw borrIR codes for every new rule pair — one
function per row, declarations mirroring the rules above (`xprt_alloc`,
`nfs_alloc_fattr`, `kvfree_call_rcu`) — and `fp_cases.c` (+
`fp_expected.json`) pins the post-filter classifications for every NFS FP
shape the postfilter learns, including the shapes that must stay in
review. `selftest_fp.py`'s
synthetic-IR rows extend for NFS shapes -O0 compilation does not
reproduce. The selftest runs the whole pipeline (`clang -O0
-gline-tables-only` → `opt sroa/mem2reg` → ownership annotate →
`borrir check --escape-on-call --assume-external-reads`) over the cases
and fails if any row's codes drift — a borrir bump cannot silently
reclassify.

### Flake wiring

- `nix/borrir/nfs.nix`: the module (rootDirs, the Kconfig asserts, the
  generated regex), following kernel.nix's structure and taking the same
  `linuxSrc` input.
- `nix/borrir/default.nix`: a third instantiation; packages
  `borrir-nfs` (report) and `borrir-nfs-compile-db`, check
  `borrir-selftest-nfs`, exported through `borrirAnalysis.packages`/
  `.checks` the way `borrir-kernel` is today.
- `flake.nix`'s quick-reference header and
  [borrir-scope.md](../netlink/borrir-scope.md) gain the third target's
  lines.

Nothing else moves: the driver (`nix/borrir/driver/check.py`) is
target-agnostic; `load_units` already re.match's complete regexes and the
kernel DB's `command` entries; `fix_callbr` normalization (asm goto, static
keys) applies to NFS files too — the NFS trees have their share of static
keys (`nfs_debug` and the `sunrpc` tracepoints), so it stays.

### Expected scale and adjudication budget

The kernel scan's adjudicated state (borrir-scope.md's triage result) is
the reference point: 25 review rows after the machine pass (from 471
before the postfilter rounds), with every classified shape in `fp.txt`
and pinned by a fixture. The NFS set is a larger tree — 176 files,
189,219 lines, versus the kernel scan's five directories plus five files
— with more async lifetime and similar density, so the first run is
budgeted at a few hundred review rows before adjudication, one
adjudication round like the kernel's (`abcec5d63`'s "67 -> 41" and
`24913bda4`'s rounds) for the shapes the existing engine does not yet
cover, and a residual queue dominated by refcount pairs (by design, the
`neigh_delete` precedent) and async hand-off frees that need reading.
The adjudication order: `by-check.txt` groups first, then `review.txt`
by tree — sunrpc first (it is the shared foundation and the smallest).

## Fuzzing

Three tracks, ordered by how directly they reuse existing repo machinery.
All three need a kernel built with `KASAN` — kernel.nix's compile-DB
build disables it, so the fuzz kernel is a separate, small Nix target,
not a mode of the compile DB.

### The fuzz kernel

A third consumer of the one kernel pin, following the inet-diag series'
shape ([nix/kernel/inet-diag-all-netns.nix](../../nix/kernel/inet-diag-all-netns.nix)
builds a guest kernel from the `linux-src` pin; the series variant
[nix/kernel/inet-diag-net-next.nix](../../nix/kernel/inet-diag-net-next.nix)
carries a patch queue):

- `allmodconfig` minus signing, plus `KASAN`, `KCOV`, `DEBUG_INFO`,
  `PANIC_ON_OOPS` off, `panic_on_warn` settable from the command line, and
  the NFS Kconfig set above forced `=y` (not `=m`, so a netns can use it
  without module loading races in the fuzzer boot).
- `pahole` 1.32 and a full kernel build in the sandbox (the compile DB's
  build already proves the toolchain works; this variant adds BTF, which
  syzkaller's `vm` images want).
- Boots through the repo's microVM harness (mkVm.nix already boots guests
  with a custom kernel and drives them over serial with expect) — the fuzz
  VM differs in that it never powers off cleanly, so the harness grows a
  "collect `dmesg`, look for KASAN reports, reboot" loop instead of a
  self-test marker.

### F1: syzkaller over the syscall surface

What it covers: the mount-option parsing surface (fs_context) and all VFS
paths over a mounted NFS — no NFS wire protocol, at least to start.

- syzkaller from nixpkgs is `0-unstable-2024-01-09` — old. Pin
  `github:google/syzkaller` as a flake input, the way borrir is pinned, so
  descriptions and `syz-manager` match the kernel pin era. `inputs.nixpkgs.follows`
  as usual.
- The VM: microVM with the fuzz kernel, `fsopen("nfs")` reachable; an
  in-guest NFS server (kernel nfsd in the same guest on loopback, exported
  tmpfs) so a mounted NFS filesystem exists for the syscall fuzzer to
  exercise. The nfsd server side itself is not the target in F1 — the
  client is; the server is scenery.
- Descriptions: **answered by N0-T02** (see the status ledger's decision
  log; syzkaller master `sys/linux/filesystem.txt`, checked 2026-12-18):
  `fsopen`'s fs name is the `filesystem` string group and that group
  contains `"nfs"`, `"nfs4"` and `"nfsd"`, and the generic
  `fsconfig$FSCONFIG_SET_STRING` passes free-string keys and values —
  so NFS option parsing is reachable through the existing upstream
  descriptions, including `nfsd`'s own control filesystem
  (`nfsd_init_fs_context`, nfsctl.c:1374). Legacy `mount$nfs`/
  `mount$nfs4` also exist (`opts ptr[in, fs_options[stringnoz]]`), with
  syzkaller's own TODO acknowledging the missing server setup — they
  exercise option parsing and nothing after it. What the upstream corpus
  does *not* reach is anything after a successful mount: no server, no
  mounted NFS, no VFS-on-NFS. That gap is N7-T02's real question — the
  in-guest server (previous bullet) plus a description that mounts
  through it, or a `mount$nfs` variant pointed at the guest's loopback
  server. Either way, F1's corpus is the syzkaller upstream corpus —
  nothing repo-local to keep honest until crashers exist.
- Where it runs: `syz-manager` on the host against microVM instances, or a
  privileged one-shot VM app (`nix run .#syz-nfs-vm -- --hours 24`), the
  same shape as `test-linkmonitor-performance-vm`. Decide in N6 by which
  one keeps `/dev/kvm` and the serial console semantics intact.

### F2: wire mutation, the corpus move

The repo's signature, and the reason to start here: capture real NFS
traffic in a microVM, then mutate it — the xfrm crafted-reply sweep
(`internal/goip/testdata/xfrm-crafted/`, `TestXfrmMonitorCrafted`) is the
working precedent, promoted from a one-shot corpus to a persistent fuzz
loop.

- **Capture** (`microvm-x86_64-nfs-capture`, the sanctioned-capture shape):
  a root guest boots, starts kernel nfsd on loopback exporting a prepared
  tmpfs, mounts it with each of NFSv3, NFSv4.0, NFSv4.1, NFSv4.2
  (`nfs-utils` 3.2.1 in nixpkgs; `nfs-ganesha` 15.10 as an alternative
  server where the kernel one refuses a corner), and runs a scripted
  workload (create/lookup/readdir/write/lock/layout returns; `pnfs` needs
  `flexfilelayout`, which the client mounts with `-o
  minorversion=1,layouttype=flexfile` and a ganesha server — note it in
  the capture's README). `tcpdump` on loopback, written to
  `pkg/nfswire/testdata/<kernel>/captures/` with a manifest, committed the
  way the netlink event corpus is.
- **The MITM proxy** (new Go package, e.g. `internal/nfsmitm`): a TCP proxy
  that rewrites server replies on their way to the kernel client, or
  client requests on their way to the kernel nfsd, with structure-aware
  mutation: an XDR field walker that picks one field per iteration
  (length, count, array bounds, string terminator, bitmap, status), plus
  byte-level mutation as the cheap second stage. Seeds are the captured
  frames; the corpus is the Go fuzz corpus shape the repo already uses
  (`fuzz-all`, `FUZZTIME`).
- **The driver VM**: boots the fuzz kernel, mounts through the proxy, and
  runs a workload; the harness polls `dmesg` over serial for KASAN splats
  and reboots on panic, the loop the fuzz kernel section describes. One
  target per side: client replies and server requests are separate
  runners with separate corpora (`nfs-client-fuzz-vm`,
  `nfsd-server-fuzz-vm`).
- **The server side** is the easier start: a raw RPC client (Go, building
  the same XDR walker) talks to the kernel nfsd in the guest directly —
  no proxy needed, and AUTH_SYS needs nothing from the environment.

### F3: in-kernel decoder harness

The targeted complement: KUnit-style tests that call decoder entry points
directly with crafted buffers, in the kernel build, run in a microVM as a
kselftest. NFS has no in-tree KUnit today; this lands as a small patch
queue against the pin, carried in the repo the way the inet-diag series'
variant does ([nix/kernel/inet-diag-net-next.nix](../../nix/kernel/inet-diag-net-next.nix)
reads its patch directory and
[nix/kernel/inet-diag-series.nix](../../nix/kernel/inet-diag-series.nix)
rebases it — kept local, not posted, unless a test is part of an upstream
fix series; the netlink postings' pattern of fix + test applies).

Ordered by value: `fs/nfsd/nfs4xdr_gen.c` is generated (excluded), so the
first target is the compound-op dispatch and the hand-written pieces the
generator calls into, then `fs/nfs/nfs4xdr.c`'s decode helpers, then
`gss_rpc_xdr.c`. F3 is the only track that reaches code F2's proxy cannot
drive cheaply (deep compound-op chains), and it doubles as the reproduction
vehicle for F2 crashers — a wire crasher plus a KUnit row is the same
evidence the bond series' `testsuite` patch carried.

### Crashers and evidence

- Crashers land in `pkg/nfswire/testdata/crashers/` (raw frame + the
  mutation recipe), each with a reproduction procedure: the VM command, the
  KASAN report excerpt, and the `file:line` citation against the pin.
- A crasher is *not* automatically a finding: it is triaged like borrIR's
  review queue. Reachable-and-security-relevant ones become corpus entries
  in [docs/nfs/upstream](#findings-record-and-upstream-workflow) with the
  netlink findings-record table format.
- The fuzz kernels' builds are gated checks (`nix flake check` members at a
  smoke budget, like `fuzz-all`'s 10s-per-target check), with long runs as
  apps — the same two-speed arrangement the Go fuzzing uses.

## Findings record and upstream workflow

- [`docs/nfs/upstream/README.md`](upstream/README.md) (created 2026-12-18,
  empty) mirrors the netlink findings record: one directory per finding,
  one line per finding in the index, an email log, and a `summary.md`
  prioritization when one is owed. Columns: the finding, affected (kernel
  version observed + pin revision), fixed upstream, evidence (the crasher
  row, the borrIR report line, the KUnit row), sent. It carries the
  finding-doc anatomy, the posting discipline (dry-run-only `send.sh`,
  `verify/` logs, two open postings counted across both corpora) and the
  `C`/`S`/`P` family-ID scheme; its location decision (this directory vs
  `kernel-nfs-*` rows in the netlink index) is recorded there as open.
- `docs/nfs/bug-classes.md` mirrors the netlink working checklist: the
  recurring shapes the corpus finds, run over target code before each
  capture increment. The netlink corpus's dozen iproute2 shapes will not
  transfer directly; the first NFS classes come from the borrIR code
  histogram (E0006/E0007 dominant) and the XDR walker's blind spots.
- Postings go to `linux-nfs@vger.kernel.org`: client findings CC the
  client entry (Trond, Anna), server findings CC the server entry (Chuck,
  Jeff). The series shape follows the bond flagship: cover letter with
  issue → test → fix, LLM use disclosed.
- The `docs/netlink/upstream` corpus is unaffected; NFS entries link there
  when a finding crosses over (the nfsd/sunrpc genl families' findings
  belong to *this* corpus, filed from the first day — `nfsd_netlink`
  admin ops are in scope for F2's netns-local track).

## Phased roadmap and tasks

Task IDs are `Nnn-Tmm`: `N` for the NFS plan, `nn` for the phase, `mm` for
the task. IDs are stable; scope changes split or defer IDs, never renumber
them. A task is done when its "Done when" passes as run, with the evidence
recorded in the status ledger
([analysis-status.md](analysis-status.md)).

| Phase | Scope | Tasks | Depends on |
|---|---|---|---|
| N0 | plan, scope, threat model, status doc | 2 | — |
| N1 | compile database extension | 3 | N0 |
| N2 | rules, fixtures, first report | 3 | N1 |
| N3 | adjudication, postfilter, findings record | 3 | N2 |
| N4 | fuzz kernel | 2 | N0 |
| N5 | capture corpus | 3 | N4 |
| N6 | F2 harnesses (server side first) | 4 | N5 |
| N7 | F1 syzkaller | 3 | N4 |
| N8 | F3 decoder harness, crasher reproductions | 2 | N6 |
| N9 | first upstream postings | 1 | N3 |

```
N0 ─┬─ N1 ─ N2 ─ N3 ──────────────────┐
    └─ N4 ─ N5 ─ N6 ─ N8 ─ N9         │
             (N7 runs alongside N5/N6, sharing N4's kernel)
```

Selected tasks with gates (the full per-task detail lives in the status
doc once N0 lands):

- **N0-T01** this document, reviewed. Done when: reviewed against the local
  trees' current state and accepted; the status ledger exists.
- **N0-T02** attack-surface verification. Done when: every row of the trust
  table cites a real entry point (function or syscall), checked against
  v7.4-rc4 or the pin — including the fsopen/name-description question in
  [F1](#f1-syzkaller-over-the-syscall-surface).
- **N1-T01** `nfs.nix` (rootDirs, the Kconfig assert pass). Done when:
  `nix build path:.#borrir-nfs-compile-db -L` succeeds, and the entry
  count the DB prints includes the five trees' files.
- **N1-T02** roots + generated-source exclusion. Done when:
  `load_units` over the new DB yields the expected file list (spot-check
  against `find fs/nfs fs/nfsd fs/nfs_common fs/lockd net/sunrpc -name
  '*.c'` minus `_gen.c`), and the NFS report's `coverage.txt` `files=` row
  matches it.
- **N1-T03** default.nix registration + flake targets + the scope doc's
  lines. Done when: `borrir-nfs` and `borrir-nfs-compile-db` build and
  `borrir-selftest-nfs` appears in `nix flake check`, the way
  `borrir-selftest-kernel` does.
- **N2-T01** rules: enumerate the sunrpc alloc/free pairs by reading the
  tree (the table above is the candidate list, not the result); each rule
  matches a real callee name. Done when: every rule in
  `driver/rules/nfs.json` cites its site in a comment, and no rule matches
  zero call sites in the run.
- **N2-T02** fixtures for every new rule: ownership rows + the fp rows for
  any NFS-specific classified shape. Done when:
  `borrir-selftest-nfs` is green as a flake check.
- **N2-T03** first full report. Done when: `borrir-nfs` builds with
  `failed=0` in coverage.txt; the numbers are recorded in the plan's
  status ledger.
- **N3-T01..T03** adjudicate sunrpc → nfsd → nfs; extend postfilter only
  per proven shape, each pinned by a fixture row; file the first
  findings in `docs/nfs/upstream`. Done when: review.txt is empty for the
  shapes classified, and every classified shape has a fixture row.
- **N4-T01** fuzz kernel derivation. Done when: the KASAN+KCOV kernel boots
  in a microVM and `dmesg` shows KASAN armed; a synthetic splat (the repo's
  existing `kcsan-task-flags` repro is the shape) is collected through the
  serial console by the harness.
- **N4-T02** crasher-collection loop in the VM harness. Done when: the
  harness survives a guest panic, records it, and reboots.
- **N5-T01..T03** capture VM (server bring-up, client mounts, workload
  script); corpus + manifest committed; README. Done when: NFSv3 and one
  NFSv4 minor version captured, checked into
  `pkg/nfswire/testdata/`, and the captures replay into a mount.
- **N6-T01** XDR field walker (Go) with unit rows: `tools/nfsxdr`, walking
  by RPC-language definitions kept in `tools/nfsxdr/xdr/`. **N6-T02** raw RPC
  client
  runner against kernel nfsd. **N6-T03** reply-side proxy for the client.
  **N6-T04** Go fuzz integration of both sides with committed seed corpora
  and a smoke-budget flake check. Done when: each runner reproduces one
  known-bad shape (a hand-crafted short reply, e.g. a truncated READDIR
  list) as a crasher *or* a clean refusal, deterministically.
- **N7-T01** syzkaller pin + manager app. **N7-T02** descriptions audit.
  **N7-T03** first continuous run window, with triage notes. Done when: a
  crasher corpus exists or the window closes clean, either way recorded.
- **N8-T01** first decoder KUnit patch queue row. **N8-T02** crasher →
  KUnit reproduction procedure. Done when: an F2 crasher (or a
  hand-crafted one) is reproduced by an in-kernel test in a VM.
- **N9-T01** first posting series. Done when: a finding with evidence and
  a fix is sent to linux-nfs@ with the cover-letter shape, and the
  findings record's `sent` column links the thread.

## Costs and risks

- **Compile-DB build time.** `nfs.nix` adds a second `LLVM=1` kernel
  build to the borrIR inputs (the open question 2 default); both are
  cached per revision, so a bump pays each once. If the two builds prove
  to dominate iteration, the sharing alternative in open question 2
  collapses them to one.
- **Adjudication load.** NFS's async lifetimes inflate E0007 and the
  refcount-shaped FPs (see [ownership rules](#ownership-rules)). If the
  first pass shows the queue at multiples of netlink's, the phases stay
  valid but N3's budget (sessions, not days) needs a real number from
  N2-T03's report before N9 is scheduled.
- **syzkaller description drift.** Pinning upstream syzkaller adds a
  moving input to `flake.lock`; the borrir precedent (pinned, bumped on a
  procedure, selftest-pinned) is the model.
- **KASAN guest throughput.** Loopback NFS in a KASAN microVM is slow; the
  capture phase (N5) deliberately uses the *stock* guest, not the fuzz
  kernel, so corpus collection does not pay KASAN's tax.
- **Wire-crasher validity.** A mutated reply that a real, correct client
  would reject before mounting is still a valid finding only if the kernel
  parses it — the walker must record where in the mount/state sequence the
  frame was injected, or the corpus conflates unreachable shapes. The
  manifest carries the injection point per seed.
- **No NFS experts in-repo yet.** The netlink corpus's findings record was
  built with subsystem fluency that NFS work must rebuild; N0-T02's
  verification pass is the deliberate first payment on that debt.

## Open questions

1. `PNFS_BLOCK_LAYOUT`/`PNFS_SCSI_LAYOUT` in the roots: they need a block
   device path in the guest to do anything, but the *decoders* are
   reachable without one. Default: include in the DB assert list, exclude
   from the analysis roots until a capture (N5) exercises them; revisit
   after the first report.
2. **Answered by N1 (2026-12-19)** — `nfs.nix` builds its own compile
   database (a second `LLVM=1` build of the same pin, 49 s buildPhase;
   the shared alternative would have saved less than a minute and
   coupled two corpora's cache keys), keeping kernel.nix byte-stable.
   Recorded in the [decision log](analysis-status.md#decision-log).
3. **Answered during N0-T02** — recorded in the status ledger's decision
   log and folded into [F1](#f1-syzkaller-over-the-syscall-surface):
   `fsopen`'s fs name is the `filesystem` string group containing `nfs`,
   `nfs4` and `nfsd`, and the generic `fsconfig` SET_STRING description
   passes free-string key/value pairs, so NFS option parsing (client and
   nfsd control mount) is reachable through the existing upstream
   descriptions. The unanswered remainder — post-mount VFS coverage — is
   now N7-T02's real question. F1's option-parsing delta is small enough
   that F2 stays the recommended start; N7 sits behind it unless the
   mounted-NFS gap turns out to be cheap to close.
4. Whether the nfsd/sunrpc genl families get proto-audit coverage (the
   xdp2 oracle's UAPI set) is a separate decision owned by the netlink
   corpus, not this plan; it is noted here only because `nfsd.yaml` and
   `sunrpc_cache.yaml` are the bridge.
5. GSS/KRB5 fuzzing needs a gssproxy or keytab in the guest to get past
   context establishment, or the walker must inject tokens post-auth from
   captures. The latter is cheaper; it also means the capture (N5) needs
   one AUTH_SYS and one krb5 mount. Decide at N5-T02.

## Out of scope

- The xdrgen specifications (`Documentation/sunrpc/xdr/*.x`) as analysis
  targets, and the generator itself.
- NFS over RDMA (`net/sunrpc/xprtrdma`): the repo has RDMA tooling
  (linkmonitor), but the fuzz kernel would need soft-roce in the guest and
  the payoff is narrower; revisit after F2 is running.
- The userspace halves: nfs-ganesha and libnfs are *tools* here (server
  for captures, oracle client), not analysis targets. nfs-utils is
  scenery. If a userspace findings corpus is wanted later, it gets its own
  plan — the way iproute2 did.
- Analyzing torvalds/master separately: findings are re-checked against
  HEAD before posting, not built against it.
- Any xtcp2 runtime feature changes. The NFS corpus documents the kernel;
  xtcp2 does not parse NFS traffic (yet — the corpus's testdata shape is
  chosen so a Go NFS wire parser could grow beside it, but that is a
  different plan).
