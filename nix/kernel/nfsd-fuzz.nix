# The nfsd fuzz guest (docs/nfs/analysis-plan.md N6-T02): the fuzz kernel
# (nix/kernel/nfs-fuzz.nix, KASAN armed) with kernel nfsd serving an export
# on the loopback, and the fuzzing runner (tools/nfsfuzz, nix/nfsfuzz.nix)
# as its only client. The server side is where the plan starts the wire
# mutation: a raw RPC client talks to the kernel's nfsd directly, and
# AUTH_SYS needs nothing from the environment.
#
# The guest runs the runner's three cases against the fuzz kernel's nfsd:
# the hand-crafted requests (shapes), each answered as the class it is
# known for; the capture corpus's own calls (seeds), each answered by a
# reply that parses; and a seeded run of mutations (mutate). The runner's
# statistics come back to the host on a raw virtio disk, and the host
# reads the serial log for a KASAN report, an oops or a panic: one is the
# finding the fuzzing is for, and it fails the check with the log kept.
#
#   nix run .#test-nfsd-fuzz-vm -- --accel=kvm --keep=1
#   evidence/captures/{shapes,seeds,mutate}-stats.txt
{
  pkgs,
  lib,
  linuxSrc,
  nfsfuzz,
}:

let
  fuzzKernel = (import ./nfs-fuzz.nix { inherit pkgs lib linuxSrc; }).packages.nfs-fuzz-kernel;

  # The return disk's driver. The fuzz kernel is allmodconfig, in which
  # virtio-pci and virtio-blk are modules: no virtio device exists until
  # they are loaded. The boot guest needs no device beyond the console; this
  # guest loads the four from its initrd, in dependency order, rather than
  # rebuild the kernel with them built in. The kernel appraises modules by
  # IMA and has no signatures for these (the signing family is off), so the
  # command line turns appraisal off, as the boot guest's does.
  modDir = "lib/modules/${fuzzKernel.modDirVersion}";
  virtioModulePaths = [
    "virtio/virtio_pci_legacy_dev.ko.gz"
    "virtio/virtio_pci_modern_dev.ko.gz"
    "virtio/virtio_pci.ko.gz"
    "block/virtio_blk.ko.gz"
  ];
  virtioModules = map (m: {
    object = "${fuzzKernel.modules}/${modDir}/kernel/drivers/${m}";
    symlink = "/modules/${baseNameOf m}";
  }) virtioModulePaths;

  name = "nfsd-fuzz";
  nfsUtils = pkgs.nfs-utils;
  # The mutations one check sends: a minute under KVM, a few under TCG.
  mutations = 2000;

  init = pkgs.writeScript "${name}-init" ''
    #!${pkgs.bash}/bin/bash
    export PATH=${
      lib.makeBinPath [
        pkgs.busybox
        nfsUtils
        pkgs.rpcbind
        pkgs.kmod
      ]
    }
    mkdir -p /proc /sys /dev /tmp /etc /run /captures /export /var/lib/nfs /var/lib/nfs/sm /var/lib/nfs/sm.bak
    mount -t proc proc /proc
    mount -t sysfs sysfs /sys
    mount -t devtmpfs devtmpfs /dev
    exec </dev/console >/dev/console 2>&1
    kmsg() { echo "$1" > /dev/kmsg; }
    # fail MESSAGE: the statistics return on the disk as they do on success
    fail() {
      kmsg "NFSDFUZZ_FAIL $1"
      dmesg > /captures/dmesg.txt 2>/dev/null
      tar -cf /dev/vda -C /captures . 2>/dev/null
      sync
      reboot -f
      exec sleep infinity
    }

    kmsg "NFSDFUZZ_BOOT"
    uname -a
    for m in virtio_pci_legacy_dev virtio_pci_modern_dev virtio_pci virtio_blk; do
      insmod "/modules/''${m}.ko.gz" || fail "insmod $m"
    done
    # the disk appears asynchronously, once the PCI probe completes
    i=0
    while [ ! -b /dev/vda ] && [ "$i" -lt 50 ]; do
      sleep 0.1
      i=$((i + 1))
    done
    [ -b /dev/vda ] || fail 'no return disk'
    ip link set lo up || fail 'loopback'
    mkdir -p /bin /sbin
    ln -s "$(command -v sh)" /bin/sh
    cat > /etc/passwd <<'EOF'
    root:x:0:0:root:/root:/bin/sh
    rpc:x:49:49:rpc:/:/sbin/nologin
    nobody:x:65534:65534:nobody:/:/bin/sh
    EOF
    cat > /etc/group <<'EOF'
    root:x:0:
    rpc:x:49:
    nogroup:x:65534:
    EOF
    # libtirpc and rpc.nfsd resolve a host and the nfs service through
    # glibc NSS: the tables, the switch, and the path to glibc's files
    # module
    echo '127.0.0.1 fuzz localhost' > /etc/hosts
    printf 'hosts: files\nservices: files\nprotocols: files\n' > /etc/nsswitch.conf
    cat > /etc/services <<'EOF'
    portmapper 111/tcp portmap sunrpc rpcbind
    portmapper 111/udp portmap sunrpc rpcbind
    nfs 2049/tcp
    nfs 2049/udp
    mountd 20048/tcp mountd
    mountd 20048/udp mountd
    status 100024/tcp status
    status 100024/udp status
    nlockmgr 32803/tcp
    nlockmgr 32803/udp
    EOF
    cat > /etc/protocols <<'EOF'
    tcp 6 TCP
    udp 17 UDP
    EOF
    cp ${pkgs.libtirpc}/etc/netconfig /etc/netconfig
    export LD_LIBRARY_PATH=${lib.getLib pkgs.glibc}/lib

    # The export: a tmpfs with a few files and a directory, so that a
    # request with a handle the server issues has a file behind it. The
    # capture corpus's handles are another server's: nfsd answers them
    # with NFS3ERR_STALE or NFS3ERR_BADHANDLE, which is a reply of its
    # own class and what the seeds case counts. (No disk filesystem: the
    # capture guest's ext4 is there for COMMIT, which this guest never
    # asks for.)
    mount -t tmpfs tmpfs /export || fail 'mount export'
    mkdir -p /export/seed/many || fail 'seed directories'
    printf 'small\n' > /export/seed/small.txt || fail 'seed small.txt'
    seq 1 1000 > /export/seed/table.txt || fail 'seed table.txt'
    i=1
    while [ "$i" -le 10 ]; do
      : > "/export/seed/many/entry$i" || fail 'seed many'
      i=$((i + 1))
    done
    # no_root_squash: the runner's AUTH_SYS credential is root's, so its
    # requests are not mapped to nobody. fsid=0: /export is the NFSv4
    # root filesystem.
    echo '/export 127.0.0.1(rw,async,no_subtree_check,no_root_squash,fsid=0,sec=sys)' > /etc/exports
    # -d: in the foreground, with its errors on the console
    syslogd -O /dev/console
    rpcbind -d &
    sleep 1
    [ -S /run/rpcbind.sock ] || fail 'rpcbind socket'
    exportfs -rav || fail 'exportfs'
    rpc.mountd --debug auth || fail 'rpc.mountd'
    mkdir -p /proc/fs/nfsd
    mount -t nfsd nfsd /proc/fs/nfsd || fail 'mount nfsd'
    rpc.nfsd 8 || fail 'rpc.nfsd'
    sleep 1
    cat /proc/fs/nfsd/versions > /captures/nfsd-versions.txt || fail 'nfsd versions'
    cat /captures/nfsd-versions.txt
    rpcinfo -p 127.0.0.1 > /captures/rpcinfo.txt 2>&1 || true

    # run CASE [RUNNER ARGS...]: one case, its statistics kept whatever it
    # finds; a case the runner reports as failed fails the guest.
    run_case() {
      local case=$1
      shift
      kmsg "NFSDFUZZ_CASE $case"
      ${nfsfuzz.bin}/bin/nfsfuzz run -addr 127.0.0.1:2049 -case "$case" -out "/captures/$case-stats.txt" "$@" \
        > "/captures/$case-run.txt" 2>&1 || fail "$case"
      cat "/captures/$case-run.txt"
      kmsg "NFSDFUZZ_RAN $case"
    }

    run_case shapes
    run_case seeds -seeds ${nfsfuzz.seeds}
    run_case mutate -seeds ${nfsfuzz.seeds} -n ${toString mutations} -seed 1
    dmesg > /captures/dmesg.txt || fail 'dmesg'
    kmsg "NFSDFUZZ_DONE"
    sync
    tar -cf /dev/vda -C /captures . || fail 'tar'
    sync
    reboot -f
    exec sleep infinity
  '';

  initrd = pkgs.makeInitrd {
    name = "${name}-initrd";
    compressor = "gzip";
    contents = [ { object = init; symlink = "/init"; } ] ++ virtioModules;
  };

  # The return disk, a raw disk the guest writes a tar of /captures onto.
  diskBytes = 16 * 1024 * 1024;

  guest = import ../microvms/mkVmCheck.nix { inherit pkgs lib; } {
    inherit name;
    timeout = "25m";
    runtimeInputs = [
      pkgs.coreutils
      pkgs.gnutar
    ];
    launch = ''
      read -r -a qemu_args <<< "$QEMU_OPTS"
      truncate -s ${toString diskBytes} capture.img
      ${pkgs.qemu}/bin/qemu-system-x86_64 "''${qemu_args[@]}" \
        -nographic -no-reboot -m 4096 -smp 4 -nic none \
        -kernel ${fuzzKernel}/bzImage -initrd ${initrd}/initrd \
        -append "console=ttyS0 rdinit=/init ima_appraise=off panic=-1" \
        -drive file="$PWD/capture.img",format=raw,if=virtio
      rc=$?
      mkdir -p "$VM_EVIDENCE/captures"
      if ! tar -xf capture.img -C "$VM_EVIDENCE/captures" 2>/dev/null; then
        echo 'NFSDFUZZ_FAIL: the statistics did not come back on the disk'
      fi
      exit "$rc"
    '';
    sentinels = [
      "NFSDFUZZ_BOOT"
      "NFSDFUZZ_RAN shapes"
      "NFSDFUZZ_RAN seeds"
      "NFSDFUZZ_RAN mutate"
      "NFSDFUZZ_DONE"
    ];
    failPattern = "NFSDFUZZ_FAIL|Kernel panic";
    evidence = {
      kernel = fuzzKernel;
      runner = nfsfuzz.bin;
      seeds = nfsfuzz.seeds;
    };
    # The finding the fuzzing is for: a KASAN report or an oops in nfsd
    # while the requests were served. The guest keeps running through an
    # oops (PANIC_ON_OOPS is off in this kernel), so the runner finishes
    # and the log carries the report: fail with it, the log kept.
    postCheck = ''
      for f in shapes-stats.txt seeds-stats.txt mutate-stats.txt; do
        if [ ! -s "$run_dir/captures/$f" ]; then
          fail "captures/$f is missing or empty"
        fi
      done
      if grep -a -n -m 3 -E 'BUG: KASAN: |Oops: |kernel NULL pointer dereference|general protection fault' "$run_dir/serial.log" > "$run_dir/splat.txt"; then
        cat "$run_dir/splat.txt"
        fail "nfsd reported a memory error under the fuzzed requests (serial.log, splat.txt)"
      fi
    '';
  };
in
{
  checks = { vm-nfsd-fuzz = guest.check; };
  apps = {
    test-nfsd-fuzz-vm = {
      type = "app";
      program = "${guest.app}/bin/test-nfsd-fuzz-vm";
    };
  };
}
