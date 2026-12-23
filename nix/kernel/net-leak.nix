# Runtime checks for two notes from the whole-net/ borrIR scan (BN1
# mesh_path_move_to_queue, BN2 x25_accept). Slim kernels from the linux-src
# pin with kmemleak and fault injection; table-driven guests in net-leak/.
#
#   nix build .#net-leak-run-mesh-debug   then  result/bin/vm-run-* DIR kvm
#   kernels: stock, fixed (candidate fix), debug (test knobs), debug-fixed
{
  pkgs,
  lib,
  linuxSrc,
}:
let
  # Read from the source, so an --override-input tree builds too.
  mkHead = builtins.substring 0 200 (builtins.readFile "${linuxSrc}/Makefile");
  mkField = n: builtins.head (builtins.match ".*\n${n} = ([^\n]*)\n.*" mkHead);
  version = "${mkField "VERSION"}.${mkField "PATCHLEVEL"}${mkField "EXTRAVERSION"}";
  modDirVersion = "${mkField "VERSION"}.${mkField "PATCHLEVEL"}.${mkField "SUBLEVEL"}${mkField "EXTRAVERSION"}";

  kernelArgs = {
    inherit version modDirVersion;
    src = linuxSrc;
    defconfig = "tinyconfig";
    enableCommonConfig = false;
    autoModules = false;
    structuredExtraConfig = with lib.kernel; {
      "64BIT" = yes;
      # nixpkgs installs a modules tree; nothing here is built as one
      MODULES = yes;
      SMP = yes;
      NR_CPUS = freeform "8";
      PRINTK = yes;
      PRINTK_TIME = yes;
      LOG_BUF_SHIFT = freeform "21";
      BUG = yes;
      BINFMT_ELF = yes;
      BINFMT_SCRIPT = yes;
      MULTIUSER = yes;
      POSIX_TIMERS = yes;
      HIGH_RES_TIMERS = yes;
      FUTEX = yes;
      EPOLL = yes;
      SYSCTL = yes;
      PROC_FS = yes;
      SYSFS = yes;
      TMPFS = yes;
      SHMEM = yes;
      DEVTMPFS = yes;
      NET = yes;
      UNIX = yes;
      INET = yes;
      PACKET = yes;
      NETDEVICES = yes;
      NET_CORE = yes;
      VETH = yes;
      TTY = yes;
      SERIAL_8250 = yes;
      SERIAL_8250_CONSOLE = yes;
      PCI = yes;
      ACPI = yes;
      BLK_DEV_INITRD = yes;
      RD_GZIP = yes;
      IKCONFIG = yes;
      IKCONFIG_PROC = yes;
      # the code under test
      WIRELESS = yes;
      CFG80211 = yes;
      MAC80211 = yes;
      MAC80211_MESH = yes;
      MAC80211_DEBUG_MENU = yes;
      MAC80211_MPATH_DEBUG = yes;
      WLAN = yes;
      MAC80211_HWSIM = yes;
      X25 = yes;
      LAPB = yes;
      WAN = yes;
      LAPBETHER = yes;
      # the instruments
      DEBUG_KERNEL = yes;
      DEBUG_FS = yes;
      DEBUG_LIST = yes;
      DEBUG_KMEMLEAK = yes;
      KALLSYMS = yes;
      KALLSYMS_ALL = yes;
      STACKTRACE = yes;
      FAULT_INJECTION = yes;
      FAILSLAB = yes;
      FAULT_INJECTION_DEBUG_FS = yes;
      FAULT_INJECTION_STACKTRACE_FILTER = yes;
    };
    extraMeta.branch = "7.4";
  };

  patch = name: {
    inherit name;
    patch = ./net-leak/patches + "/${name}.patch";
  };
  mkKernel = patches: (pkgs.buildLinux kernelArgs).override { kernelPatches = patches; };
  kernels = {
    stock = mkKernel [ ];
    fixed = mkKernel [ (patch "0002-candidate-fix") ];
    debug = mkKernel [ (patch "0001-debug-knobs") ];
    debug-fixed = mkKernel [
      (patch "0001-debug-knobs")
      (patch "0003-candidate-fix-on-debug")
    ];
  };

  tools = pkgs.stdenv.mkDerivation {
    name = "net-leak-tools";
    src = lib.fileset.toSource {
      root = ./net-leak;
      fileset = lib.fileset.unions [
        ./net-leak/Makefile
        ./net-leak/rawsend.c
        ./net-leak/x25test.c
      ];
    };
    installPhase = "make install out=$out";
  };

  mkGuest =
    suite: kernelName:
    let
      kernel = kernels.${kernelName};
      kind = if lib.hasSuffix "fixed" kernelName then "fixed" else "stock";
      debug = if lib.hasPrefix "debug" kernelName then "1" else "0";
      name = "net-leak-${suite}-${kernelName}";
      suiteCommand =
        if suite == "mesh" then
          ''
            bash ${./net-leak/mesh-run.sh} ${kind} ${debug} ${./net-leak/mesh-cases.tsv} \
              || echo NETLEAK_ROWS_FAILED
          ''
        else if suite == "natural" then
          ''
            bash ${./net-leak/mesh-natural.sh} 1500 ${debug}
          ''
        else
          ''
            ip link add veth0 type veth peer name veth1
            ip link set veth0 up
            ip link set veth1 up
            sleep 1
            ip link set lapb0 up
            ip link set lapb1 up
            ip -br link
            x25test ${kind} || echo NETLEAK_ROWS_FAILED
          '';
      init = pkgs.writeScript "${name}-init" ''
        #!${pkgs.bash}/bin/bash
        export PATH=${
          lib.makeBinPath [
            # iproute2 first: busybox ip cannot create a veth pair
            pkgs.iproute2
            pkgs.gawk
            pkgs.bash
            pkgs.iw
            tools
            pkgs.busybox
          ]
        }
        mkdir -p /proc /sys /dev /tmp
        mount -t proc proc /proc
        mount -t sysfs sysfs /sys
        mount -t devtmpfs devtmpfs /dev
        mount -t debugfs debugfs /sys/kernel/debug
        exec </dev/console >/dev/console 2>&1
        echo NETLEAK_BOOT suite=${suite} kernel=${kernelName}
        uname -a
        printf 'kernel_config_sha256='
        zcat /proc/config.gz | sha256sum
        ${suiteCommand}
        echo NETLEAK_DONE
        sync
        reboot -f
        exec sleep infinity
      '';
      initrd = pkgs.makeInitrd {
        name = "${name}-initrd";
        compressor = "gzip";
        contents = [
          {
            object = init;
            symlink = "/init";
          }
        ];
      };
      radios = if suite == "x25" then "0" else "3";
    in
    import ../microvms/mkVmCheck.nix { inherit pkgs lib; } {
      inherit name;
      timeout = "30m";
      launch = ''
        read -r -a qemu_args <<< "$QEMU_OPTS"
        exec ${pkgs.qemu}/bin/qemu-system-x86_64 "''${qemu_args[@]}" \
          -nographic -no-reboot -m 2048 -smp 4 -nic none \
          -kernel ${kernel}/bzImage -initrd ${initrd}/initrd \
          -append "console=ttyS0 rdinit=/init loglevel=7 panic=-1 kmemleak=on slab_nomerge mac80211_hwsim.radios=${radios}"
      '';
      sentinels = [
        "NETLEAK_BOOT"
        "NETLEAK_DONE"
      ];
      # A WARNING is an expected product of the injected rows.
      failPattern = "NETLEAK_HARNESS_FAIL|NETLEAK_ROWS_FAILED|Kernel panic";
      evidence = { inherit kernel; };
    };

  guests = lib.listToAttrs (
    lib.concatMap (
      suite:
      map (kernelName: {
        name = "${suite}-${kernelName}";
        value = mkGuest suite kernelName;
      }) (lib.attrNames kernels)
    ) [ "mesh" "x25" "natural" ]
  );
in
{
  packages =
    lib.mapAttrs' (n: k: lib.nameValuePair "net-leak-kernel-${n}" k) kernels
    // lib.mapAttrs' (n: g: lib.nameValuePair "net-leak-run-${n}" g.runner) guests
    // {
      net-leak-tools = tools;
    };
  checks = lib.mapAttrs' (n: g: lib.nameValuePair "vm-net-leak-${n}" g.check) guests;
}
