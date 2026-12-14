# borrIR over the netlink boundary: iproute2 and the kernel's netlink surface

**Scope doc.** This is the record of what `nix/borrir` scans, why the
harness looks the way it does, and what the reports mean. The two code
sides of the netlink boundary xtcp2 lives on — iproute2 (the reference
userspace) and the kernel's netlink-facing code — are checked with
[borrIR](https://github.com/fzakaria/borrir) (pinned at `1790d74c`), the
LLVM-IR borrow checker, through the harness FRR built for their own tree
(`nix/analysis/borrir` in the FRR checkout): the same driver design,
generalized, with the FRR-specific adjudication tables dropped and the
generic shapes kept.

## What runs

```
nix build .#borrir-iproute2     # report: <out>/review.txt is the queue
nix build .#borrir-kernel       # report: <out>/review.txt is the queue
nix build .#borrir-iproute2-compile-db   # the databases, for debugging units
nix build .#borrir-kernel-compile-db
nix flake check                 # the two selftests gate the rules files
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
