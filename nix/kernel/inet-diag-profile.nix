{ pkgs, binaries }:
let
  inherit (pkgs) lib;
  evidence = ../../kernel/inet-diag-all-netns/results/bounded-kvm/tenant-polls;
  replay = pkgs.writeShellScriptBin "inet-diag-tenant-replay" ''
    export PYTHONPATH=${./.}
    exec ${pkgs.python3}/bin/python3 -B ${./inet_diag_replay.py} "''${INET_DIAG_MANIFESTS:-${evidence}}" "$@"
  '';
  patch = ../../kernel/inet-diag-all-netns/experiments/reuse-dump-arrays-stock.patch;
  cells = lib.cartesianProduct {
    compiler = [
      "gcc"
      "clang"
    ];
    init = [
      "zero"
      "none"
    ];
  };
  cellPackages =
    { compiler, init }:
    let
      name = "inet-diag-profile-${compiler}-${init}";
      kernel = pkgs.linux_latest.override (args: {
        argsOverride = (args.argsOverride or { }) // {
          stdenv = if compiler == "clang" then pkgs.llvmPackages.stdenv else pkgs.stdenv;
          structuredExtraConfig = with lib.kernel; {
            INIT_STACK_ALL_ZERO = lib.mkForce (if init == "zero" then yes else no);
            INIT_STACK_NONE = lib.mkForce (if init == "none" then yes else no);
          };
        };
      });
      object =
        patched:
        let
          k =
            if patched then
              kernel.override (args: {
                kernelPatches = (args.kernelPatches or [ ]) ++ [
                  {
                    name = "reuse";
                    inherit patch;
                  }
                ];
              })
            else
              kernel;
        in
        k.overrideAttrs (old: {
          dontFixup = true;
          buildFlags = [ "net/ipv4/tcp_diag.o" ];
          installPhase = ''
            mkdir -p "$out" "$modules" "$dev"
            cd "$buildRoot"
            cp .config net/ipv4/.tcp_diag.o.cmd net/ipv4/tcp_diag.o "$out/"
            grep -Fx 'CONFIG_CC_IS_${lib.toUpper compiler}=y' .config
            grep -Fx 'CONFIG_INIT_STACK_${if init == "zero" then "ALL_ZERO" else "NONE"}=y' .config
            ${pkgs.binutils}/bin/objdump -drSl --disassemble=tcp_diag_dump net/ipv4/tcp_diag.o > "$out/dump.asm"
            ${pkgs.binutils}/bin/nm -S net/ipv4/tcp_diag.o | grep -w tcp_diag_dump > "$out/size.txt"
          '';
          postInstall = "";
          dontStrip = true;
        });
      test = import ../tests/inet-diag-stock-reuse.nix {
        inherit pkgs binaries;
        kernelPackages = pkgs.linuxPackagesFor kernel;
      };
    in
    {
      "${name}-driver" = test.driver;
      "${name}-objects" = pkgs.linkFarm "${name}-objects" [
        {
          name = "stock";
          path = object false;
        }
        {
          name = "reuse";
          path = object true;
        }
      ];
    };
in
{
  packages = lib.foldl' (a: b: a // b) { } (map cellPackages cells);
  app = {
    type = "app";
    program = "${replay}/bin/inet-diag-tenant-replay";
  };
  check = pkgs.runCommand "inet-diag-replay-tests" { } ''
    PYTHONPATH=${./.} ${pkgs.python3}/bin/python3 -B ${./test_inet_diag_replay.py}
    touch "$out"
  '';
}
