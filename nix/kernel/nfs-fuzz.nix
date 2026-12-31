# The NFS fuzz kernel (docs/nfs/analysis-plan.md, N4-T01): the one kernel
# pin's third consumer, following the inet-diag series' shape
# (nix/kernel/inet-diag-all-netns.nix builds guests from the same pin).
#
#   allmodconfig minus signing, plus KASAN/KCOV/DEBUG_INFO, PANIC_ON_OOPS
#   off (the loop reboots on panic; an oops must keep the guest running so
#   the harness can collect the report), panic_on_warn stays a command
#   line parameter, and the NFS Kconfig set forced =y -- not =m, so a
#   netns can reach the NFS code without module loading races in the
#   fuzzer boot (the plan's N0-T02 verified list).
#
# The first guest is the loop's prototype: boot, prove KASAN armed in
# dmesg, insmod the synthetic reproducer (nfs-fuzz-repro/, the
# kcsan-task-flags repro's shape) and collect its report through the
# serial console. The crasher-collection loop (N4-T02) drives the same
# guest once per row of a case table, classifies each run from its
# serial log, records every crash signature once and boots the next run
# whatever the last one did -- a panic included. N5 brings the server
# and the mounted NFS.
#
#   nix build .#nfs-fuzz-kernel                the kernel (dev, modules too:
#                                              `.#nfs-fuzz-kernel^*`; each
#                                              output needs a GC root of its
#                                              own or the store GC takes it,
#                                              an hour to rebuild)
#   nix build .#nfs-fuzz-kasan-reproducer      the repro module
#   nix run .#test-nfs-fuzz-boot-vm            one boot on this host
#   nix build .#checks.x86_64-linux.vm-nfs-fuzz-boot   the same, sandboxed
#   nix run .#test-nfs-fuzz-loop-vm            the loop on this host
#   nix build .#checks.x86_64-linux.vm-nfs-fuzz-loop   the same, sandboxed (KVM
#                                              passes in with the host's; without
#                                              it, ~3 min a boot)
#   nix build .#checks.x86_64-linux.nfs-fuzz-loop-harness
#                                              the loop, a stub for the guest
{
  pkgs,
  lib,
  linuxSrc,
}:
let
  # Same pin as the borrir scan's compile DB and the inet-diag kernels
  # (flake.nix's linux-src input); the versions are the pin's.
  version = "7.4-rc4";
  modDirVersion = "7.4.0-rc4";

  kernelArgs = {
    inherit version modDirVersion;
    src = linuxSrc;
    defconfig = "allmodconfig";
    enableCommonConfig = false;
    # The plan's config. KASAN_INLINE keeps the report-to-splat path that
    # the fuzzer wants (the shadow check fires on the access itself);
    # KCOV is the coverage socket syzkaller (N7) and the harness reuse.
    # The signing/keyring family goes with it: SECURITY_LOCKDOWN_LSM
    # selects MODULE_SIG and IMA_APPRAISE_MODSIG selects MODULE_SIG_FORMAT
    # under allmodconfig, so the one "minus signing" must cut the selectors
    # too (the compile DB's verified list, kernel.nix:130).
    structuredExtraConfig = with lib.kernel; {
      MODULE_SIG = no;
      # MODULE_SIG_ALL / _FORMAT and SYSTEM_REVOCATION_KEYS go implicit:
      # with MODULE_SIG, SECURITY_LOCKDOWN_LSM, IMA_APPRAISE_MODSIG and
      # SYSTEM_BLACKLIST_KEYRING off they are invisible, and nixpkgs'
      # verifier rejects options that land outside the .config
      # ("unused option")
      SECURITY_LOCKDOWN_LSM = no;
      IMA_APPRAISE_MODSIG = no;
      # SYSTEM_TRUSTED_KEYRING is select-pinned under allmodconfig
      # (SYSTEM_DATA_VERIFICATION, which fs-verity/ubifs/ipe/dm-verity
      # select), so it stays on: harmless for fuzzing, and nixpkgs'
      # toolchain builds the certs. MODULE_SIG off is the part that
      # matters -- unsigned modules must load.
      SYSTEM_BLACKLIST_KEYRING = no;
      WERROR = no;
      # TEST_KALLSYMS's Makefile rule runs gen_test_kallsyms.sh, whose
      # #!/usr/bin/env shebang has no interpreter in the build sandbox --
      # the only build-executed env-shebang script in the tree (checked:
      # the rest are selftests, never run at build time). A kselftest
      # module, nothing the fuzzer needs.
      TEST_KALLSYMS = no;
      # RANDSTRUCT is a choice: pin the none member (the allmodconfig
      # default; the fuzzer wants deterministic layouts)
      RANDSTRUCT_NONE = yes;
      X86_NATIVE_CPU = no;
      KASAN = yes;
      KASAN_GENERIC = yes;
      KASAN_INLINE = yes;
      STACKTRACE = yes;
      KCOV = yes;
      # KCOV's boot selftest panics the guest when the timer tick's
      # interrupt-entry code leaks coverage PCs (sched_clock, the
      # CONFIG_DEBUG_PI_LIST plist checks) -- in this KVM guest it
      # fired at 8.4s every boot: "kcov: interrupt selftest detected
      # spurious coverage". That selftest is a kcov-developer aid,
      # not a correctness gate; KCOV itself stays on (the N7 socket).
      KCOV_SELFTEST = no;
      # Three more allmodconfig traps, each pinned by a failed boot
      # (all in `structuredExtraConfig` because allmodconfig flips
      # these debug aids ON as built-ins):
      #
      # - OF_UNITTEST: the dt selftests run as a late initcall and one
      #   of them deliberately does an of_node_put() underflow that is
      #   *expected* to WARN -- but BUG_ON_DATA_CORRUPTION (also
      #   allmodconfig) turns the WARN into a BUG, oopsing init at
      #   150s: "kernel BUG at lib/refcount.c:37" every boot.
      # - KFENCE: its allocation-gate timer toggles a static key via
      #   smp_text_poke, and one boot wedged CPU#1 for 999s waiting
      #   for CPU#0's do_sync_core (soft lockup, "non-responsive CSD
      #   lock"). KASAN is this guest's allocator instrument; KFENCE
      #   off is one less periodic text-poke in a 4-vCPU guest.
      # - DEBUG_TEST_DRIVER_REMOVE: unbinds and rebinds every built-in
      #   driver after probe -- minutes of churn and a standing flake
      #   source, serving nothing in the fuzz guest.
      OF_UNITTEST = no;
      KFENCE = no;
      DEBUG_TEST_DRIVER_REMOVE = no;
      DEBUG_INFO = yes;
      DEBUG_INFO_DWARF5 = yes;
      DEBUG_INFO_BTF = yes;
      PANIC_ON_OOPS = no;
      # ftrace, off: with allmodconfig the tracer selftests ran at
      # boot ("Testing tracer wakeup_dl: PASSED"), and after the last
      # one T1 livelocked inside the ftrace trampoline region
      # (monitor dump: RIP 0xffffffffb125e45f, module_alloc'd ftrace
      # ops memory) -- every function call then goes through the
      # trampoline, KASAN_INLINE makes each checked access crawl, and
      # the boot wedges for hours. Nothing this guest needs (KASAN
      # reports, KCOV, the module's markers) uses ftrace; with FTRACE
      # off the whole tracer zoo (FUNCTION_TRACER, DYNAMIC_FTRACE,
      # STACK_TRACER, the selftests) disappears from the config on its
      # own -- naming STACK_TRACER here would be an unused-option error.
      FTRACE = no;
      # The console and /proc/config.gz the boot evidence needs:
      # allmodconfig makes both drivers MODULES, and a module console
      # can never attach to console=ttyS0 (the first boot spent its
      # whole timeout silently up in userspace -- RIP was in kernel
      # text, serial dead). Forced =y: the 8250 console and the
      # embedded config, the same things the inet-diag guests carry.
      SERIAL_8250 = yes;
      SERIAL_8250_CONSOLE = yes;
      # BINFMT_SCRIPT, allmodconfig's cruelest tristate: as a MODULE
      # it cannot load before userspace exists, and /init is a bash
      # script -- the kernel reached "Run /init as init process" and
      # failed with ENOEXEC (error -8) every boot. The inet-diag
      # guests never see this because their slim configs carry =y.
      BINFMT_SCRIPT = yes;
      # KALLSYMS_SELFTEST, off: the selftest walks every one of the
      # 385k symbols with kallsyms_lookup_name -- an O(n^2) strcmp
      # grind that measured 1100s under KVM (19 minutes of a silent
      # serial line before "kallsyms_selftest: finish"). A kallsyms
      # developer aid; kallsyms itself stays on.
      KALLSYMS_SELFTEST = no;
      # KGDB, off -- allmodconfig boots KGDB_TESTS, which single-steps
      # the kernel 1000 times and then installs 100 breakpoints on
      # kernel_clone ("kgdbts:RUN kernel_clone for 100 breakpoints").
      # Every fork in the guest then lands in kgdb_breakpoint() and
      # waits forever for a debugger that is never attached: the bash
      # init hung here on its very first fork of busybox (PID 1 sat
      # with an mm and comm="init" while nothing printed), and any
      # BUG/oops/die path afterwards spams "KGDB: waiting... or $3#33
      # for KDB" on every CPU until the timeout. The guest is driven
      # over the serial console; there is no interactive debugger.
      KGDB = no;
      # The allmodconfig LSM list boots the whole debug zoo
      # (selinux, smack, tomoyo, apparmor, ipe, loadpin, safesetid,
      # bpf) with no policy behind any of it: crypto and module
      # requests stall, and the module load in the first static-init
      # boot came back EPERM with no kernel-side reason printed
      # (MODULE_SIG off, modules_disabled=0, PID 1 cap_effective full
      # -- pinned in the 2026-12-21 decision log). The fuzz guest
      # needs none of them; the slim default stack is what the
      # inet-diag guests boot with.
      LSM = freeform "landlock,lockdown,yama,integrity";
      SECURITY_SELINUX = no;
      SECURITY_SMACK = no;
      SECURITY_TOMOYO = no;
      SECURITY_APPARMOR = no;
      SECURITY_IPE = no;
      SECURITY_LOADPIN = no;
      SECURITY_SAFESETID = no;
      # Crypto self-tests, off: allmodconfig makes most crypto
      # algorithms modules, and with no modprobe in the initramfs the
      # test threads spend 60s per algorithm timing out ("alg: self-
      # tests for ccm(aes) ... failed (rc=-110)", then WARN at
      # crypto/testmgr.c:5680). 7.4-rc4 reworked the old
      # CRYPTO_MANAGER_DISABLE_TESTS into this CRYPTO_SELFTESTS bool;
      # the algorithms the fuzzer needs are compiled in, the test
      # manager is a developer aid.
      CRYPTO_SELFTESTS = no;
      IKCONFIG = yes;
      IKCONFIG_PROC = yes;
      # the NFS Kconfig set, =y not =m (the N0-T02 verified list; the
      # same symbols nfs.nix asserts before the borrir build)
      NFS_FS = yes;
      NFS_V2 = yes;
      NFS_V3 = yes;
      NFS_V3_ACL = yes;
      NFS_V4 = yes;
      NFS_V4_0 = yes;
      NFS_V4_2 = yes;
      PNFS_FILE_LAYOUT = yes;
      PNFS_FLEXFILE_LAYOUT = yes;
      NFSD = yes;
      NFSD_V2 = yes;
      NFSD_V4 = yes;
      NFSD_PNFS = yes;
      NFS_LOCALIO = yes;
      LOCKD = yes;
      SUNRPC = yes;
      SUNRPC_GSS = yes;
      RPCSEC_GSS_KRB5 = yes;
    };
    extraMeta.branch = "7.4";
  };

  fuzzKernel = pkgs.buildLinux kernelArgs;

  # The synthetic splat: one deterministic use-after-free read, the
  # crasher-collection loop's first row. Built against the fuzz kernel
  # the way inet-diag's task_flags_repro is built against its kernel.
  kasanReproducer =
    pkgs.stdenv.mkDerivation
      {
        name = "nfs-fuzz-kasan-reproducer";
        src = ./nfs-fuzz-repro;
        nativeBuildInputs = fuzzKernel.moduleBuildDependencies;
        buildPhase = ''
          runHook preBuild
          make -C ${fuzzKernel.dev}/lib/modules/${modDirVersion}/build M="$PWD" modules
          runHook postBuild
        '';
        installPhase = ''
          mkdir -p "$out/lib"
          cp nfs_fuzz_repro.ko "$out/lib/"
        '';
      };

  provenance = pkgs.writeText "nfs-fuzz-provenance.txt" (
    "source_input=flake linux-src (torvalds v7.4-rc4 b6a9fa34ce41)\n"
    + "flake_lock_sha256=${builtins.hashFile "sha256" ../../flake.lock}\n"
    + "config=allmodconfig minus MODULE_SIG{,_ALL}, plus KASAN/KCOV/DEBUG_INFO/BTF, NFS set =y\n"
  );

  # The boot guest: KASAN armed in dmesg, the repro's one report
  # collected through the serial console. The failPattern deliberately
  # does NOT match BUG:/KASAN: (unlike every inet-diag guest): a splat
  # is the guest's product, and the loop below decides what to do with
  # one. A panic still fails this single-shot run.
  #
  # NFS_FUZZ_CASE in the environment becomes nfs-fuzz.case=<name> on the
  # guest's command line: unset is the uaf row (this check), and the
  # crasher-collection loop sets it per run through the same launcher.
  bootGuest =
    import ../microvms/mkVmCheck.nix { inherit pkgs lib; }
      {
        name = "nfs-fuzz-boot";
        timeout = "20m";
        launch = ''
          read -r -a qemu_args <<< "$QEMU_OPTS"
          exec ${pkgs.qemu}/bin/qemu-system-x86_64 "''${qemu_args[@]}" \
            -nographic -no-reboot -m 4096 -smp 4 -nic none \
            -kernel ${fuzzKernel}/bzImage -initrd ${initrd}/initrd \
            -append "console=ttyS0 rdinit=/init ima_appraise=off panic=-1 panic_on_warn=0''${NFS_FUZZ_CASE:+ nfs-fuzz.case=$NFS_FUZZ_CASE}"
        '';
        sentinels = [
          "NFS_FUZZ_BOOT"
          "KernelAddressSanitizer initialized (generic)"
          "BUG: KASAN: slab-use-after-free in nfs_fuzz_repro_init"
          "NFS_FUZZ_REPRO_DONE"
          "NFS_FUZZ_REPRO_PASS"
        ];
        failPattern = "NFS_FUZZ_TEST_FAIL|Kernel panic";
        evidence = {
          inherit provenance;
          kernel = fuzzKernel;
          reproducer = kasanReproducer;
        };
      };

  # The reproducer module must not be referenced from the init
  # script's store paths: kasanReproducer's output references the
  # kernel's whole build tree (moduleBuildDependencies), and
  # makeInitrd includes the closure of every contents object -- the
  # boot tried to unpack a 617MB -> 1.5GB initramfs, spent 231s at it
  # under KASAN_INLINE, and silently lost files to unpack memory
  # pressure until /init's interpreter was gone ("Failed to execute
  # /init (error -8)"). A plain copy of the 18K .ko would still carry
  # the reference (its DWARF line strings embed the kernel -dev store
  # path), so the copy discards its references: the .ko is a
  # self-contained object and the module's own derivation keeps the
  # real reference. The initrd then stays busybox-sized.
  reproModule = pkgs.stdenvNoCC.mkDerivation {
    name = "nfs-fuzz-repro-ko";
    __structuredAttrs = true;
    buildCommand = ''
      install -Dm644 ${kasanReproducer}/lib/nfs_fuzz_repro.ko \
        $out/nfs_fuzz_repro.ko
    '';
    unsafeDiscardReferences.out = true;
  }; 

  init = pkgs.writeShellScript "nfs-fuzz-boot-init" ''
    set -eu
    # Full bash trace on fd 2: the serial carries every command as it
    # runs, so a silent exit-1 names the failing line itself.
    set -x
    # Step markers on fd 2 (PID 1's inherited /dev/console -- no
    # /dev dependency, prints even before devtmpfs mounts). When a boot
    # dies silently these say which command was the last to run.
    s() { echo "init: $1" >&2; }
    s start
    export PATH=${lib.makeBinPath [ pkgs.busybox ]}
    s path
    mkdir -p /proc /sys /dev /run /tmp /var
    s mkdir
    ln -s /run /var/run
    s ln
    mount -t proc proc /proc
    s mount-proc
    mount -t sysfs sysfs /sys
    s mount-sysfs
    mount -t devtmpfs devtmpfs /dev
    s mount-devtmpfs
    exec </dev/console >/dev/console 2>&1
    # Record lines go through /dev/kmsg: each becomes one printk record,
    # so the console prints it whole. A userspace write to the serial
    # console goes out in FIFO-sized pieces, and a printk between two
    # pieces splits the line mid-word -- the loop's first real run
    # logged `NFS_FUZZ_CASE=oo[   43.017947][    T1] CPA  protect ...`
    # then `ps` -- which no grep can read.
    kmsg() { echo "$1" > /dev/kmsg; }
    kmsg NFS_FUZZ_BOOT
    cat ${provenance}
    kmsg "kernel_config_sha256=$(zcat /proc/config.gz | sha256sum | cut -d' ' -f1)"
    uname -a
    # dmesg is the KASAN-armed evidence; the boot log carries it, this
    # marker makes the read explicit. The grep must not kill the init:
    # the ring has wrapped before /init runs (the early-boot
    # KASAN-init line rotates out under the CPA flood), so a miss is
    # expected on every boot -- the serial console keeps the line
    # either way (the check's sentinel reads the serial, not dmesg).
    dmesg | grep -F 'KernelAddressSanitizer initialized' \
      || echo 'kasan-init line already wrapped out of the ring'
    s pre-insmod
    # The crash shape rides the command line (the loop passes
    # nfs-fuzz.case=<name>; unset is the uaf row). insmod's exit status
    # is recorded, not fatal: an oops inside the module's init kills the
    # insmod task, and the guest must go on reporting it -- PANIC_ON_OOPS
    # is off for exactly this.
    case_id=uaf
    for arg in $(cat /proc/cmdline); do
      case "$arg" in nfs-fuzz.case=*) case_id=''${arg#nfs-fuzz.case=} ;; esac
    done
    kmsg "NFS_FUZZ_CASE=$case_id"
    insmod_rc=0
    ${pkgs.kmod}/bin/insmod /nfs_fuzz_repro.ko "case=$case_id" || insmod_rc=$?
    kmsg "NFS_FUZZ_INSMOD_RC=$insmod_rc"
    s insmod-done
    sync
    # reboot -f, not poweroff -f: this kernel's ACPI S5 path wedges
    # QEMU open after the guest is down (the poweroff task exits with
    # irq disabled -- WARN at kernel/exit.c:906 -- and QEMU 11.1.2
    # never notices), while the reboot path exits QEMU immediately
    # via -no-reboot. The run's evidence is the serial log either way.
    ${pkgs.busybox}/bin/reboot -f
    # PID 1 must not exit if the reboot fails.
    exec sleep infinity
  '';

  initrd = pkgs.makeInitrd {
    name = "nfs-fuzz-boot-initrd";
    compressor = "gzip";
    contents = [
      {
        object = init;
        symlink = "/init";
      }
      {
        object = "${reproModule}/nfs_fuzz_repro.ko";
        symlink = "/nfs_fuzz_repro.ko";
      }
    ];
  };
  # The crasher-collection loop (N4-T02): the boot guest's launcher, run
  # once per row of the case table. It owns only the loop -- the budget
  # per run, the classification of each serial log, the deduplicated
  # crash records -- because a loop's verdict is per run and no single
  # sentinel set can state it (a panic is a collected crash here, not a
  # failed run).
  stripEscapes = import ../microvms/stripEscapes.nix { inherit pkgs; };

  loopCases = ./nfs-fuzz-repro/loop-cases.tsv;

  loopRunner = pkgs.writeShellApplication {
    name = "nfs-fuzz-loop";
    runtimeInputs = with pkgs; [ coreutils gnugrep gnused ];
    text = ''
      # usage: nfs-fuzz-loop EVIDENCE_DIR
      #
      # QEMU_OPTS and NFS_FUZZ_LAUNCHER (the boot guest's launcher) come
      # from the environment, as mkVmCheck's runner passes them, so this
      # script's own closure is coreutils, grep and sed: the harness check
      # drives it with a stub launcher, no kernel or KVM needed.
      #
      # One boot per row of the case table (case<TAB>expected outcome),
      # each cut off by the run budget: NFS_FUZZ_RUN_BUDGET, else a default
      # that follows how the guest will really run (below): under TCG, a host
      # or CI runner without KVM, a boot takes ~3 minutes, and
      # a KVM budget would end it before the module loaded. A run's serial
      # log is kept under runs/; every distinct crash signature is recorded
      # once under crashes/ with the run that first hit it and a hit count;
      # index.tsv carries one row per run. The loop never stops for what the
      # guest did -- a panic, an oops or a hang is a recorded outcome, and
      # the next run boots regardless.
      if [ "$#" -ne 1 ]; then
        echo 'usage: nfs-fuzz-loop EVIDENCE_DIR' >&2
        exit 2
      fi
      out=$1
      mkdir -p "$out/runs" "$out/crashes"
      out=$(cd "$out" && pwd)
      : "''${QEMU_OPTS:?nfs-fuzz-loop: QEMU_OPTS is unset}"
      : "''${NFS_FUZZ_LAUNCHER:?nfs-fuzz-loop: NFS_FUZZ_LAUNCHER is unset}"
      # The default budget follows how the guest will really run. A KVM
      # boot of this kernel takes ~25s, a TCG one 170-300s. QEMU_OPTS names
      # the accelerator, but `accel=kvm:tcg` (mkVmCheck's auto) means
      # whichever QEMU gets: /dev/kvm decides that one.
      case "$QEMU_OPTS" in
        *accel=tcg*) default_budget=600s ;;
        *accel=kvm | *accel=kvm\ *) default_budget=120s ;;
        *)
          if [ -w /dev/kvm ]; then default_budget=120s; else default_budget=600s; fi
          ;;
      esac
      budget=''${NFS_FUZZ_RUN_BUDGET:-$default_budget}
      table=''${NFS_FUZZ_LOOP_CASES:-${loopCases}}

      # What differs between two boots of one crash: the printk timestamp
      # and thread, the symbol offsets, any address (0x-prefixed or the
      # bare 16 hex digits a page fault prints).
      normalize() {
        sed -E 's/^\[ *[0-9]+\.[0-9]+\](\[[^]]*\])? //' \
          | sed -E 's/\+0x[0-9a-f]+\/0x[0-9a-f]+//g; s/0x[0-9a-f]{6,}/0xN/g; s/\b[0-9a-f]{16}\b/0xN/g' \
          | tr -d '\r'
      }

      # classify LOG RC: outcome and signature from a run's serial log.
      # The severest line wins, because one crash prints several -- a
      # NULL read under KASAN may report before it oopses.
      classify() {
        local log=$1 rc=$2 spec line
        outcome=unknown
        signature=
        for spec in \
          'panic:Kernel panic' \
          'oops:Oops: |kernel NULL pointer dereference|general protection fault|kernel BUG at|unable to handle (page fault|kernel paging request)' \
          'kasan:BUG: KASAN: '
        do
          line=$(grep -a -m1 -E "''${spec#*:}" "$log" || true)
          if [ -n "$line" ]; then
            outcome=''${spec%%:*}
            signature=$(printf '%s\n' "$line" | normalize)
            return
          fi
        done
        if grep -a -qF 'NFS_FUZZ_REPRO_PASS' "$log"; then
          outcome=ok
        elif [ "$rc" -eq 124 ] || [ "$rc" -eq 137 ]; then
          outcome=timeout
        fi
      }

      # record_crash LOG CASE RUN: one directory per signature, the first
      # run's log, and a hit count.
      record_crash() {
        local log=$1 case_id=$2 run=$3 slug dir count
        slug=$(printf '%s' "$signature" | tr '[:upper:]' '[:lower:]' \
          | sed -E 's/[^a-z0-9]+/-/g; s/^-+//; s/-+$//' | cut -c1-72)
        dir=$out/crashes/$slug
        if [ ! -d "$dir" ]; then
          mkdir -p "$dir"
          cp "$log" "$dir/serial.log"
          {
            printf 'signature=%s\n' "$signature"
            printf 'case=%s\n' "$case_id"
            printf 'first_run=%s\n' "$run"
            printf '%s\n' "$config_sha"
          } > "$dir/info.txt"
          unique=$((unique + 1))
        fi
        count=$(cat "$dir/count" 2>/dev/null || echo 0)
        echo $((count + 1)) > "$dir/count"
        crash_runs=$((crash_runs + 1))
      }

      printf 'run\tcase\texpected\toutcome\trc\tseconds\tsignature\n' > "$out/index.tsv"
      runs=0
      unique=0
      crash_runs=0
      bad=0
      while IFS=$'\t' read -r case_id expected; do
        case "$case_id" in "" | '#'*) continue ;; esac
        runs=$((runs + 1))
        dir=$(printf '%s/runs/%02d-%s' "$out" "$runs" "$case_id")
        mkdir -p "$dir"
        printf 'NFS_FUZZ_LOOP_RUN run=%s case=%s expected=%s budget=%s\n' "$runs" "$case_id" "$expected" "$budget"
        started=$SECONDS
        rc=0
        NFS_FUZZ_CASE=$case_id timeout --kill-after=10s "$budget" \
          "$NFS_FUZZ_LAUNCHER" \
          </dev/null >"$dir/serial.raw" 2>&1 || rc=$?
        ${stripEscapes}/bin/vm-strip-escapes "$dir/serial.raw" > "$dir/serial.log"
        rm -f "$dir/serial.raw"
        classify "$dir/serial.log" "$rc"
        seconds=$((SECONDS - started))
        printf 'NFS_FUZZ_LOOP_RESULT run=%s case=%s outcome=%s rc=%s seconds=%s\n' \
          "$runs" "$case_id" "$outcome" "$rc" "$seconds"
        if [ "$outcome" = panic ] || [ "$outcome" = oops ] || [ "$outcome" = kasan ]; then
          config_sha=$(grep -a -m1 -oE 'kernel_config_sha256=[0-9a-f]+' "$dir/serial.log" || true)
          config_sha=''${config_sha:-kernel_config_sha256=unknown}
          record_crash "$dir/serial.log" "$case_id" "$runs"
        fi
        printf 'run=%s case=%s outcome=%s\n' "$runs" "$case_id" "$outcome" > "$dir/summary.txt"
        printf '%s\t%s\t%s\t%s\t%s\t%s\t%s\n' "$runs" "$case_id" "$expected" "$outcome" \
          "$rc" "$seconds" "$signature" >> "$out/index.tsv"
        if [ "$outcome" != "$expected" ]; then
          printf 'NFS_FUZZ_LOOP_FAIL: run=%s case=%s expected=%s got=%s\n' \
            "$runs" "$case_id" "$expected" "$outcome"
          bad=$((bad + 1))
        fi
      done < "$table"

      printf 'NFS_FUZZ_LOOP_DONE runs=%s crash_runs=%s unique=%s\n' "$runs" "$crash_runs" "$unique"
      if [ "$bad" -ne 0 ]; then
        printf 'NFS_FUZZ_LOOP_FAIL: %s run(s) off their expected outcome\n' "$bad"
        exit 1
      fi
      # Deduplication is reported (crash_runs against unique), not
      # asserted here: a table without a repeated crash cannot exhibit it.
      # checks.nfs-fuzz-loop-harness asserts it on the repo's own table.
      printf 'NFS_FUZZ_LOOP_PASS runs=%s unique=%s\n' "$runs" "$unique"
    '';
  };

  loopGuest =
    import ../microvms/mkVmCheck.nix { inherit pkgs lib; }
      {
        name = "nfs-fuzz-loop";
        # Seven runs at the TCG budget, the longest: a host without KVM.
        timeout = "80m";
        launch = ''
          NFS_FUZZ_LAUNCHER=${bootGuest.launcher}/bin/vm-launch-nfs-fuzz-boot \
            exec ${loopRunner}/bin/nfs-fuzz-loop "$VM_EVIDENCE"
        '';
        sentinels = [
          "NFS_FUZZ_LOOP_DONE"
          "NFS_FUZZ_LOOP_PASS"
        ];
        failPattern = "NFS_FUZZ_LOOP_FAIL";
        evidence = {
          inherit provenance;
          kernel = fuzzKernel;
          reproducer = kasanReproducer;
          cases = loopCases;
        };
      };
in
{
  packages = {
    nfs-fuzz-kernel = fuzzKernel;
    nfs-fuzz-kasan-reproducer = kasanReproducer;
    test-nfs-fuzz-boot-vm = bootGuest.app;
    test-nfs-fuzz-loop-vm = loopGuest.app;
    nfs-fuzz-loop = loopRunner;
  };
  checks = {
    vm-nfs-fuzz-boot = bootGuest.check;
    vm-nfs-fuzz-loop = loopGuest.check;
    # The loop driven by a stub guest: classification, crash records,
    # the reboot after a panic, the run budget and the failure path, with
    # no kernel to build (nix/checks/nfs-fuzz-loop-harness.nix).
    nfs-fuzz-loop-harness = import ../checks/nfs-fuzz-loop-harness.nix {
      inherit pkgs lib;
      nfsFuzzLoop = loopRunner;
    };
  };
  apps = {
    test-nfs-fuzz-boot-vm = {
      type = "app";
      program = "${bootGuest.app}/bin/test-nfs-fuzz-boot-vm";
    };
    test-nfs-fuzz-loop-vm = {
      type = "app";
      program = "${loopGuest.app}/bin/test-nfs-fuzz-loop-vm";
    };
  };
}
