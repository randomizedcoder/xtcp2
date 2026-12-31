# nix/microvms/devlink-size-patch-check.nix
#
# Runs resource_test of the kernel selftest netdevsim/devlink.sh with two
# versions of the test and two builds of iproute2, for the unsent drafts in
# docs/netlink/upstream: next-postings/24-lib-unsigned-minus-sign (refuse
# "-1" as an unsigned number) and kernel-postings/8-netdevsim-devlink-size
# (the test passes ' -1' as a size). It loads netdevsim and moves it between
# network namespaces, so it belongs in a guest and not on the host.
#
# tools: /share/devlink-size/{iproute2,selftests}-{stock,patched} for the
# guest, with the selftests of the guest's own kernel source. mkRunner: the
# host runner, which boots the netlink-dump-capture VM with the tools added
# and drives it with scripts/devlink-size-patch-check.exp.
{
  pkgs,
  constants,
}:
let
  drafts = ../../docs/netlink/upstream;

  stock = pkgs.iproute2.overrideAttrs (_: {
    version = "7.4.0";
    src = pkgs.fetchurl {
      url = "mirror://kernel/linux/utils/net/iproute2/iproute2-7.4.0.tar.xz";
      sha256 = "0l625vcxmpsprpkq4blp5wsc9n1x4iznglvxsqga1s4p34pckvja";
    };
  });

  patched = stock.overrideAttrs (old: {
    patches = (old.patches or [ ]) ++ [
      (
        drafts
        + "/next-postings/24-lib-unsigned-minus-sign/0001-lib-refuse-a-minus-sign-in-the-unsigned-number-parse.patch"
      )
    ];
  });

  selftestPatch =
    drafts
    + "/kernel-postings/8-netdevsim-devlink-size/0001-selftests-netdevsim-write-the-maximum-resource-size-.patch";

  tools =
    pkgs.runCommand "xtcp2-devlink-size-patch-check-tools"
      {
        kernelSrc = pkgs.linuxPackages_latest.kernel.src;
        nativeBuildInputs = [ pkgs.xz ];
      }
      ''
        share=$out/share/devlink-size
        mkdir -p $share/selftests-stock $out/bin
        ln -s ${stock} $share/iproute2-stock
        ln -s ${patched} $share/iproute2-patched
        ln -s ${pkgs.jq}/bin/jq $out/bin/jq
        # NixOS links only known share directories into the system path.
        ln -s $share $out/bin/devlink-size-share
        # The * of tar also matches a slash: this takes net/lib/sh and net/forwarding.
        # tar's * also matches a slash: this takes net/lib/sh and net/forwarding.
        tar xf $kernelSrc -C $share/selftests-stock --strip-components=1 --wildcards \
          '*/tools/testing/selftests/net/*.sh' \
          '*/tools/testing/selftests/drivers/net/netdevsim/*.sh'
        cp -r $share/selftests-stock $share/selftests-patched
        patch -d $share/selftests-patched -p1 < ${selftestPatch}
      '';

  scripts =
    pkgs.runCommand "xtcp2-devlink-size-patch-check-scripts"
      {
        vmLib = ./scripts/vm-lib.exp;
        driver = ./scripts/devlink-size-patch-check.exp;
      }
      ''
        mkdir -p $out
        cp $vmLib $out/vm-lib.exp
        cp $driver $out/devlink-size-patch-check.exp
      '';

  mkRunner =
    { arch, vm }:
    let
      cfg = constants.architectures.${arch};
    in
    pkgs.writeShellApplication {
      name = "xtcp2-devlink-size-patch-check-${arch}";
      runtimeInputs = with pkgs; [
        coreutils
        expect
        netcat-gnu
      ];
      text = ''
        TIMEOUT_SEC=600
        OUT_DIR=""
        while [ $# -gt 0 ]; do
          case "$1" in
            --timeout) TIMEOUT_SEC="$2"; shift 2 ;;
            --out)     OUT_DIR="$2"; shift 2 ;;
            -h|--help)
              echo "usage: $0 [--timeout <seconds>] [--out <dir>]"
              echo "  Boots a microvm and runs resource_test of netdevsim/devlink.sh in it, with two"
              echo "  versions of the test and two builds of iproute2."
              echo "  --out keeps summary.txt and one file per row;"
              echo "  the default is a new temporary directory."
              exit 0
              ;;
            *) echo "unknown arg: $1" >&2; exit 1 ;;
          esac
        done
        if [ -z "$OUT_DIR" ]; then
          OUT_DIR=$(mktemp -d -t xtcp2-devlink-size-patch-check-XXXX)
        fi
        mkdir -p "$OUT_DIR"

        LOG="$OUT_DIR/driver.log"
        QEMU_LOG="$OUT_DIR/guest-boot.log"

        ${vm}/bin/microvm-run > "$QEMU_LOG" 2>&1 &
        vm_pid=$!

        nc_pid=""
        for _ in $(seq 1 30); do
          if nc -z 127.0.0.1 ${toString cfg.virtioPort} 2>/dev/null; then
            nc 127.0.0.1 ${toString cfg.virtioPort} >> "$QEMU_LOG" 2>&1 &
            nc_pid=$!
            break
          fi
          sleep 1
        done

        trap '
          if kill -0 "$vm_pid" 2>/dev/null; then
            kill "$vm_pid" 2>/dev/null || true
            wait "$vm_pid" 2>/dev/null || true
          fi
          if [ -n "$nc_pid" ]; then
            kill "$nc_pid" 2>/dev/null || true
          fi
        ' EXIT

        rc=0
        timeout "$TIMEOUT_SEC" \
          expect ${scripts}/devlink-size-patch-check.exp \
            ${toString cfg.serialPort} "$OUT_DIR" 2>&1 \
          | tee "$LOG" || rc=$?

        echo ""
        echo "results: $OUT_DIR"
        if [ "$rc" -eq 124 ]; then
          echo "FAIL: the driver did not finish within $TIMEOUT_SEC s"
          exit 2
        fi
        if [ "$rc" -ne 0 ]; then
          echo "FAIL: the driver exited $rc"
          exit "$rc"
        fi
        echo "PASS: every row gave the expected result"
      '';
    };
in
{
  inherit
    stock
    patched
    tools
    mkRunner
    ;
}
