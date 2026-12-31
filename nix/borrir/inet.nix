# nix/borrir/inet.nix
#
# The IPv4, IPv6 and TCP half of the borrIR scan: net/ipv4 and net/ipv6
# whole (TCP lives in net/ipv4/tcp*.c). Same build as kernel.nix
# (LLVM=1 allmodconfig, directory goals only, no vmlinux linked) and
# the same ownership rules (rules/kernel.json), so the kernel selftest
# already gates them; this file adds no selftest of its own.
#
#   nix build .#borrir-inet              report: review.txt is the queue
#   nix build .#borrir-inet-compile-db   the database, for debugging units
{
  pkgs,
  lib,
  llvm,
  driver,
  borrir,
  linuxSrc,
  # The scope; net.nix reuses this file for the whole of net/.
  name ? "inet",
  rootDirs ? [
    "net/ipv4"
    "net/ipv6"
  ],
  # Asserted =y/=m before the build so the scope cannot shrink silently.
  configSymbols ? [
    "INET"
    "IPV6"
    "TCP_MD5SIG"
    "TCP_AO"
    "MPTCP"
    "NETFILTER"
  ],
}:

let

  targets = map (d: d + "/") rootDirs;
  genDirs = rootDirs;

  rootsRegex = "(?:" + lib.concatStringsSep "|" rootDirs + ")/.*\\.c$";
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
        name = "xtcp2-linux-borrir-compile-db-${name}";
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

          for sym in ${lib.concatStringsSep " " configSymbols}; do
            case "$(grep "^CONFIG_$sym=" .config)" in
              "CONFIG_$sym=y"|"CONFIG_$sym=m") ;;
              *) echo "${name} scope assert failed: $sym is not y/m" >&2; exit 1 ;;
            esac
          done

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

  report = mkRun "borrir-${name}" ''
    python3 ${driver}/check.py ${compileDb} $out \
      ${lib.escapeShellArg rootsRegex} ${lib.escapeShellArg generatedRegex} \
      ${driver}/rules/kernel.json
  '';

in
{
  inherit compileDb report;
}
