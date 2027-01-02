# nix/microvms/default.nix
#
# Entry point for xtcp2 microvm infrastructure.
#
# Exports per-arch attribute sets:
#   vms.${arch}                          the runnable minimal microvm
#   lifecycle.${arch}.fullTest           host-side launcher (minimal)
#   checks.${arch}.lifecycle             flake-check-compatible (minimal)
#
# Currently supportedArchs = [ "x86_64" ]. To add another, edit constants.nix.
#
{
  pkgs,
  lib,
  microvm,
  nixpkgs,
  xtcp2Package,
  xtcp2AllPackage,
  # tools/parityscope, for the goip-parity runner's --changed-since.
  goipParityScope,
  # tools/paritytiming, for the goip-parity runner's --timing.
  goipParityTiming,
  # The standalone ipfeed-collector. Passed separately because it is no
  # longer part of the xtcp2-all join (see nix/binaries.nix joinVariant):
  # it is a sidecar daemon, not one of the daemon's own tools. Only the
  # interface-naming flavor's xtcp2-asn-collector unit uses it.
  ipfeedCollectorPackage,
  # Normalizes a locked IP metadata artifact into bootstrap.lookup.parquet.zst
  # for the dedicated ipmeta-bootstrap microVM flavor.
  ipmetaBootstrapTool ? null,
  # Optional: the streamLayeredImage script for oci-xtcp2-tcp-stress.
  # Phase C ("tcp-stress" sink) loads this into the in-VM docker daemon
  # at boot and spawns N containers from it. When null, the tcp-stress
  # flavor attrs are not exposed.
  tcpStressImage ? null,
  # Optional: a coverage-instrumented xtcp2 build (see nix/binaries.nix
  # xtcp2-cover). When non-null, the coverage flavor is exposed. The
  # microvm runs the cover binary with GOCOVERDIR set to a tmpfs path,
  # then the self-test stops xtcp2 to flush counter data and tar+base64s
  # it out via the serial console for the host lifecycle runner to scrape.
  xtcp2CoverPackage ? null,
  # Optional: the go-native RDMA redaction and manifest tool
  # (nix/tests/rdma-capture-manifest.nix). The RDMA capture runner promotes
  # the guest's native stage with it; without it, that stage is dropped.
  rdmaCaptureManifest ? null,
  # Optional: the golden capture's xtcp2 (the production s3parquet-enrich
  # build) and the xtcp2-golden tool its runner scrubs with. Both non-null
  # expose the s3parquet-golden flavor and its runner.
  goldenXtcp2Package ? null,
  goldenTool ? null,
  # nix/ernic: the golden VM's rocm-ernic NICs and the runner's servers.
  ernic ? null,
}:

