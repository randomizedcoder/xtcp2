# A small, pinned kernel and paired disposable guests. No host privileges,
# host networking or neighboring source checkout are inputs to this build.
{
  pkgs,
  lib,
  goSource ? null,
  xtcp2Package ? null,
  namePrefix ? "inet-diag-all-netns",
  patchDirectory ? ../../kernel/inet-diag-all-netns,
  # "standalone": the first prototype's self-contained script and its flags.
  # "ksft": a test built on tools/testing/selftests/net/lib/py.
  selftestStyle ? "standalone",
  sourceSpec ? {
    revision = "b6a9fa34ce4187cb69d3c588a4bbffc31ce5db8f";
    hash = "sha256:0c0z0xarjc3fwzpyakz322i0xnxlm416pny3zf0iag0ki7kmx6iw";
    version = "7.4-rc4";
    modDirVersion = "7.4.0-rc4";
  },
}:
let
  inherit (sourceSpec) revision;
  ksft = selftestStyle == "ksft";
  gitSource = pkgs.fetchgit {
    inherit (sourceSpec) hash;
    name = sourceSpec.name or "linux-${revision}-source";
    url = sourceSpec.gitUrl;
    rev = revision;
    fetchSubmodules = false;
  };
  archive =
    if sourceSpec ? gitUrl then
      pkgs.runCommand "linux-${revision}-source.tar.gz"
        {
          nativeBuildInputs = [
            pkgs.gnutar
            pkgs.gzip
          ];
        }
        ''
          tar --sort=name --mtime=@1 --owner=0 --group=0 --numeric-owner \
            --transform='flags=rh;s,^\.,linux-${revision},' \
            -C ${gitSource} -c . | gzip -n > "$out"
        ''
    else
      pkgs.fetchurl {
        url = "https://codeload.github.com/torvalds/linux/tar.gz/${revision}";
        inherit (sourceSpec) hash;
      };
  # codeload URLs end in a commit rather than a suffix recognized by unpackPhase.
  source = pkgs.runCommand "linux-${revision}.tar.gz" { } "ln -s ${archive} $out";
  series = import ./inet-diag-series.nix {
    inherit lib;
    dir = patchDirectory;
  };
  kernelSeries = import ./inet-diag-series.nix {
    inherit lib;
    dir = patchDirectory;
    seriesFile = "kernel-series";
  };
  patches = lib.imap0 (i: patch: {
    name = "inet-diag-all-netns-${toString i}";
    inherit patch;
  }) kernelSeries;
  provenance = pkgs.writeText "inet-diag-all-netns-provenance.txt" (
    "source_revision=${revision}\n"
    + "source_hash=${sourceSpec.hash}\n"
    + "source_hash_kind=${if sourceSpec ? gitUrl then "recursive-nar" else "archive"}\n"
    + "flake_lock_sha256=${builtins.hashFile "sha256" ../../flake.lock}\n"
    + lib.concatMapStrings (
      patch: "patch_sha256=${builtins.hashFile "sha256" patch} ${baseNameOf patch}\n"
    ) series
  );
  # Build only what this initramfs guest needs. Both kernels use this config.
  # The large production kernels used by the ordinary VM flavors are untouched.
  kernelArgs = {
    inherit (sourceSpec) version modDirVersion;
    src = source;
    defconfig = "tinyconfig";
    enableCommonConfig = false;
    autoModules = false;
    structuredExtraConfig =
      with lib.kernel;
      {
        "64BIT" = yes;
        MODULES = yes;
        FW_LOADER = yes;
        SMP = yes;
        NR_CPUS = freeform "4";
        PRINTK = yes;
        BUG = yes;
        BINFMT_ELF = yes;
        BINFMT_SCRIPT = yes;
        MULTIUSER = yes;
        POSIX_TIMERS = yes;
        HIGH_RES_TIMERS = yes;
        FUTEX = yes;
        EPOLL = yes;
        SIGNALFD = yes;
        TIMERFD = yes;
        EVENTFD = yes;
        ADVISE_SYSCALLS = yes;
        SYSCTL = yes;
        PROC_FS = yes;
        SYSFS = yes;
        TMPFS = yes;
        SHMEM = yes;
        DEVTMPFS = yes;
        NAMESPACES = yes;
        USER_NS = yes;
        NET_NS = yes;
        NET = yes;
        UNIX = yes;
        INET = yes;
        IPV6 = yes;
        INET_DIAG = yes;
        INET_TCP_DIAG = yes;
        TCP_MD5SIG = yes;
        PACKET = yes;
        NETDEVICES = yes;
        NET_CORE = yes;
        DUMMY = yes;
        VETH = yes;
        TTY = yes;
        SERIAL_8250 = yes;
        SERIAL_8250_CONSOLE = yes;
        SERIAL_8250_NR_UARTS = freeform "4";
        SERIAL_8250_RUNTIME_UARTS = freeform "4";
        PCI = yes;
        ACPI = yes;
        BLK_DEV_INITRD = yes;
        RD_GZIP = yes;
        IKCONFIG = yes;
        IKCONFIG_PROC = yes;
        DEBUG_KERNEL = yes;
        DEBUG_LIST = yes;
        DEBUG_NET = yes;
        PROVE_LOCKING = yes;
      }
      # rds_tcp gives every netns a kernel TCP listener (no netns reference).
      // lib.optionalAttrs bounded {
        RDS = yes;
        RDS_TCP = yes;
      };
    extraMeta.branch = "7.4";
  };
  baseKernel = pkgs.buildLinux kernelArgs;
  kernel = baseKernel.override { kernelPatches = patches; };
  mkVariantKernel =
    extraConfig:
    pkgs.buildLinux (
      kernelArgs
      // {
        kernelPatches = patches;
        structuredExtraConfig = kernelArgs.structuredExtraConfig // extraConfig;
      }
    );
  kasanKernel = mkVariantKernel (
    with lib.kernel;
    {
      KASAN = yes;
      KASAN_GENERIC = yes;
      KASAN_INLINE = yes;
      STACKTRACE = yes;
      SLUB_TINY = no;
      FILE_LOCKING = yes;
    }
  );
  noSysctlKernel = mkVariantKernel { SYSCTL = lib.kernel.no; };
  kcsanConfig = with lib.kernel; {
    KCSAN = yes;
    KCSAN_SELFTEST = yes;
    KCSAN_EARLY_ENABLE = yes;
    KCSAN_STRICT = yes;
    KCSAN_VERBOSE = yes;
    FILE_LOCKING = yes;
  };
  kcsanKernel = mkVariantKernel kcsanConfig;
  # Keep the original diagnostic result reproducible. A separate pair uses
  # frame-pointer unwinding to avoid stale stack entries from UNWINDER_GUESS.
  kcsanFrameKernel = mkVariantKernel (
    kcsanConfig
    // {
      UNWINDER_FRAME_POINTER = lib.kernel.yes;
      UNWINDER_GUESS = lib.kernel.no;
      UNWINDER_ORC = lib.kernel.no;
    }
  );
  kcsanFrameControlKernel = kcsanFrameKernel.override { kernelPatches = [ ]; };
  taskFlagsReproducer = pkgs.stdenv.mkDerivation {
    name = "inet-diag-kcsan-task-flags-reproducer";
    src = ./kcsan-task-flags;
    nativeBuildInputs = kcsanFrameControlKernel.moduleBuildDependencies;
    buildPhase = ''
      runHook preBuild
      make -C ${kcsanFrameControlKernel.dev}/lib/modules/${sourceSpec.modDirVersion}/build M="$PWD" modules
      runHook postBuild
    '';
    installPhase = ''
      mkdir -p "$out/lib"
      cp task_flags_repro.ko "$out/lib/"
    '';
  };
  modularKernel = mkVariantKernel (
    with lib.kernel;
    {
      INET_DIAG = module;
      INET_TCP_DIAG = module;
      FILE_LOCKING = yes;
    }
  );
  regressionKernel = mkVariantKernel {
    IO_URING = lib.kernel.yes;
    FILE_LOCKING = lib.kernel.yes;
    CGROUPS = lib.kernel.yes;
  };
  benchmarkKernelArgs = kernelArgs // {
    structuredExtraConfig = kernelArgs.structuredExtraConfig // {
      FILE_LOCKING = lib.kernel.yes;
      PROVE_LOCKING = lib.kernel.no;
      DEBUG_NET = lib.kernel.no;
      DEBUG_LIST = lib.kernel.no;
    };
  };
  benchmarkControlKernel = pkgs.buildLinux benchmarkKernelArgs;
  benchmarkKernel = benchmarkControlKernel.override { kernelPatches = patches; };
  # Timing runs use the kernels above. Profiling adds perf and tracing, whose
  # overhead must stay out of the timings.
  profileControlKernel = pkgs.buildLinux (
    benchmarkKernelArgs
    // {
      structuredExtraConfig =
        benchmarkKernelArgs.structuredExtraConfig
        // (with lib.kernel; {
          PERF_EVENTS = yes;
          KALLSYMS = yes;
          KALLSYMS_ALL = yes;
          STACKTRACE = yes;
          FTRACE = yes;
          FUNCTION_TRACER = yes;
          IRQSOFF_TRACER = yes;
          KPROBES = yes;
          UNWINDER_FRAME_POINTER = yes;
          UNWINDER_GUESS = no;
          UNWINDER_ORC = no;
        });
    }
  );
  profileKernel = profileControlKernel.override { kernelPatches = patches; };
  benchClient = pkgs.runCommandCC "inet-diag-bench-client" { } ''
    mkdir -p "$out/bin"
    $CC -O2 -Wall -Wextra -Werror -o "$out/bin/diag-bench" ${./inet-diag-bench/diag_bench.c}
  '';
  scaleScript = builtins.path {
    path = ./inet_diag_scale.py;
    name = "inet-diag-scale.py";
  };
  # The selftest is whichever patch of the series names selftests, so the
  # kernel part of the series can be any number of patches.
  selftestPatch = lib.findFirst (
    patch: lib.hasInfix "selftests" (baseNameOf patch)
  ) (throw "inet-diag-all-netns: no selftests patch in the series") series;
  ksftPython = pkgs.python3.withPackages (ps: [ ps.pyyaml ]);
  bounded = namePrefix == "inet-diag-all-netns-bounded";
  buildWideConfig =
    defconfig:
    pkgs.buildLinux {
      inherit (kernelArgs)
        src
        version
        modDirVersion
        extraMeta
        ;
      inherit defconfig;
      kernelPatches = patches;
      enableCommonConfig = false;
      autoModules = false;
      extraMakeFlags = [ "W=1" ];
    };
  decoder32 = pkgs.runCommand "inet-diag-cookie-decoder-i686" { } ''
    cd ${selftest}/src/tools/testing/selftests/net
    ${pkgs.pkgsi686Linux.python3.withPackages (ps: [ ps.pyyaml ])}/bin/python3 - <<'PY' > "$out"
    import struct
    assert struct.calcsize("P") == 4
    import inet_diag_all_netns as test
    test.ksft_run(cases=[test.test_decoder])
    test.ksft_exit()
    PY
    grep -F 'pass:5 fail:0 xfail:0 xpass:0 skip:0 error:0' "$out"
  '';
  # Keep changed-file W=1 coverage available when an unrelated driver or
  # filesystem prevents a complete allyesconfig/allmodconfig build.
  checkWideObjects =
    defconfig:
    let
      wide = buildWideConfig defconfig;
    in
    pkgs.stdenv.mkDerivation {
      name = "inet-diag-${defconfig}-objects";
      src = source;
      patches = kernelSeries;
      inherit (wide) nativeBuildInputs;
      dontConfigure = true;
      buildPhase = ''
        cp ${wide.configfile} .config
        chmod u+w .config
        make olddefconfig
        make -j"$NIX_BUILD_CORES" W=1 kernel/nstree.o net/core/{net_namespace,sock_diag,sysctl_net_core}.o \
          net/ipv4/{inet_diag,tcp_diag}.o security/selinux/nlmsgtab.o
      '';
      installPhase = "install -Dm644 .config $out/config";
    };
  selinuxKernel = mkVariantKernel (
    with lib.kernel;
    {
      AUDIT = yes;
      SECURITY = yes;
      SECURITY_NETWORK = yes;
      SECURITY_SELINUX = yes;
      SECURITY_SELINUX_DEVELOP = no;
      LSM = freeform "selinux";
    }
  );
  # Build two disposable guest policies using the class definitions of this kernel.
  selinuxPolicies =
    pkgs.runCommandCC "inet-diag-guest-policies"
      {
        nativeBuildInputs = [
          pkgs.checkpolicy
          pkgs.gnutar
          pkgs.gzip
        ];
      }
      ''
        mkdir -p generated "$out" linux
        # The source archive the kernels build from; no second fetch.
        tar -xzf ${source} -C linux --strip-components=1 \
          --exclude='*/asm-generic/asm-offsets.h' \
          linux-${revision}/include linux-${revision}/security/selinux/include \
          linux-${revision}/scripts/selinux/mdp
        cp ${selinuxKernel.dev}/lib/modules/${selinuxKernel.modDirVersion}/build/include/generated/autoconf.h generated/
        cc -I. -Ilinux/include -Ilinux/security/selinux/include \
          linux/scripts/selinux/mdp/mdp.c -o mdp
        ./mdp policy.conf contexts
        sed -i '/^policycap /d' policy.conf
        sed -i '/^type base_t;/a type diag_t;' policy.conf
        sed -i '/^allow base_t base_t:netlink_tcpdiag_socket /a allow base_t diag_t:netlink_tcpdiag_socket *;' policy.conf
        checkpolicy -o "$out/allow" policy.conf
        grep -Fx 'allow base_t diag_t:netlink_tcpdiag_socket *;' policy.conf
        sed -i 's/^allow base_t diag_t:netlink_tcpdiag_socket \*;/allow base_t diag_t:netlink_tcpdiag_socket ~nlmsg_read;/' policy.conf
        checkpolicy -o "$out/deny" policy.conf
        # Per-type rules: 20 is SOCK_DIAG_BY_FAMILY; the host-wide type 22 is absent.
        sed -i 's/^allow base_t diag_t:netlink_tcpdiag_socket ~nlmsg_read;/allow base_t diag_t:netlink_tcpdiag_socket *;/' policy.conf
        sed -i '/^type diag_t;/a policycap netlink_xperm;\nallowxperm base_t diag_t:netlink_tcpdiag_socket nlmsg { 20 };' policy.conf
        checkpolicy -o "$out/xperm" policy.conf
      '';
  # lib/py locates the kernel tree from its own path and imports pyynl, so
  # keep the in-tree layout for the few directories it needs.
  ksftSelftest =
    pkgs.runCommand "inet-diag-all-netns-selftest"
      {
        nativeBuildInputs = [
          pkgs.gnutar
          pkgs.gzip
          pkgs.patch
        ];
      }
      ''
        tar -xzf ${source} --strip-components=1 --wildcards \
          '*/tools/testing/selftests/net/Makefile' \
          '*/tools/testing/selftests/net/lib/py/*' \
          '*/tools/net/ynl/pyynl/*'
        patch -p1 < ${selftestPatch}
        mkdir -p "$out/bin" "$out/src"
        cp -r tools "$out/src/"
        chmod +x "$out/src/tools/testing/selftests/net/inet_diag_all_netns.py"
        cat > "$out/bin/inet-diag-all-netns-selftest" <<EOF
        #!${pkgs.runtimeShell}
        cd $out/src/tools/testing/selftests/net
        exec ${ksftPython}/bin/python3 ./inet_diag_all_netns.py "\$@"
        EOF
        chmod +x "$out/bin/inet-diag-all-netns-selftest"
      '';
  # Build the actual in-tree test from the series. Extract only its directory's
  # Makefile from the pinned archive; patching adds the executable test itself.
  selftest = if ksft then ksftSelftest else standaloneSelftest;
  standaloneSelftest =
    pkgs.runCommand "inet-diag-all-netns-selftest"
      {
        nativeBuildInputs = [
          pkgs.gnutar
          pkgs.gzip
          pkgs.patch
        ];
      }
      ''
            tar -xzf ${source} --strip-components=1 --wildcards '*/tools/testing/selftests/net/Makefile'
            patch -p1 < ${selftestPatch}
            mkdir -p "$out/bin"
            cp tools/testing/selftests/net/inet_diag_all_netns.py "$out/bin/inet-diag-all-netns-selftest"
        chmod +x "$out/bin/inet-diag-all-netns-selftest"
            substituteInPlace "$out/bin/inet-diag-all-netns-selftest" \
              --replace-fail '#!/usr/bin/env python3' '#!${pkgs.python3}/bin/python3'
      '';
  regressionTests = import ./inet-diag-xtcp2-regression.nix {
    inherit pkgs;
    inherit (goSource) vendoredSource;
  };
  regressionScript = builtins.path {
    path = ./inet_diag_xtcp2_regression.py;
    name = "inet-diag-xtcp2-regression.py";
  };
  benchmarkScript = builtins.path {
    path = ./inet_diag_benchmark.py;
    name = "inet-diag-benchmark.py";
  };
  modeCheckScript = builtins.path {
    path = ./inet_diag_mode_check.py;
    name = "inet-diag-mode-check.py";
  };
  # The ksft test skips on a kernel without the feature; these guests need a
  # positive check instead. The standalone script took flags for the same.
  modeGuest =
    mode: flags:
    if ksft then
      {
        testCommand = "${pkgs.python3}/bin/python3 ${modeCheckScript} ${mode}";
        extraSentinels = [ "INET_DIAG_MODE_CHECK_PASS" ];
      }
    else
      { testArgs = flags; };
  stressGuest =
    if ksft then
      { prepare = "export INET_DIAG_ALL_NETNS_STRESS=1"; }
    else
      { testArgs = "--expect-default-off --stress"; };
  kcsanSentinels = [
    "kcsan: selftest: 3/3 tests passed"
    "kcsan: strict mode configured"
  ];
  # Read-only, nonempty files exercise capability checks in initramfs
  # vfs_truncate(), before userspace or any experimental netlink request.
  kcsanBootFiles =
    pkgs.runCommand "inet-diag-kcsan-boot-files"
      {
        nativeBuildInputs = [ pkgs.python3 ];
      }
      ''
        mkdir -p "$out"
        python3 - "$out" <<'PY'
        import pathlib
        import sys
        root = pathlib.Path(sys.argv[1])
        for index in range(8192):
            path = root / str(index)
            path.write_bytes(b'x')
            path.chmod(0o444)
        PY
      '';
  mkGuest =
    {
      suffix ? "",
      selectedKernel ? kernel,
      testArgs ? lib.optionalString (!ksft) "--expect-default-off",
      prepare ? "",
      memory ? 1536,
      smp ? 2,
      cpu ? null,
      timeout ? "12m",
      testCommand ? null,
      extraEvidence ? { },
      extraSentinels ? [ ],
      tenantEvidence ? false,
      instrumentTenant ? false,
      requireKvm ? false,
      guestTools ? [
        pkgs.coreutils
        pkgs.util-linux
        pkgs.iproute2
        pkgs.python3
      ],
      extraContents ? [ ],
    }:
    let
      name = "${namePrefix}${suffix}";
      init = pkgs.writeShellScript "${name}-init" ''
        set -eu
        export PATH=${lib.makeBinPath guestTools}
        mkdir -p /proc /sys /dev /run /tmp /var
        ln -s /run /var/run
        mount -t proc proc /proc
        mount -t sysfs sysfs /sys
        mount -t devtmpfs devtmpfs /dev
        exec </dev/console >/dev/console 2>&1
        echo INET_DIAG_TEST_BOOT
        cat ${provenance}
        printf 'kernel_config_sha256='
        ${pkgs.busybox}/bin/zcat /proc/config.gz | sha256sum
        uname -a
        ${prepare}
        # A failed test must power off as well, so the runner returns promptly.
        rc=0
        ${
          if testCommand == null then
            "${selftest}/bin/inet-diag-all-netns-selftest ${testArgs}"
          else
            testCommand
        } || rc=$?
        if [ "$rc" -eq 0 ]; then
          echo INET_DIAG_TEST_PASS
        else
          echo INET_DIAG_TEST_FAIL rc="$rc"
        fi
        sync
        ${pkgs.busybox}/bin/poweroff -f
        # PID 1 must not exit if poweroff fails.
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
        ]
        ++ extraContents;
      };
    in
    import ../microvms/mkVmCheck.nix { inherit pkgs lib; } {
      inherit name timeout;
      launch = ''
        read -r -a qemu_args <<< "$QEMU_OPTS"
        ${lib.optionalString requireKvm ''
          if [[ "$QEMU_OPTS" == *accel=tcg* ]]; then
            echo 'Full benchmark requires KVM; use the benchmark-smoke app for TCG.' >&2
            exit 2
          fi
          qemu_args=(-machine accel=kvm)
        ''}
        exec ${pkgs.qemu}/bin/qemu-system-x86_64 "''${qemu_args[@]}" \
          -nographic -no-reboot -m ${toString memory} -smp ${toString smp} -nic none \
          ${lib.optionalString (cpu != null) "-cpu ${cpu}"} \
          ${lib.optionalString tenantEvidence ''
            -virtfs "local,path=$VM_EVIDENCE,mount_tag=evidence,security_model=none,id=ev" \
          ''} -kernel ${selectedKernel}/bzImage -initrd ${initrd}/initrd \
          -append "console=ttyS0 rdinit=/init panic=-1${lib.optionalString tenantEvidence " tenant_boot=\${TENANT_BOOT:-0} tenant_rounds=\${TENANT_ROUNDS:-10}"}${lib.optionalString instrumentTenant " tenant_fixture=\${TENANT_FIXTURE:?set TENANT_FIXTURE}"}"
      '';
      sentinels = [
        "INET_DIAG_TEST_BOOT"
        "INET_DIAG_TEST_PASS"
      ]
      ++ extraSentinels;
      failPattern = "INET_DIAG_TEST_FAIL|INET_DIAG_BENCHMARK_FAIL|XTCP2_INET_DIAG_REGRESSION_FAIL|--- FAIL:|--- SKIP:|# SKIP|not ok|BUG:|WARNING:|Kernel panic|possible circular locking|KASAN:|KCSAN:";
      evidence = {
        inherit
          selectedKernel
          source
          selftest
          provenance
          ;
      }
      // extraEvidence;
    };
  patched = mkGuest { };
  control = mkGuest (
    {
      suffix = "-control";
      selectedKernel = baseKernel;
    }
    // modeGuest "control" "--control"
  );
  stress = mkGuest (
    {
      suffix = "-stress";
      timeout = "30m";
    }
    // stressGuest
  );
  kasan = mkGuest {
    suffix = "-kasan";
    selectedKernel = kasanKernel;
    memory = 2048;
    timeout = "20m";
  };
  noSysctl = mkGuest (
    {
      suffix = "-no-sysctl";
      selectedKernel = noSysctlKernel;
    }
    // modeGuest "no-sysctl" "--expect-policy-unavailable"
  );
  # Without namespaces only init_net exists; the global dump must still work.
  noNetnsKernel = mkVariantKernel { NET_NS = lib.kernel.no; };
  noNetns = mkGuest (
    {
      suffix = "-nonetns";
      selectedKernel = noNetnsKernel;
      prepare = "ip link set lo up";
    }
    // modeGuest "nonetns" ""
  );
  withKcsan =
    guest:
    guest
    // {
      timeout = "30m";
      extraSentinels = (guest.extraSentinels or [ ]) ++ kcsanSentinels;
    };
  kcsan = mkGuest (
    withKcsan (
      {
        suffix = "-kcsan";
        selectedKernel = kcsanKernel;
      }
      // stressGuest
    )
  );
  kcsanControl = mkGuest (
    withKcsan (
      {
        suffix = "-kcsan-control";
        selectedKernel = kcsanKernel.override { kernelPatches = [ ]; };
      }
      // modeGuest "control" "--control"
    )
  );
  kcsanFrame = mkGuest (
    withKcsan (
      {
        suffix = "-kcsan-frame";
        selectedKernel = kcsanFrameKernel;
      }
      // stressGuest
    )
  );
  kcsanFrameControl = mkGuest (
    withKcsan (
      {
        suffix = "-kcsan-frame-control";
        selectedKernel = kcsanFrameControlKernel;
      }
      // modeGuest "control" "--control"
    )
  );
  kcsanBootControl = mkGuest {
    suffix = "-kcsan-boot-control";
    selectedKernel = kcsanFrameControlKernel;
    guestTools = [ pkgs.busybox ];
    testCommand = "test \"$(find ${kcsanBootFiles} -type f | wc -l)\" -eq 8192 && echo KCSAN_BOOT_FIXTURE_PASS";
    extraContents = [
      {
        object = kcsanBootFiles;
        symlink = "/fixture";
      }
    ];
    extraEvidence = { inherit kcsanBootFiles; };
    timeout = "15m";
    extraSentinels = [
      "kcsan: selftest: 3/3 tests passed"
      "kcsan: strict mode configured"
      "KCSAN_BOOT_FIXTURE_PASS"
    ];
  };
  kcsanFlagsControl = mkGuest {
    suffix = "-kcsan-flags-control";
    selectedKernel = kcsanFrameControlKernel;
    guestTools = [ pkgs.busybox ];
    testCommand = "${pkgs.busybox}/bin/insmod ${taskFlagsReproducer}/lib/task_flags_repro.ko && echo KCSAN_FLAGS_REPRO_PASS";
    extraEvidence = { inherit taskFlagsReproducer; };
    timeout = "15m";
    extraSentinels = [
      "kcsan: selftest: 3/3 tests passed"
      "kcsan: strict mode configured"
      "KCSAN_FLAGS_REPRO_START"
      "KCSAN_FLAGS_REPRO_DONE"
      "KCSAN_FLAGS_REPRO_PASS"
    ];
  };
  modular = mkGuest {
    suffix = "-modular";
    selectedKernel = modularKernel;
    prepare = ''
      ${pkgs.kmod}/bin/insmod ${modularKernel.modules}/lib/modules/${modularKernel.modDirVersion}/kernel/net/ipv4/inet_diag.ko
      ${pkgs.kmod}/bin/insmod ${modularKernel.modules}/lib/modules/${modularKernel.modDirVersion}/kernel/net/ipv4/tcp_diag.ko
      cat /proc/modules
    '';
    extraEvidence.modulePackage = modularKernel.modules;
  };
  benchmarkProbe =
    if bounded then
      (import ./inet-diag-net-next.nix {
        inherit
          pkgs
          lib
          goSource
          xtcp2Package
          ;
        variant = "snapshot";
      }).packages.inet-diag-all-netns-snapshot-selftest
    else
      selftest;
  tenantGuest =
    lockStats: scheduler:
    mkGuest {
      suffix =
        "-bench-tenant" + lib.optionalString lockStats "-lockstat" + lib.optionalString scheduler "-sched";
      selectedKernel = benchmarkKernel.override {
        structuredExtraConfig =
          benchmarkKernelArgs.structuredExtraConfig
          // (with lib.kernel; {
            VIRTIO_MENU = yes;
            VIRTIO_PCI = yes;
            NET_9P = yes;
            NET_9P_VIRTIO = yes;
            "9P_FS" = yes;
          })
          // lib.optionalAttrs scheduler {
            FTRACE = lib.kernel.yes;
            SCHED_TRACER = lib.kernel.yes;
          }
          // lib.optionalAttrs lockStats { LOCK_STAT = lib.kernel.yes; };
      };
      cpu = "host";
      memory = 4096;
      requireKvm = true;
      tenantEvidence = true;
      instrumentTenant = lockStats;
      timeout = "3h";
      prepare = ''
        ${lib.optionalString scheduler "mount -t tracefs tracefs /sys/kernel/tracing"}
        mkdir /evidence
        mount -t 9p -o trans=virtio,version=9p2000.L evidence /evidence
        ulimit -n 8192
      '';
      testCommand = "${lib.optionalString scheduler "TENANT_SCHED=${./inet_diag_sched.py}"} ${pkgs.python3}/bin/python3 ${./inet_diag_tenant.py} ${benchmarkScript} ${benchmarkProbe}/bin/inet-diag-all-netns-selftest";
      extraSentinels = [ "INET_DIAG_TENANT_PASS" ];
    };
  mkBenchmark =
    {
      control ? false,
      smoke ? false,
    }:
    let
      mode = if control then "control" else "patched";
      profile = if smoke then "smoke" else "full";
    in
    mkGuest {
      suffix = "-benchmark${lib.optionalString control "-control"}${lib.optionalString smoke "-smoke"}";
      selectedKernel = if control then benchmarkControlKernel else benchmarkKernel;
      requireKvm = !smoke;
      timeout = "45m";
      testCommand = "${pkgs.python3}/bin/python3 ${benchmarkScript} --selftest ${benchmarkProbe}/bin/inet-diag-all-netns-selftest --kernel ${mode} --profile ${profile}";
      extraEvidence = { inherit benchmarkScript benchmarkProbe; };
      extraSentinels = [ "INET_DIAG_BENCHMARK_PASS" ];
    };
  # control | snapshot | cursor: what the scale benchmark labels its samples.
  seriesKind = if ksft then "cursor" else "snapshot";
  mkScale =
    {
      control ? false,
      profile ? "scale",
      perf ? false,
      localOnly ? false,
    }:
    let
      full = profile == "scale";
      plain = if control then benchmarkControlKernel else benchmarkKernel;
      traced = if control then profileControlKernel else profileKernel;
    in
    mkGuest {
      suffix = "-bench-${
        if localOnly then
          "local"
        else if perf then
          "profile"
        else
          profile
      }${lib.optionalString control "-control"}";
      selectedKernel = if perf then traced else plain;
      requireKvm = full;
      memory = if full then 12288 else 2048;
      smp = 4;
      cpu = if full then "host" else null;
      timeout = "120m";
      guestTools = [
        pkgs.coreutils
        pkgs.util-linux
        pkgs.iproute2
        pkgs.python3
      ];
      testCommand =
        "${pkgs.python3}/bin/python3 ${scaleScript} --client ${benchClient}/bin/diag-bench"
        + " --kernel ${if control then "control" else seriesKind} --profile ${profile}"
        + lib.optionalString localOnly " --only q1"
        + lib.optionalString perf " --perf ${pkgs.perf}/bin/perf --only q1,q3";
      extraEvidence = { inherit scaleScript benchClient; };
      extraSentinels = [ "INET_DIAG_SCALE_PASS" ];
    };
  # Experiments for the bounded candidate; every arm uses the benchmark config.
  # noreuse reverts the series' first patch in place; sample records kernel PCs.
  sparseGuest =
    {
      noreuse ? false,
      sample ? false,
      question ? "sparse",
    }:
    let
      experiment = ../../kernel/inet-diag-all-netns/experiments/noreuse-dump-arrays.patch;
      noreuseKernel = benchmarkControlKernel.override {
        kernelPatches = patches ++ [
          {
            name = "noreuse-dump-arrays";
            patch = experiment;
          }
        ];
      };
    in
    mkGuest {
      suffix =
        "-bench-${question}" + lib.optionalString noreuse "-noreuse" + lib.optionalString sample "-perf";
      selectedKernel =
        if noreuse then
          noreuseKernel
        else if sample then
          profileKernel
        else
          benchmarkKernel;
      requireKvm = true;
      memory = 4096;
      smp = 2;
      cpu = "host";
      prepare = lib.optionalString noreuse "echo experiment_sha256=${builtins.hashFile "sha256" experiment}";
      testCommand =
        "${pkgs.python3}/bin/python3 ${scaleScript} --client ${benchClient}/bin/diag-bench"
        + " --kernel cursor --profile scale --only ${question}"
        + lib.optionalString sample " --perf ${pkgs.perf}/bin/perf"
        + " && echo 0 > /proc/sys/net/core/sock_diag_all_netns"
        + " && ${selftest}/bin/inet-diag-all-netns-selftest";
      extraEvidence = {
        inherit scaleScript benchClient;
      }
      // lib.optionalAttrs noreuse { inherit experiment; };
      extraSentinels = [ "INET_DIAG_SCALE_PASS" ];
    };
  variants = {
    bench-scale = mkScale { };
    bench-scale-control = mkScale { control = true; };
    bench-smoke = mkScale { profile = "smoke"; };
    bench-smoke-control = mkScale {
      profile = "smoke";
      control = true;
    };
    bench-profile = mkScale { perf = true; };
    bench-profile-control = mkScale {
      perf = true;
      control = true;
    };
    inherit
      stress
      kasan
      kcsan
      modular
      ;
    no-sysctl = noSysctl;
    kcsan-control = kcsanControl;
    kcsan-frame = kcsanFrame;
    kcsan-frame-control = kcsanFrameControl;
    kcsan-boot-control = kcsanBootControl;
    kcsan-flags-control = kcsanFlagsControl;
  }
  # The Python benchmark imports the standalone selftest as its parser.
  // lib.optionalAttrs (!ksft || bounded) {
    benchmark = mkBenchmark { };
    benchmark-control = mkBenchmark { control = true; };
    benchmark-smoke = mkBenchmark { smoke = true; };
    benchmark-control-smoke = mkBenchmark {
      control = true;
      smoke = true;
    };
  }
  // lib.optionalAttrs ksft { nonetns = noNetns; }
  // lib.optionalAttrs bounded {
    bench-local = mkScale { localOnly = true; };
    bench-local-control = mkScale {
      localOnly = true;
      control = true;
    };
    bench-tenant = tenantGuest false false;
    bench-tenant-sched = tenantGuest false true;
    bench-tenant-lockstat = tenantGuest true false;
    bench-sparse = sparseGuest { };
    bench-sparse-noreuse = sparseGuest { noreuse = true; };
    bench-sparse-perf = sparseGuest { sample = true; };
    bench-tenantcost = sparseGuest { question = "tenantcost"; };
    bench-tenantcost-noreuse = sparseGuest {
      question = "tenantcost";
      noreuse = true;
    };
    selinux = mkGuest {
      suffix = "-selinux";
      selectedKernel = selinuxKernel;
      prepare = ''
        mkdir -p /sys/fs/selinux
        mount -t selinuxfs selinuxfs /sys/fs/selinux
        echo 1 > /proc/sys/net/core/sock_diag_all_netns
      '';
      testCommand = "${pkgs.python3}/bin/python3 ${./inet_diag_selinux.py} ${selinuxPolicies} ${modeCheckScript}";
      extraSentinels = [ "INET_DIAG_SELINUX_PASS" ];
    };
  }
  // lib.optionalAttrs (goSource != null && xtcp2Package != null) {
    xtcp2 = mkGuest {
      suffix = "-xtcp2";
      selectedKernel = regressionKernel;
      prepare = "test -r /proc/self/cgroup";
      testCommand = "${pkgs.python3}/bin/python3 ${regressionScript} ${xtcp2Package}/bin/xtcp2 ${regressionTests}/bin/xtcp.test";
      extraEvidence = {
        inherit xtcp2Package regressionScript regressionTests;
        xtcp2Source = goSource.src;
      };
      extraSentinels = [ "XTCP2_INET_DIAG_REGRESSION_PASS" ];
    };
  };
