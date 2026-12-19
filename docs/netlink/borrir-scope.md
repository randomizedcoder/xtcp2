# borrIR over the netlink boundary: iproute2 and the kernel's netlink surface

**Scope doc.** This is the record of what `nix/borrir` scans, why the
harness looks the way it does, and what the reports mean. The two code
sides of the netlink boundary xtcp2 lives on — iproute2 (the reference
userspace) and the kernel's netlink-facing code — are checked with
[borrIR](https://github.com/fzakaria/borrir) (pinned at `1790d74c`), the
LLVM-IR borrow checker, through the harness FRR built for their own tree
(`nix/analysis/borrir` in the FRR checkout): the same driver design,
generalized, with the FRR-specific adjudication tables dropped and the
generic shapes kept. The third target, the NFS subsystem scan
(`nix/borrir/nfs.nix`), reuses this harness unchanged and keeps its own
rules and adjudication in `nix/borrir/driver/rules/nfs.json` and
[docs/nfs/analysis-plan.md](../nfs/analysis-plan.md) — its corpus, trust
model and review queue are recorded there, not here.

## What runs

```
nix build .#borrir-iproute2     # report: <out>/review.txt is the queue
nix build .#borrir-kernel       # report: <out>/review.txt is the queue
nix build .#borrir-nfs          # report: <out>/review.txt is the queue
nix build .#borrir-iproute2-compile-db   # the databases, for debugging units
nix build .#borrir-kernel-compile-db
nix build .#borrir-nfs-compile-db
nix flake check                 # the three selftests gate the rules files
```

The reports are **packages, not checks**: findings are a review queue,
not a pass/fail gate. The selftests (`checks.borrir-selftest-*`) are
checks, so the ownership rules cannot silently rot: every alloc/free
pair in `nix/borrir/driver/rules/*.json` has a fixture case that must
produce (or not produce) exactly the expected borrIR codes.

Read the report as:

* `review.txt` — the queue: findings that survived the post-filter.
* `fp.txt` / `fpcount.txt` — findings classified as known-FP shapes,
  with the reason.
* `detail.txt` — findings with borrIR's secondary spans (acquisition
  sites, prior borrows).
* `failed.txt` — units that could not be compiled or parsed.

## The scope

Deliberately **not** a whole-tree scan on either side:

* **iproute2** (`nix/borrir/iproute2.nix` `rootDirs`): `ip lib tc
  bridge dcb devlink dpll genl misc netshaper rdma ss tipc vdpa netem` —
  every netlink-CLI directory (bison/flex output excluded as generated).
* **kernel** (`nix/borrir/kernel.nix` `rootDirs`/`rootFiles`):
  `net/netlink` (the transport), `net/sched` (everything `tc`
  programs), `net/bridge`, `net/l2tp`, `drivers/net/vxlan`, plus the
  individual netlink-facing files `net/core/{rtnetlink,neighbour,
  fib_rules}.c` and `net/ipv4/{ipmr,ipmr_base}.c`. The tree is built
  `LLVM=1 allmodconfig` with debug info, sanitizers, LTO, CFI, module
  signing and keyrings switched off (they change nothing the -O0 IR
  recompile sees, and each one drags in more tools), then only the
  scoped directory goals are built — `make net/sched/` and friends are
  single-target Kbuild goals, so no vmlinux is ever linked.
* **nfs** (`nix/borrir/nfs.nix` `rootDirs`): `fs/nfs`, `fs/nfsd`,
  `fs/nfs_common`, `fs/lockd`, `net/sunrpc` — the client and server
  trees behind NFS's wire formats, from the same `linux-src` pin as the
  kernel scan. Two additions the scope makes necessary: a Kconfig
  assert pass (the five trees hang off explicit Kconfig families that
  nothing else selects, so a Kconfig change could silently drop a root;
  each symbol is asserted `=y`/`=m` before the build) and a
  generated-source cut (`fs/nfsd/nfs{2,4}xdr_gen.c`,
  `fs/lockd/nlm{3,4}xdr_gen.c` are xdrgen output — findings against
  generated parsers file against code no human edits).

