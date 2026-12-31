# nix/microvms/tipc-patch-check.nix
#
# Stock-against-patched run of iproute2's `tipc` for the unsent drafts in
# docs/netlink/upstream/next-postings (9-tipc-link-get-broadcast-json,
# 10-tipc-node-get-help-null, 33-tipc-usage-texts and
# 34-tipc-is-name-bound). `tipc` opens the TIPCv2 generic netlink family
# before it parses a command, which loads the tipc module, so the run belongs
# in a guest and not on the host.
#
# tools: `tipc-stock` (iproute2 7.4.0) and `tipc-patched` (the same plus the
# draft patches), each also with ASan and UBSan, for the guest PATH.
# mkRunner: the host runner, which boots the netlink-dump-capture VM with the
# tools added and drives it with scripts/tipc-patch-check.exp.
{
  pkgs,
  constants,
}:
let
  drafts = ../../docs/netlink/upstream/next-postings;

  stock = pkgs.iproute2.overrideAttrs (_: {
    version = "7.4.0";
    src = pkgs.fetchurl {
      url = "mirror://kernel/linux/utils/net/iproute2/iproute2-7.4.0.tar.xz";
      sha256 = "0l625vcxmpsprpkq4blp5wsc9n1x4iznglvxsqga1s4p34pckvja";
    };
  });

  patched = stock.overrideAttrs (old: {
    patches = (old.patches or [ ]) ++ [
      (drafts + "/33-tipc-usage-texts/0001-tipc-correct-usage-texts.patch")
      (drafts + "/34-tipc-is-name-bound/0001-tipc-stop-is_name-at-the-start-of-the-string.patch")
      (drafts + "/9-tipc-link-get-broadcast-json/0001-tipc-fix-crash-in-link-get-broadcast-with-j.patch")
      (
        drafts
        + "/10-tipc-node-get-help-null/0001-tipc-fix-crash-on-h-for-node-subcommands-without-hel.patch"
      )
    ];
  });

  # The same two builds with ASan and UBSan. The flags go to the compiler
  # wrapper, so configure and the link step see them as well.
  sanitized =
    drv:
    drv.overrideAttrs (old: {
      hardeningDisable = [ "all" ];
      env = (old.env or { }) // {
        NIX_CFLAGS_COMPILE = "-fsanitize=address,undefined -g -O1 -fno-omit-frame-pointer";
        ASAN_OPTIONS = "detect_leaks=0";
      };
    });

  tools = pkgs.runCommand "xtcp2-tipc-patch-check-tools" { } ''
    mkdir -p $out/bin
    ln -s ${stock}/bin/tipc $out/bin/tipc-stock
    ln -s ${patched}/bin/tipc $out/bin/tipc-patched
    ln -s ${sanitized stock}/bin/tipc $out/bin/tipc-asan-stock
    ln -s ${sanitized patched}/bin/tipc $out/bin/tipc-asan-patched
  '';

  scripts =
    pkgs.runCommand "xtcp2-tipc-patch-check-scripts"
      {
        vmLib = ./scripts/vm-lib.exp;
        driver = ./scripts/tipc-patch-check.exp;
      }
      ''
        mkdir -p $out
        cp $vmLib $out/vm-lib.exp
        cp $driver $out/tipc-patch-check.exp
      '';

  mkRunner =
    { arch, vm }:
    let
      cfg = constants.architectures.${arch};
    in
    pkgs.writeShellApplication {
      name = "xtcp2-tipc-patch-check-${arch}";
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
              echo "  Boots a microvm, loads the tipc module in it, and runs each row of"
              echo "  scripts/tipc-patch-check.exp with tipc-stock and tipc-patched."
              echo "  --out keeps summary.txt and one file per row and build;"
              echo "  the default is a new temporary directory."
              exit 0
              ;;
            *) echo "unknown arg: $1" >&2; exit 1 ;;
          esac
        done
        if [ -z "$OUT_DIR" ]; then
          OUT_DIR=$(mktemp -d -t xtcp2-tipc-patch-check-XXXX)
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
          expect ${scripts}/tipc-patch-check.exp \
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