in
{
  inherit
    kernel
    baseKernel
    selftest
    patched
    control
    variants
    ;
  packages = {
    inet-diag-all-netns-kernel = kernel;
    inet-diag-all-netns-control-kernel = baseKernel;
    inet-diag-all-netns-kasan-kernel = kasanKernel;
    inet-diag-all-netns-kcsan-kernel = kcsanKernel;
    inet-diag-all-netns-no-sysctl-kernel = noSysctlKernel;
    inet-diag-all-netns-modular-kernel = modularKernel;
    inet-diag-all-netns-xtcp2-kernel = regressionKernel;
    inet-diag-all-netns-benchmark-kernel = benchmarkKernel;
    inet-diag-all-netns-benchmark-control-kernel = benchmarkControlKernel;
    inet-diag-all-netns-selftest = selftest;
    test-inet-diag-all-netns-vm = patched.app;
    test-inet-diag-all-netns-control-vm = control.app;
  }
  // lib.optionalAttrs bounded {
    inet-diag-all-netns-decoder32 = decoder32;
    inet-diag-all-netns-allyesconfig = buildWideConfig "allyesconfig";
    inet-diag-all-netns-allmodconfig = buildWideConfig "allmodconfig";
    inet-diag-all-netns-allyesconfig-objects = checkWideObjects "allyesconfig";
    inet-diag-all-netns-allmodconfig-objects = checkWideObjects "allmodconfig";
  }
  // lib.mapAttrs' (
    name: guest: lib.nameValuePair "test-inet-diag-all-netns-${name}-vm" guest.app
  ) variants;
  checks = {
    vm-inet-diag-all-netns = patched.check;
    vm-inet-diag-all-netns-control = control.check;
  }
  // lib.mapAttrs' (name: guest: lib.nameValuePair "vm-inet-diag-all-netns-${name}" guest.check) (
    builtins.removeAttrs variants [
      "bench-tenant"
      "bench-tenant-lockstat"
      "bench-tenant-sched"
    ]
  );
  apps = {
    test-inet-diag-all-netns-vm = {
      type = "app";
      program = "${patched.app}/bin/test-${namePrefix}-vm";
    };
    test-inet-diag-all-netns-control-vm = {
      type = "app";
      program = "${control.app}/bin/test-${namePrefix}-control-vm";
    };
  }
  // lib.mapAttrs' (
    name: guest:
    lib.nameValuePair "test-inet-diag-all-netns-${name}-vm" {
      type = "app";
      program = "${guest.app}/bin/test-${namePrefix}-${name}-vm";
    }
  ) variants;
}
