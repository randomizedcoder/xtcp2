# The NFS client fuzz guest (docs/nfs/analysis-plan.md N6-T03): the fuzz
# kernel (nix/kernel/nfs-fuzz.nix, KASAN armed) as an NFS CLIENT, mounting
# from the replay server (tools/nfsreplay serve) with its replies changed on
# the way out -- the reply side of the wire mutation, the client's reading
# of a server's answers. The capture guest's kernel is replaced by the fuzz
# kernel; everything else is the replay guest's (nix/kernel/nfs-replay.nix):
# the same loopback setup, the same mounts of the capture's exports, the
# same return disk.
#
# The guest mounts each capture (NFSv3 and NFSv4.1 over AUTH_SYS) once
# unopposed (the control: the fuzz kernel's client reads the capture as
# the stock kernel's does) and then once per change: the two hand-crafted
# shapes, and a seeded run. The mount is always made unopposed -- the
# mutator arms itself at the client's first request naming a token, which
# the workload sends first -- so a changed reply reaches a mounted client,
# not the mount itself. The workload (nix/kernel/nfs-capture/
# fuzz-workload.sh) fails nothing itself; it counts each read's outcome, and
# the counts, the server's statistics, its log of every answer that came
# from another request and of every miss, its trace of each call and the
# reply it got, and the workload's output come back to the host on a raw
# virtio disk. The host reads the serial log for a KASAN report, an oops
# or a panic: one is the finding the fuzzing is for, and it fails the
# check with the log kept.
#
# The serial log also holds the object-debug check's own report, at some
# of the unmounts (five in the eight cases, one at each control's):
# "ODEBUG: free active (active state 0) object ... type: timer_list
# hint: kobject_delayed_cleanup" — a timer_list object freed while its
# timer was still queued, the timer the kernel's kobject code queues for
# a delayed cleanup. It is the client's teardown, not a reply's doing
# (the controls print it too), and it is not a memory error: the check
# does not fail on it.
#
#   nix run .#test-nfs-client-fuzz-vm -- --accel=kvm --keep=1
#   evidence/captures/<case>-{stats,workload,server,trace}.txt
{
  pkgs,
  lib,
  linuxSrc,
  nfsreplay,
}:

