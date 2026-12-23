# nix/borrir/default.nix
#
# borrIR (github:fzakaria/borrir), a borrow checker over LLVM IR, run
# against the two C sides of the netlink boundary xtcp2 lives on:
# iproute2 (the reference userspace) and the kernel's netlink surface.
# The harness is ported from FRR's nix/analysis/borrir (the same
# driver design, generalized), where it ran over the full FRR tree.
#
#   nix build .#borrir-iproute2     ip/ lib/ tc/ bridge/ ... (all netlink dirs)
#   nix build .#borrir-kernel       net/netlink net/sched net/bridge ... (scoped)
#   nix build .#borrir-nfs          fs/nfs fs/nfsd fs/nfs_common fs/lockd net/sunrpc
#   nix build .#borrir-inet         net/ipv4 net/ipv6 (IPv4, IPv6, TCP)
#   nix build .#borrir-net          all of net/ (SCTP, MPTCP, TIPC, netfilter, ...)
#   nix flake check                 runs all three selftests (checks.borrir-*)
#
# Read the reports as: review.txt = the queue, fp.txt = classified
# known-FP shapes, detail.txt = findings with borrIR's secondary spans.
# The selftests pin the ownership rules: every alloc/free pair in
# rules/*.json has a fixture case that must produce (or not produce)
# exactly the expected borrIR codes.
{
  pkgs,
  lib,
  iproute2Src,
  linuxSrc,
  borrir,
}:

let
  llvm = pkgs.llvmPackages_22;
  driver = ./driver;

  iproute2 = import ./iproute2.nix {
    inherit
      pkgs
      lib
      llvm
      driver
      borrir
      iproute2Src
      ;
  };

  kernel = import ./kernel.nix {
    inherit
      pkgs
      lib
      llvm
      driver
      borrir
      linuxSrc
      ;
  };

  nfs = import ./nfs.nix {
    inherit
      pkgs
      lib
      llvm
      driver
      borrir
      linuxSrc
      ;
  };

  inet = import ./inet.nix {
    inherit
      pkgs
      lib
      llvm
      driver
      borrir
      linuxSrc
      ;
  };

  net = import ./net.nix {
    inherit
      pkgs
      lib
      llvm
      driver
      borrir
      linuxSrc
      ;
  };
in
{
  packages = {
    borrir-iproute2 = iproute2.report;
    borrir-kernel = kernel.report;
    borrir-iproute2-compile-db = iproute2.compileDb;
    borrir-kernel-compile-db = kernel.compileDb;
    borrir-nfs = nfs.report;
    borrir-nfs-compile-db = nfs.compileDb;
    borrir-inet = inet.report;
    borrir-inet-compile-db = inet.compileDb;
    borrir-net = net.report;
    borrir-net-compile-db = net.compileDb;
  };

  checks = {
    borrir-selftest-iproute2 = iproute2.selftest;
    borrir-selftest-kernel = kernel.selftest;
    borrir-selftest-nfs = nfs.selftest;
  };
}
