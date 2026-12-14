# nix/borrir/iproute2.nix
#
# The iproute2 half of the borrIR scan: a clang-built compilation database
# recorded by bear, then the shared driver over the netlink-facing
# directories. Everything the `ip`/`tc`/`bridge`/... tools do crosses
# netlink, so the scope is the whole tool tree minus man/tests; the
# netlink-relevant function pairs that borrIR cannot know are taught via
# driver/rules/iproute2.json.
#
#   nix build .#borrir-iproute2              report: review.txt is the queue
#   nix build .#borrir-iproute2-compile-db   the database, for debugging units
#
# The local checkout (override input, see flake.nix):
#   nix build .#borrir-iproute2 \
#     --override-input iproute2-src git+file:///home/das/Downloads/iproute2?ref=<sha>&shallow=1
#
# The build is the nixpkgs iproute2 recipe (same deps, same CC := gcc
# fix) but with the LLVM 22 stdenv so `clang -emit-llvm` in the driver
# sees exactly the dialect the units were compiled with.
{
  pkgs,
  lib,
  llvm,
  driver,
  borrir,
  iproute2Src,
}:

let
  # Every directory that talks netlink; man/ is docs, testsuite/ and
  # examples/ are not built by `make`.
  rootDirs = [
    "ip"
    "lib"
    "tc"
    "bridge"
    "dcb"
    "devlink"
    "dpll"
    "genl"
    "misc"
    "netshaper"
    "rdma"
    "ss"
    "tipc"
    "vdpa"
    # netem/ holds the distribution tables q_netem compiles (tc/q_netem.c)
    "netem"
  ];

  rootsRegex =
    "(?:" + lib.concatStringsSep "|" rootDirs + ")/.*\\.c$";
  # bison/flex output (misc/ssfilter.*, tc/emp_ematch.*) is machine-
  # written; findings there are not worth a hand review (the .y-labeled
  # rows are #line artifacts from the tab.c the bison emits).
  generatedRegex = "(ssfilter|emp_ematch)\\.(c|h|lex\\.c|tab\\.c|tab\\.h)$";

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
        name = "xtcp2-iproute2-borrir-compile-db";
        src = iproute2Src;

        nativeBuildInputs = [
          pkgs.bear
          pkgs.bison
          pkgs.flex
          pkgs.pkg-config
          pkgs.jq
        ];
        buildInputs = with pkgs; [
          db
          iptables
          libmnl
          python3
          elfutils
          libbpf
        ];

        postPatch = ''
          substituteInPlace Makefile \
            --replace-fail "CC := gcc" "CC ?= $CC"
        '';

        buildPhase = ''
          runHook preBuild
          srcTop="$PWD"
          ./configure
          bear --output "$srcTop/compile_commands.json" -- make -j"$NIX_BUILD_CORES"
          runHook postBuild
        '';

        # The configured, built tree minus objects and binaries: the
        # driver recompiles each unit itself, so only the sources and the
        # recorded flags matter.
        installPhase = ''
          runHook preInstall
          find . \( -name '*.o' -o -name '*.a' -o -name '*.so*' \) -delete
          find . -type f -perm -0100 -delete
          mkdir -p "$out"
          cp -r . "$out/"
          # bear records the nix cc-wrapper; the driver drops argv[0] and
          # rebuilds the command itself. Relocate to $out so every
          # 'file'/'directory'/-I resolves, like the frr harness did.
          sed "s|$srcTop|$out|g" compile_commands.json \
            | jq 'map(.file = (if (.file | startswith("/")) then .file else .directory + "/" + .file end))' \
            > "$out/compile_commands.json"
          echo "compile_commands.json entries: $(jq length "$out/compile_commands.json")"
          runHook postInstall
        '';
      };

  report = mkRun "borrir-iproute2" ''
    python3 ${driver}/check.py ${compileDb} $out \
      ${lib.escapeShellArg rootsRegex} ${lib.escapeShellArg generatedRegex} \
      ${driver}/rules/iproute2.json
  '';

  selftest = mkRun "borrir-selftest-iproute2" ''
    mkdir -p $out/fp
    cp ${driver}/fixtures/iproute2/ownership_cases.c .
    cp ${driver}/fixtures/iproute2/fp_cases.c .
    python3 ${driver}/check.py --files $out ${driver}/rules/iproute2.json ownership_cases.c
    python3 ${driver}/selftest.py ${driver}/fixtures/iproute2/expected.json $out/report.txt | tee $out/result.txt
    r1=''${PIPESTATUS[0]}
    python3 ${driver}/check.py --files $out/fp ${driver}/rules/iproute2.json fp_cases.c
    python3 ${driver}/selftest_fp.py ${driver}/fixtures/iproute2/fp_expected.json $out/fp ${driver}/rules/iproute2.json | tee -a $out/result.txt
    r2=''${PIPESTATUS[0]}
    [ "$r1" -eq 0 ] && [ "$r2" -eq 0 ]
  '';
in
{
  inherit compileDb report selftest;
}
