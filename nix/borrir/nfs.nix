# nix/borrir/nfs.nix
#
# The NFS subsystem half of the borrIR scan (docs/nfs/analysis-plan.md):
# fs/nfs fs/nfsd fs/nfs_common fs/lockd net/sunrpc -- the client and
# server trees behind NFS's wire formats, the trust table's territory.
# Built the same way kernel.nix builds the netlink surface (LLVM=1
# allmodconfig, directory goals only, no vmlinux ever linked), with two
# additions that scope makes necessary:
#
#   the Kconfig assert pass   the five trees hang off explicit Kconfig
#                             families (NFSD, LOCKD, SUNRPC_GSS...) that
#                             nothing else selects, so a Kconfig
#                             change can silently drop a root from
#                             allmodconfig and `make` would not notice
#                             the scope shrinking. kernel.nix's roots
#                             are all default-on; these are not, so
#                             each symbol is asserted =y/=m before the
#                             build (the list is the trust table's
#                             verified set, v7.4-rc4 file:line cites in
#                             the analysis plan).
#
#   the generated-source cut  this scope is the first with committed
#                             generated C: fs/nfsd/nfs{2,4}xdr_gen.c and
#                             fs/lockd/nlm{3,4}xdr_gen.c are xdrgen
#                             output (from Documentation/sunrpc/xdr/*.x).
#                             Findings against generated parsers file
#                             against code no human edits, so the
#                             generatedRegex cuts them; the spec files
#                             are the honest target (out of scope).
#
#   nix build .#borrir-nfs              report: review.txt is the queue
#   nix build .#borrir-nfs-compile-db   the database, for debugging units
#
# The local checkout (override input, see flake.nix):
#   nix build .#borrir-nfs \
#     --override-input linux-src git+file:///home/das/Downloads/linux?ref=<sha>&shallow=1
{
  pkgs,
  lib,
  llvm,
  driver,
  borrir,
  linuxSrc,
}:

