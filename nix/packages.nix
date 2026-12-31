# nix/packages.nix
#
# Package definitions for xtcp2.
#
# Three categories:
#   - nativeBuildInputs: build-time tools (compilers, codegen)
#   - buildInputs: libraries needed at link/runtime (xtcp2 is pure Go, so empty)
#   - devTools: extras for the developer shell only
#
{ pkgs }:

let
  versions = import ./versions.nix { inherit pkgs; };
in
{
  # Build-time only (used inside derivations)
  nativeBuildInputs = [
    versions.go
    pkgs.git
    pkgs.cacert
  ];

  # Link/runtime deps. xtcp2 is pure Go (CGO_ENABLED=0) so this stays empty.
  buildInputs = [ ];

  # Developer shell only. Goal: every contributor command works out of the box.
  #
  # Everything here builds on every supported host. Tools that only exist on
  # Linux live in devToolsLinux so the macOS shell (nix/darwin.nix) can take
  # this list as is; `lib.meta.availableOn` on the pinned nixpkgs is the
  # authority for which is which.
  devTools = with pkgs; [
    # Go ecosystem
    versions.go
    gopls
    gotools
    delve
    go-tools # staticcheck etc.
    versions.golangci-lint
    versions.gosec

    # protobuf / gRPC
    versions.buf
    versions.protoc
    versions.grpcurl

    # netlink / TCP debugging. `ss` ships inside iproute2, which is Linux-only
    # (devToolsLinux); on a Mac the collector is xtcp2-mac itself.
    tcpdump

    # HTTP / data plumbing
    curl
    jq
    netcat-gnu

    # Nix tooling
    versions.nixfmt

    openssh
    tmux

    # Container plumbing
    skopeo # inspect dockerTools-built images without docker

    # S3 / parquet debugging on the host. Garage (the in-VM S3 server) is
    # Linux-only (devToolsLinux); Vector is left out while nixpkgs' vector
    # 0.59.0 fails to build (vector-common denies Rust's fetch_update
    # deprecation); no microvm flavor uses it.
    rclone
    duckdb
  ];

  # Linux-only developer tools: iproute2/ss, the ptrace tracers, io_uring,
  # the microvm stack and Garage. See devTools above for why they are apart.
  devToolsLinux = with pkgs; [
    # ss ships inside iproute2 — no separate nixpkgs attr exists for it.
    iproute2
    strace
    ltrace

    # io_uring observability
    liburing # provides io_uring-test / liburing headers for native probing

    # MicroVM tooling
    qemu_kvm
    expect # drives the vm-verify-*.exp scripts

    # Garage is the in-VM S3 server since nixpkgs dropped MinIO.
    garage_2
  ];

  # Combined list (everything for the Linux dev shell)
  allDevPackages =
    let
      self = import ./packages.nix { inherit pkgs; };
    in
    self.nativeBuildInputs ++ self.buildInputs ++ self.devTools ++ self.devToolsLinux;
}
