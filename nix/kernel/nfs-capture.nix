# The NFS capture guest (docs/nfs/analysis-plan.md N5): a stock kernel from
# the linux-src pin with the NFS client and server built in, a server and a
# client on its own loopback, a fixed workload on two mounts (NFSv3 over
# AUTH_SYS, NFSv4.1 over AUTH_SYS) and tcpdump on lo. A third, short capture
# is the NFSv3 mount again with nordirplus, which makes the client send
# READDIR where its default is READDIRPLUS. Three more are NFSv4.1 under
# RPCSEC_GSS (krb5i with the whole workload, krb5 and krb5p with the
# directory steps only): the guest runs its own Kerberos KDC and the two
# GSS daemons, so the client's tickets and the server's keytab never leave
# it. The captures and the server's and the client's nfsstat counters come
# back to the host on a raw virtio disk, which the launcher unpacks into the
# evidence directory.
#
#   nix run .#test-nfs-capture-vm -- --accel=kvm --keep=1
#   evidence/captures/{nfsv3,nfsv3-readdir,nfsv41,nfsv41-krb5i,
#                      nfsv41-krb5,nfsv41-krb5p}.pcap, server-nfsstat.txt,
#
# The kernel is built without NFS_LOCALIO, the same-host shortcut that lets
# a client read and write through nfsd without the RPC wire, so every
# request and reply between this client and this server is on the wire.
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

  kernel = (pkgs.buildLinux {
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
      NR_CPUS = freeform "4";
      PRINTK = yes;
      PRINTK_TIME = yes;
      LOG_BUF_SHIFT = freeform "19";
      BUG = yes;
      BINFMT_ELF = yes;
      BINFMT_SCRIPT = yes;
      MULTIUSER = yes;
      # tinyconfig sets EXPERT, under which these gates default to n; the
      # NFS client and server depend on FILE_LOCKING, and the server on
      # FSNOTIFY, which only INOTIFY_USER selects; the virtio drivers depend
      # on VIRTIO_MENU
      FILE_LOCKING = yes;
      INOTIFY_USER = yes;
      VIRTIO_MENU = yes;
      BLOCK = yes;
      POSIX_TIMERS = yes;
      HIGH_RES_TIMERS = yes;
      FUTEX = yes;
      EPOLL = yes;
      SIGNALFD = yes;
      TIMERFD = yes;
      EVENTFD = yes;
      SYSCTL = yes;
      PROC_FS = yes;
      SYSFS = yes;
      TMPFS = yes;
      SHMEM = yes;
      DEVTMPFS = yes;
      NET = yes;
      UNIX = yes;
      INET = yes;
      IPV6 = yes;
      # tcpdump's socket
      PACKET = yes;
      TTY = yes;
      SERIAL_8250 = yes;
      SERIAL_8250_CONSOLE = yes;
      PCI = yes;
      ACPI = yes;
      # the disk the captures go back on
      VIRTIO = yes;
      VIRTIO_PCI = yes;
      VIRTIO_BLK = yes;
      # the export's filesystem: on tmpfs nfsd reports every write as
      # already stable, and the client would never send COMMIT
      EXT4_FS = yes;
      BLK_DEV_INITRD = yes;
      RD_GZIP = yes;
      IKCONFIG = yes;
      IKCONFIG_PROC = yes;
      KALLSYMS = yes;
      # the code on the wire: the client and the server, every version a
      # stock kernel serves (NFSv3, 4.0, 4.1 and 4.2; this kernel builds 4.1
      # with NFS_V4 and 4.2 with NFS_V4_2) and RPCSEC_GSS_KRB5, which
      # NFSD_V4 selects and the krb5 mount uses
      NFS_FS = yes;
      NFS_V3 = yes;
      NFS_V4 = yes;
      NFS_V4_0 = yes;
      NFS_V4_2 = yes;
      NFSD = yes;
      NFSD_V4 = yes;
      # client tracking for v4 state recovery through rpc.mountd, instead of
      # the nfsdcld upcall, which would time out on every start
      NFSD_LEGACY_CLIENT_TRACKING = yes;
      SUNRPC_GSS = yes;
      RPCSEC_GSS_KRB5 = yes;
      # NFS_LOCALIO stays off (this kernel defaults it to n)
    };
    extraMeta.branch = "7.4";
  }).override { kernelPatches = [ ]; };

  tools = pkgs.stdenv.mkDerivation {
    name = "nfs-capture-tools";
    src = lib.fileset.toSource {
      root = ./nfs-capture;
      fileset = lib.fileset.unions [
        ./nfs-capture/Makefile
        ./nfs-capture/nfs-lock.c
      ];
    };
    installPhase = "make install out=$out";
  };

  name = "nfs-capture";
  nfsUtils = pkgs.nfs-utils;

  init = pkgs.writeScript "${name}-init" ''
    #!${pkgs.bash}/bin/bash
    export PATH=${
      lib.makeBinPath [
        pkgs.busybox
        nfsUtils
        pkgs.rpcbind
        pkgs.tcpdump
        pkgs.e2fsprogs
        pkgs.kmod
        pkgs.krb5
        pkgs.keyutils
        tools
      ]
    }
    mkdir -p /proc /sys /dev /tmp /etc /run /var/lib/nfs /var/lib/nfs/v4recovery /export /mnt /captures
    : > /var/lib/nfs/rmtab
    mount -t proc proc /proc
    mount -t sysfs sysfs /sys
    mount -t devtmpfs devtmpfs /dev
    # the kernel's rpcbind upcall connects to /var/run/rpcbind.sock; rpcbind
    # puts its socket in /run
    ln -s /run /var/run
    exec </dev/console >/dev/console 2>&1
    # The serial console splits a userspace write mid-word; a record goes
    # through /dev/kmsg, one printk record each.
    kmsg() { echo "$1" > /dev/kmsg; }
    fail() { kmsg "NFSCAPTURE_FAIL $1"; sync; reboot -f; exec sleep infinity; }

    kmsg "NFSCAPTURE_BOOT"
    uname -a
    printf 'kernel_config_sha256='
    zcat /proc/config.gz | sha256sum
    if [ -e /sys/module/nfs/parameters/localio_enabled ]; then
      echo 'NFS_LOCALIO: built in'
      fail 'the kernel has NFS_LOCALIO: the capture would miss reads and writes'
    fi
    echo 'NFS_LOCALIO: not built'

    ip link set lo up || fail 'loopback'
    mkdir -p /bin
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
    # The export is on ext4, a filesystem with a disk: on tmpfs nfsd reports
    # every write as already stable and the client never sends COMMIT. The
    # files seeded here are the ones the client reads without a cache hit,
    # and /export/seed/other is a second filesystem exported separately, so
    # the client crosses an export boundary. /dev/vda is the return disk.
    [ -b /dev/vdb ] || fail 'no export disk'
    mkfs.ext4 -q /dev/vdb || fail 'mkfs'
    mount -t ext4 /dev/vdb /export || fail 'mount export'
    mkdir -p /export/seed/many /export/seed/other || fail 'seed directories'
    mount -t tmpfs tmpfs /export/seed/other || fail 'mount seed/other'
    seq 1 150000 > /export/seed/table.txt || fail 'seed table.txt'
    printf 'small\n' > /export/seed/small.txt || fail 'seed small.txt'
    truncate -s 1M /export/seed/hole.bin || fail 'seed hole.bin'
    ln -s small.txt /export/seed/link || fail 'seed link'
    printf 'the other export\n' > /export/seed/other/file.txt || fail 'seed other'
    i=1
    while [ "$i" -le 40 ]; do
      : > "/export/seed/many/entry$i" || fail 'seed many'
      i=$((i + 1))
    done
    printf 'root only\n' > /export/seed/denied || fail 'seed denied'
    chmod 0600 /export/seed/denied || fail 'seed denied mode'

    # async: WRITE replies are UNSTABLE and the client follows with COMMIT.
    # no_root_squash: root's files stay root's, so a 0600 file is denied to
    # nobody and the ACCESS procedure has both answers on the wire.
    # No crossmnt on /export: with it, nfs-utils 3.1.1's rpc.mountd crashes
    # (over the nfsd netlink family) or never answers (over the procfs pipes)
    # the fsid lookup of the mount, and the client hangs. A lookup from
    # /export into /export/seed/other therefore fails with an error reply.
    # fsid=0: /export is the NFSv4 root filesystem.
    echo '/export 127.0.0.1(rw,async,no_subtree_check,no_root_squash,fsid=0,sec=sys:krb5:krb5i:krb5p)' > /etc/exports
    echo '/export/seed/other 127.0.0.1(rw,async,no_subtree_check,no_root_squash,fsid=1,sec=sys:krb5:krb5i:krb5p)' >> /etc/exports
    # libtirpc and rpc.nfsd resolve a host and the nfs service through glibc
    # NSS: the tables, the switch, and the path to glibc's files module
    # (the krb5 mounts use the name cap, which rpc.gssd turns into the
    # server's principal nfs/cap@NFSCAP.TEST)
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
    # libtirpc's transport table, whose path is baked into the library
    cp ${pkgs.libtirpc}/etc/netconfig /etc/netconfig
    export LD_LIBRARY_PATH=${lib.getLib pkgs.glibc}/lib

    # -d: in the foreground, with its errors on the console; without it
    # rpcbind forks, reports success, and may still die on an IPv6 socket
    # rpcbind and rpc.mountd report errors through syslog, even in debug
    # mode; put it on the console
    syslogd -O /dev/console
    rpcbind -d &
    sleep 1
    [ -S /run/rpcbind.sock ] || fail 'rpcbind socket'
    netstat -ln > /captures/listening.txt 2>&1
    sleep 1
    rpcinfo -p 127.0.0.1 > /captures/rpcinfo.txt || echo 'rpcinfo: failed'
    exportfs -rav || fail 'exportfs'
    rpc.mountd --debug auth || fail 'rpc.mountd'
    # (nixpkgs' nfs-utils is built without the NFSv2 server, so rpc.nfsd
    # enables only the versions the kernel has)
    mkdir -p /proc/fs/nfsd
    mount -t nfsd nfsd /proc/fs/nfsd || fail 'mount nfsd'
    rpc.nfsd 8 || fail 'rpc.nfsd'
    sleep 1
    cat /proc/fs/nfsd/versions > /captures/nfsd-versions.txt || fail 'nfsd versions'
    cat /captures/nfsd-versions.txt

    # NFSv3 locking needs statd for lock recovery; mount.nfs would start it
    # itself and give up if it dies for want of its state directory
    mkdir -p /var/lib/nfs/sm /var/lib/nfs/sm.bak
    rpc.statd || fail 'rpc.statd'
    sleep 1
    rpcinfo -p 127.0.0.1 | grep -q 100024 || fail 'statd registration'

    # RPCSEC_GSS. A Kerberos KDC on the loopback, whose realm exists only in
    # this guest; one keytab with the machine's principal nfs/<hostname>,
    # which the server accepts contexts with and the client's rpc.gssd takes
    # its tickets from (root has no credentials of its own, so it uses the
    # machine's); and two daemons: rpc.svcgssd accepts the client's contexts
    # for the server over rpc_pipefs (the kernel's default; gssproxy is the
    # other way) and maps the principal to a uid through libnfsidmap, and
    # rpc.gssd starts the client's contexts.
    hostname cap || fail 'hostname'
    mkdir -p /var/lib/nfs/rpc_pipefs
    mount -t rpc_pipefs rpc_pipefs /var/lib/nfs/rpc_pipefs || fail 'rpc_pipefs'
    mkdir -p /var/lib/krb5kdc
    cat > /etc/krb5.conf <<'EOF'
    [libdefaults]
        default_realm = NFSCAP.TEST
        rdns = false
        dns_canonicalize_hostname = false

    [realms]
        NFSCAP.TEST = {
            kdc = 127.0.0.1
        }

    [domain_realm]
        .nfscap.test = NFSCAP.TEST
        nfscap.test = NFSCAP.TEST
    EOF
    cat > /var/lib/krb5kdc/kdc.conf <<'EOF'
    [kdcdefaults]
        kdc_ports = 88
        kdc_tcp_ports = 88
    EOF
    echo '*/admin *' > /var/lib/krb5kdc/kadm5.acl
    # the master key's password is empty: the database is made anew at every
    # boot and never leaves the guest
    printf '\n\n' | kdb5_util create -r NFSCAP.TEST -s > /dev/null 2>&1 || fail 'kdb5_util'
    kadmin.local -q 'addprinc -randkey nfs/cap' > /dev/null || fail 'addprinc'
    kadmin.local -q 'ktadd -k /etc/krb5.keytab nfs/cap' > /dev/null || fail 'ktadd'
    chmod 0600 /etc/krb5.keytab
    krb5kdc -n &
    sleep 1
    kinit -kt /etc/krb5.keytab nfs/cap || fail 'kinit'
    kdestroy
    cat > /etc/idmapd.conf <<'EOF'
    [General]
        Domain = nfscap.test

    [Translation]
        Method = nsswitch
        GSS-Methods = static, nsswitch

    [Mapping]
        Nobody-User = nobody
        Nobody-Group = nogroup

    # the machine's principal is root on the server. A context rpc.gssd
    # starts with the machine's credentials arrives as root; one it starts
    # with a user's own ticket arrives as the principal that names, and a
    # user with no ticket of their own gets no context at all
    [Static]
        nfs/cap@NFSCAP.TEST = root
    EOF
    rpc.svcgssd -f &
    rpc.gssd -f &
    sleep 2
    # NFSv4 idmapping, for the krb5 captures. With AUTH_SYS alone the client
    # sends numeric owners and the server maps them numerically; with
    # RPCSEC_GSS the client idmaps and owner names travel in both directions,
    # which takes the client's keyring upcall (request-key running
    # nfsidmap) and the server's rpc.idmapd, started before those captures
    # only so the AUTH_SYS ones stay as they are.
    mkdir -p /sbin
    ln -s ${pkgs.keyutils}/bin/request-key /sbin/request-key
    cat > /etc/request-key.conf <<'EOF'
    create id_resolver * * ${nfsUtils}/bin/nfsidmap -t 600 %k %d
    EOF

    # capture NAME MOUNT-SPEC MOUNT-HELPER OPTIONS VERSION [WORKLOAD-PROFILE [SENTINEL-TAG]]
    # mounts with the spec and the options, runs the workload, records the
    # mount's options, and unmounts; the capture on lo runs from before the
    # mount to after the unmount. The workload profile and the sentinel tag
    # distinguish a repeat of a version's mount from the first one.
    capture() {
      local cname=$1 spec=$2 helper=$3 opts=$4 vers=$5 profile=''${6:-full} tag=''${7:-}
      # immediate mode: with the default mmap ring a lightly loaded
      # capture never fills a block, and a short one would end with
      # nothing delivered
      tcpdump -i lo -n -s 0 --immediate-mode -w "/captures/$cname.pcap" 'tcp or udp' &
      local cpid=$!
      sleep 2
      if ! "$helper" "$spec" /mnt -o "$opts"; then
        kill -INT "$cpid" 2>/dev/null
        fail "mount $cname"
      fi
      kmsg "NFSCAPTURE_MOUNTED vers=$vers''${tag:+ $tag}"
      nfsstat -m > "/captures/$cname-mount.txt"
      if ${lib.getExe workload} /mnt /export "$vers" "$profile"; then
        kmsg "NFSCAPTURE_WORKLOAD vers=$vers''${tag:+ $tag}"
      else
        umount /mnt
        kill -INT "$cpid" 2>/dev/null
        fail "workload $cname"
      fi
      # the unmount's own requests (NFSv4: DESTROY_SESSION and
      # DESTROY_CLIENTID) belong to the capture
      sleep 1
      umount /mnt || fail "umount $cname"
      sleep 2
      kill -INT "$cpid" 2>/dev/null
      wait "$cpid" || fail "tcpdump $cname"
    }

    capture nfsv3 127.0.0.1:/export "${nfsUtils}/bin/mount.nfs" vers=3,proto=tcp 3
    capture nfsv41 127.0.0.1:/ "${nfsUtils}/bin/mount.nfs4" vers=4.1,proto=tcp 4.1
    capture nfsv3-readdir 127.0.0.1:/export "${nfsUtils}/bin/mount.nfs" vers=3,proto=tcp,nordirplus 3 dirs nordirplus
    # RPCSEC_GSS at its three protection levels, on the NFSv4.1 mount: krb5i
    # (integrity: a checksum of the payload travels with every request and
    # reply) with every step, krb5 (authentication only: the payload itself
    # is in the clear) and krb5p (privacy: the payload is sealed) with the
    # directory steps only.
    rpc.idmapd -f &
    sleep 1
    capture nfsv41-krb5i cap:/ "${nfsUtils}/bin/mount.nfs4" vers=4.1,proto=tcp,sec=krb5i 4.1 gss krb5i
    capture nfsv41-krb5 cap:/ "${nfsUtils}/bin/mount.nfs4" vers=4.1,proto=tcp,sec=krb5 4.1 dirs krb5
    capture nfsv41-krb5p cap:/ "${nfsUtils}/bin/mount.nfs4" vers=4.1,proto=tcp,sec=krb5p 4.1 dirs krb5p

    nfsstat -s > /captures/server-nfsstat.txt || fail 'nfsstat -s'
    nfsstat -c > /captures/client-nfsstat.txt || fail 'nfsstat -c'
    cat /captures/server-nfsstat.txt
    ls -l /captures
    tar -cf /dev/vda -C /captures . || fail 'tar'
    kmsg "NFSCAPTURE_DONE"
    sync
    reboot -f
    exec sleep infinity
  '';

  initrd = pkgs.makeInitrd {
    name = "${name}-initrd";
    compressor = "gzip";
    contents = [ { object = init; symlink = "/init"; } ];
  };

  # The workload, checked by shellcheck at build time and run in strict mode.
  # Its store-path interpreter is in the guest too: the initrd is cut from
  # the same store.
  workload = pkgs.writeShellApplication {
    name = "nfs-capture-workload";
    text = builtins.readFile ./nfs-capture/workload.sh;
  };

  # The return disk, a raw disk the guest writes a tar of /captures onto
  # (tar's end-of-archive blocks end it; the rest of the disk is zeros), and
  # the disk the guest formats as ext4 for its export.
  diskBytes = 64 * 1024 * 1024;
  exportDiskBytes = 512 * 1024 * 1024;

  guest = import ../microvms/mkVmCheck.nix { inherit pkgs lib; } {
    inherit name;
    timeout = "20m";
    runtimeInputs = [
      pkgs.coreutils
      pkgs.gnutar
    ];
    launch = ''
      read -r -a qemu_args <<< "$QEMU_OPTS"
      truncate -s ${toString diskBytes} capture.img
      truncate -s ${toString exportDiskBytes} export.img
      ${pkgs.qemu}/bin/qemu-system-x86_64 "''${qemu_args[@]}" \
        -nographic -no-reboot -m 2048 -smp 4 -nic none \
        -kernel ${kernel}/bzImage -initrd ${initrd}/initrd \
        -append "console=ttyS0 rdinit=/init panic=-1" \
        -drive file="$PWD/capture.img",format=raw,if=virtio \
        -drive file="$PWD/export.img",format=raw,if=virtio
      rc=$?
      mkdir -p "$VM_EVIDENCE/captures"
      if ! tar -xf capture.img -C "$VM_EVIDENCE/captures" 2>/dev/null; then
        echo 'NFSCAPTURE_FAIL: the captures did not come back on the disk'
      fi
      exit "$rc"
    '';
    sentinels = [
      "NFSCAPTURE_BOOT"
      "NFSCAPTURE_MOUNTED vers=3"
      "NFSCAPTURE_MOUNTED vers=4.1"
      "NFSCAPTURE_WORKLOAD vers=3"
      "NFSCAPTURE_WORKLOAD vers=4.1"
      "NFSCAPTURE_MOUNTED vers=3 nordirplus"
      "NFSCAPTURE_WORKLOAD vers=3 nordirplus"
      "NFSCAPTURE_MOUNTED vers=4.1 krb5i"
      "NFSCAPTURE_WORKLOAD vers=4.1 krb5i"
      "NFSCAPTURE_MOUNTED vers=4.1 krb5"
      "NFSCAPTURE_WORKLOAD vers=4.1 krb5"
      "NFSCAPTURE_MOUNTED vers=4.1 krb5p"
      "NFSCAPTURE_WORKLOAD vers=4.1 krb5p"
      "NFSCAPTURE_DONE"
    ];
    failPattern = "NFSCAPTURE_FAIL|NFS_WORKLOAD_FAIL|Kernel panic";
    evidence = {
      inherit kernel;
      workload = lib.getExe workload;
    };
    postCheck = ''
      for f in nfsv3.pcap nfsv3-readdir.pcap nfsv41.pcap nfsv41-krb5i.pcap nfsv41-krb5.pcap nfsv41-krb5p.pcap server-nfsstat.txt client-nfsstat.txt; do
        if [ ! -s "$run_dir/captures/$f" ]; then
          fail "captures/$f is missing or empty"
        fi
      done
      # the pcap file header's magic number: microsecond or nanosecond
      # timestamps, either byte order
      for f in nfsv3.pcap nfsv3-readdir.pcap nfsv41.pcap nfsv41-krb5i.pcap nfsv41-krb5.pcap nfsv41-krb5p.pcap; do
        magic=$(head -c 4 "$run_dir/captures/$f" | od -An -tx1 | tr -d ' \n')
        case "$magic" in
          d4c3b2a1 | a1b2c3d4 | 4d3cb2a1 | a1b23c4d) ;;
          *) fail "captures/$f is not a pcap file (magic $magic)" ;;
        esac
      done
    '';
  };
in
{
  packages = {
    nfs-capture-kernel = kernel;
    nfs-capture-tools = tools;
    nfs-capture-run = guest.runner;
  };
  checks = { vm-nfs-capture = guest.check; };
  apps = {
    test-nfs-capture-vm = {
      type = "app";
      program = "${guest.app}/bin/test-nfs-capture-vm";
    };
  };
}