let
  fuzzKernel = (import ./nfs-fuzz.nix { inherit pkgs lib linuxSrc; }).packages.nfs-fuzz-kernel;

  # The return disk's driver. The fuzz kernel is allmodconfig, in which
  # virtio-pci and virtio-blk are modules: no virtio device exists until
  # they are loaded. This guest loads the four from its initrd, in
  # dependency order, rather than rebuild the kernel with them built in.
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

  # The NFS client needs no loading: the fuzz kernel has NFS built in
  # (nix/kernel/nfs-fuzz.nix sets it =y, and the client's and the lock
  # manager's symbols are in its System.map); only the disk's drivers are
  # modules in that kernel.

  name = "nfs-client-fuzz";
  nfsUtils = pkgs.nfs-utils;
  corpus = nfsreplay.corpus;
  # The arm token (nfsreplay serve -mutate-arm): the workload's first
  # request names it.
  arm = "ARM-ME";

  init = pkgs.writeScript "${name}-init" ''
    #!${pkgs.bash}/bin/bash
    export PATH=${
      lib.makeBinPath [
        pkgs.busybox
        nfsUtils
        pkgs.jq
      ]
    }
    mkdir -p /proc /sys /dev /tmp /etc /run /captures /mnt /var/lib/nfs/sm /var/lib/nfs/sm.bak
    mount -t proc proc /proc
    mount -t sysfs sysfs /sys
    mount -t devtmpfs devtmpfs /dev
    exec </dev/console >/dev/console 2>&1
    kmsg() { echo "$1" > /dev/kmsg; }
    # fail MESSAGE: the evidence returns on the disk as it does on success
    fail() {
      kmsg "NFSCLIENTFUZZ_FAIL $1"
      tar -cf /dev/vda -C /captures . 2>/dev/null
      sync
      reboot -f
      exec sleep infinity
    }

    kmsg "NFSCLIENTFUZZ_BOOT"
    uname -a
    ip link set lo up || fail 'loopback'
    mkdir -p /bin /sbin
    ln -s "$(command -v sh)" /bin/sh
    cat > /etc/passwd <<'EOF'
    root:x:0:0:root:/root:/bin/sh
    nobody:x:65534:65534:nobody:/:/bin/sh
    EOF
    cat > /etc/group <<'EOF'
    root:x:0:
    nogroup:x:65534:
    EOF
    # libtirpc and the mount helpers resolve a host and the nfs service
    # through glibc NSS: the tables, the switch, and glibc's files module
    echo '127.0.0.1 cap localhost' > /etc/hosts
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
    # the client names itself by its hostname in its open and lock owners,
    # and so in its requests: the capture's guest was called cap
    hostname cap || fail 'hostname'
    export LD_LIBRARY_PATH=${lib.getLib pkgs.glibc}/lib

    for m in virtio_pci_legacy_dev virtio_pci_modern_dev virtio_pci virtio_blk; do
      insmod "/modules/$m.ko.gz" || fail "insmod $m"
    done

    # stop_replay NAME PID: the server writes its final statistics as it ends.
    stop_replay() {
      kill -TERM "$2" 2>/dev/null
      wait "$2" || fail "replay server $1"
    }


    # run_case NAME CAPTURE MOUNT-HELPER MUTATION-FLAGS...: mount the capture
    # unopposed, arm the mutator with the workload's first request, run the
    # workload, and count the reads by their outcome. A read that fails is
    # the client's answer to a changed reply: counted, not fatal.
    run_case() {
      local name=$1 cname=$2 helper=$3 flags=$4 server path options
      read -r server path options <<< "$(jq -r --arg n "$cname" \
        '.captures[] | select(.name == $n) | "\(.mount.server) \(.mount.path) \(.mount.options)"' \
        "${corpus}/manifest.json")"
      [ -n "$server" ] && [ -n "$path" ] && [ -n "$options" ] || fail "no mount recorded for $cname"
      # -v: the server's own account of every answer from another request and
      # every miss goes to the disk with the case's counts
      ${nfsreplay.bin}/bin/nfsreplay serve -v -pcap "${corpus}/captures/$cname.pcap"  -stats "/captures/$name-stats.txt" -trace "/captures/$name-trace.txt" $flags 2> "/captures/$name-server.log" &
      local spid=$!
      sleep 1
      "$helper" "$server:$path" /mnt -o "$options" || fail "mount $cname"
      kmsg "NFSCLIENTFUZZ_MOUNTED $name"
      nfsstat -m > "/captures/$name-mount.txt"
      ${lib.getExe workload} /mnt ${arm} > "/captures/$name-workload.txt" 2>&1 || fail "workload $name"
      kmsg "NFSCLIENTFUZZ_RAN $name $(tail -n 1 "/captures/$name-workload.txt")"
      # each failure's own words, to the console too: the disk comes back
      # only at the end, and a run that ends early still has them
      grep '^err ' "/captures/$name-workload.txt" | while IFS= read -r line; do
        kmsg "NFSCLIENTFUZZ_ERR $name $line"
      done
      # a client in recovery can hold the unmount: a timeout is recorded
      # and the mount let go, not the run's end
      timeout 60 umount /mnt || kmsg "NFSCLIENTFUZZ_UMOUNT_TIMEOUT $name"
      stop_replay "$cname" "$spid"
      sleep 1
      # the evidence so far returns with every case, not only at the end
      tar -cf /dev/vda -C /captures . 2>/dev/null
    }

    run_case control-v3 nfsv3 "${nfsUtils}/bin/mount.nfs" ""
    run_case short-readdir-v3 nfsv3 "${nfsUtils}/bin/mount.nfs" "-mutate short-readdir -mutate-arm ${arm}"
    run_case status-unknown-v3 nfsv3 "${nfsUtils}/bin/mount.nfs" "-mutate status-unknown -mutate-arm ${arm}"
    run_case seeded-v3 nfsv3 "${nfsUtils}/bin/mount.nfs" "-mutate-seed 1 -mutate-rate 3 -mutate-arm ${arm}"
    run_case control-v41 nfsv41-sys "${nfsUtils}/bin/mount.nfs4" ""
    run_case short-readdir-v41 nfsv41-sys "${nfsUtils}/bin/mount.nfs4" "-mutate short-readdir -mutate-arm ${arm}"
    run_case status-unknown-v41 nfsv41-sys "${nfsUtils}/bin/mount.nfs4" "-mutate status-unknown -mutate-arm ${arm}"
    run_case seeded-v41 nfsv41-sys "${nfsUtils}/bin/mount.nfs4" "-mutate-seed 1 -mutate-rate 3 -mutate-arm ${arm}"

    tar -cf /dev/vda -C /captures . || fail 'tar'
    kmsg "NFSCLIENTFUZZ_DONE"
    sync
    reboot -f
    exec sleep infinity
  '';

  initrd = pkgs.makeInitrd {
    name = "${name}-initrd";
    compressor = "gzip";
    contents = [
      { object = init; symlink = "/init"; }
    ] ++ virtioModules;
  };

  # The workload, checked by shellcheck at build time and run in strict mode.
  workload = pkgs.writeShellApplication {
    name = "nfs-client-fuzz-workload";
    runtimeInputs = [ pkgs.coreutils pkgs.findutils ];
    text = builtins.readFile ./nfs-capture/fuzz-workload.sh;
  };

  # The guest's memory: the initramfs is the closure of its tools, unpacked
  # into ramfs, and this kernel takes KASAN's shadow and the allmodconfig
  # build's own use out of the same guest -- at 4 GiB the unpacking ran
  # out and the kernel said "Initramfs unpacking failed: write error",
  # leaving whichever files it had not reached missing.

  # The return disk, a raw disk the guest writes a tar of /captures onto.
  diskBytes = 8 * 1024 * 1024;

  cases = [
    "control-v3"
    "short-readdir-v3"
    "status-unknown-v3"
    "seeded-v3"
    "control-v41"
    "short-readdir-v41"
    "status-unknown-v41"
    "seeded-v41"
  ];
  # The cases whose replies are changed, and the statistics that show the
  # mutator was at work in each: a changed shape is counted by its name, a
  # seeded change as a mutation.
  mutated = {
    short-readdir-v3 = "changed by shape";
    status-unknown-v3 = "changed by shape";
    seeded-v3 = "mutation ";
    short-readdir-v41 = "changed by shape";
    status-unknown-v41 = "changed by shape";
    seeded-v41 = "mutation ";
  };

  guest = import ../microvms/mkVmCheck.nix { inherit pkgs lib; } {
    inherit name;
    # a loaded host boots the allmodconfig kernel in minutes, and a client
    # sent a cut listing spends minutes retransmitting before it refuses
    timeout = "60m";
    runtimeInputs = [
      pkgs.coreutils
      pkgs.gnutar
    ];
    launch = ''
      read -r -a qemu_args <<< "$QEMU_OPTS"
      truncate -s ${toString diskBytes} capture.img
      ${pkgs.qemu}/bin/qemu-system-x86_64 "''${qemu_args[@]}" \
        -nographic -no-reboot -m 12288 -smp 4 -nic none \
        -kernel ${fuzzKernel}/bzImage -initrd ${initrd}/initrd \
        -append "console=ttyS0 rdinit=/init ima_appraise=off panic=-1" \
        -drive file="$PWD/capture.img",format=raw,if=virtio
      rc=$?
      mkdir -p "$VM_EVIDENCE/captures"
      if ! tar -xf capture.img -C "$VM_EVIDENCE/captures" 2>/dev/null; then
        echo 'NFSCLIENTFUZZ_FAIL: the evidence did not come back on the disk'
      fi
      exit "$rc"
    '';
    sentinels = [
      "NFSCLIENTFUZZ_BOOT"
      "NFSCLIENTFUZZ_MOUNTED control-v3"
      "NFSCLIENTFUZZ_RAN control-v3"
      "NFSCLIENTFUZZ_MOUNTED short-readdir-v3"
      "NFSCLIENTFUZZ_RAN short-readdir-v3"
      "NFSCLIENTFUZZ_MOUNTED status-unknown-v3"
      "NFSCLIENTFUZZ_RAN status-unknown-v3"
      "NFSCLIENTFUZZ_MOUNTED seeded-v3"
      "NFSCLIENTFUZZ_RAN seeded-v3"
      "NFSCLIENTFUZZ_MOUNTED control-v41"
      "NFSCLIENTFUZZ_RAN control-v41"
      "NFSCLIENTFUZZ_MOUNTED short-readdir-v41"
      "NFSCLIENTFUZZ_RAN short-readdir-v41"
      "NFSCLIENTFUZZ_MOUNTED status-unknown-v41"
      "NFSCLIENTFUZZ_RAN status-unknown-v41"
      "NFSCLIENTFUZZ_MOUNTED seeded-v41"
      "NFSCLIENTFUZZ_RAN seeded-v41"
      "NFSCLIENTFUZZ_DONE"
    ];
    # (and an initramfs that failed to unpack: the kernel says so once,
    # and every file it did not reach is then simply not there)
    failPattern = "NFSCLIENTFUZZ_FAIL|NFS_FUZZ_WORKLOAD_FAIL|Kernel panic|Initramfs unpacking failed";
    evidence = {
      inherit fuzzKernel;
      workload = lib.getExe workload;
    };
    # The finding the fuzzing is for -- a KASAN report or an oops in the
    # client -- fails the check with the log kept; and so does a case whose
    # statistics show no reply was changed, since it then fuzzed nothing.
    postCheck = ''
      if grep -a -n -m 3 -E 'BUG: KASAN: |Oops: |kernel NULL pointer dereference|general protection fault' "$run_dir/serial.log" > "$run_dir/splat.txt"; then
        cat "$run_dir/splat.txt"
        fail "a memory error in the client: $run_dir/serial.log"
      fi
      for case in ${lib.concatStringsSep " " cases}; do
        for kind in stats workload; do
          if [ ! -s "$run_dir/captures/$case-$kind.txt" ]; then
            fail "captures/$case-$kind.txt is missing or empty"
          fi
        done
      done
      if ! grep -q '^NFS_FUZZ_WORKLOAD ok=' "$run_dir/captures/control-v3-workload.txt"; then
        fail "the control workload did not count its reads"
      fi
      ${lib.concatStringsSep "\n" (lib.mapAttrsToList (case: needle: ''
        if ! grep -q -F -- "${needle}" "$run_dir/captures/${case}-stats.txt"; then
          fail "no reply was changed in ${case}: captures/${case}-stats.txt"
        fi
      '') mutated)}
    '';
  };
in
{
  checks = { vm-nfs-client-fuzz = guest.check; };
  apps = {
    test-nfs-client-fuzz-vm = {
      type = "app";
      program = "${guest.app}/bin/test-nfs-client-fuzz-vm";
    };
  };
}