Growing the scope means editing `rootDirs`/`rootFiles` only: the same
lists drive the build targets, the compilation database and the report
roots.

## Why the harness looks the way it does

### Annotation placement (the two experiments)

borrIR knows the libc pairs natively (`malloc`/`free`, `strdup`,
`realloc`…) but neither iproute2 nor the kernel uses `free()` for its
own objects: json writers, skbs, kmem and neighbour references have
their own allocators and deallocators. `driver/ownership.py` teaches
those to borrIR as LLVM attributes from `driver/rules/*.json`
(`returns: "alloc"` → `noalias`, `frees: N` → `borrir.free` on
parameter N, `borrows` → `borrir.ref`), and the placement rules were
decided **empirically** against borrIR `1790d74c`:

1. **`frees` and `returns: alloc` are valid on declare *and* define
   lines.** The kernel's deallocators and allocators are plain
   `static inline` wrappers (`kfree_skb` → `__kfree_skb`,
   `nlmsg_unicast` → `netlink_unicast`, `nlmsg_new` → `alloc_skb`), so
   at -O0 they appear as internal *defines*, never declarations. A
   define-line annotation propagates through borrIR's callee summary to
   every caller (verified: the caller gets E0002 for a use-after-free
   while the wrapper's own body stays clean).

2. **`borrows` (`borrir.ref` = readonly+shared) must go on declares and
   call lines only.** On a define it makes borrIR check the callee's own
   body with readonly parameter semantics, which flags the callee's own
   legitimate stores (E0004).

This asymmetry is the reason the kernel rule set annotates both
`netlink_unicast` (a declaration: `frees: 1`, skb is parameter 1) and
its static-inline wrappers separately (`rtnl_unicast(skb, net, pid)`
takes the skb as parameter **0**; `nlmsg_unicast(sk, skb, portid)` as
parameter 1 — the `frees` indices are 0-based parameter indexes, and
every one of them was checked against the v7.4-rc4 signatures; the
same audit fixed `krealloc` (p is parameter 0) and
`skb_free_datagram` (skb is parameter 1)).

### borrIR cannot follow a stack slot that is passed on

At -O0 every C local lives in its own alloca. borrIR tracks what a slot
holds only while the slot is never passed to a callee (`followed_slots`
excludes passed-on slots — a callee may write through the pointer,
`posix_memalign` style). Two consequences:

* The plain iproute2 idiom `json_writer_t *w = jsonw_new(f); …
  jsonw_destroy(&w);` keeps the raw allocation live at return — the
  `frees` annotation kills the *slot*, which is all borrIR sees — so
  every real `jsonw_destroy(&w)` call site reports E0007 raw. (The same
  applies to any `destroy(&p)`-shaped API.)
* The C null guard `if (!w) return;` tests the *loaded slot*, not the
  allocation register, so the guard does not register against the
  allocation.

The post-filter (`driver/postfilter.py`) handles both, in the E0007
refutation engine:

* The value chain grows with **loads from a dedicated slot** — a stack
  place (alloca, or a constant-index field of one) whose every store
  stores a chain value or NULL. That links the null guard to the
  allocation.
* A **frees-rule call taking the dedicated slot as its frees argument**
  (`destroy(&w)`) counts as the free itself, at the call site, so the
  usual CFG path reasoning decides whether it happens on every path.
* A store into a **non-stack** place (a heap object, a global, a
  caller's object) stays an escape, as in the FRR engine; but a store
  into a stack slot that never reaches a frees-rule callee is **not**
  an escape — a local slot that dies with the frame holding the last
  reference is exactly the leak E0007 exists to report. (The FRR
  engine counted every store as a consume, which would have swallowed
  `print_only_then_leak`-shaped real leaks in these trees; the
  fixture `fixtures/*/fp_cases.c` keeps one of each to pin this.)

The kernel mostly passes its pointers directly (`neigh_release(n)`,
`free_fib_info(fi)`), where borrIR's own analysis is complete: the
`neigh_ok`/`fib_ok` fixture rows come out with no findings at all,
null guard included — the dedicated-slot machinery is needed only for
the iproute2 double-pointer destroyers.

### The other borrIR shapes the E0007 engine refutes

The full-tree triage (the round that took iproute2 from 76 review rows
to 9 and the kernel from 471 to 25) isolated more -O0/borrIR shapes,
each now part of the engine and pinned by a fixture:

* **DFS state explosion** — many independent conditionals between the
  allocation and the return (tcp_show_info) blow the 20000-state cap
  through the branch-facts tuples. Facts are a prune, never a
  widening: on overflow the engine retries with plain reachability.
* **phi-merged returns** — clang at -O0 folds every `return` into one
  ret fed by a phi, and borrIR's provenance of a phi that also merges
  null loses the root, so every null-guarded allocator reports a
  leak at its ret. A ret edge whose phi incoming carries the chain
  hands the allocation off on that path (path-sensitive; a `return
  NULL` with the value live stays in review).
* **embedded-member hand-off** — `list_add_tail(&item->list, head)`:
  the chain grows through getelementptrs of chain values, so a callee
  taking `&obj->field` escapes the object and a store *into* the
  object's fields is a mutation, not a hand-off.
* **ERR_PTR slot stores** — `p = alloc(); p = ERR_PTR(err); return
  p;` stores an inttoptr into the slot; sentinels join null as the
  allowed non-chain stores.
* **volatile publication** — `rcu_assign_pointer` stores through a
  volatile, round-tripped via ptrtoint/inttoptr, and the store regexes
  now take the qualifiers, `@globals`, and both halves of the round
  trip. A variable-index gep is stack only when its base is an
  alloca (`tab[i]` through a local is an escape).
* **lifted null guards** — `if (!p)` compiles to xor/zext/sext chains
  ending in `icmp ne i64 %lifted, 0`; the guard walk descends the
  lifting chain counting polarity flips, or the OOM path of every
  allocator reads as a leak.
* **`br i1 false`** — the WARN_ON macros leave constant-folded
  branches; `_succs` yields the taken edge.

And the classifier's adjudicated-FP shapes beyond E0007:

* **E0003 parent+embedded call arguments** — `helper(ctx, &ctx->field)`
  (devlink's `dl_argv_uint32_t(dl, &dl->flash.overwrite)`, the
  kernel's `call_rcu(&obj->rcu, …)`): one argument a constant-index
  selector into the other's object. The same register passed twice is
  the intrusive-list head-as-node cast (`__skb_queue_after(list,
  (struct sk_buff *)list, newsk)`).
* **E0004 const globals** — any rodata global (policy tables,
  `@all_zeros_mac`, `rtnl_msg_handlers`) into a callee whose
  unannotated parameter borrIR models as mutable; borrIR's own “is a
  immutable global” secondary is the proof. A readonly parameter
  forwarded to another unannotated callee is the same shape.
* **E0006 memset/memcpy aggregates** — `memset(&buf[0], 0, n)` through
  a cursor is the array's own storage; a memcpy whose destination
  cursors into the borrowed buffer with a foreign source is
  `addattr_l`'s append idiom. A memcpy with both operands from the
  same buffer stays for reading — that is the real overlap shape.

## The triage result

The review queues are the product; `fp.txt` records every classified
shape with its reason. After the machine pass, what is left needs a
human:

**iproute2 (9 rows)** — `lib/utils.c:read_prop` **double `fclose`**:
the success path closes the FILE* at line 83 and the malformed-value
branches after it (89, 94) `goto out` → `fclose(fp)` again at 100 — a real bug (UB on
a closed FILE*, heap-corruption class), drafted upstream as T23 →
[posting 29](upstream/next-postings/29-read-prop-double-fclose/)
(`iproute2-tunnel-tuntap.md`'s original triage). The five E0005s are the
`filter.flushb = flushb` idiom (a file-scope global retaining a stack
buffer past the flush loop — real escape, benign in iproute2's
one-command-per-process lifecycle). `lnstat_util.c:254` and the two
E0003s are single-alias calls to read by hand.

**kernel (25 rows)** — two E0002 refcount shapes that need the
refcount borrIR cannot see: `neigh_delete` (`neigh_release` then
`neigh_remove_one` — the table's reference keeps the object alive;
introduced by `5071034e4af7` “Really delete an arp/neigh entry”), and
`nlmsg_notify` (`refcount_inc(&skb->users)` before the multicast
compensating the multicast+unicast double consume). Seven E0007s are
double-test correlations (`tcf_chain0_head_change_cb_add` re-loads
`chain0` between two tests of it; correlating loads of the same place
through intervening calls cannot be proven sound cheaply — those stay
by design). The rest are single derived-alias calls and scoped stack
escapes (`LIST_HEAD` batching heads, `cb->extack = &extack`) whose
safety depends on callee behavior.

### Kernel IR quirks the driver repairs

* **`callbr` (asm goto)** — the kernel headers are full of it (jump
  labels, static calls, instrumented atomics), and borrIR's IR parser
  does not know the instruction. `check.py:fix_callbr` rewrites
  `callbr … to label %x [label %y…]` into `call …` + `br label %x`:
  the asm-goto edges become unreachable labels (still parsed, never
  walked), the fallthrough becomes an ordinary branch, and the `!`
  label constraints are dropped from the constraint string.
* **The nix clang wrapper injects `-nostdlibinc`** on every
  invocation, and Kbuild's clang flags carry
  `-Werror=unused-command-line-argument`, which errors on the
  headerless `scripts/mod/empty.c` TU the prepare step compiles. The
  kernel is therefore built with the **raw** clang
  (`llvm.clang-unwrapped`) as `CC`, while `HOSTCC` keeps the wrapped
  one (the host tools need libc).
* **`-mllvm -enable-fs-discriminator=true`** and friends are dropped
  from the recorded flags (`keep_flags`'s `SKIP_PAIRED`): codegen and
  debug-info options that the -O0 IR recompile must not inherit.
* Kconfig `select` chains force `scripts/sign-file` (the one hostprog
  with a libcrypto dependency) unless `SECURITY_LOCKDOWN_LSM` and
  `IMA_APPRAISE_MODSIG` are disabled along with `MODULE_SIG`, and
  `X86_NATIVE_CPU` would record `-march=native` — a `.cmd` database
  describing the build machine instead of the tree.

### Compilation databases

iproute2's recursive make records a per-subdirectory `directory` with
subdir-relative `-I` flags, so the driver compiles each unit from its
own recorded directory with the absolute file path, while the report
labels stay relative to the database root. The kernel's
`gen_compile_commands.py` writes `command` strings rather than
`arguments` lists; `load_units` takes either.

## Iterating

*Local checkouts* (see `flake.nix` for the exact URLs):

```
nix build .#borrir-kernel \
  --override-input linux-src 'git+file:///home/das/Downloads/linux?ref=<branch>&shallow=1'
nix build .#borrir-iproute2 \
  --override-input iproute2-src 'git+file:///home/das/Downloads/iproute2?ref=<branch>&shallow=1'
```

*Fixtures:* `nix/borrir/driver/fixtures/{iproute2,kernel}/` —
`ownership_cases.c` (+`expected.json`) pins the raw borrIR codes for
every rule pair (the annotation layer), and `fp_cases.c`
(+`fp_expected.json`) pins the post-filter classifications, including
the shapes that must stay in review. `selftest_fp.py` additionally
runs synthetic-IR diagnostics for the shapes -O0 compilation does not
reproduce.

*Adding a rule:* add the entry to `rules/*.json`, add an
`ownership_cases.c` row to `expected.json`, and run the selftest — a
wrong `frees` index shows up immediately as a missing E0002.
