# The stock kernel of the NFS guests (nix/kernel/nfs-capture.nix and
# nix/kernel/nfs-replay.nix): the linux-src pin with the NFS client and server
# built in, and without NFS_LOCALIO, the same-host shortcut that lets a client
# read and write through nfsd without the RPC wire, so every request and reply
# between a client and a server in the guest is on the wire.
#
# tinyconfig sets EXPERT, under which several gates the NFS client and server
# depend on default to n; those are named below.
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
in
# no patches: the stock source, as the analysis reads it
(pkgs.buildLinux {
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
}).override { kernelPatches = [ ]; }
