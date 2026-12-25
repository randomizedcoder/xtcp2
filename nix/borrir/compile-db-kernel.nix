# nix/borrir/compile-db-kernel.nix
#
# Self-contained compilation database of the pinned net-next tree, limited
# to the netlink-facing directories borrIR analyzes (nix/borrir/roots.nix).
#
# Source: the SAME pin the inet-diag guests use —
# kernel/inet-diag-all-netns/net-next/source.json — so the borrow checker
# reads the tree the kernel findings were checked against, and there is
# exactly one kernel pin in the repo.
#
# The build: allmodconfig (so every cls/act/bridge/vxlan/... object in the
# analysis roots gets compiled and recorded), minus the options whose build
# tools the sandbox does not have (pahole for BTF, signing for MODULE_SIG,
# sanitizers and -g for speed, WERROR so a toolchain bump cannot turn a
# warning into a build failure). The Kconfig symbols the analysis roots need
# are then asserted present — a silently dropped dependency would mean an
# empty analysis over that root, so the build fails instead.
#
# compile_commands.json comes from the kernel's own
# scripts/clang-tools/gen_compile_commands.py, run directly over the built
# directories. The `make compile_commands.json` target would work too, but it
# lists vmlinux.a and modules.order as prerequisites, i.e. it first wants a
# full kernel build.
#
# The .cmd files the script reads record gcc (from this build); borrIR's
# driver recompiles each TU with clang, so only the recorded -I/-D/-U set
# matters, as with the iproute2 database.
{ pkgs, lib }:

let
  # kernel/inet-diag-all-netns/net-next/source.json is the repo's net-next
  # pin, shared with the inet-diag guests, so there is one kernel REVISION
  # in the repo. Its recorded narHash (sha256-CySTDoL/…) predates a fetchgit
  # behaviour change: fetching the SAME revision of the SAME tree now
  # yields fetchHash below (measured by the failed build of this very
  # derivation on 2026-12-12). When the inet-diag net-next tree is next
  # built, its source.json needs the same correction — the revision is
  # identical, only the checkout hashing moved. Re-measure on a revision
  # bump (nix flake prefetch git+<gitUrl> --rev <rev>).
  spec = lib.importJSON ../../kernel/inet-diag-all-netns/net-next/source.json;
  fetchHash = "sha256-qdYBo81yLSUi/lG3r2gkYjPaL9sikpK+LXS1YhNXyyc=";
  roots = import ./roots.nix;
in
pkgs.stdenv.mkDerivation {
  name = "linux-netlink-compile-db-${builtins.substring 0 12 spec.revision}";

  src = pkgs.fetchgit {
    hash = fetchHash;
    name = spec.name or "linux-${spec.revision}-source";
    url = spec.gitUrl;
    rev = spec.revision;
    fetchSubmodules = false;
  };

  enableParallelBuilding = true;

  # scripts/config is #!/usr/bin/env bash; the sandbox has no /usr/bin/env.
  postPatch = ''
    patchShebangs scripts/config
  '';

  nativeBuildInputs = with pkgs; [
    bc
    bison
    flex
    perl
    python3
    elfutils # objtool: gelf_*, not the legacy pkgs.libelf
    openssl
  ];

  buildPhase = ''
    runHook preBuild
    srcTop="$PWD"

    make allmodconfig

    # Turn off what the sandbox cannot build (pahole, module signing) or
    # does not need (debug info: the driver generates its own
    # -gline-tables-only IR; sanitizers: they only slow the build, their
    # flags never reach the driver's recompile).
    scripts/config \
      -d DEBUG_INFO -d DEBUG_INFO_BTF -d MODULE_SIG -d WERROR \
      -d KASAN -d KCSAN -d UBSAN -d KMSAN -d KCOV -d GCOV_KERNEL \
      -d SHADOW_CALL_STACK -d GCC_PLUGINS \
      -d LTO_NONE -d LTO_CLANG_THIN -d LTO_CLANG_FULL
    make olddefconfig

    # The analysis roots must have survived the config; olddefconfig drops
    # a symbol whose dependencies allmodconfig left unsatisfied, and an
    # empty analysis over a root would otherwise go unnoticed.
    for sym in ${lib.concatStringsSep " " roots.kernelConfigSymbols}; do
      if ! grep -q "^CONFIG_$sym=[ym]$" .config; then
        echo "CONFIG_$sym is not set; the borrow-check root that needs it would be empty." >&2
        exit 1
      fi
    done

    make -j"$NIX_BUILD_CORES" prepare
    make -j"$NIX_BUILD_CORES" ${lib.concatStringsSep " " roots.kernelBuildDirs}

    python3 scripts/clang-tools/gen_compile_commands.py \
      -a "$AR" -o "$srcTop/compile_commands.json" \
      ${lib.concatStringsSep " " roots.kernelBuildDirs}

    runHook postBuild
  '';

  installPhase = ''
    runHook preInstall
    find . \( -name '*.o' -o -name '*.a' -o -name '*.ko' \
      -o -name '.*.cmd' -o -name '*.mod' -o -name '*.o.d' \
      -o -name 'modules*.order' -o -name '*.symvers' \) -delete
    mkdir -p "$out"
    cp -r . "$out/"
    # The script records the sandbox build directory; relocate it so the
    # driver compiles from the installed tree. 'file' entries are already
    # absolute; 'command' strings carry the same $srcTop in any absolute
    # -I flags.
    sed "s|$srcTop|$out|g" compile_commands.json > "$out/compile_commands.json"
    echo "compile_commands.json entries: $(grep -c '"file"' "$out/compile_commands.json")"
    echo "revision=${spec.revision}" > "$out/net-next-rev"
    runHook postInstall
  '';
}
