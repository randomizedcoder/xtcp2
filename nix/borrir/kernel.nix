# nix/borrir/kernel.nix
#
# The kernel half of the borrIR scan: only the netlink surface that
# iproute2 talks to, not the whole kernel. The tree is built with LLVM=1
# under allmodconfig (one config knob, every object in scope compiles),
# but ONLY the scoped directories and files -- `make net/sched/` and
# friends are single-target Kbuild goals, so no vmlinux is ever linked.
# The compilation database is then generated from the .cmd files by the
# kernel's own scripts/clang-tools/gen_compile_commands.py, and the
# shared driver recompiles each unit to LLVM IR for borrIR.
#
#   nix build .#borrir-kernel              report: review.txt is the queue
#   nix build .#borrir-kernel-compile-db   the database, for debugging units
#
# The local checkout (override input, see flake.nix):
#   nix build .#borrir-kernel \
#     --override-input linux-src git+file:///home/das/Downloads/linux?ref=<sha>&shallow=1
#
# The default scope is deliberately the netlink surface:
#   net/netlink      af_netlink, genetlink, policy (the transport itself)
#   net/core         rtnetlink.c, neighbour.c, fib_rules.c (the rtnetlink core)
#   net/sched        every qdisc/classifier/action that `tc` programs
#   net/bridge       the bridge netlink family (`bridge` and `ip link`)
#   net/l2tp         l2tp_netlink (`ip l2tp`)
#   drivers/net/vxlan  vxlan fdb/vnifilter handling (`bridge fdb`)
#   net/ipv4         ipmr.c, ipmr_base.c (mroute selectors, `ip mrule`)
# Growing the scope means editing `rootDirs`/`rootFiles` below and
# re-running; nothing else changes (the same lists drive the build
# targets, the database and the report roots).
{
  pkgs,
  lib,
  llvm,
  driver,
  borrir,
  linuxSrc,
}:

let
  # Whole directories under the netlink surface.
  rootDirs = [
    "net/netlink"
    "net/sched"
    "net/bridge"
    "net/l2tp"
    "drivers/net/vxlan"
  ];

  # Individual files from bigger directories where only these files are
  # netlink-facing (net/core/dev.c is 9k lines of mostly-not-netlink).
  rootFiles = [
    "net/core/rtnetlink.c"
    "net/core/neighbour.c"
    "net/core/fib_rules.c"
    "net/ipv4/ipmr.c"
    "net/ipv4/ipmr_base.c"
  ];

  # The Kbuild goals: `dir/` builds every object in dir and below (the
  # trailing slash is what makes it a directory goal); `file.o` builds
  # one object. Single-target mode sets KBUILD_MODULES, so =m objects
  # compile without linking any module.
  targets = (map (d: d + "/") rootDirs)
    ++ (map (f: lib.removeSuffix ".c" f + ".o") rootFiles);

  # gen_compile_commands.py takes directories, not object goals: the
  # dirs of the single files (net/core for net/core/rtnetlink.c).
  genDirs = lib.unique (rootDirs ++ (map dirOf rootFiles));

  rootsRegex =
    "(?:" + lib.concatStringsSep "|" rootDirs + ")/.*\\.c$"
    + "|(?:" + lib.concatStringsSep "|" (map (f: lib.escapeRegex f) rootFiles) + ")$";
  # No generated C in this scope; the pattern never matches.
  generatedRegex = "(?!)";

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

  compileDb =
    llvm.stdenv.mkDerivation
      {
        name = "xtcp2-linux-borrir-compile-db";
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

        # Speed and determinism: allmodconfig would otherwise build the
        # scoped objects with full debug info and the sanitizers/LTO
        # toolchains on. None of that changes the IR the driver derives
        # (the driver recompiles every unit itself at -O0), so it is all
        # switched off to keep the build fast and free of extra tools.
        buildPhase = ''
          runHook preBuild

          make -s LLVM=1 allmodconfig
          patchShebangs scripts/config
          # WERROR (allmodconfig default) makes the clang wrapper's
          # -nostdlibinc a -Werror on the empty TU scripts/mod/empty.o;
          # SECURITY_LOCKDOWN_LSM selects MODULE_SIG, and IMA_APPRAISE_MODSIG
          # selects MODULE_SIG_FORMAT; both force scripts/sign-file, which is
          # the one hostprog with a libcrypto dependency; X86_NATIVE_CPU
          # would record -march=native in the .cmd files, so the database
          # would describe the build machine instead of the tree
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
          grep -E "MODULE_SIG|IMA_APPRAISE_MODSIG" .config || true

          # CC is the RAW clang (llvm.clang is the wrapped one): the
          # wrapper injects -nostdlibinc on every invocation, and Kbuild's
          # clang flags carry -Werror=unused-command-line-argument, which
          # errors on the headerless scripts/mod/empty.c TU the prepare step
          # compiles. HOSTCC stays wrapped: the host tools need libc.
          make -j"$NIX_BUILD_CORES" LLVM=1 \
            CC="${llvm.clang-unwrapped}/bin/clang" \
            ${lib.concatStringsSep " " targets}

          # Only the units that were built above enter the database: the
          # scoped dirs and files, straight from the .cmd files (the tool
          # takes directories: within them, only the objects `make` built
          # above have .cmd files at all, which is what scopes the files).
          python3 scripts/clang-tools/gen_compile_commands.py \
            ${lib.concatStringsSep " " genDirs}
          runHook postBuild
        '';

        # The tree with generated headers intact (include/generated,
        # arch/x86/include/generated are inputs to every unit) minus the
        # objects, the .cmd files and the two thirds of the tree no -I
        # flag ever references. Keeping the source layout intact means
        # the driver can recompile any unit with its recorded flags.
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
          # scripts/kernel-doc symlinks into tools/, which is gone above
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

  report = mkRun "borrir-kernel" ''
    python3 ${driver}/check.py ${compileDb} $out \
      ${lib.escapeShellArg rootsRegex} ${lib.escapeShellArg generatedRegex} \
      ${driver}/rules/kernel.json
  '';

  selftest = mkRun "borrir-selftest-kernel" ''
    mkdir -p $out/fp
    cp ${driver}/fixtures/kernel/ownership_cases.c .
    cp ${driver}/fixtures/kernel/fp_cases.c .
    python3 ${driver}/check.py --files $out ${driver}/rules/kernel.json ownership_cases.c
    python3 ${driver}/selftest.py ${driver}/fixtures/kernel/expected.json $out/report.txt | tee $out/result.txt
    r1=''${PIPESTATUS[0]}
    python3 ${driver}/check.py --files $out/fp ${driver}/rules/kernel.json fp_cases.c
    python3 ${driver}/selftest_fp.py ${driver}/fixtures/kernel/fp_expected.json $out/fp ${driver}/rules/kernel.json | tee -a $out/result.txt
    r2=''${PIPESTATUS[0]}
    [ "$r1" -eq 0 ] && [ "$r2" -eq 0 ]
  '';
in
{
  inherit compileDb report selftest;
}