let
  constants = import ./constants.nix;
  microvmLib = import ./lib.nix {
    inherit
      pkgs
      lib
      constants
      rdmaCaptureManifest
      ;
  };

  mkOne =
    arch:
    import ./mkVm.nix {
      inherit
        pkgs
        lib
        microvm
        nixpkgs
        arch
        xtcp2Package
        xtcp2AllPackage
        ipfeedCollectorPackage
        ;
      sink = "minimal";
    };

  # discoveryKernels are the kernels the namespace-discovery tests boot besides
  # linuxPackages_latest, by app suffix. xtcp2 lists namespaces with listns(2)
  # on Linux >= 6.19 and falls back to the /proc scan below that, so the set
  # spans both sides: 6.12 (the LTS most fleets run) and 6.18 (the last
  # kernel without listns) take the fallback, 7.2 and 7.3 take listns.
  discoveryKernels = {
    "6_12" = pkgs.linuxPackages_6_12;
    "6_18" = pkgs.linuxPackages_6_18;
    "7_2" = pkgs.linuxPackages_7_2;
    "7_3" = pkgs.linuxPackages_7_3;
  };

  # The discovery method xtcp2 must select on kernelPackages, from the
  # kernel's version: the self-test fails the run on any other
  # (self-test.nix check 21).
  nsDiscoveryOn =
    kernelPackages:
    if lib.versionAtLeast kernelPackages.kernel.version "6.19" then "listns" else "proc";

  # The minimal lifecycle VM on another kernel. forceProc runs xtcp2 with
  # NS_DISCOVERY=proc, so the fallback is also exercised on a kernel that has
  # listns.
  mkOneOnKernel =
    kernelPackages: forceProc: arch:
    import ./mkVm.nix {
      inherit
        pkgs
        lib
        microvm
        nixpkgs
        arch
        xtcp2Package
        xtcp2AllPackage
        ipfeedCollectorPackage
        ;
      sink = "minimal";
      extraModules = [ { boot.kernelPackages = lib.mkForce kernelPackages; } ];
      expectedNsDiscovery = if forceProc then "proc" else nsDiscoveryOn kernelPackages;
      xtcp2Environment = lib.optionalAttrs forceProc { NS_DISCOVERY = "proc"; };
    };

  # UDS security lifecycle flavor: both operator listeners are private Unix
  # sockets and the guest self-test drives them with the shipped clients.
  mkOneUdsSecurity =
    arch:
    import ./mkVm.nix {
      inherit
        pkgs
        lib
        microvm
        nixpkgs
        arch
        xtcp2Package
        xtcp2AllPackage
        ipfeedCollectorPackage
        ;
      sink = "uds-security";
    };

  mkOneCoverage =
    arch:
    import ./mkVm.nix {
      inherit
        pkgs
        lib
        microvm
        nixpkgs
        arch
        xtcp2AllPackage
        ipfeedCollectorPackage
        ;
      xtcp2Package = xtcp2CoverPackage;
      sink = "coverage";
    };

  mkOneCoverageIoUring =
    arch:
    import ./mkVm.nix {
      inherit
        pkgs
        lib
        microvm
        nixpkgs
        arch
        xtcp2AllPackage
        ipfeedCollectorPackage
        ;
      xtcp2Package = xtcp2CoverPackage;
      sink = "coverage-iouring";
    };

  mkOneSoak =
    arch:
    import ./mkVm.nix {
      inherit
        pkgs
        lib
        microvm
        nixpkgs
        arch
        xtcp2Package
        xtcp2AllPackage
        ipfeedCollectorPackage
        ;
      sink = "soak";
    };

  mkOneTcpStress =
    arch:
    import ./mkVm.nix {
      inherit
        pkgs
        lib
        microvm
        nixpkgs
        arch
        xtcp2Package
        xtcp2AllPackage
        ipfeedCollectorPackage
        tcpStressImage
        ;
      sink = "tcp-stress";
    };

  # interface-naming: docker-free host-ns veth topology that proves xtcp2 stamps
  # the correct bound + egress interface names (see mkVm.nix isInterfaceNaming).
  mkOneInterfaceNaming =
    arch:
    import ./mkVm.nix {
      inherit
        pkgs
        lib
        microvm
        nixpkgs
        arch
        xtcp2Package
        xtcp2AllPackage
        ipfeedCollectorPackage
        ;
      sink = "interface-naming";
    };

  mkOneIpmetaBootstrap =
    arch:
    import ./mkVm.nix {
      inherit
        pkgs
        lib
        microvm
        nixpkgs
        arch
        xtcp2Package
        xtcp2AllPackage
        ipfeedCollectorPackage
        ipmetaBootstrapTool
        ;
      sink = "ipmeta-bootstrap";
    };

  mkOneClickPipe =
    arch:
    import ./mkVm.nix {
      inherit
        pkgs
        lib
        microvm
        nixpkgs
        arch
        xtcp2Package
        xtcp2AllPackage
        ipfeedCollectorPackage
        ;
      sink = "clickhouse-pipeline";
    };

  # Same redpanda+clickhouse stack as clickhouse-pipeline, but xtcp2 inserts
  # DIRECTLY into ClickHouse over HTTP (bypassing Kafka) — the non-Kafka
  # ingestion path. Self-test emits CLICKHOUSE_HTTP.
  mkOneClickHttp =
    arch:
    import ./mkVm.nix {
      inherit
        pkgs
        lib
        microvm
        nixpkgs
        arch
        xtcp2Package
        xtcp2AllPackage
        ipfeedCollectorPackage
        ;
      sink = "clickhouse-http";
    };

  # Runtime-control rate test: the clickhouse-pipeline stack + a steady
  # 100-connection tcp load + an in-VM monitor that drives xtcp2ctl and
  # asserts the ClickHouse ingest rate responds. Host runner is duration-
  # bounded (mkClickPipeRateRunner). No tcp-stress image needed.
  mkOneClickPipeRate =
    arch:
    import ./mkVm.nix {
      inherit
        pkgs
        lib
        microvm
        nixpkgs
        arch
        xtcp2Package
        xtcp2AllPackage
        ipfeedCollectorPackage
        ;
      sink = "clickhouse-pipeline-rate";
    };

  # Full end-to-end integration stress test: clickhouse-pipeline stack +
  # the tcp-stress socket-load containers. Needs tcpStressImage (to
  # docker-load and spawn the load containers) in addition to the pipeline.
  mkOneClickPipeStress =
    arch:
    import ./mkVm.nix {
      inherit
        pkgs
        lib
        microvm
        nixpkgs
        arch
        xtcp2Package
        xtcp2AllPackage
        ipfeedCollectorPackage
        tcpStressImage
        ;
      sink = "clickhouse-pipeline-stress";
    };

  # The same load and tables through NATS JetStream instead of Redpanda.
  mkOneNatsPipeStress =
    arch:
    import ./mkVm.nix {
      inherit
        pkgs
        lib
        microvm
        nixpkgs
        arch
        xtcp2Package
        xtcp2AllPackage
        ipfeedCollectorPackage
        tcpStressImage
        ;
      sink = "nats-pipeline-stress";
    };

  # Mixed: clickhouse-pipeline + Garage + a second xtcp2 instance
  # writing parquet so ClickHouse can query both paths.
  mkOneClickPipeParquet =
    arch:
    import ./mkVm.nix {
      inherit
        pkgs
        lib
        microvm
        nixpkgs
        arch
        xtcp2Package
        xtcp2AllPackage
        ipfeedCollectorPackage
        ;
      sink = "clickhouse-pipeline-parquet";
    };

  # Runs xtcp2 with -ioUring. The flag has no environment override, and
  # services.xtcp2.extraArgs is a list option, so this module's flag is
  # appended to whatever the flavor passes.
  ioUringModules = [ { services.xtcp2.extraArgs = [ "-ioUring" ]; } ];

  mkOneS3ParquetWith =
    extraModules: arch:
    import ./mkVm.nix {
      inherit
        pkgs
        lib
        microvm
        nixpkgs
        arch
        xtcp2Package
        xtcp2AllPackage
        ipfeedCollectorPackage
        extraModules
        ;
      sink = "s3parquet";
    };
  mkOneS3Parquet = mkOneS3ParquetWith [ ];

  # valkey lifecycle flavor: native in-VM Valkey server + pre-subscribed
  # consumer; xtcp2 PUBLISHes to the pub/sub channel and the self-test proves
  # records are consumed back.
  mkOneValkey =
    arch:
    import ./mkVm.nix {
      inherit
        pkgs
        lib
        microvm
        nixpkgs
        arch
        xtcp2Package
        xtcp2AllPackage
        ipfeedCollectorPackage
        ;
      sink = "valkey";
    };

  # socket-sink lifecycle flavors: xtcp2 streams jsonl over the raw
  # tcp/udp/unix/unixgram dest to an in-VM ncat receiver; the self-test
  # validates the received records + the per-scheme send counter (RAW_SOCKET).
  # Native, no docker/broker.
  mkOneSocketSinkWith =
    extraModules: sinkName: arch:
    import ./mkVm.nix {
      inherit
        pkgs
        lib
        microvm
        nixpkgs
        arch
        xtcp2Package
        xtcp2AllPackage
        ipfeedCollectorPackage
        extraModules
        ;
      sink = sinkName;
    };
  mkOneSocketSink = mkOneSocketSinkWith [ ];
  mkOneTcpSink = mkOneSocketSink "tcp-sink";
  mkOneUdpSink = mkOneSocketSink "udp-sink";
  mkOneUnixSink = mkOneSocketSink "unix-sink";
  mkOneUnixgramSink = mkOneSocketSink "unixgram-sink";

  # nats lifecycle flavor: native in-VM NATS server + pre-subscribed consumer.
  mkOneNats =
    arch:
    import ./mkVm.nix {
      inherit
        pkgs
        lib
        microvm
        nixpkgs
        arch
        xtcp2Package
        xtcp2AllPackage
        ipfeedCollectorPackage
        ;
      sink = "nats";
    };

  # nsq lifecycle flavor: native in-VM nsqd + an nsq_tail consumer.
  mkOneNsq =
    arch:
    import ./mkVm.nix {
      inherit
        pkgs
        lib
        microvm
        nixpkgs
        arch
        xtcp2Package
        xtcp2AllPackage
        ipfeedCollectorPackage
        ;
      sink = "nsq";
    };

  mkOneS3ParquetLong =
    arch:
    import ./mkVm.nix {
      inherit
        pkgs
        lib
        microvm
        nixpkgs
        arch
        xtcp2Package
        xtcp2AllPackage
        ipfeedCollectorPackage
        ;
      sink = "s3parquet-long";
    };

  # s3parquet-long + the tcp-stress socket-load containers = the parquet→S3
  # upload analog of clickhouse-pipeline-stress. Needs tcpStressImage (to
  # docker-load and spawn the load containers).
  mkOneS3ParquetStress = arch: mkOneS3ParquetStressWith arch { };

  # mkOneS3ParquetStress plus an investigation variant's mkVm arguments
  # (xtcp2Environment, cpuStress).
  mkOneS3ParquetStressWith =
    arch: variant:
    import ./mkVm.nix (
      {
        inherit
          pkgs
          lib
          microvm
          nixpkgs
          arch
          xtcp2Package
          xtcp2AllPackage
          ipfeedCollectorPackage
          tcpStressImage
          ;
        sink = "s3parquet-stress";
      }
      // variant
    );

  # s3parquet-stress variants for docs/investigations/envelope-post-flush-drop.md:
  # the -netlinkers A/B (NETLINKERS overrides the flag), the io_uring
  # netlinker (-ioUring), and stress-ng CPU contention on both vCPUs. Each is an app,
  # microvm-x86_64-s3parquet-stress-<name>, run with the stress runner.
  s3ParquetStressVariantArgs = {
    nl1.xtcp2Environment.NETLINKERS = "1";
    nl4.xtcp2Environment.NETLINKERS = "4";
    nl8.xtcp2Environment.NETLINKERS = "8";
    iouring.extraModules = ioUringModules;
    cpuload.cpuStress = {
      workers = 2;
      loadPct = 90;
    };
    cpuload-nl1 = {
      xtcp2Environment.NETLINKERS = "1";
      cpuStress = {
        workers = 2;
        loadPct = 90;
      };
    };
  };

  # Low-activity counterpart of s3parquet-stress: 1h poll + 2 sockets/container,
  # so parquet files flush on the staleness timer, not the byte cap. Same
  # tcpStressImage (the load containers), reuses mkS3ParquetStressRunner.
  mkOneS3ParquetLowfreq =
    arch:
    import ./mkVm.nix {
      inherit
        pkgs
        lib
        microvm
        nixpkgs
        arch
        xtcp2Package
        xtcp2AllPackage
        ipfeedCollectorPackage
        tcpStressImage
        ;
      sink = "s3parquet-lowfreq";
    };

  # Golden-record capture: one poll of the production binary over a fixed
  # container + named-netns workload. extraModules lets a gate recapture it
  # differently, e.g. FP-9 with services.xtcp2.capabilities changed.
  hasGolden = tcpStressImage != null && goldenXtcp2Package != null && goldenTool != null;
  mkOneS3ParquetGoldenWith =
    extraModules: arch:
    import ./mkVm.nix {
      inherit
        pkgs
        lib
        microvm
        nixpkgs
        arch
        xtcp2AllPackage
        ipfeedCollectorPackage
        tcpStressImage
        extraModules
        ernic
        ;
      xtcp2Package = goldenXtcp2Package;
      sink = "s3parquet-golden";
    };

  # tcp-families: the golden harness over sockets of each address family,
  # on the same production binary.
  mkOneS3ParquetFamilies =
    arch:
    import ./mkVm.nix {
      inherit
        pkgs
        lib
        microvm
        nixpkgs
        arch
        xtcp2AllPackage
        ipfeedCollectorPackage
        tcpStressImage
        ;
      xtcp2Package = goldenXtcp2Package;
      sink = "s3parquet-families";
    };

  # Deliberately misconfigured: drops CAP_SYS_ADMIN from xtcp2's
  # capability set so the startup capability check refuses to start
  # the daemon. Used to validate the fail-early diagnostic.
  mkOneCapCheckFail =
    arch:
    import ./mkVm.nix {
      inherit
        pkgs
        lib
        microvm
        nixpkgs
        arch
        xtcp2Package
        xtcp2AllPackage
        ipfeedCollectorPackage
        ;
      sink = "capcheck-fail";
    };

  # discovery-bench: root VM that runs the namespace-discovery A/B grid
  # (tools/discovery-bench -mode grid) against a real kernel, then powers off.
  mkOneDiscoveryBench = mkOneDiscoveryBenchOn null;

  # The same VM on another kernel; null keeps mkVm's linuxPackages_latest.
  # The grid reports the listns rows only where the kernel has listns.
  mkOneDiscoveryBenchOn =
    kernelPackages: arch:
    import ./mkVm.nix {
      inherit
        pkgs
        lib
        microvm
        nixpkgs
        arch
        xtcp2Package
        xtcp2AllPackage
        ipfeedCollectorPackage
        ;
      sink = "discovery-bench";
      extraModules = lib.optional (kernelPackages != null) {
        boot.kernelPackages = lib.mkForce kernelPackages;
      };
    };

  # socket-scale: root VM that runs xtcp2 against namespaces with 10^5
  # sockets, a SYN flood and a namespace flood, then powers off.
  mkOneSocketScale =
    arch:
    import ./mkVm.nix {
      inherit
        pkgs
        lib
        microvm
        nixpkgs
        arch
        xtcp2Package
        xtcp2AllPackage
        ipfeedCollectorPackage
        ;
      sink = "socket-scale";
    };

  # netlink-dump-capture: root VM that records RTM_GET* DUMP requests and their
  # replies into pcaps, with the `ip -d` / `ip -j` sidecars those fixtures are
  # checked against, then emits the lot over the serial console and powers off.
  # Unlike the retired nlmon-capture oneshot (V401) the sequence is not baked
  # in — the host drives it with
  # scripts/capture-netlink-dumps.exp. See mkVm.nix isNetlinkDumpCapture.
  mkOneNetlinkDumpCapture = mkOneNetlinkDumpCaptureOn null;

  # The same VM on another kernel from the pinned nixpkgs; null keeps mkVm's
  # linuxPackages_latest. Only the RDMA capture boots the others, so its
  # corpus spans kernels the way the sock_diag pcaps do.
  mkOneNetlinkDumpCaptureOn =
    kernelPackages: arch:
    import ./mkVm.nix {
      inherit
        pkgs
        lib
        microvm
        nixpkgs
        arch
        xtcp2Package
        xtcp2AllPackage
        ipfeedCollectorPackage
        ;
      sink = "netlink-dump-capture";
      extraModules = lib.optional (kernelPackages != null) {
        boot.kernelPackages = lib.mkForce kernelPackages;
      };
    };

  # tipc-patch-check: the netlink-dump-capture VM plus tipc-stock and
  # tipc-patched, for the unsent tipc drafts. See tipc-patch-check.nix.
  tipcPatchCheckLib = import ./tipc-patch-check.nix { inherit pkgs constants; };
  tipcPatchCheck = lib.genAttrs constants.supportedArchs (arch: {
    runner = tipcPatchCheckLib.mkRunner {
      inherit arch;
      vm = import ./mkVm.nix {
        inherit
          pkgs
          lib
          microvm
          nixpkgs
          arch
          xtcp2Package
          xtcp2AllPackage
          ipfeedCollectorPackage
          ;
        sink = "netlink-dump-capture";
        extraModules = [ { environment.systemPackages = [ tipcPatchCheckLib.tools ]; } ];
      };
    };
  });

  # mac-len-patch-check: the same VM plus the stock and the patched tc and ip,
  # for the unsent series 18 draft. See mac-len-patch-check.nix.
  macLenPatchCheckLib = import ./mac-len-patch-check.nix { inherit pkgs constants; };
  macLenPatchCheck = lib.genAttrs constants.supportedArchs (arch: {
    runner = macLenPatchCheckLib.mkRunner {
      inherit arch;
      vm = import ./mkVm.nix {
        inherit
          pkgs
          lib
          microvm
          nixpkgs
          arch
          xtcp2Package
          xtcp2AllPackage
          ipfeedCollectorPackage
          ;
        sink = "netlink-dump-capture";
        extraModules = [ { environment.systemPackages = [ macLenPatchCheckLib.tools ]; } ];
      };
    };
  });

  # fdb-help-patch-check: the same VM plus the stock and the patched bridge and ip,
  # for the unsent posting 32 draft. See fdb-help-patch-check.nix.
  fdbHelpPatchCheckLib = import ./fdb-help-patch-check.nix { inherit pkgs constants; };
  fdbHelpPatchCheck = lib.genAttrs constants.supportedArchs (arch: {
    runner = fdbHelpPatchCheckLib.mkRunner {
      inherit arch;
      vm = import ./mkVm.nix {
        inherit
          pkgs
          lib
          microvm
          nixpkgs
          arch
          xtcp2Package
          xtcp2AllPackage
          ipfeedCollectorPackage
          ;
        sink = "netlink-dump-capture";
        extraModules = [ { environment.systemPackages = [ fdbHelpPatchCheckLib.tools ]; } ];
      };
    };
  });

  # The kernel selftest netdevsim/devlink.sh, stock and with the draft of
  # kernel-postings/8-netdevsim-devlink-size, on stock and patched iproute2.
  devlinkSizePatchCheckLib = import ./devlink-size-patch-check.nix { inherit pkgs constants; };
  devlinkSizePatchCheck = lib.genAttrs constants.supportedArchs (arch: {
    runner = devlinkSizePatchCheckLib.mkRunner {
      inherit arch;
      vm = import ./mkVm.nix {
        inherit
          pkgs
          lib
          microvm
          nixpkgs
          arch
          xtcp2Package
          xtcp2AllPackage
          ipfeedCollectorPackage
          ;
        sink = "netlink-dump-capture";
        extraModules = [ { environment.systemPackages = [ devlinkSizePatchCheckLib.tools ]; } ];
      };
    };
  });

  # rdmaCaptureKernels are the kernels besides linuxPackages_latest the RDMA
  # corpus is captured on, by app suffix. Each writes
  # pkg/xtcpnl/testdata/<its uname>/rdma/.
  rdmaCaptureKernels = {
    "6_1" = pkgs.linuxPackages_6_1;
    "6_6" = pkgs.linuxPackages_6_6;
    "6_12" = pkgs.linuxPackages_6_12;
    "6_18" = pkgs.linuxPackages_6_18;
    "7_2" = pkgs.linuxPackages_testing;
  };

  # goip-parity: the same quiet root VM, driven to capture an ip/goip/ip triple
  # per command from the shared clean topology and then run `goip-parity
  # compare` on the result IN THE GUEST. Tier C of the parity harness; the host
  # driver is scripts/goip-parity.exp. See mkVm.nix isGoipParity for why this is
  # a third flavor rather than another capture set inside the one above.
  mkOneGoipParityWith =
    arch: extraModules:
    import ./mkVm.nix {
      inherit
        pkgs
        lib
        microvm
        nixpkgs
        arch
        extraModules
        xtcp2Package
        xtcp2AllPackage
        ipfeedCollectorPackage
        ;
      sink = "goip-parity";
    };
  mkOneGoipParity = arch: mkOneGoipParityWith arch [ ];

  # link-write-capture: the same quiet root VM plus the bonding module, driven
  # to build a bond with a real LACP partner across two namespaces and capture
  # its readback state in three negotiation states. Phase 0 of
  # docs/netlink/link-write-path.md; the driver is
  # scripts/capture-link-writes.exp. See mkVm.nix isLinkWriteCapture for why
  # this is its own flavor rather than a namespace in netlink-dump-capture.
  mkOneLinkWriteCapture =
    arch:
    import ./mkVm.nix {
      inherit
        pkgs
        lib
        microvm
        nixpkgs
        arch
        xtcp2Package
        xtcp2AllPackage
        ipfeedCollectorPackage
        ;
      sink = "link-write-capture";
    };

  # nlcap-workbench: the quiet root guest, kept up and driven over ssh by
  # xtcp2-nlcap-ws (./workbench). Not built from the repository's source, so
  # an edit to Go, docs or fixtures never rebuilds it. See mkVm.nix
  # isNlcapWorkbench.
  mkOneNlcapWorkbench =
    arch:
    import ./mkVm.nix {
      inherit
        pkgs
        lib
        microvm
        nixpkgs
        arch
        xtcp2Package
        xtcp2AllPackage
        ipfeedCollectorPackage
        ;
      sink = "nlcap-workbench";
    };

  # lacp-a / lacp-b: the two VMs of lacp-pair-capture, Tier 2 of
  # docs/netlink/link-write-path.md (phase 8). A is the link-write-capture
  # guest with two virtio-net LACP ports, driven by
  # scripts/capture-lacp-pair.exp; B is its static partner. See mkVm.nix
  # isLacpA for the dgram links between them.
  mkOneLacp =
    side: arch:
    import ./mkVm.nix {
      inherit
        pkgs
        lib
        microvm
        nixpkgs
        arch
        xtcp2Package
        xtcp2AllPackage
        ipfeedCollectorPackage
        ;
      sink = "lacp-${side}";
    };

  vms = lib.genAttrs constants.supportedArchs mkOne;

  vmsUdsSecurity = lib.genAttrs constants.supportedArchs mkOneUdsSecurity;

  vmsCoverage = lib.optionalAttrs (xtcp2CoverPackage != null) (
    lib.genAttrs constants.supportedArchs mkOneCoverage
  );

  vmsCoverageIoUring = lib.optionalAttrs (xtcp2CoverPackage != null) (
    lib.genAttrs constants.supportedArchs mkOneCoverageIoUring
  );

  vmsSoak = lib.genAttrs constants.supportedArchs mkOneSoak;

  vmsTcpStress = lib.optionalAttrs (tcpStressImage != null) (
    lib.genAttrs constants.supportedArchs mkOneTcpStress
  );

  vmsInterfaceNaming = lib.genAttrs constants.supportedArchs mkOneInterfaceNaming;

  vmsIpmetaBootstrap = lib.genAttrs constants.supportedArchs mkOneIpmetaBootstrap;

  vmsClickPipe = lib.genAttrs constants.supportedArchs mkOneClickPipe;

  vmsClickHttp = lib.genAttrs constants.supportedArchs mkOneClickHttp;

  vmsClickPipeRate = lib.genAttrs constants.supportedArchs mkOneClickPipeRate;

  vmsNatsPipeStress = lib.optionalAttrs (tcpStressImage != null) (
    lib.genAttrs constants.supportedArchs mkOneNatsPipeStress
  );

  vmsClickPipeStress = lib.optionalAttrs (tcpStressImage != null) (
    lib.genAttrs constants.supportedArchs mkOneClickPipeStress
  );

  vmsClickPipeParquet = lib.genAttrs constants.supportedArchs mkOneClickPipeParquet;

  vmsS3ParquetLong = lib.genAttrs constants.supportedArchs mkOneS3ParquetLong;

  vmsS3ParquetStress = lib.optionalAttrs (tcpStressImage != null) (
    lib.genAttrs constants.supportedArchs mkOneS3ParquetStress
  );

  # vmsS3ParquetStressVariants.<name>.<arch>
  vmsS3ParquetStressVariants = lib.optionalAttrs (tcpStressImage != null) (
    lib.mapAttrs (
      _name: variant: lib.genAttrs constants.supportedArchs (arch: mkOneS3ParquetStressWith arch variant)
    ) s3ParquetStressVariantArgs
  );

  vmsS3ParquetGolden = lib.optionalAttrs hasGolden (
    lib.genAttrs constants.supportedArchs (mkOneS3ParquetGoldenWith [ ])
  );
  vmsS3ParquetFamilies = lib.optionalAttrs hasGolden (
    lib.genAttrs constants.supportedArchs mkOneS3ParquetFamilies
  );

  vmsS3ParquetLowfreq = lib.optionalAttrs (tcpStressImage != null) (
    lib.genAttrs constants.supportedArchs mkOneS3ParquetLowfreq
  );

  vmsCapCheckFail = lib.genAttrs constants.supportedArchs mkOneCapCheckFail;

  vmsS3Parquet = lib.genAttrs constants.supportedArchs mkOneS3Parquet;
  # io_uring counterparts of three lifecycle flavors: s3parquet (the receiver
  # under the no-drop check) and the udp/unix sinks (the io_uring datagram and
  # stream destination sends).
  vmsS3ParquetIoUring = lib.genAttrs constants.supportedArchs (mkOneS3ParquetWith ioUringModules);
  vmsUdpSinkIoUring = lib.genAttrs constants.supportedArchs (
    mkOneSocketSinkWith ioUringModules "udp-sink"
  );
  vmsUnixSinkIoUring = lib.genAttrs constants.supportedArchs (
    mkOneSocketSinkWith ioUringModules "unix-sink"
  );

  vmsValkey = lib.genAttrs constants.supportedArchs mkOneValkey;

  vmsTcpSink = lib.genAttrs constants.supportedArchs mkOneTcpSink;
  vmsUdpSink = lib.genAttrs constants.supportedArchs mkOneUdpSink;
  vmsUnixSink = lib.genAttrs constants.supportedArchs mkOneUnixSink;
  vmsUnixgramSink = lib.genAttrs constants.supportedArchs mkOneUnixgramSink;

  vmsNats = lib.genAttrs constants.supportedArchs mkOneNats;

  vmsNsq = lib.genAttrs constants.supportedArchs mkOneNsq;

  vmsDiscoveryBench = lib.genAttrs constants.supportedArchs mkOneDiscoveryBench;

  vmsSocketScale = lib.genAttrs constants.supportedArchs mkOneSocketScale;

  vmsNetlinkDumpCapture = lib.genAttrs constants.supportedArchs mkOneNetlinkDumpCapture;

  vmsGoipParity = lib.genAttrs constants.supportedArchs mkOneGoipParity;

  # The parity guest with room for the runner's --preview: more vCPUs, and
  # memory for 10 copies at once. The gate's own VM keeps its size.
  vmsGoipParityWide = lib.genAttrs constants.supportedArchs (
    arch:
    mkOneGoipParityWith arch [
      {
        microvm = {
          vcpu = lib.mkForce 16;
          mem = lib.mkForce 12288;
        };
        environment.systemPackages = [ (import ./parity-replay.nix { inherit pkgs; }) ];
      }
    ]
  );

  vmsLinkWriteCapture = lib.genAttrs constants.supportedArchs mkOneLinkWriteCapture;

  vmsNlcapWorkbench = lib.genAttrs constants.supportedArchs mkOneNlcapWorkbench;

  # The workbench's host CLI, guest batch runner and hermetic check.
  nlcapWorkbench = lib.genAttrs constants.supportedArchs (
    arch:
    import ./workbench {
      inherit pkgs lib;
      vm = vmsNlcapWorkbench.${arch};
      netlinkCaptureHelper = import ./netlink-capture.nix { inherit pkgs; };
      cfg = constants.architectures.${arch};
    }
  );

  vmsLacpA = lib.genAttrs constants.supportedArchs (mkOneLacp "a");
  vmsLacpB = lib.genAttrs constants.supportedArchs (mkOneLacp "b");

  lifecycle = lib.genAttrs constants.supportedArchs (arch: {
    fullTest = microvmLib.mkLifecycleFullTest {
      inherit arch;
      vm = vms.${arch};
      # No flavor-specific tokens; baseSentinels already surfaces every
      # check the minimal self-test emits (Check 4+ breadcrumbs included).
    };
  });

  # The minimal lifecycle on each of discoveryKernels (suffix -kernel-6_18 and
  # so on), plus the newest of them with the /proc scan forced
  # (-kernel-7_3-proc). The NS checks are the same on every one; check 21
  # asserts the method each kernel calls for.
  lifecycleKernels = lib.genAttrs constants.supportedArchs (
    arch:
    lib.mapAttrs (name: kernelPackages: {
      fullTest = microvmLib.mkLifecycleFullTest {
        inherit arch;
        vm = mkOneOnKernel kernelPackages false arch;
        suffix = "-kernel-${name}";
      };
    }) discoveryKernels
    // {
      "7_3-proc" = {
        fullTest = microvmLib.mkLifecycleFullTest {
          inherit arch;
          vm = mkOneOnKernel discoveryKernels."7_3" true arch;
          suffix = "-kernel-7_3-proc";
        };
      };
    }
  );

  lifecycleUdsSecurity = lib.genAttrs constants.supportedArchs (arch: {
    fullTest = microvmLib.mkLifecycleFullTest {
      inherit arch;
      vm = vmsUdsSecurity.${arch};
      suffix = "-uds-security";
      extraSentinels = [ "UDS_SECURITY" ];
    };
  });

  # interface-naming lifecycle: boots the veth-topology VM and greps the IFNAME
  # and ASN verdicts (the flavor also runs the loopback ipfeed-collector → xtcp2
  # -enrichAsn chain, see mkVm.nix asnDbPath). Native (no docker), but the
  # self-test polls the jsonl for up to ~2 min per check while the locality
  # snapshot refreshes, the artifact lands and records accrue, so keep a
  # generous timeout.
  lifecycleInterfaceNaming = lib.genAttrs constants.supportedArchs (arch: {
    fullTest = microvmLib.mkLifecycleFullTest {
      inherit arch;
      vm = vmsInterfaceNaming.${arch};
      suffix = "-interface-naming";
      extraSentinels = [
        "IFNAME"
        "ASN"
        "LOCALITY_EVENTS"
        "EVENTS_EXPORT"
      ];
      # Checks 5f/5g each poll for up to 2 min (x waitScale). That fits inside
      # the default stall watchdog, and the old 600 s absolute cap is now below
      # the default backstop, so both overrides are dropped — the progress
      # watchdog is what guards this flavor.
    };
  });

  lifecycleIpmetaBootstrap = lib.genAttrs constants.supportedArchs (arch: {
    fullTest = microvmLib.mkLifecycleFullTest {
      inherit arch;
      vm = vmsIpmetaBootstrap.${arch};
      suffix = "-ipmeta-bootstrap";
      extraSentinels = [
        "IPMETA_BOOTSTRAP"
        "IPMETA_RECOVERY"
        "IPMETA_BAD_UPDATE"
      ];
    };
  });

  lifecycleValkey = lib.genAttrs constants.supportedArchs (arch: {
    fullTest = microvmLib.mkLifecycleFullTest {
      inherit arch;
      vm = vmsValkey.${arch};
      suffix = "-valkey";
      # Baseline sentinels plus the valkey consume-back verdict. Valkey boots
      # fast (native server, no docker), and the self-test waits up to ~60 s
      # for the subscriber to accumulate messages — comfortably inside the
      # default stall watchdog, so no per-flavor override is needed.
      extraSentinels = [ "VALKEY_CONSUME" ];
    };
  });

  # Lifecycle runner for a socket-sink flavor (tcp/udp/unix/unixgram). Baseline
  # sentinels plus the raw-socket verdict. Native (no docker), but the self-test
  # waits for records to stream over the socket + reach the sink.
  mkLifecycleSocketSink =
    vmsAttr: suffixName:
    lib.genAttrs constants.supportedArchs (arch: {
      fullTest = microvmLib.mkLifecycleFullTest {
        inherit arch;
        vm = vmsAttr.${arch};
        suffix = suffixName;
        extraSentinels = [ "RAW_SOCKET" ];
      };
    });
  lifecycleTcpSink = mkLifecycleSocketSink vmsTcpSink "-tcp-sink";
  lifecycleUdpSink = mkLifecycleSocketSink vmsUdpSink "-udp-sink";
  lifecycleUnixSink = mkLifecycleSocketSink vmsUnixSink "-unix-sink";
  lifecycleUnixgramSink = mkLifecycleSocketSink vmsUnixgramSink "-unixgram-sink";
  lifecycleUdpSinkIoUring = mkLifecycleSocketSink vmsUdpSinkIoUring "-udp-sink-iouring";
  lifecycleUnixSinkIoUring = mkLifecycleSocketSink vmsUnixSinkIoUring "-unix-sink-iouring";

  lifecycleNats = lib.genAttrs constants.supportedArchs (arch: {
    fullTest = microvmLib.mkLifecycleFullTest {
      inherit arch;
      vm = vmsNats.${arch};
      suffix = "-nats";
      extraSentinels = [ "NATS_CONSUME" ];
    };
  });

  lifecycleNsq = lib.genAttrs constants.supportedArchs (arch: {
    fullTest = microvmLib.mkLifecycleFullTest {
      inherit arch;
      vm = vmsNsq.${arch};
      suffix = "-nsq";
      extraSentinels = [ "NSQ_CONSUME" ];
    };
  });

  mkLifecycleS3Parquet =
    vmsAttr: suffixName:
    lib.genAttrs constants.supportedArchs (arch: {
      fullTest = microvmLib.mkLifecycleFullTest {
        inherit arch;
        vm = vmsAttr.${arch};
        suffix = suffixName;
        # The s3parquet-specific sentinels alongside the baseline set. The
        # worker accumulates rows for several poll cycles before triggering the
        # 1 MiB-threshold finalize, but it keeps emitting sentinels while it
        # does, so the default stall watchdog covers it.
        extraSentinels = [
          "S3PARQUET_FILES"
          "S3PARQUET_ROWS"
          "S3PARQUET_EVENTDATE"
          "S3PARQUET_OUTAGE"
          "S3PARQUET_SPILL"
        ];
      };
    });
  lifecycleS3Parquet = mkLifecycleS3Parquet vmsS3Parquet "-s3parquet";
  lifecycleS3ParquetIoUring = mkLifecycleS3Parquet vmsS3ParquetIoUring "-s3parquet-iouring";

  # Direct HTTP→ClickHouse lifecycle test: boots the clickhouse-http VM
  # (redpanda + clickhouse + xtcp2 inserting over HTTP) and greps the
  # self-test's CLICKHOUSE_HTTP verdict. Generous timeout: docker image pulls +
  # ClickHouse init + the first HTTP insert landing rows takes several minutes.
  lifecycleClickHttp = lib.genAttrs constants.supportedArchs (arch: {
    fullTest = microvmLib.mkLifecycleFullTest {
      inherit arch;
      vm = vmsClickHttp.${arch};
      suffix = "-clickhouse-http";
      extraSentinels = [ "CLICKHOUSE_HTTP" ];
      # docker image pulls + ClickHouse initdb are one long legitimately
      # silent stretch — no sentinels land for minutes at a time.
      stallSec = 900;
    };
  });

  # clickhouse-pipeline lifecycle test: boots the kafka→ClickHouse VM (redpanda +
  # clickhouse + dockerd + lldpd + xtcp2 with the metadata enrichers on) and
  # greps the pipeline + enrichment self-test verdicts. These sentinels are NOT
  # in baseSentinels, so they must be listed here to surface a FAIL:
  #   CLICKHOUSE_RECORDS/RECONCILE — rows flow end-to-end + reconcile with Prom.
  #   SCHEMA_VERSION               — rows route to the current epoch's _vN table,
  #                                  no other epoch or table, Merge union +
  #                                  daemon_version.
  #   ENRICH_NIC/CONTAINER/LLDP    — the enrichers (nic/container/lldp) land in
  #                                  ClickHouse (or degrade best-effort).
  #   ENRICH_BESTEFFORT_NEGATIVE   — missing enricher sockets are non-fatal.
  # Generous timeout: first-boot docker image pulls + ClickHouse init + the
  # kafka-engine consume lag + the enrichment queries' own retry windows.
  lifecycleClickPipe = lib.genAttrs constants.supportedArchs (arch: {
    fullTest = microvmLib.mkLifecycleFullTest {
      inherit arch;
      vm = vmsClickPipe.${arch};
      suffix = "-clickhouse-pipeline";
      # Discard the persistent /var/lib/docker disk (mkVm.nix microvm.volumes
      # for isAnyClickPipe) between lifecycle runs so ClickHouse re-runs its
      # initdb schema scripts against the current DDL — otherwise a disk left
      # over from an earlier boot pins the table to a stale schema and new
      # columns (e.g. the enrichment uplink_*/container_name fields) never
      # appear. Path mirrors mkVm.nix's clickhouse-pipeline docker image.
      resetDockerImg = "/tmp/xtcp2-microvm-clickhouse-pipeline-docker.img";
      extraSentinels = [
        "CLICKHOUSE_RECORDS"
        "CLICKHOUSE_RECONCILE"
        "SCHEMA_VERSION"
        "ENRICH_NIC"
        "ENRICH_CONTAINER"
        "ENRICH_LLDP"
        "ENRICH_BESTEFFORT_NEGATIVE"
        # idiag_ext request/response contract verified against the real kernel:
        # bit-set ⟺ ext-gated attribute present; default ext=254 yields no MEMINFO.
        "IDIAG_EXT_PROBE"
      ];
      # docker image pulls + ClickHouse initdb are one long legitimately
      # silent stretch — no sentinels land for minutes at a time.
      stallSec = 900;
    };
  });

  lifecycleCoverage = lib.optionalAttrs (xtcp2CoverPackage != null) (
    lib.genAttrs constants.supportedArchs (arch: {
      fullTest = microvmLib.mkLifecycleFullTest {
        inherit arch;
        vm = vmsCoverage.${arch};
        suffix = "-coverage";
        scrapeCoverage = true;
        # baseSentinels already surfaces NS_LIFECYCLE + NS_TRAFFIC (Checks
        # 8+9) and every other check, so no extraSentinels needed here.
      };
    })
  );

  lifecycleCoverageIoUring = lib.optionalAttrs (xtcp2CoverPackage != null) (
    lib.genAttrs constants.supportedArchs (arch: {
      fullTest = microvmLib.mkLifecycleFullTest {
        inherit arch;
        vm = vmsCoverageIoUring.${arch};
        suffix = "-coverage-iouring";
        scrapeCoverage = true;
      };
    })
  );

  soak = lib.genAttrs constants.supportedArchs (arch: {
    runner = microvmLib.mkSoakRunner {
      inherit arch;
      vm = vmsSoak.${arch};
    };
  });

  s3parquetLong = lib.genAttrs constants.supportedArchs (arch: {
    runner = microvmLib.mkS3ParquetRunner {
      inherit arch;
      vm = vmsS3ParquetLong.${arch};
    };
  });

  tcpStress = lib.optionalAttrs (tcpStressImage != null) (
    lib.genAttrs constants.supportedArchs (arch: {
      runner = microvmLib.mkTcpStressRunner {
        inherit arch;
        vm = vmsTcpStress.${arch};
      };
    })
  );

  discoveryBench = lib.genAttrs constants.supportedArchs (arch: {
    runner = microvmLib.mkDiscoveryBenchRunner {
      inherit arch;
      vm = vmsDiscoveryBench.${arch};
    };
    kernels = lib.mapAttrs (
      _: kernelPackages:
      microvmLib.mkDiscoveryBenchRunner {
        inherit arch;
        vm = mkOneDiscoveryBenchOn kernelPackages arch;
      }
    ) discoveryKernels;
  });

  socketScale = lib.genAttrs constants.supportedArchs (arch: {
    runner = microvmLib.mkSocketScaleRunner {
      inherit arch;
      vm = vmsSocketScale.${arch};
    };
  });

  # Golden-record runner: boots the s3parquet-golden VM, scrubs the one
  # object it emits and writes pkg/xtcp/testdata/golden/<guest kernel>/. A
  # runner, not a check — see mkGoldenCaptureRunner's comment.
  goldenCapture = lib.optionalAttrs hasGolden (
    lib.genAttrs constants.supportedArchs (arch: {
      runner = microvmLib.mkGoldenCaptureRunner {
        inherit arch goldenTool;
        ernicRunMany = lib.mapNullable (
          e:
          let
            g = import ./golden-ernic.nix { ernic = e; };
          in
          e.runMany {
            name = "golden";
            inherit (g) nics fabric;
          }
        ) ernic;
        ernicOracle = lib.mapNullable (e: {
          bin = "${e.oracle}/bin/ernic-oracle";
          inherit (import ./golden-ernic.nix { ernic = e; }) oracleArgs;
        }) ernic;
        vm = vmsS3ParquetGolden.${arch};
      };
    })
  );

  # tcp-families runner: boots the s3parquet-families VM and fails on any
  # address-family row the guest reports failed.
  tcpFamilies = lib.optionalAttrs hasGolden (
    lib.genAttrs constants.supportedArchs (arch: {
      runner = microvmLib.mkFamiliesRunner {
        inherit arch;
        vm = vmsS3ParquetFamilies.${arch};
      };
    })
  );

  # rtnetlink DUMP-capture runner: boots the netlink-dump-capture VM and then
  # drives it over the serial console with scripts/capture-netlink-dumps.exp,
  # rather than waiting on a baked-in oneshot. Same reasons as above for being
  # a runner and not a check, plus one more: the driver needs to write the
  # decoded fixtures into the working tree.
  netlinkDumpCapture = lib.genAttrs constants.supportedArchs (arch: {
    runner = microvmLib.mkNetlinkDumpCaptureRunner {
      inherit arch;
      vm = vmsNetlinkDumpCapture.${arch};
    };
  });

  # The committed `ip.save` files the goip-parity rows read, each named
  # <slug>.save: the bytes `ip` saved in the capture, not a second save taken
  # in the guest. The two address restore rows read theirs (addr-write-path.md
  # phase 9); the route showdump rows read route_save's (G2-T01), and the
  # rule restore row rule_save's (G3-T02).
  goipParitySaveBlobs =
    let
      dir = ../../pkg/xtcpnl/testdata/7_1_4/link-write/addr-save;
      rtnl = ../../pkg/xtcpnl/testdata/7_1_4/link-write/rtnl;
      monfile = ../../internal/goip/testdata/monitor;
    in
    pkgs.runCommand "xtcp2-goip-parity-save-blobs"
      {
        restoreFresh = dir + "/restore_fresh/ip.save";
        restoreExisting = dir + "/restore_existing/ip.save";
        routeSave = rtnl + "/route_save/ip.save";
        ruleSave = rtnl + "/rule_save/ip.save";
      }
      ''
        mkdir -p $out
        cp $restoreFresh $out/restore_fresh.save
        cp $restoreExisting $out/restore_existing.save
        cp $routeSave $out/route_save.save
        cp $ruleSave $out/rule_save.save
        # The EG2 monfile rows' own inputs and records, the same discipline
        # the restore rows' .save files ride: the blobs the rows replay, the
        # text refusal, and the committed goldens the comparator holds the
        # sides to — the ip sides the .ip730 record, the goip side the one
        # its knob names. The specs stay host-side: the .nl is the input,
        # the spec its reviewable source (T03 regenerates the one from the
        # other hermetically).
        mkdir -p $out/monfile
        cp ${monfile}/*.nl ${monfile}/*.txt $out/monfile/
        cp ${monfile}/*.ip730.out ${monfile}/*.ip720.out $out/monfile/
      '';

  # goip/ip parity runner (Tier C): boots the goip-parity VM, drives it with
  # scripts/goip-parity.exp, and reports the verdict the GUEST reached — the
  # comparison runs in there, so the captures never have to leave for the
  # answer to exist. A runner and not a check for the same reasons as the two
  # above, and additionally because it is the only tier that needs real
  # sockets.
  goipParity = lib.genAttrs constants.supportedArchs (arch: {
    runner = microvmLib.mkGoipParityRunner {
      inherit arch;
      vm = vmsGoipParity.${arch};
      saveBlobs = goipParitySaveBlobs;
      scopeTool = goipParityScope;
      timingTool = goipParityTiming;
    };
  });

  # The same runner over the wide VM, for --preview.
  goipParityWide = lib.genAttrs constants.supportedArchs (arch: {
    runner = microvmLib.mkGoipParityRunner {
      inherit arch;
      vm = vmsGoipParityWide.${arch};
      saveBlobs = goipParitySaveBlobs;
      scopeTool = goipParityScope;
      timingTool = goipParityTiming;
    };
  });

  # Bond / LACP readback capture runner (link-write-path.md phase 0): boots
  # the link-write-capture VM and drives it with scripts/capture-link-writes.exp.
  # A runner and not a check for netlinkDumpCapture's reasons: /dev/kvm, and
  # the point of the run is to write fixtures into the working tree.
  #
  # sections.<name> is the same runner with `--only <name>`, one section of
  # the corpus (scripts/link-write-sections.exp, whose ALL this list
  # mirrors: a name here that isn't there fails the run with NLCAP_ERR
  # before any capture). The full set takes hours on a loaded host; a
  # section is minutes.
  linkWriteCapture = lib.genAttrs constants.supportedArchs (
    arch:
    let
      runner = microvmLib.mkLinkWriteCaptureRunner {
        inherit arch;
        vm = vmsLinkWriteCapture.${arch};
      };
    in
    {
      inherit runner;
      sections = lib.genAttrs linkWriteSections (
        section:
        pkgs.writeShellApplication {
          name = "xtcp2-link-write-capture-${section}-${arch}";
          text = ''
            exec ${runner}/bin/xtcp2-link-write-capture-${arch} --only ${section} "$@"
          '';
        }
      );
    }
  );

  # The sections of capture-link-writes.exp, in run order.
  linkWriteSections = [
    "lacp"
    "addr"
    "write"
    "rtnl"
    "genl"
    "xfrm"
    "kinds"
    "brmpls"
  ];

  # RDMA nldev capture runner: the netlink-dump-capture VM driven by
  # scripts/capture-rdma.exp. A runner for netlinkDumpCapture's reasons.
  rdmaCapture = lib.genAttrs constants.supportedArchs (arch: {
    runner = microvmLib.mkRdmaCaptureRunner {
      inherit arch;
      vm = vmsNetlinkDumpCapture.${arch};
    };
    kernels = lib.mapAttrs (
      _: kernelPackages:
      microvmLib.mkRdmaCaptureRunner {
        inherit arch;
        vm = mkOneNetlinkDumpCaptureOn kernelPackages arch;
      }
    ) rdmaCaptureKernels;
  });

  # Tier 2 LACP capture runner (link-write-path.md phase 8): boots lacp-b and
  # then lacp-a on two point-to-point dgram links and drives A with
  # scripts/capture-lacp-pair.exp. A runner for linkWriteCapture's reasons,
  # and two VMs at once besides.
  lacpPairCapture = lib.genAttrs constants.supportedArchs (arch: {
    runner = microvmLib.mkLacpPairRunner {
      inherit arch;
      vmA = vmsLacpA.${arch};
      vmB = vmsLacpB.${arch};
    };
  });

  # Runtime-control rate test runner: boots the clickhouse-pipeline-rate VM,
  # waits for the in-VM monitor's XTCP2_RATE_DONE (or --timeout), and passes
  # only if the ingest rate responded to set-poll-frequency + poll-burst.
  # No tcpStressImage needed (the steady load is the default-ns tcp_server/
  # tcp_client pair, not the load containers).
  clickPipeRate = lib.genAttrs constants.supportedArchs (arch: {
    runner = microvmLib.mkClickPipeRateRunner {
      inherit arch;
      vm = vmsClickPipeRate.${arch};
    };
  });

  # Full end-to-end integration stress test: the dedicated
  # clickhouse-pipeline-stress VM (redpanda + clickhouse + the tcp-stress
  # socket-load containers + xtcp2), wrapped in a duration-bounded host
  # runner that asserts records keep reaching ClickHouse over time from the
  # load containers' namespaces. Gated on tcpStressImage (the load
  # containers need the OCI image). Leaves the interactive
  # `microvm-x86_64-clickhouse-pipeline` boot available unchanged.
  clickPipeStress = lib.optionalAttrs (tcpStressImage != null) (
    lib.genAttrs constants.supportedArchs (arch: {
      runner = microvmLib.mkClickPipeStressRunner {
        inherit arch;
        vm = vmsClickPipeStress.${arch};
      };
    })
  );

  # The same runner over the nats-pipeline-stress VM.
  natsPipeStress = lib.optionalAttrs (tcpStressImage != null) (
    lib.genAttrs constants.supportedArchs (arch: {
      runner = microvmLib.mkClickPipeStressRunner {
        inherit arch;
        vm = vmsNatsPipeStress.${arch};
        broker = "nats";
      };
    })
  );

  # Parquet→S3 upload stress soak: the s3parquet-stress VM (in-VM Garage +
  # xtcp2 writing parquet + the tcp-stress load containers), wrapped in a
  # duration-bounded host runner that asserts uploads keep advancing and the
  # Garage disk stays healthy. Gated on tcpStressImage like clickPipeStress.
  s3ParquetStress = lib.optionalAttrs (tcpStressImage != null) (
    lib.genAttrs constants.supportedArchs (arch: {
      runner = microvmLib.mkS3ParquetStressRunner {
        inherit arch;
        vm = vmsS3ParquetStress.${arch};
      };
    })
  );

  # s3ParquetStressVariants.<name>.<arch>.runner: the stress runner over each
  # investigation variant's VM.
  s3ParquetStressVariants = lib.mapAttrs (
    name: vmsByArch:
    lib.genAttrs constants.supportedArchs (arch: {
      runner = microvmLib.mkS3ParquetStressRunner {
        inherit arch;
        vm = vmsByArch.${arch};
        label = "s3parquet-stress-${name}";
      };
    })
  ) vmsS3ParquetStressVariants;

  # Parquet→S3 low-activity verification: the s3parquet-lowfreq VM (1h poll,
  # 2 sockets/container) wrapped in the SAME host runner as the stress flavor —
  # it asserts uploads still advance (driven by the staleness timer, since the
  # byte cap can't be reached with so few sockets).
  s3ParquetLowfreq = lib.optionalAttrs (tcpStressImage != null) (
    lib.genAttrs constants.supportedArchs (arch: {
      runner = microvmLib.mkS3ParquetStressRunner {
        inherit arch;
        vm = vmsS3ParquetLowfreq.${arch};
        # 2h default so a no-arg run reliably captures the ~hourly timer flush.
        defaultDurationSec = 7200;
      };
    })
  );

  # nix flake check compatible derivations: the lifecycle runner boots the VM
  # inside the build sandbox, which has /dev/kvm because the derivation
  # requires the kvm system feature (a builder without it declines the build
  # instead of failing it). The sandbox has its own network namespace, so the
  # console ports cannot collide with a VM on the host. $out keeps the
  # runner's summary, the console transcript and QEMU's log, escapes
  # stripped (stripEscapes.nix); a failure prints the summary and the
  # transcript's tail.
  lifecycleCheck =
    arch: suffix: fullTest:
    pkgs.runCommand "xtcp2-microvm-lifecycle-${arch}${suffix}"
      {
        nativeBuildInputs = [
          fullTest
          (import ./stripEscapes.nix { inherit pkgs; })
        ];
        requiredSystemFeatures = [ "kvm" ];
      }
      ''
        mkdir -p "$out"
        rc=0
        xtcp2-lifecycle-full-test-${arch}${suffix} < /dev/null > "$out/summary.raw" 2>&1 || rc=$?
        vm-strip-escapes "$out/summary.raw" > "$out/summary.txt"
        rm "$out/summary.raw"
        # The runner's transcript is mktemp -t xtcp2-vm-XXXX.log in $TMPDIR,
        # QEMU's output beside it as .log.qemu.
        for log in "$TMPDIR"/xtcp2-vm-*.log; do
          [ -e "$log" ] || continue
          vm-strip-escapes "$log" > "$out/serial.log"
          if [ -e "$log.qemu" ]; then
            vm-strip-escapes "$log.qemu" > "$out/qemu.log"
          fi
        done
        if [ "$rc" -ne 0 ]; then
          cat "$out/summary.txt"
          echo '--- the last 60 lines of serial.log ---'
          tail -n 60 "$out/serial.log" 2>/dev/null || true
          exit 1
        fi
      '';

  checks = lib.genAttrs constants.supportedArchs (
    arch: lifecycleCheck arch "" lifecycle.${arch}.fullTest
  );

  # The same check on the kernels either side of listns: 6.18, the last
  # without it (the /proc scan), and 7.3 with the /proc scan forced. The plain
  # check above already covers listns, on linuxPackages_latest.
  kernelChecks = lib.genAttrs constants.supportedArchs (
    arch:
    lib.genAttrs [
      "6_18"
      "7_3-proc"
    ] (name: lifecycleCheck arch "-kernel-${name}" lifecycleKernels.${arch}.${name}.fullTest)
  );

in
{
  clickPipeVerdictCheck = microvmLib.clickPipeVerdictCheck;
  inherit
    vms
    vmsUdsSecurity
    vmsCoverage
    vmsCoverageIoUring
    vmsSoak
    vmsTcpStress
    vmsClickPipe
    vmsClickHttp
    vmsClickPipeRate
    vmsClickPipeStress
    vmsNatsPipeStress
    vmsClickPipeParquet
    vmsS3Parquet
    vmsS3ParquetIoUring
    vmsUdpSinkIoUring
    vmsUnixSinkIoUring
    vmsValkey
    vmsTcpSink
    vmsUdpSink
    vmsUnixSink
    vmsUnixgramSink
    vmsNats
    vmsNsq
    vmsS3ParquetLong
    vmsS3ParquetStress
    vmsS3ParquetStressVariants
    vmsS3ParquetLowfreq
    vmsS3ParquetGolden
    vmsS3ParquetFamilies
    mkOneS3ParquetGoldenWith
    vmsCapCheckFail
    vmsDiscoveryBench
    vmsSocketScale
    vmsNetlinkDumpCapture
    vmsGoipParity
    vmsLinkWriteCapture
    vmsNlcapWorkbench
    nlcapWorkbench
    vmsLacpA
    vmsLacpB
    vmsIpmetaBootstrap
    s3parquetLong
    discoveryBench
    socketScale
    goldenCapture
    tcpFamilies
    netlinkDumpCapture
    goipParity
    goipParityWide
    linkWriteCapture
    rdmaCapture
    tipcPatchCheck
    macLenPatchCheck
    fdbHelpPatchCheck
    devlinkSizePatchCheck
    lacpPairCapture
    clickPipeRate
    clickPipeStress
    natsPipeStress
    s3ParquetStress
    s3ParquetStressVariants
    s3ParquetLowfreq
    lifecycle
    lifecycleKernels
    kernelChecks
    lifecycleUdsSecurity
    lifecycleClickHttp
    lifecycleClickPipe
    lifecycleS3Parquet
    lifecycleS3ParquetIoUring
    lifecycleUdpSinkIoUring
    lifecycleUnixSinkIoUring
    lifecycleValkey
    lifecycleTcpSink
    lifecycleUdpSink
    lifecycleUnixSink
    lifecycleUnixgramSink
    lifecycleNats
    lifecycleNsq
    lifecycleCoverage
    lifecycleCoverageIoUring
    lifecycleInterfaceNaming
    lifecycleIpmetaBootstrap
    vmsInterfaceNaming
    soak
    tcpStress
    checks
    ;
}
