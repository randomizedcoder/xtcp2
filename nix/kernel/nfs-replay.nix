# The NFS replay guest (docs/nfs/analysis-plan.md N5-T03): the capture guest's
# stock kernel (nix/kernel/nfs-stock-kernel.nix) with an NFS client and
# nothing of a server in it but the replay server (tools/nfsreplay), which
# binds the ports the capture's server used and answers the client from a
# capture of pkg/nfswire/testdata. The guest mounts each capture that can be
# replayed into a mount — NFSv3 and NFSv4.1 over AUTH_SYS — and checks that
# the client reads what the capture's server had. The server's statistics,
# which say how many of its answers came from the capture exactly, from
# another request to the same object, or from no record at all, come back to
# the host on a raw virtio disk.
#
#   nix run .#test-nfs-replay-vm -- --accel=kvm --keep=1
#   evidence/captures/{nfsv3,nfsv41-sys}-stats.txt
#
# There is no rpcbind in the guest: a capture records the portmapper's
# answers (GETPORT calls for mountd, statd and the lock manager), and the
# replay server binds the portmapper's port itself.
{
  pkgs,
  lib,
  linuxSrc,
  nfsreplay,
}:

let
  kernel = import ./nfs-stock-kernel.nix { inherit pkgs lib linuxSrc; };

  name = "nfs-replay";
  nfsUtils = pkgs.nfs-utils;
  corpus = nfsreplay.corpus;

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
    # fail MESSAGE: the statistics return on the disk as they do on success
    fail() {
      kmsg "NFSREPLAY_FAIL $1"
      tar -cf /dev/vda -C /captures . 2>/dev/null
      sync
      reboot -f
      exec sleep infinity
    }

    kmsg "NFSREPLAY_BOOT"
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

    # stop_replay NAME PID: the server writes its final statistics as it ends.
    stop_replay() {
      kill -TERM "$2" 2>/dev/null
      wait "$2" || fail "replay server $1"
    }

    # replay NAME MOUNT-HELPER: the replay server answers on the capture's
    # ports from the mount's first request on. The mount's server, its
    # exported path and its options are the capture's own (the mounts and
    # the manifest record them), so the client sends what it sent then.
    replay() {
      local cname=$1 helper=$2 vers=$3 server path options
      read -r server path options <<< "$(jq -r --arg n "$cname" \
        '.captures[] | select(.name == $n) | "\(.mount.server) \(.mount.path) \(.mount.options)"' \
        "${corpus}/manifest.json")"
      [ -n "$server" ] && [ -n "$path" ] && [ -n "$options" ] || fail "no mount recorded for $cname"
      ${nfsreplay.bin}/bin/nfsreplay serve -v -pcap "${corpus}/captures/$cname.pcap" -stats "/captures/$cname-stats.txt" &
      local spid=$!
      sleep 1
      "$helper" "$server:$path" /mnt -o "$options" || fail "mount $cname"
      kmsg "NFSREPLAY_MOUNTED $cname"
      nfsstat -m > "/captures/$cname-mount.txt"
      if ${lib.getExe workload} /mnt "$vers"; then
        kmsg "NFSREPLAY_VERIFIED $cname"
      else
        umount /mnt
        stop_replay "$cname" "$spid"
        fail "checks $cname"
      fi
      umount /mnt || fail "umount $cname"
      sleep 1
      stop_replay "$cname" "$spid"
    }

    replay nfsv3 "${nfsUtils}/bin/mount.nfs" 3
    replay nfsv41-sys "${nfsUtils}/bin/mount.nfs4" 4.1

    for f in /captures/*-stats.txt; do
      echo "== $f"
      cat "$f"
    done
    tar -cf /dev/vda -C /captures . || fail 'tar'
    kmsg "NFSREPLAY_DONE"
    sync
    reboot -f
    exec sleep infinity
  '';

  initrd = pkgs.makeInitrd {
    name = "${name}-initrd";
    compressor = "gzip";
    contents = [ { object = init; symlink = "/init"; } ];
  };

  # The checks, checked by shellcheck at build time and run in strict mode.
  workload = pkgs.writeShellApplication {
    name = "nfs-replay-workload";
    text = builtins.readFile ./nfs-capture/replay-workload.sh;
  };

  # The return disk, a raw disk the guest writes a tar of /captures onto.
  diskBytes = 8 * 1024 * 1024;

  guest = import ../microvms/mkVmCheck.nix { inherit pkgs lib; } {
    inherit name;
    timeout = "10m";
    runtimeInputs = [
      pkgs.coreutils
      pkgs.gnutar
    ];
    launch = ''
      read -r -a qemu_args <<< "$QEMU_OPTS"
      truncate -s ${toString diskBytes} capture.img
      ${pkgs.qemu}/bin/qemu-system-x86_64 "''${qemu_args[@]}" \
        -nographic -no-reboot -m 2048 -smp 4 -nic none \
        -kernel ${kernel}/bzImage -initrd ${initrd}/initrd \
        -append "console=ttyS0 rdinit=/init panic=-1" \
        -drive file="$PWD/capture.img",format=raw,if=virtio
      rc=$?
      mkdir -p "$VM_EVIDENCE/captures"
      if ! tar -xf capture.img -C "$VM_EVIDENCE/captures" 2>/dev/null; then
        echo 'NFSREPLAY_FAIL: the statistics did not come back on the disk'
      fi
      exit "$rc"
    '';
    sentinels = [
      "NFSREPLAY_BOOT"
      "NFSREPLAY_MOUNTED nfsv3"
      "NFSREPLAY_VERIFIED nfsv3"
      "NFSREPLAY_MOUNTED nfsv41-sys"
      "NFSREPLAY_VERIFIED nfsv41-sys"
      "NFSREPLAY_DONE"
    ];
    failPattern = "NFSREPLAY_FAIL|NFS_REPLAY_FAIL|Kernel panic";
    evidence = {
      inherit kernel;
      workload = lib.getExe workload;
    };
    postCheck = ''
      for f in nfsv3-stats.txt nfsv41-sys-stats.txt; do
        if [ ! -s "$run_dir/captures/$f" ]; then
          fail "captures/$f is missing or empty"
        fi
      done
    '';
  };
in
{
  checks = { vm-nfs-replay = guest.check; };
  apps = {
    test-nfs-replay-vm = {
      type = "app";
      program = "${guest.app}/bin/test-nfs-replay-vm";
    };
  };
}
