# nix/borrir/borrir.nix
#
# The borrIR runner factory: one report and one selftest derivation per
# target (iproute2, kernel-netlink). The pipeline per compilation unit is
# driver/check.py's: clang -O0 -gline-tables-only -> opt sroa/mem2reg ->
# ownership annotations (rules/*.json) -> borrir check. See the driver's
# docstring for the report shape.
#
# The derivation uses borrir's own LLVM revision (pkgs.llvmPackages is what
# its package wraps llvm-as/llvm-dis/opt with, since the input follows this
# flake's nixpkgs), so the IR dialect cannot skew between the compiler and
# the checker.
{
  pkgs,
  lib,
  borrir,
  driver,
}:

let
  llvm = pkgs.llvmPackages;

  # The stdenv of this LLVM, so that its cc wrapper sees the target's
  # buildInputs (the compile DB's -I paths are absolute, but the wrapper's
  # default include set keeps -emit-llvm recompiles of every TU hermetic).
  mkRun =
    name: deps: script:
    pkgs.runCommandWith
      {
        inherit (llvm) stdenv;
        name = "xtcp2-${name}";
        derivationArgs = {
          nativeBuildInputs = [
            llvm.llvm
            borrir
            pkgs.pkg-config
            pkgs.python3
          ];
          buildInputs = deps;
          hardeningDisable = [ "all" ];
          env.PYTHONDONTWRITEBYTECODE = "1";
        };
      }
      ''
        mkdir -p $out
        ${script}
      '';

  # target: { name, compileDb, rootsRegex, generatedRegex, rules, deps, fixtures }
  mkBorrir =
    target:
    let
      inherit (target) name;
    in
    {
      inherit (target) compileDb;

      # Report only; never fails on findings — everything is adjudicated
      # from report.txt/review.txt (see driver/postfilter.py's docstring).
      report = mkRun "borrir-${name}" target.deps ''
        python3 ${driver}/check.py --rules ${target.rules} ${target.compileDb} $out \
          ${lib.escapeShellArg target.rootsRegex} \
          ${lib.escapeShellArg target.generatedRegex}
      '';

      # The rules and the whole pipeline, pinned per target: every function
      # of fixtures/<name>/cases.c must produce exactly the codes in
      # expected.json. Registered as a flake check.
      selftest = mkRun "borrir-${name}-selftest" [ ] ''
        cp ${target.fixtures}/cases.c .
        python3 ${driver}/check.py --files --rules ${target.rules} $out cases.c
        python3 ${driver}/selftest.py ${target.fixtures}/expected.json $out/report.txt | tee $out/result.txt
        exit ''${PIPESTATUS[0]}
      '';
    };
in
mkBorrir
