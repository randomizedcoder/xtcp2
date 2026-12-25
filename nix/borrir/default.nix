# nix/borrir/default.nix
#
# borrIR (github:fzakaria/borrir), a borrow checker for LLVM IR — use after
# free, double free, leaks, dangling stack pointers and aliasing, checked
# one function at a time — over the two upstream trees the netlink findings
# corpus is filed against (docs/netlink/upstream):
#
#   iproute2        iproute2 main, pinned by the flake input iproute2-src.
#                   The corpus's userspace half: tc/bridge/ip/tipc/... print
#                   and write paths, where B110, W383-W386, Q34/Q36 and the
#                   rest of the memory-safety findings live.
#   kernel-netlink  net-next at the repo's existing kernel pin (the same
#                   source.json the inet-diag guests build), over the
#                   netlink-facing subsystems the kernel findings cover:
#                   net/core, net/netlink, net/sched, net/bridge, net/l2tp,
#                   net/mptcp, net/ipv6/ila, drivers/net/vxlan, ipmr.
#
# Targets (nix build path:.#NAME -L):
#   borrir-iproute2, borrir-kernel-netlink     the reports (never fail on
#                                              findings; adjudicate
#                                              review.txt, then extend
#                                              driver/postfilter.py)
#   borrir-selftest-iproute2, borrir-selftest-kernel
#                                              also flake checks: the
#                                              rules and the pipeline,
#                                              pinned per fixture row
#   borrir-compile-db-iproute2, borrir-compile-db-kernel-netlink
#                                              the compilation databases
#
# borrIR's own libc pairs (malloc/calloc/strdup/realloc/free/fclose) are
# built in; the trees' own allocators (kmalloc/kfree, nlmsg_new/kfree_skb,
# open_memstream/fclose, ...) are taught via rules/*.json, and each rule is
# pinned by a fixture row. The harness is the FRR one (frr's
# nix/analysis/borrir), adapted: --rules selects the pair table, roots are
# complete regexes, and compilation databases may carry bear's "arguments"
# or the kernel gen_compile_commands.py's "command" form.
{
  pkgs,
  lib,
  borrir,
  iproute2Src,
}:

let
  driver = ./driver;
  roots = import ./roots.nix;
  mkBorrir = import ./borrir.nix {
    inherit
      pkgs
      lib
      borrir
      driver
      ;
  };

  iproute2CompileDb = import ./compile-db-iproute2.nix {
    inherit pkgs;
    src = iproute2Src;
  };

  kernelCompileDb = import ./compile-db-kernel.nix { inherit pkgs lib; };

  # The compile DB's -I paths point into these store paths; the runner
  # needs them in its closure to recompile each TU.
  iproute2Deps = with pkgs; [
    db
    iptables
    libmnl
    elfutils
    libbpf
    python3
  ];
in
{
  iproute2 = mkBorrir {
    name = "iproute2";
    compileDb = iproute2CompileDb;
    rootsRegex = roots.iproute2.regex;
    generatedRegex = roots.iproute2.generatedRegex;
    rules = ./rules/iproute2.json;
    deps = iproute2Deps;
    fixtures = ./fixtures/iproute2;
  };

  kernel = mkBorrir {
    name = "kernel-netlink";
    compileDb = kernelCompileDb;
    rootsRegex = roots.kernel.regex;
    generatedRegex = roots.kernel.generatedRegex;
    rules = ./rules/kernel.json;
    deps = [ ];
    fixtures = ./fixtures/kernel;
  };
}