let
  # The five trees (fs/nfs/filelayout, flexfilelayout, blocklayout and
  # net/sunrpc/{auth_gss,xprtrdma} are inside them; directory goals
  # build the whole subtree).
  rootDirs = [
    "fs/nfs"
    "fs/nfsd"
    "fs/nfs_common"
    "fs/lockd"
    "net/sunrpc"
  ];

  # Every Kconfig symbol a root needs, verified against v7.4-rc4 by
  # N0-T02 (docs/nfs/analysis-status.md). PNFS_BLOCK_LAYOUT and
  # PNFS_SCSI_LAYOUT are deliberately absent: they need a block device
  # to do anything and the decoders are reachable without them, so
  # they are an optional root (analysis plan, open question 1).
  configSymbols = [
    "NFS_FS"
    "NFS_V2"
    "NFS_V3"
    "NFS_V3_ACL"
    "NFS_V4"
    "NFS_V4_0"
    "NFS_V4_2"
    "PNFS_FILE_LAYOUT"
    "PNFS_FLEXFILE_LAYOUT"
    "NFSD"
    "NFSD_V2"
    "NFSD_V4"
    "NFSD_PNFS"
    "NFS_LOCALIO"
    "LOCKD"
    "SUNRPC"
    "SUNRPC_GSS"
    "RPCSEC_GSS_KRB5"
  ];

  # `dir/` builds every object in dir and below (the trailing slash is
  # what makes it a directory goal); single-target mode sets
  # KBUILD_MODULES, so =m objects compile without linking any module.
  targets = map (d: d + "/") rootDirs;

  rootsRegex = "(?:" + lib.concatStringsSep "|" rootDirs + ")/.*\\.c$";

  # The xdrgen output (_gen.c, name-shaped so future generated files
  # are covered without an edit).
  generatedRegex = "(^|/)[a-z0-9_]+_gen\\.c$";

  mkRun =
    name: script:
    pkgs.runCommandWith
      {
        inherit (llvm) stdenv;
        name = "xtcp2-${name}";
        derivationArgs = {
          nativeBuildInputs = [
            llvm.llvm
            borrir
            pkgs.python3
          ];
          hardeningDisable = [ "all" ];
          env.PYTHONDONTWRITEBYTECODE = "1";
        };
      }
      ''
        mkdir -p $out
        ${script}
      '';

  compileDb = llvm.stdenv.mkDerivation {
    name = "xtcp2-linux-borrir-compile-db-nfs";

    src = linuxSrc;

    nativeBuildInputs = with pkgs; [
      # LLVM=1 Kbuild passes -fuse-ld=lld for host programs, and the
      # clang wrapper resolves it from lld on PATH; AR=llvm-ar and
      # friends (objtool) need the LLVM core tools too
      llvm.lld
      llvm.llvm
      bc
      bison
      flex
      perl
      python3
      # objtool links libelf when CONFIG_OBJTOOL is on (allmodconfig)
      elfutils
    ];

    # Speed and determinism: the same disable list kernel.nix carries
    # (full debug info, sanitizers, LTO and -march=native would all
    # end up in the .cmd files the database is generated from), plus
    # the scope assert pass below.
    buildPhase = ''
      runHook preBuild

      make -s LLVM=1 allmodconfig
      patchShebangs scripts/config
      perl scripts/config -d DEBUG_INFO \
        -d DEBUG_INFO_DWARF_TOOLCHAIN_DEFAULT \
        -d DEBUG_INFO_DWARF4 -d DEBUG_INFO_DWARF5 \
        -d DEBUG_INFO_BTF -d GCOV_KERNEL -d KCOV \
        -d KASAN -d UBSAN \
        -d LTO_CLANG_THIN -d LTO_CLANG_FULL -d CFI_CLANG \
        -d MODULE_SIG -d MODULE_SIG_ALL -d MODULE_SIG_FORMAT \
        -d WERROR -d SECURITY_LOCKDOWN_LSM -d IMA_APPRAISE_MODSIG \
        -d SYSTEM_TRUSTED_KEYRING -d SYSTEM_BLACKLIST_KEYRING \
        -d SYSTEM_REVOCATION_KEYS -d RANDSTRUCT -d X86_NATIVE_CPU

      make -s LLVM=1 olddefconfig

      # The scope assert (see the header): every symbol a root
      # depends on must be on (=y or =m), or the build fails before
      # an empty scan can be produced.
      for sym in ${lib.concatStringsSep " " configSymbols}; do
        case "$(grep "^CONFIG_$sym=" .config)" in
          "CONFIG_$sym=y"|"CONFIG_$sym=m") ;;
          *)
            echo "NFS scope assert failed: $sym is not y/m:" \
              "$(grep "^CONFIG_$sym" .config || echo unset)" >&2
            exit 1
            ;;
        esac
      done

      # CC is the RAW clang (llvm.clang is the wrapped one): the
      # wrapper injects -nostdlibinc on every invocation, and
      # Kbuild's clang flags carry
      # -Werror=unused-command-line-argument, which errors on the
      # headerless scripts/mod/empty.c TU the prepare step compiles.
      # HOSTCC stays wrapped: the host tools need libc.
      make -j"$NIX_BUILD_CORES" LLVM=1 \
        CC="${llvm.clang-unwrapped}/bin/clang" \
        ${lib.concatStringsSep " " targets}

      # Only the units that were built above enter the database (the
      # same gen_compile_commands.py scoping kernel.nix uses).
      python3 scripts/clang-tools/gen_compile_commands.py \
        ${lib.concatStringsSep " " rootDirs}
      runHook postBuild
    '';

    installPhase = ''
      runHook preInstall
      srcTop="$(realpath "$PWD")"
      find . \( -name '*.o' -o -name '*.a' -o -name '*.ko' \
        -o -name '.*.cmd' -o -name '*.mod' -o -name '*.mod.c' \
        -o -name '*.symtypes' -o -name '*.symversions' \
        -o -name '*.ll' -o -name 'modules.order' \
        -o -name 'Module.symvers' \
        -o -type f -name 'vmlinux*' \) -delete
      rm -rf .tmp_versions Documentation tools rust samples
      rm -f scripts/kernel-doc
      mkdir -p "$out"
      cp -r . "$out/"
      # gen_compile_commands records realpath'd /build paths; relocate
      # to $out so 'directory'/'file' resolve in the report run.
      sed "s|$srcTop|$out|g" compile_commands.json > "$out/compile_commands.json"
      python3 -c 'import json,sys; print("compile_commands.json entries:", len(json.load(open(sys.argv[1]))))' \
        "$out/compile_commands.json"
      runHook postInstall
    '';
  };

  report = mkRun "borrir-nfs" ''
    python3 ${driver}/check.py ${compileDb} $out \
      ${lib.escapeShellArg rootsRegex} ${lib.escapeShellArg generatedRegex} \
      ${driver}/rules/nfs.json
  '';

  selftest = mkRun "borrir-selftest-nfs" ''
    mkdir -p $out/fp
    cp ${driver}/fixtures/nfs/ownership_cases.c .
    cp ${driver}/fixtures/nfs/fp_cases.c .
    python3 ${driver}/check.py --files $out ${driver}/rules/nfs.json ownership_cases.c
    python3 ${driver}/selftest.py ${driver}/fixtures/nfs/expected.json $out/report.txt | tee $out/result.txt
    r1=''${PIPESTATUS[0]}
    python3 ${driver}/check.py --files $out/fp ${driver}/rules/nfs.json fp_cases.c
    python3 ${driver}/selftest_fp.py ${driver}/fixtures/nfs/fp_expected.json $out/fp ${driver}/rules/nfs.json | tee -a $out/result.txt
    r2=''${PIPESTATUS[0]}
    [ "$r1" -eq 0 ] && [ "$r2" -eq 0 ]
  '';
in
{
  inherit compileDb report selftest;
}
