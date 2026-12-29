# nix/microvms/mac-len-patch-check.nix
#
# Stock-against-patched run of iproute2's `tc` and `ip` for the unsent draft
# in docs/netlink/upstream/next-postings/series-18-tc-flower-parse: a MAC
# address shorter than six bytes in `tc ... action vlan push_eth` and
# `ip macsec`. The vlan action needs the act_vlan module and macsec needs
# real root, so the run belongs in a guest and not on the host.
#
# tools: `tc-stock`, `ip-stock` (iproute2 7.4.0) and `tc-patched`,
# `ip-patched` (the same plus the draft patches), for the guest PATH.
# mkRunner: the host runner, which boots the netlink-dump-capture VM with the
# tools added and drives it with scripts/mac-len-patch-check.exp.
{
  pkgs,
  constants,
}:
let
  series = ../../docs/netlink/upstream/next-postings/series-18-tc-flower-parse;

  stock = pkgs.iproute2.overrideAttrs (_: {
    version = "7.4.0";
    src = pkgs.fetchurl {
      url = "mirror://kernel/linux/utils/net/iproute2/iproute2-7.4.0.tar.xz";
      sha256 = "0l625vcxmpsprpkq4blp5wsc9n1x4iznglvxsqga1s4p34pckvja";
    };
  });

  patched = stock.overrideAttrs (old: {
    patches =
      (old.patches or [ ])
      ++ map (p: series + "/${p}") [
        "0001-tc-flower-refuse-a-MAC-address-that-is-not-six-bytes.patch"
        "0002-tc-vlan-refuse-a-MAC-address-that-is-not-six-bytes.patch"
        "0003-ip-macsec-refuse-an-address-that-is-not-six-bytes.patch"
      ];
  });

  tools = pkgs.runCommand "xtcp2-mac-len-patch-check-tools" { } ''
    mkdir -p $out/bin
    ln -s ${stock}/bin/tc $out/bin/tc-stock
    ln -s ${stock}/bin/ip $out/bin/ip-stock
    ln -s ${patched}/bin/tc $out/bin/tc-patched
    ln -s ${patched}/bin/ip $out/bin/ip-patched
  '';

  scripts =
    pkgs.runCommand "xtcp2-mac-len-patch-check-scripts"
      {
        vmLib = ./scripts/vm-lib.exp;
        driver = ./scripts/mac-len-patch-check.exp;
      }
      ''
        mkdir -p $out
        cp $vmLib $out/vm-lib.exp
        cp $driver $out/mac-len-patch-check.exp
      '';

  mkRunner =
    { arch, vm }:
    let
      cfg = constants.architectures.${arch};
    in
    pkgs.writeShellApplication {
      name = "xtcp2-mac-len-patch-check-${arch}";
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
              echo "  Boots a microvm, loads act_vlan and macsec in it, and runs each row of"
              echo "  scripts/mac-len-patch-check.exp with the stock and the patched tc and ip."
              echo "  --out keeps summary.txt and one file per row and build;"
              echo "  the default is a new temporary directory."
              exit 0
              ;;
            *) echo "unknown arg: $1" >&2; exit 1 ;;
          esac
        done
        if [ -z "$OUT_DIR" ]; then
          OUT_DIR=$(mktemp -d -t xtcp2-mac-len-patch-check-XXXX)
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
          expect ${scripts}/mac-len-patch-check.exp \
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
        echo "PASS: every row gave the expected status on both builds"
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
