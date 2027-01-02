# nix/microvms/mkVm.nix
#
# Parameterized NixOS-microvm definition for xtcp2 lifecycle testing.
#
# Mirrors xdp2's mkVm pattern but slimmed for v1:
#   - x86_64-linux only (KVM accelerated)
#   - imports modules/xtcp2-service.nix as the single systemd-unit source
#   - bundles the self-test as a oneshot service triggered after xtcp2
#   - shares /nix/store with the host via 9p
#
# Flavors selected by `sink`:
#   - "minimal" (default): xtcp2 alone, JSONL configFile (currently a no-op
#                          stub; the netlink-readout check tolerates a missing
#                          file). Cheap CI smoke.
#   - "s3parquet":         xtcp2 → Garage (S3) Parquet upload, all inside the VM.
#                          Reuses the garage-bucket-bootstrap module; the xtcp2
#                          daemon talks to Garage directly via the minio-go
#                          client. Self-test scrapes a single .parquet object
#                          and exits. Lifecycle smoke for CI.
#   - "s3parquet-long":    Same plumbing as "s3parquet" but no self-test
#                          oneshot. A monitor service emits a heartbeat
#                          sentinel each `S3PARQUET_REPORT_INTERVAL` seconds
#                          (default 3600). Pairs with mkS3ParquetRunner for
#                          multi-hour soak runs.
#   - "clickhouse-pipeline", "soak", "tcp-stress", "coverage[-iouring]".
#
{
  pkgs,
  lib,
  microvm,
  nixpkgs,
  arch,
  xtcp2Package,
  xtcp2AllPackage,
  # Standalone ipfeed-collector (no longer inside the xtcp2-all join).
  ipfeedCollectorPackage,
  ipmetaBootstrapTool ? null,
  sink ? "minimal",
  # Required when sink == "tcp-stress". The OCI image (streamLayeredImage
  # script) that the in-VM container spawn unit loads via `docker load`.
  tcpStressImage ? null,
  # Additional isolated validation modules; ordinary flavors remain unchanged.
  extraModules ? [ ],
  # Extra environment for the xtcp2 unit. xtcp2 lets NETLINKERS, DEBUG_LEVEL,
  # GOMAXPROCS and others override its flags, so a variant can change them
  # without touching a flavor's arg list. Empty leaves the VM unchanged.
  xtcp2Environment ? { },
  # The namespace-discovery method the self-test asserts xtcp2 selected
  # ("listns" or "proc"); "" asserts only that one is selected. Set by the
  # per-kernel lifecycle flavors (default.nix discoveryKernels).
  expectedNsDiscovery ? "",
  # stress-ng CPU contention alongside xtcp2: { workers; loadPct; } runs
  # `stress-ng --cpu <workers> --cpu-load <loadPct>` for the life of the VM.
  # null (the default) adds nothing.
  cpuStress ? null,
  # nix/ernic. When set, the golden flavor also carries the rocm-ernic ionic
  # NICs of golden-ernic.nix (docs/design-rocm-ernic-nics.md).
  ernic ? null,
}:

let
  constants = import ./constants.nix;
  cfg = constants.architectures.${arch};

  # Guest-side mechanism for the two driven netlink flavors: one helper the
  # host driver invokes a subcommand at a time over the serial console. Built
  # unconditionally (it is a cheap shell wrapper) but only put on the guest's
  # PATH by those flavors - see isNetlinkDriven in environment.systemPackages
  # below.
  #
  # The goip-parity guest's helper is built against parityIproute2, so every
  # `ip` it runs is the parity pin's.
  netlinkCaptureHelper = import ./netlink-capture.nix {
    pkgs = if isGoipParity then pkgs // { iproute2 = parityIproute2; } else pkgs;
  };
  # iproute2 7.4.0, the parity pin (nix/upstream-pins.json): the goip-parity
  # guest's `ip`, `bridge` and `ss`, at hiPrio in environment.systemPackages
  # below so it wins system-path over nixpkgs' 7.2.0. Only that guest gets
  # it; overriding pkgs.iproute2 would rebuild everything that depends on it.
  parityIproute2 = import ../iproute2-7-4-0.nix { inherit pkgs; };
  # The BPF lwt object (nix/nlcap-lwt-bpf), which the goip-parity guest
  # links at /run/nlcap-ws/lwt_bpf.o, the workbench's path, so its bpf encap
  # rows read as the lwtenc corpus's (NX9-T01 of
  # docs/netlink/goip-parity-next.md).
  nlcapLwtBpf = import ../nlcap-lwt-bpf { inherit pkgs; };
  # The go-native RDMA capture script; the RDMA capture driver
  # (scripts/capture-rdma.exp) runs it in the netlink-driven guests.
  rdmaNativeCapture = import ../tests/rdma-native-capture.nix { inherit pkgs; };
  xtcp2Exec = import ../lib/xtcp2-exec-start.nix { inherit pkgs lib; };

  isCoverage = sink == "coverage" || sink == "coverage-iouring";
  isCoverageIoUring = sink == "coverage-iouring";
  isSoak = sink == "soak";
  # tcp-sink = a lightweight lifecycle flavor that proves the raw `tcp`
  # destination end-to-end: xtcp2 streams jsonl records over TCP to an in-VM
  # ncat receiver (dual-stack), and the self-test validates the received
  # records + the destTCP send counter. No docker, no broker.
  # socket-sink flavors: <scheme>-sink proves the raw tcp/udp/unix/unixgram
  # destination end-to-end. xtcp2 streams jsonl records over the dest to a
  # dual-stack ncat receiver, which writes everything to socketSinkFile for the
  # RAW_SOCKET self-test check to validate. No docker, no broker.
  socketSinkScheme =
    if sink == "tcp-sink" then
      "tcp"
    else if sink == "udp-sink" then
      "udp"
    else if sink == "unix-sink" then
      "unix"
    else if sink == "unixgram-sink" then
      "unixgram"
    else
      "";
  isSocketSink = socketSinkScheme != "";
  socketSinkPort = 13001; # inet dests (tcp/udp)
  socketSinkPath = "/run/xtcp2-sink.sock"; # unix dests
  socketSinkFile = "/tmp/xtcp2-socket-sink.out";
  # -dest value per scheme. `localhost` (dual-stack) for inet dests.
  socketSinkDest =
    if socketSinkScheme == "tcp" then
      "tcp:localhost:${toString socketSinkPort}"
    else if socketSinkScheme == "udp" then
      "udp:localhost:${toString socketSinkPort}"
    else
      "${socketSinkScheme}:${socketSinkPath}"; # unix:/path or unixgram:/path
  # ncat receiver invocation per scheme (its stdout is redirected to
  # socketSinkFile by the service). inet dests listen dual-stack on ::
  # (bindv6only=0 also accepts IPv4-mapped); unix dests bind the socket path.
  socketSinkReceiverCmd =
    if socketSinkScheme == "tcp" then
      "${pkgs.nmap}/bin/ncat --listen --keep-open :: ${toString socketSinkPort}"
    else if socketSinkScheme == "udp" then
      "${pkgs.nmap}/bin/ncat --udp --listen --keep-open :: ${toString socketSinkPort}"
    else if socketSinkScheme == "unix" then
      "${pkgs.nmap}/bin/ncat --unixsock --listen --keep-open ${socketSinkPath}"
    else
      # unixgram: ncat can't LISTEN on a unix DATAGRAM socket (`--unixsock
      # --udp --listen` fails with "connect: Invalid argument"), so use socat's
      # UNIX-RECV, which binds a unix datagram socket and streams received
      # datagrams to stdout (-u = unidirectional recv→stdout).
      "${pkgs.socat}/bin/socat -u UNIX-RECV:${socketSinkPath} -";
  # Receiver service body. writeShellApplication (not writeShellScript) so the
  # body is shellcheck'd at build time — that check is the only shell linting
  # in this repo. One derivation per scheme, so four separate lint runs.
  socketSinkScript = pkgs.writeShellApplication {
    name = "xtcp2-socket-sink";
    runtimeInputs = [ pkgs.coreutils ]; # rm
    text = ''
      # A stale unix socket path would make ncat fail to bind on restart.
      # rm -f already exits 0 for a missing path; `|| true` additionally keeps
      # a permission error from aborting under errexit, which is not worth
      # failing the unit for when ncat's own bind is the real gate.
      rm -f ${socketSinkPath} 2>/dev/null || true
      exec ${socketSinkReceiverCmd} > ${socketSinkFile}
    '';
  };
  # Send-side Writes counter (function, variable) per scheme. udp is labelled
  # under the legacy Inetdiager/udpWrites; the rest are destXxx/Writes.
  socketSinkMetricFn =
    if socketSinkScheme == "udp" then
      "Inetdiager"
    else if socketSinkScheme == "tcp" then
      "destTCP"
    else if socketSinkScheme == "unix" then
      "destUnix"
    else
      "destUnixGram";
  socketSinkMetricVar = if socketSinkScheme == "udp" then "udpWrites" else "Writes";
  # minimal = the lifecycle correctness gate. Unlike soak (which shares the
  # basic `-dest null` args), minimal writes jsonl to a file so the self-test
  # can validate the daemon's serialized output content (OUTPUT_CONTENT check).
  isMinimal = sink == "minimal";
  isTcpStress = sink == "tcp-stress";
  # uds-security exercises both operator-facing listener transports through
  # the real packaged clients, with bearer auth enabled on both sockets: the
  # default metrics socket plus the documented gRPC socket.
  isUdsSecurity = sink == "uds-security";
  udsRuntimeDir = "/run/xtcp2";
  udsGrpcSocket = "${udsRuntimeDir}/grpc.sock";
  udsPromSocket = "${udsRuntimeDir}/metrics.sock";
  udsAuthToken = vmListenerToken;
  # Every guest listener checks this token, which each scrape and client
  # call sends. It is test data, not a deployment secret.
  vmListenerToken = "xtcp2-vm-integration-test-token";
  vmListenerTokenFile = "/etc/xtcp2/listener-token";
  vmAuthHeader = ''-H "Authorization: Bearer $(cat ${vmListenerTokenFile})"'';
  vmGrpcTcp =
    port: "-network tcp -target 127.0.0.1 -port ${port} -auth-token-file ${vmListenerTokenFile}";
  # The TCP listeners the VM checks scrape and dial. TCP needs a credential,
  # so both check the test token; the gRPC listener serves every method
  # under it (grpc-admin alone carries no read/admin split).
  mkTcpListenerArgs = promPort: grpcPort: [
    "-listener=name=prometheus,serves=health+metrics+metrics-detail,address=:${toString promPort},network=tcp,tokenFile=${vmListenerTokenFile}"
    "-listener=name=grpc,serves=grpc-admin,address=:${toString grpcPort},network=tcp,tokenFile=${vmListenerTokenFile}"
  ];
  # interface-naming = a docker-free host-ns flavor that proves xtcp2 names
  # interfaces correctly end-to-end. It builds two veth pairs (a peer netns holds
  # the far ends), runs the tcp_client/tcp_server generators bound to specific
  # interfaces, and enables -enrichLocality so the self-test can assert the bound
  # (idiag_if) and route-egress interface names on the daemon's jsonl records.
  # It reuses the tcp-stress socket generators but NOT docker: docker containers
  # get their own netns and cannot see host veth/dummy interfaces, so the
  # SO_BINDTODEVICE + custom-egress topology the user asked for must live in the
  # host ns where xtcp2 also reads it.
  isInterfaceNaming = sink == "interface-naming";
  isIpmetaBootstrap = sink == "ipmeta-bootstrap";
  # clickhouse-pipeline = tcp-stress + redpanda + clickhouse + kafka
  # destination. Same docker setup but two extra containers + xtcp2
  # configured with -dest kafka:localhost:19092 so the records flow
  # through the same pipeline as the production compose.
  isClickPipe = sink == "clickhouse-pipeline";
  # clickhouse-http = the same redpanda+clickhouse stack, but xtcp2 inserts
  # DIRECTLY into ClickHouse over its HTTP interface (localhost:18123),
  # bypassing Kafka entirely — the non-Kafka ingestion path, which had no e2e
  # coverage. redpanda stays up (idle) so the kafka-engine table is happy.
  isClickHttp = sink == "clickhouse-http";
  # clickhouse-pipeline + s3parquet mixed: existing redpanda + clickhouse
  # stack PLUS in-VM Garage (S3) + a second xtcp2 instance writing parquet.
  # ClickHouse can query the parquet files via the s3() table function /
  # an S3-engine table — same VM that runs the kafka path, validating
  # the "operator wants both pipelines on one host" deployment shape.
  isClickPipeParquet = sink == "clickhouse-pipeline-parquet";
  # clickhouse-pipeline-stress = the full end-to-end integration stress
  # test: the clickhouse-pipeline stack (redpanda + clickhouse + kafka +
  # xtcp2) PLUS the tcp-stress load containers (20 × 250 sockets). Unlike
  # the plain clickhouse-pipeline flavor (which only sees the redpanda/
  # clickhouse infra netns), this drives real socket load through the
  # discovery path and validates those records reach ClickHouse.
  isClickPipeStress = sink == "clickhouse-pipeline-stress";
  # nats-pipeline-stress = the same load and ClickHouse tables, but through NATS
  # JetStream, plus a 60 s broker outage every hour.
  isNatsPipeStress = sink == "nats-pipeline-stress";
  # s3parquet = Garage + xtcp2 writing Parquet directly to S3 (lifecycle).
  isS3Parquet = sink == "s3parquet";
  # s3parquet-long = same destination, no self-test, monitor service emits
  # hourly file-count sentinels. Long-soak runner consumes them.
  isS3ParquetLong = sink == "s3parquet-long";
  # capcheck-fail = a deliberately-misconfigured s3parquet-long VM that
  # drops CAP_SYS_ADMIN from the service. xtcp2's startup capability
  # check should refuse to start; the lifecycle test verifies the
  # expected error appears on the serial console.
  isCapCheckFail = sink == "capcheck-fail";
  # s3parquet-stress = the parquet→S3 upload analog of clickhouse-pipeline-stress:
  # xtcp2 writes Parquet to an in-VM Garage under the SAME tcp-stress load
  # (20 × 250 sockets), bounded to ~1h of retained objects (periodic rclone delete),
  # with the disk guard + RSS/thread leak check + a repeatable soak runner.
  isS3ParquetStress = sink == "s3parquet-stress";
  # s3parquet-lowfreq = the LOW-activity counterpart of s3parquet-stress: same
  # parquet→Garage sink and container load, but xtcp2 polls once an HOUR
  # (-frequency 1h) with only 2 sockets/container. The 63 MiB byte cap is never
  # reached, so parquet files finalize purely on the staleness TIMER
  # (max(1h,30m)=1h) — this flavor verifies the bucket still fills under low
  # poll frequency + low socket count. Lighter than stress (no dedicated disks,
  # no retention).
  isS3ParquetLowfreq = sink == "s3parquet-lowfreq";
  # s3parquet-golden = one poll of the production s3parquet-enrich binary over
  # a fixed workload (3 containers, a named netns, the host), uploaded as one
  # Parquet object and emitted on the console; `nix run
  # .#capture-golden-records` scrubs it into pkg/xtcp/testdata/golden/. FP-9
  # recaptures it with services.xtcp2.capabilities changed via extraModules.
  isS3ParquetGolden = sink == "s3parquet-golden";
  # s3parquet-families = the golden harness (second poll, unix metrics,
  # Parquet read back with duckdb) over sockets of each address family
  # (tcp4, tcp6, dual-stack containers and a tcp6 named netns), checking
  # rows per family against ss -4 / ss -6: `nix run
  # .#microvm-x86_64-tcp-families`.
  isS3ParquetFamilies = sink == "s3parquet-families";
  # Flavors built on the golden harness.
  isGoldenHarness = isS3ParquetGolden || isS3ParquetFamilies;
  # clickhouse-pipeline-rate = the runtime-control behavioral test: the
  # clickhouse-pipeline stack (redpanda + clickhouse + kafka + xtcp2) PLUS a
  # steady 100-connection tcp_server/tcp_client load (a stable rate
  # denominator). A dedicated in-VM monitor drives xtcp2ctl through a
  # baseline→fast→revert poll-frequency schedule plus a poll-burst, and asserts
  # the RATE of rows arriving in xtcp.xtcp_flat_records responds and returns —
  # end-to-end proof the operator-control CLI changes live daemon behavior.
  isClickPipeRate = sink == "clickhouse-pipeline-rate";
  # discovery-bench = a root VM that runs the namespace-discovery A/B grid
  # (tools/discovery-bench -mode grid) against a real kernel, then powers off.
  # No downstream/dockerd — it only needs ip netns + many cheap processes.
  isDiscoveryBench = sink == "discovery-bench";
  # socket-scale = a root VM that drives xtcp2's socket-count gate, dump caps
  # and per-owner namespace quota with real kernel load: namespaces holding
  # 10^5 sockets (tools/sockfill), a SYN flood, and a namespace flood. The run
  # script starts and stops xtcp2 itself, so services.xtcp2 is off.
  isSocketScale = sink == "socket-scale";
  # RETIRED (V401): the nlmon-capture oneshot is gone. It was a root VM
  # whose only job was to record REAL rtnetlink NOTIFICATIONS (link up/down,
  # addr add/del, route add/del, neigh add/del) into a pcap, base64 it out
  # over the serial console, and power off. Its product is committed and stays
  # — pkg/xtcpnl/testdata/7_1_4/netlink_route_events*.pcap, the base event
  # corpus — but the flavor itself predates every driven-machinery fix
  # (WARMUP sleeps, no bind wait, no immediate mode, no ring buffer, no stop
  # sentinel, no drop-count readback, no floors), so re-running it regenerates
  # nothing the corpus compares against. The event shapes are the goip-parity
  # VM's `ev*` rows now; the decision and the reason are recorded in
  # docs/netlink/goip-parity-events.md (EG2-T02).
  #
  # Why it was a VM and not the host script (nix/capture-netlink-fixtures.nix):
  # `nlmon` mirrors EVERY netlink datagram in its namespace, so on a real
  # workstation the capture is buried in NetworkManager / nl80211 / systemd
  # chatter — the host script's `ether[14:2]==0` filter exists solely to survive
  # that. A guest we control is quiet, so the events we trigger are the events
  # we capture. It also needs no sudo.
  #
  # It captured EVENTS. Its sibling below captures DUMPS. They used
  # to be split guest-vs-host, which is no longer true - see
  # isNetlinkDumpCapture and docs/netlink/collection.md.
  #
  # netlink-dump-capture = a root VM whose only job is to record RTM_GET*
  # DUMP requests and their replies into pcaps, with the `ip -d` / `ip -j`
  # sidecars that are those fixtures' source of truth, then base64 the lot out
  # over the serial console and power off.
  #
  # Why this replaced the host script (nix/capture-netlink-fixtures.nix) as
  # the fixture source, rather than sitting alongside it:
  #
  #   - The reply side used to be a property of whoever ran the script. The
  #     committed netlink_route_getaddr.pcap carries SIX distinct portids and
  #     24 stray multicast notifications, because a workstation has other
  #     things running; the latter would fail the parity comparator's own
  #     capture-hygiene rule. In here the interface set is the one the driver
  #     built.
  #   - Feature coverage stopped depending on the host having the feature. An
  #     ECMP route, an RFC 5549 IPv4-via-IPv6 route and a route carrying
  #     RTA_METRICS all exist because the driver created them, so
  #     RTA_MULTIPATH / RTA_VIA / RTA_METRICS get REAL captured positives
  #     instead of hand-written bytes.
  #   - The iproute2 pin became enforced instead of coincidental. The `ip`
  #     doing the asking is `pkgs.iproute2` from this flake's lock, so the
  #     ip_version sidecar and nix/upstream-pins.json's iproute2 entry cannot
  #     disagree. On the host they agreed only because the operator happened
  #     to run the same nixpkgs.
  #   - No sudo.
  #
  # Unlike the retired nlmon-capture oneshot (V401), the sequence is NOT
  # baked in as a systemd service: the host drives it over the console with expect, so the capture set can be
  # changed without rebuilding the VM. See nix/microvms/netlink-capture.nix
  # (mechanism) and scripts/capture-netlink-dumps.exp (policy).
  isNetlinkDumpCapture = sink == "netlink-dump-capture";
  # goip-parity = the same quiet root VM again, driven to capture an
  # ip/goip/ip triple per command and then run `goip-parity compare` on the
  # result IN THE GUEST. Tier C of the parity harness.
  #
  # Why a third flavor rather than another capture set in the one above: the
  # two answer different questions and must not share a run. The dump capture
  # produces FIXTURES, and it is allowed to fail a capture and still be worth
  # committing what it got. This produces a VERDICT, where a missing capture
  # has to make the command report MISSING rather than quietly shrink the set
  # being compared. Folding them together would mean one exit status standing
  # for both, and the two have opposite defaults.
  #
  # It shares everything that should be shared: the same guest helper
  # (nix/microvms/netlink-capture.nix), the same namespace topology
  # (scripts/netlink-topology.exp), the same expect library. What differs is
  # policy, which lives in scripts/goip-parity.exp.
  #
  # `ip monitor` is deliberately NOT started here, unlike the retired
  # nlmon-capture oneshot (V401): for
  # dumps it multiplies deliveries, and a multicast notification inside a
  # read-only capture window is a capture-hygiene FAILURE by the comparator's
  # design - so a monitor would fail the run it was meant to observe.
  isGoipParity = sink == "goip-parity";
  # link-write-capture = the same quiet root VM, driven to build a bond in one
  # namespace with a real LACP partner in another (two veth pairs between
  # them) and capture its readback state as the negotiation reaches each of
  # three states. Phase 0 of docs/netlink/link-write-path.md; the driver is
  # scripts/capture-link-writes.exp.
  #
  # A fourth flavor rather than a fourth namespace in netlink-dump-capture
  # for one reason: it needs the bonding module, and a module is
  # kernel-wide. Loading it in the dump flavor's guest would be a change to
  # that guest that its fixtures did not ask for - the trap the tunnel
  # modules already set once (see boot.kernelModules below).
  isLinkWriteCapture = sink == "link-write-capture";
  # lacp-a / lacp-b = the two VMs of lacp-pair-capture, Tier 2 of
  # docs/netlink/link-write-path.md: the same bond as link-write-capture, but
  # over two virtio-net NICs per VM joined by point-to-point dgram links,
  # with the partner bond in a second kernel. A is driven over serial by
  # scripts/capture-lacp-pair.exp. B is a static partner: lacp-partner-bond
  # below builds its bond at boot and nothing drives it.
  #
  # The links are qemu `-netdev dgram` unix-socket pairs rather than any
  # interface type microvm.nix offers, because a bridge between the two VMs
  # would never forward a LACPDU (BR_GROUPFWD_LACP is in
  # BR_GROUPFWD_RESTRICTED, net/bridge/br_private.h), and microvm.nix's
  # types are user/tap/macvtap/bridge. See lacpNicArgs.
  isLacpA = sink == "lacp-a";
  isLacpB = sink == "lacp-b";
  isLacpPair = isLacpA || isLacpB;
  # nlcap-workbench = the quiet root guest kept up and driven over ssh, for
  # capturing generated rows of iproute2 commands in seconds instead of a
  # rebuild and a cold boot per change (docs/netlink/coverage-status.md,
  # "Workbench and generated rows"; the host side is
  # nix/microvms/workbench/xtcp2-nlcap-ws.nix).
  #
  # Two things make it cheap to keep up, and both are load-bearing:
  #
  #   - It does NOT get xtcp2AllPackage. Every other guest does, and that
  #     package is built from the whole repository, so any edit to a test, a
  #     doc or a fixture rebuilds ~35 Go derivations and changes the VM's
  #     closure. This guest's closure depends only on nixpkgs and this file.
  #
  #   - The capture helper and the batch runner are NOT in its closure
  #     either. The guest mounts the host's /nix/store over 9p (`shares`
  #     below), so the host CLI builds them and runs them by store path. A
  #     change to either is a host build of one small derivation, picked up
  #     by the next ssh call, with no reboot.
  #
  # Its ssh key is ephemeral and never enters the store: the host CLI writes
  # a fresh public key to ./authorized_keys in the directory it starts qemu
  # from, qemu hands it over as a fw_cfg blob, and nlcap-ws-authorized-keys
  # below installs it before sshd starts.
  isNlcapWorkbench = sink == "nlcap-workbench";
  # The flavors that load the bonding module (see boot.kernelModules).
  needsBonding = isLinkWriteCapture || isGoipParity || isLacpPair;
  # The driven/quiet netlink flavors, which share a guest shape: no xtcp2
  # daemon, no self-test, nlmon + the link-type modules, and the exfil tools.
  # Named once so a new predicate cannot be added to some of the places that
  # need it and not the others - which is how a flavor ends up with a chatty
  # guest and a capture full of somebody else's traffic. lacp-b is in it for
  # the guest shape alone: it captures nothing, but a daemon on the partner
  # would be one more thing that is not the switch it stands in for.
  isNetlinkQuiet =
    isNetlinkDumpCapture || isGoipParity || isLinkWriteCapture || isLacpPair || isNlcapWorkbench;
  # The ones that are driven over the serial console by an expect script —
  # every netlink flavor since the nlmon-capture oneshot retired (V401); its
  # baked-in sequence is why the contrast used to need naming. These are the
  # ones that need `xtcp2-nlcap` on the guest PATH.
  isNetlinkDriven = isNetlinkDumpCapture || isGoipParity || isLinkWriteCapture || isLacpA;

  # The VM's identity: hostname (which also names microvm.nix's QMP socket,
  # <hostname>.sock in the runner's working directory) and the two console
  # ports. Every flavor but the lacp pair uses the architecture's own.
  vmId =
    if isLacpA then
      {
        inherit (cfg) serialPort virtioPort;
        inherit (cfg.lacpA) hostname;
      }
    else if isLacpB then
      cfg.lacpB
    else if isNlcapWorkbench then
      {
        inherit (cfg.nlcapWs) hostname serialPort virtioPort;
      }
    else
      {
        inherit (cfg) hostname serialPort virtioPort;
      };

  # The two LACP ports of this VM, one per dgram link. Link N joins A's laN
  # to B's lbN: each end binds its own unix socket and sends to the other's,
  # so the pair is a wire with exactly two ends, with no tap, no host bridge
  # and no root. The socket paths are relative, and the runner starts both
  # qemus in one temporary directory.
  #
  # The MACs are the ones the Tier 1 veth ends have
  # (scripts/link-write-topology.exp), so PERM_HWADDR and PARTNER_MAC read
  # the same in both tiers and a test can say so. The PCI slots are pinned
  # so the two ports enumerate, and so take their ifindexes, in a fixed
  # order. The netdev ids are what the driver's QMP set_link names.
  lacpPorts =
    let
      mk = side: peer: n: {
        name = "l${side}${toString n}";
        mac = "02:00:00:00:0${side}:0${toString n}";
        netdev = "lacp${toString n}";
        local = "link${toString n}-${side}.sock";
        remote = "link${toString n}-${peer}.sock";
        slot = "0x${toString (n + 15)}";
      };
    in
    if isLacpA then
      map (mk "a" "b") [
        1
        2
      ]
    else if isLacpB then
      map (mk "b" "a") [
        1
        2
      ]
    else
      [ ];

  # speed and duplex are not decoration. virtio-net reports SPEED_UNKNOWN /
  # DUPLEX_UNKNOWN unless the device config says otherwise
  # (drivers/net/virtio_net.c), and 802.3ad disables LACP on a port that is
  # not full duplex (__get_duplex, drivers/net/bonding/bond_3ad.c), so
  # without duplex=full the two bonds never aggregate.
  lacpNicArgs = lib.concatMap (p: [
    "-netdev"
    "dgram,id=${p.netdev},local.type=unix,local.path=${p.local},remote.type=unix,remote.path=${p.remote}"
    "-device"
    "virtio-net-pci,netdev=${p.netdev},mac=${p.mac},addr=${p.slot},speed=10000,duplex=full,romfile="
  ]) lacpPorts;
  # valkey = a native in-VM Valkey (Redis-protocol) server + a pre-subscribed
  # consumer; xtcp2 PUBLISHes each record to the pub/sub channel and the
  # self-test proves records flow through end-to-end. No docker, no persistence;
  # a lightweight lifecycle flavor (falls through to the default mem budget).
  isValkey = sink == "valkey";
  # nats = a native in-VM NATS server + a pre-subscribed consumer; xtcp2
  # PUBLISHes each record to a NATS subject and the self-test proves records
  # flow through end-to-end. Same shape as the valkey flavor.
  isNats = sink == "nats";
  # nsq = a native in-VM nsqd + an nsq_tail consumer; xtcp2 PUBLISHes each record
  # to an nsq topic and the self-test proves records are consumed (via nsqd's
  # per-channel finish_count in /stats). Same shape as valkey/nats.
  isNsq = sink == "nsq";
  # Convenience predicate — most plumbing (garage module, port forwards,
  # mem budget, daemon args base) is shared.
  isAnyS3Parquet =
    isS3Parquet
    || isS3ParquetLong
    || isCapCheckFail
    || isClickPipeParquet
    || isS3ParquetStress
    || isS3ParquetLowfreq
    || isGoldenHarness;
  # All flavors that bring up the redpanda + clickhouse docker stack.
  isAnyClickPipe =
    isClickPipe
    || isClickPipeParquet
    || isClickPipeStress
    || isNatsPipeStress
    || isClickPipeRate
    || isClickHttp;
  # Flavors that spawn the tcp-stress socket-load containers.
  isAnyTcpStressLoad =
    isTcpStress || isClickPipeStress || isNatsPipeStress || isS3ParquetStress || isS3ParquetLowfreq;
  # Anything that needs dockerd inside the VM (the tcp-stress load containers
  # need it too, so the s3parquet stress/lowfreq flavors pull docker in even
  # though their sink is Garage).
  needsDocker =
    isTcpStress || isAnyClickPipe || isS3ParquetStress || isS3ParquetLowfreq || isGoldenHarness;
  effectiveMem =
    if isClickPipeParquet then
      # Mixed flavor needs more — clickhouse + redpanda + 2× xtcp2 +
      # Garage + Pyroscope all in one VM.
      cfg.memClickPipeParquet
    else if isClickPipeStress || isNatsPipeStress then
      # Pipeline stack + the tcp-stress load containers in one VM.
      cfg.memClickPipeStress
    else if isS3ParquetStress then
      # Garage + xtcp2 (parquet) + the tcp-stress load containers, no CH/Redpanda.
      cfg.memS3ParquetStress
    else if isAnyClickPipe then
      cfg.memClickPipe
    else if isAnyS3Parquet then
      cfg.memClickPipe
    else if isTcpStress then
      cfg.memTcpStress
    else if isSoak then
      # nsTest's churn working set (~320 MiB) OOM-loops at the 1024 MiB
      # baseline; give the soak its own larger budget.
      cfg.memSoak
    else if isDiscoveryBench then
      # The grid sweep spawns up to a few thousand processes per cell.
      cfg.memDiscoveryBench
    else if isSocketScale then
      # ~2 KiB of kernel memory per TCP socket, 500k sockets at once.
      cfg.memSocketScale
    else
      cfg.mem;

  coverDir = "/var/lib/xtcp2cov";

  selfTest = import ./self-test.nix {
    inherit pkgs lib;
    inherit (cfg) promPort grpcPort;
    coverageEnabled = isCoverage;
    inherit coverDir;
    # The kafka-oriented rows+errors check (Check 11) runs on the kafka
    # flavors; the http-direct flavor runs its own CLICKHOUSE_HTTP check.
    runClickhouseCheck = isAnyClickPipe && !isClickHttp;
    runClickhouseHttpCheck = isClickHttp;
    runClickhouseParquetCheck = isClickPipeParquet;
    # Enrichment end-to-end checks (ENRICH_NIC / ENRICH_CONTAINER / ENRICH_LLDP
    # / ENRICH_BESTEFFORT_NEGATIVE) run on the plain clickhouse-pipeline flavor,
    # whose xtcp2 carries -enrichContainer/-enrichNic/-enrichLldp and which has
    # dockerd + lldpd + the kafka→ClickHouse path the checks query against.
    runEnrichCheck = isClickPipe;
    # idiag_ext request/response contract probe against the real kernel. Gated to
    # the plain clickhouse-pipeline flavor (same as the enrich checks) so it runs
    # in the routinely-exercised lifecycle-clickhouse-pipeline test.
    runNlProbeCheck = isClickPipe;
    clickhousePassword = clickPipeChPassword;
    runS3ParquetCheck = isS3Parquet;
    runValkeyCheck = isValkey;
    valkeyChannel = valkeyTopic;
    runNatsCheck = isNats;
    natsSubject = natsTopic;
    runNsqCheck = isNsq;
    nsqTopic = nsqTopicName;
    nsqChannel = nsqChannelName;
    # minimal flavor only: validate the daemon's jsonl file-dest output.
    runFileOutputCheck = isMinimal;
    inherit fileOutputPath;
    inherit expectedNsDiscovery;
    runUdsSecurityCheck = isUdsSecurity;
    inherit udsGrpcSocket udsPromSocket udsAuthToken;
    listenerTokenFile = vmListenerTokenFile;
    # interface-naming flavor only: assert the bound + egress interface names.
    runInterfaceNamingCheck = isInterfaceNaming;
    ifnameBound = ifnBoundIf;
    ifnameEgress = ifnEgrIf;
    # interface-naming flavor only: assert the ASN enrichment on the 8.8.8.8:53
    # record produced by the xtcp2-asn-dialer unit, and the loadAsn/prefixes
    # gauge against the fixture's prefix count.
    runAsnCheck = isInterfaceNaming;
    # interface-naming flavor only: an address added after start must classify
    # LOCALITY_SELF through the -localityEvents listener.
    runLocalityEventsCheck = isInterfaceNaming;
    localityEventsIf = ifnEgrIf;
    # interface-naming flavor only (EXD-T03): the daemon runs -eventsEnable
    # beside -localityEvents, and the EVENTS_EXPORT check drives a link
    # add/up/addr/del sequence in the daemon's own namespace and reads the
    # export back from -eventsDest.
    runEventsExportCheck = isInterfaceNaming;
    inherit
      eventsExportPath
      asnDbPath
      asnCachePath
      asnDialTarget
      asnDialPort
      asnExpectedAsn
      asnExpectedOwner
      asnExpectedPrefixes
      ;
    runIpmetaBootstrapCheck = isIpmetaBootstrap;
    runNsInspectCheck = !isIpmetaBootstrap;
    # ipmetaDbPath is NOT inherited into self-test.nix: that runner has no such
    # argument any more, because it never read one. The let binding below is
    # still live — xtcp2's own argv passes it as -asnDbPath, and the
    # ipfeed-collector invocations write to it.
    inherit
      ipmetaCachePath
      ipmetaBadMarker
      ipmetaDialTarget
      ipmetaDialPort
      ipmetaBootstrapExpectedAsn
      ipmetaBootstrapExpectedOwner
      ipmetaLiveExpectedAsn
      ipmetaLiveExpectedOwner
      ipmetaExpectedPrefixes
      ;
    # tcp-sink flavor only: validate records received over the raw TCP dest.
    runRawSocketCheck = isSocketSink;
    inherit
      socketSinkScheme
      socketSinkFile
      socketSinkMetricFn
      socketSinkMetricVar
      ;
  };

  # Default monitor cadence for the s3parquet-long flavor. 60 s is fast
  # enough for short smoke runs to see file growth, and the host-side
  # runner aggregates the per-minute sentinels into hourly summaries for
  # long-running tests. Override via the systemd env at boot if you want
  # genuine hourly cadence (e.g. for a 12 h soak that doesn't need
  # per-minute resolution).
  s3ParquetReportIntervalDefault = 60;

  # tcp_server/tcp_client tunables for the soak flavor. They share the
  # same port base (cmd/tcp_server/tcp_server.go startPort = 4000), so
  # `tcpServerCount` listeners → 4000..4000+N-1, and `tcpClientCount`
  # clients dial those same ports. Setting client < server is fine
  # (extra listeners stay idle); setting client > server means the
  # excess clients fail to dial.
  soakTcpServerCount = 100;
  soakTcpClientCount = 100;
  soakTcpClientSleep = "5s";
  soakTcpPads = 2048;
  soakTcpConnect = "127.0.0.1";

  # Phase C tcp-stress tunables. N containers each running TCP_MODE=both
  # (server + client) with M sockets, so the total visible-to-xtcp2
  # socket count is roughly numContainers * socketsPerContainer * 2
  # (server + accepted-conn pair per port). Each container gets its
  # own netns courtesy of docker's bridge network, exercising xtcp2's
  # /proc/<pid>/ns/net scan discovery (Method B) under real socket load.
  # Keep numContainers modest so the per-VM resource budget stays sane.
  tcpStressNumContainers = 20;
  # 250/container × 20 containers × 2 (server + accepted-conn) ≈ 10k sockets
  # visible to xtcp2 — a 2.5× bump from the original 100 for the 24h
  # clickhouse-pipeline stress run. Stays within the clickhouse-pipeline
  # memory budget (see clickPipeClickhouseMemory / memClickPipe).
  # The s3parquet-lowfreq flavor drops to 2/container (~40 sockets across the
  # 20 netns) so the parquet byte cap is never reached and the staleness TIMER
  # is the sole flush driver — the whole point of that flavor.
  tcpStressSocketsPerContainer = if isS3ParquetLowfreq then 2 else 250;
  tcpStressClientSleep = "5s";
  tcpStressPads = 1024;

  # interface-naming flavor topology. Two veth pairs whose far ends live in a
  # dedicated peer netns so each connected /24 has exactly one owning device in
  # the host ns (no route ambiguity). The host ns runs the clients; the peer ns
  # runs the echo servers. Interface names must be <=15 chars.
  #   ifn-bound (10.88.1.1/24) <-> ifn-boundp (10.88.1.2/24, peer ns)
  #   ifn-egr   (10.88.2.1/24) <-> ifn-egrp   (10.88.2.2/24, peer ns)
  # A dummy + bridge are added purely for naming variety (not asserted).
  ifnPeerNs = "ifnpeer";
  ifnBoundIf = "ifn-bound";
  ifnBoundPeer = "ifn-boundp";
  ifnBoundHostIp = "10.88.1.1";
  ifnBoundPeerIp = "10.88.1.2";
  ifnEgrIf = "ifn-egr";
  ifnEgrPeer = "ifn-egrp";
  ifnEgrHostIp = "10.88.2.1";
  ifnEgrPeerIp = "10.88.2.2";
  ifnSocketCount = 24;
  ifnServerCount = 64;

  # ASN enrichment (interface-naming flavor). Proves the whole ASN chain end to
  # end without touching the internet for the *feed*: a synthetic goog.json in
  # the real gstatic format (Google's public-DNS ranges only) is served over
  # loopback, ipfeed-collector runs its real fetch → parse → asnmap → Parquet
  # pipeline against it, and xtcp2 (-enrichAsn) loads the artifact. A dialer
  # holds a TCP connection to ${asnDialTarget}:${toString asnDialPort} so the
  # daemon emits a LOCALITY_REMOTE record whose destination matches 8.8.8.0/24
  # → AS15169 / network_owner "google" (the ASN self-test check asserts that).
  # The collector is deliberately ordered AFTER xtcp2 so the artifact arrives
  # late and the daemon's retry-on-tick path (not just the startup load) is
  # what installs it.
  asnFeedPort = 8099;
  asnFeedStartDelay = "5s";
  asnDir = "/run/xtcp2-asn";
  asnDbPath = "${asnDir}/asn.parquet";
  asnCachePath = "${asnDir}/current.lookup.parquet.zst";
  asnDialTarget = "8.8.8.8";
  asnDialPort = 53;
  asnExpectedAsn = "15169";
  asnExpectedOwner = "google";
  asnFeedPrefixes = [
    { ipv4Prefix = "8.8.4.0/24"; }
    { ipv4Prefix = "8.8.8.0/24"; }
    { ipv6Prefix = "2001:4860:4860::/48"; }
  ];
  # The daemon's loadAsn/prefixes gauge must equal the fixture's prefix count
  # (derived, so adding a prefix above cannot silently desynchronise the check).
  asnExpectedPrefixes = toString (builtins.length asnFeedPrefixes);
  asnFeedFixture = pkgs.writeTextDir "goog.json" (
    builtins.toJSON {
      syncToken = "1700000000000";
      creationTime = "2026-01-01T00:00:00.000000";
      prefixes = asnFeedPrefixes;
    }
  );
  # Same shape as cmd/ipfeed-collector/sources/gcp-goog.yaml with the URL
  # pointed at the in-VM fixture server.
  asnSourcesDir = pkgs.writeTextDir "gcp-goog.yaml" ''
    name: gcp-goog
    provider: gcp
    url: http://127.0.0.1:${toString asnFeedPort}/goog.json
    parser: gcp_ipranges
    source_type: provider_feed
    confidence: authoritative
    defaults:
      network_owner: google
      service_operator: google
    enabled: true
  '';
  asnCollectorTwice = pkgs.writeShellApplication {
    name = "xtcp2-asn-collector-twice";
    runtimeInputs = [ ipfeedCollectorPackage ];
    text = ''
      set -eu
      ipfeed-collector -sources-dir ${asnSourcesDir} -out-file ${asnDbPath} -no-upload -max-attempts 20 -backoff-base 500ms -backoff-cap 5s -v
      sleep 7
      ipfeed-collector -sources-dir ${asnSourcesDir} -out-file ${asnDbPath} -no-upload -max-attempts 20 -backoff-base 500ms -backoff-cap 5s -v
    '';
  };

  ipmetaDir = "/run/xtcp2-ipmeta";
  ipmetaDbPath = "${ipmetaDir}/asn.parquet";
  ipmetaCachePath = "${ipmetaDir}/current.lookup.parquet.zst";
  ipmetaBadMarker = "${ipmetaDir}/bad-written";
  ipmetaBootstrapPath = "/share/xtcp2/ipmeta/bootstrap.lookup.parquet.zst";
  ipmetaDialTarget = "203.0.113.42";
  ipmetaDialPort = 53;
  ipmetaFeedPort = 8100;
  ipmetaFeedStartDelay = "10s";
  ipmetaBootstrapExpectedAsn = "64500";
  ipmetaBootstrapExpectedOwner = "fixture-net";
  ipmetaLiveExpectedAsn = "15169";
  ipmetaLiveExpectedOwner = "google";
  ipmetaExpectedPrefixes = "1";
  ipmetaBootstrapArtifact =
    if ipmetaBootstrapTool == null then
      throw "mkVm.nix: ipmeta-bootstrap sink requires ipmetaBootstrapTool"
    else
      import ../ipmeta-bootstrap {
        inherit pkgs lib;
        inherit ipmetaBootstrapTool;
        lockFile = ../testdata/ipmeta-bootstrap/ipmeta-bootstrap-lock.json;
      };
  ipmetaFeedFixture = pkgs.runCommand "xtcp2-ipmeta-feed-fixtures" { } ''
    mkdir -p "$out"
    cat > "$out/live.json" <<'EOF'
    ${builtins.toJSON {
      syncToken = "1800000000000";
      creationTime = "2026-01-01T00:00:00.000000";
      prefixes = [
        { ipv4Prefix = "203.0.113.0/24"; }
      ];
    }}
    EOF
    cat > "$out/empty.json" <<'EOF'
    ${builtins.toJSON {
      syncToken = "1800000000001";
      creationTime = "2026-01-01T00:00:01.000000";
      prefixes = [ ];
    }}
    EOF
  '';
  ipmetaGoodSourcesDir = pkgs.writeTextDir "gcp-goog.yaml" ''
    name: gcp-goog-ipmeta-good
    provider: gcp
    url: http://127.0.0.1:${toString ipmetaFeedPort}/live.json
    parser: gcp_ipranges
    source_type: provider_feed
    confidence: authoritative
    defaults:
      network_owner: google
      service_operator: google
    enabled: true
  '';
  ipmetaEmptySourcesDir = pkgs.writeTextDir "gcp-goog-empty.yaml" ''
    name: gcp-goog-ipmeta-empty
    provider: gcp
    url: http://127.0.0.1:${toString ipmetaFeedPort}/empty.json
    parser: gcp_ipranges
    source_type: provider_feed
    confidence: authoritative
    defaults:
      network_owner: google
      service_operator: google
    enabled: true
  '';
  ipmetaCollectorScenario = pkgs.writeShellApplication {
    name = "xtcp2-ipmeta-collector-scenario";
    runtimeInputs = [
      ipfeedCollectorPackage
      pkgs.coreutils
    ];
    text = ''
      set -eu
      mkdir -p ${ipmetaDir}
      ipfeed-collector -sources-dir ${ipmetaGoodSourcesDir} -out-file ${ipmetaDbPath} -no-upload -max-attempts 20 -backoff-base 500ms -backoff-cap 5s -v
      sleep 7
      ipfeed-collector -sources-dir ${ipmetaGoodSourcesDir} -out-file ${ipmetaDbPath} -no-upload -max-attempts 20 -backoff-base 500ms -backoff-cap 5s -v
      sleep 7
      ipfeed-collector -sources-dir ${ipmetaEmptySourcesDir} -out-file ${ipmetaDbPath} -no-upload -max-attempts 3 -backoff-base 500ms -backoff-cap 2s -v || true
      touch ${ipmetaBadMarker}
    '';
  };

  # Builds the host-ns + peer-ns veth topology. Idempotent-ish: it tears down a
  # previous run's netns/links first so a service restart re-converges cleanly.
  ifnameNetSetupScript = pkgs.writeShellApplication {
    name = "xtcp2-ifname-netsetup";
    runtimeInputs = with pkgs; [
      iproute2
      coreutils
    ];
    text = ''
      # Best-effort teardown of any prior run (ignore missing).
      ip netns del ${ifnPeerNs} 2>/dev/null || true
      ip link del ${ifnBoundIf} 2>/dev/null || true
      ip link del ${ifnEgrIf} 2>/dev/null || true
      ip link del ifn-dummy 2>/dev/null || true
      ip link del ifn-br 2>/dev/null || true

      ip netns add ${ifnPeerNs}
      ip -n ${ifnPeerNs} link set lo up

      # veth pairs; move the far ends into the peer netns.
      ip link add ${ifnBoundIf} type veth peer name ${ifnBoundPeer}
      ip link add ${ifnEgrIf} type veth peer name ${ifnEgrPeer}
      ip link set ${ifnBoundPeer} netns ${ifnPeerNs}
      ip link set ${ifnEgrPeer} netns ${ifnPeerNs}

      # Host ns near ends + on-link /24 routes (auto-added by ip addr add).
      ip addr add ${ifnBoundHostIp}/24 dev ${ifnBoundIf}
      ip addr add ${ifnEgrHostIp}/24 dev ${ifnEgrIf}
      ip link set ${ifnBoundIf} up
      ip link set ${ifnEgrIf} up

      # Peer ns far ends.
      ip -n ${ifnPeerNs} addr add ${ifnBoundPeerIp}/24 dev ${ifnBoundPeer}
      ip -n ${ifnPeerNs} addr add ${ifnEgrPeerIp}/24 dev ${ifnEgrPeer}
      ip -n ${ifnPeerNs} link set ${ifnBoundPeer} up
      ip -n ${ifnPeerNs} link set ${ifnEgrPeer} up

      # Extra host-ns interfaces for naming variety (dummy + bridge). Not asserted
      # by the self-test but exercise the RTM_GETLINK ifindex->name resolution.
      ip link add ifn-dummy type dummy
      ip addr add 10.88.9.1/24 dev ifn-dummy
      ip link set ifn-dummy up
      ip link add ifn-br type bridge
      ip addr add 10.88.8.1/24 dev ifn-br
      ip link set ifn-br up

      echo "xtcp2-ifname-netsetup: topology ready"
      ip -br addr show
    '';
  };

  # Phase E clickhouse-pipeline tunables. Image tags are deliberately
  # exposed here so a future tag bump doesn't require touching the
  # ExecStart strings deep in the systemd unit defs.
  # ClickHouse 25.x disables network access for the `default` user
  # when no password is configured (returns code 194 REQUIRED_PASSWORD).
  # Set a known password so host-side queries via the forwarded :18123
  # work without further setup. Override at deploy time if you don't
  # want a hardcoded local-dev password.
  clickPipeChPassword = "xtcp";
  # ClickHouse container memory cap. Default 3500m for the plain
  # clickpipe flavor (12h-validated). The mixed flavor adds Garage +
  # a second xtcp2 + nsTest churn and needs more — see constants.nix
  # `memClickPipeParquet` for the OOM history. Bumped 12000m → 14000m
  # after the 4h soak showed CH parked at ~10.45 GiB MemoryTracking
  # against the internal cap derived from the container limit (88 %
  # of 12000m = 10.55 GiB) and the kafka_engine's per-batch 131 MiB
  # decode buffer allocation getting rejected ~2 %/min. 14000m raises
  # the internal cap to ~12.3 GiB; VM at 16 GiB leaves ~2 GiB headroom
  # for the rest of the stack.
  clickPipeClickhouseMemory = if isClickPipeParquet then "14000m" else "3500m";

  clickPipeRedpandaImage = "docker.redpanda.com/redpandadata/redpanda:v25.1.7";
  # ClickHouse uses MAJOR.MINOR.PATCH.SUBPATCH versioning; the precise
  # numeric tag for an LTS line at any given point is hard to predict, so
  # we use a floating "<major>.<minor>-alpine" tag which Docker Hub
  # repoints at the latest patch. Pin to a precise tag for reproducibility
  # once you've validated which patch works.
  #
  # Kafka-engine consumer-stall history under heavy ingest:
  #   * 25.3  → stalls at ~19-21k rows (max.poll.interval.ms rebalance loop)
  #   * 25.8  → ~3x better (~60k) but the consumer still silently detaches
  #   * 26.7  → trying the latest stable to see if the detach is fixed
  # PINNED, not floating: the 26.7-alpine tag repointed under us between
  # lifecycle runs (26.7.0 -> 26.7.38.18) and the newer base's BusyBox rm
  # rejects `rm --recursive` (only -r/-R), killing initdb at 010 before any
  # table exists - the clickhouse-pipeline gate would have caught it on the
  # next boot. 26.7.38.18 is the exact image the EXC-T01 container probe
  # validated the events DDL against (V407): same column set, same
  # ProtobufList mapping. Re-pin deliberately after validating a newer one.
  # NATS needs 26.12: 26.7 never reads again after a NATS restart, and drops
  # multi-row messages when nats_handle_error_mode is 'stream'.
  clickPipeClickhouseImage =
    if isNatsPipeStress then
      "clickhouse/clickhouse-server:26.12.13.5-alpine"
    else
      "clickhouse/clickhouse-server:26.7.38.18-alpine";
  natsPipeImage = "nats:2.12.15-alpine";
  clickPipeKafkaTopic = "xtcp";
  # Bind the SQL initdb scripts from the repo into a nix-store path that
  # the clickhouse container can mount read-only. Anchored to the build/
  # tree the existing docker-compose uses, so the same SQL drives both.
  # The full directory is needed — script 020 creates the xtcp database
  # which scripts 035/040/050 depend on. Skipping it produces
  # `Database xtcp does not exist (UNKNOWN_DATABASE)` and code 81 exit.
  # ClickHouse's kafka_engine table is declared with
  # kafka_schema = 'xtcp_flat_record.proto:XtcpFlatRecord' — clickhouse
  # looks for that file under /var/lib/clickhouse/format_schemas/. Mirror
  # the production Dockerfile by mounting a tiny derivation containing
  # just the .proto in there.
  clickPipeProtoSchemas = pkgs.runCommand "xtcp2-clickhouse-format-schemas" { } ''
    mkdir -p $out
    cp ${../../proto/xtcp_flat_record/v1/xtcp_flat_record.proto} \
       $out/xtcp_flat_record.proto
    chmod -R a+rX $out
  '';

  # Replaces the Kafka engine clause: the columns come from the Kafka SQL.
  natsPipeEngineSql = pkgs.writeText "xtcp2-nats-engine.sql" ''
    ENGINE = NATS
    SETTINGS
      nats_url = 'nats:4222',
      nats_stream = '${natsPipeStream}',
      nats_consumer_name = '${natsPipeConsumer}',
      nats_subjects = '${clickPipeKafkaTopic}',
      nats_schema = 'xtcp_flat_record.proto:XtcpFlatRecord',
      nats_format = 'ProtobufList',
      nats_num_consumers = 1,
      nats_handle_error_mode = 'stream',
      nats_max_block_size = 1024,
      nats_flush_interval_ms = 2000;
  '';
  natsPipeStream = "XTCP";
  natsPipeConsumer = "clickhouse";
  natsPipeMaxAgeSec = 600;
  natsPipeMaxGiB = 4;

  clickPipeInitdb = pkgs.runCommand "xtcp2-clickhouse-initdb" { } ''
    mkdir -p $out
    # Copy 005..050 plus the sql/ subdir. The README script
    # `000_clickhouse_runs_all_dot_sh_and_dot_sql_files` is just a
    # comment artifact, but copying everything is simpler than picking.
    cp -r ${../../build/containers/clickhouse/initdb.d}/005_start.sh $out/
    cp -r ${../../build/containers/clickhouse/initdb.d}/010_clear_tracking_files.sh $out/
    cp -r ${../../build/containers/clickhouse/initdb.d}/020_drop_database_xtcp.sh $out/
    cp -r ${../../build/containers/clickhouse/initdb.d}/035_recreate_xtcp_xtcp_flat_records.sql.sh $out/
    cp -r ${../../build/containers/clickhouse/initdb.d}/040_recreate_xtcp_xtcp_flat_records_kafka.sql.sh $out/
    cp -r ${../../build/containers/clickhouse/initdb.d}/050_recreate_xtcp_xtcp_flat_records_mv.sql.sh $out/
    cp -r ${../../build/containers/clickhouse/initdb.d}/055_recreate_xtcp_xtcp_flat_records_errors_mv.sql.sh $out/
    cp -r ${../../build/containers/clickhouse/initdb.d}/sql $out/sql
    ${lib.optionalString isNatsPipeStress ''
      # NATS has no topic, partition or offset, and _error is NULL (not "") when
      # a message parsed.
      chmod -R u+w $out/sql
      kafka=$out/sql/xtcp_xtcp_flat_records_kafka.sql
      sed -i '/^ENGINE = Kafka$/,$d' "$kafka"
      cat ${natsPipeEngineSql} >> "$kafka"
      sed -i "s/length(_error) == 0/ifNull(_error, ''') = '''/" \
        $out/sql/xtcp_xtcp_flat_records_mv.sql
      sed -i -E \
        -e "s/^( *)_topic( +AS topic,)/\1_subject\2/" \
        -e "s/^( *)_(partition|offset)( +AS )/\10\3/" \
        -e "s/^( *)_(error|raw_message)( +AS )/\1ifNull(_\2, ''')\3/" \
        -e "s/length\(_error\) > 0/ifNull(_error, ''') != '''/" \
        $out/sql/xtcp_xtcp_flat_records_errors_mv.sql
      # Fail the build if an edit to the Kafka SQL made one of these miss.
      [ "$(grep -c 'ifNull(_error' $out/sql/xtcp_xtcp_flat_records_mv.sql)" -eq 3 ]
      [ "$(grep -c 'ifNull(_' $out/sql/xtcp_xtcp_flat_records_errors_mv.sql)" -eq 3 ]
      if grep -E '^ *_(topic|partition|offset) |^ENGINE = Kafka|length\(_error\)' \
        "$kafka" $out/sql/xtcp_xtcp_flat_records_mv.sql \
        $out/sql/xtcp_xtcp_flat_records_errors_mv.sql; then
        echo "Kafka SQL left in the NATS flavor" >&2
        exit 1
      fi
    ''}
    # The init scripts write tracking files into out/; pre-create it
    # so they don't fail on the first run. Same as the compose flow.
    mkdir -p $out/out
    chmod -R a+rX $out
  '';

  # config.d overrides mounted into /etc/clickhouse-server/config.d/.
  # Disables the chatty internal observability tables (latency_log,
  # metric_log, etc.) whose background merges trip the per-server
  # max-memory cap under heavy ingest. See the XML for details.
  clickPipeConfigD = pkgs.runCommand "xtcp2-clickhouse-config-d" { } ''
    mkdir -p $out
    cp ${../../build/containers/clickhouse/config.d/disable_chatty_logs.xml} \
       $out/disable_chatty_logs.xml
    cp ${../../build/containers/clickhouse/config.d/limit_memory.xml} \
       $out/limit_memory.xml
    cp ${../../build/containers/clickhouse/config.d/kafka_client_tuning.xml} \
       $out/kafka_client_tuning.xml
    cp ${../../build/containers/clickhouse/config.d/listen.xml} \
       $out/listen.xml
    chmod -R a+rX $out
  '';

  # users.d override: allow the `default` user to connect from any source
  # network. The image restricts it to localhost-inside-container, which blocks
  # the clickhouse-http flavor's host-side xtcp2 (host → docker -p proxy → the
  # container sees the docker gateway IP). Auth is still enforced by
  # CLICKHOUSE_PASSWORD. Mounted read-WRITE (the entrypoint writes the password
  # file default-user.xml into users.d; a read-only mount makes it exit).
  clickPipeUsersD = pkgs.runCommand "xtcp2-clickhouse-users-d" { } ''
    mkdir -p $out
    cp ${../../build/containers/clickhouse/users.d/allow-host.xml} \
       $out/allow-host.xml
    chmod -R a+rX $out
  '';

  # nsTest churn parameters tuned for soak runs. Production nsTest defaults
  # are 1000 initial namespaces + 100ms sleep — which inside a microvm
  # creates an explosive boot-time spike (1000 × `ip netns add` back-to-back
  # before any churn). Soak runs benefit from a smaller initial fill and a
  # bit more breathing room between iterations so the daemon's /proc-scan
  # discovery + reconcile + nsAdd path runs continuously without ever being
  # completely idle. Sized empirically — increase if you want harsher loading.
  # Soak workload sizing. The mixed clickpipe-parquet flavor runs
  # TWO xtcp2 instances tracking the same namespaces independently
  # (kafka path + parquet path), so each in-flight ns handler costs
  # ~2× the OS threads vs a single-xtcp2 flavor. Cut both knobs
  # roughly in half to keep each instance well under its 2000-thread
  # cap with headroom for the inevitable cleanup lag from the
  # persistent-connection model.
  soakInitialNs = if isClickPipeParquet then 100 else 200;
  soakChurnSleep = if isClickPipeParquet then "250ms" else "100ms";
  # Per-ns persistent loopback connections. 100 conns × 200 ns =
  # 20,000 ESTABLISHED sockets across the working set. With 5 payload
  # sizes × 4 send intervals = 20 distinct io profiles, the TCPInfo
  # readout xtcp2 sees has real spread instead of a single shape.
  # Mixed flavor uses 25 (matched smaller ns count + slower churn
  # for the two-xtcp2-instance overhead).
  soakConnsPerNs = if isClickPipeParquet then 25 else 100;
  # Period (seconds) between /metrics scrapes. 60s lines up with most
  # default Prometheus scrape intervals.
  soakScrapePeriodSec = 60;
  soakMetricsLog = "/var/log/xtcp2-soak-metrics.log";

  soakChurnScript = pkgs.writeShellApplication {
    name = "xtcp2-soak-churn";
    runtimeInputs = with pkgs; [
      coreutils
      iproute2
    ];
    text = ''
      # Run nsTest with reduced initial-fill + slightly longer churn
      # sleep so a 1h / 24h run doesn't drown the journal in
      # `ip netns add` lines before any actual churn happens.
      #
      # -conns ${toString soakConnsPerNs}: after each `ip netns add`,
      # nsTest enters the new ns, brings lo UP, opens N persistent
      # loopback TCP connections with varied io profiles, and keeps
      # them running for the ns's lifetime. xtcp2 then sees 2N
      # ESTABLISHED sockets per ns in every poll with real spread
      # across TCPInfo segs/bytes/rtt (different payload sizes +
      # send intervals per conn). When the churn loop deletes the
      # ns, nsTest signals the per-ns generator to close cleanly
      # before `ip netns del` runs.
      exec ${xtcp2AllPackage}/bin/nsTest \
        -initial ${toString soakInitialNs} \
        -sleep ${soakChurnSleep} \
        -conns ${toString soakConnsPerNs}
    '';
  };

  # (Retired) Shell-based ns-traffic driver. Replaced by the
  # in-process `-traffic` flag on nsTest (cmd/nsTest/nsTest.go),
  # which avoids the `ip netns exec` race that left this version
  # producing files=0 over a 12h soak. Kept around as a reference
  # for future ad-hoc injectors but no longer wired up.
  soakNsTrafficScript_UNUSED = pkgs.writeShellApplication {
    name = "xtcp2-soak-ns-traffic";
    runtimeInputs = with pkgs; [
      bash # ip netns exec resolves `bash` via PATH; must be in runtimeInputs
      coreutils
      iproute2
      nmap # provides ncat
      util-linux
    ];
    text = ''
      # Picks a single ns and runs a quick listener+connect pair inside
      # its loopback. The listener exits when the client disconnects
      # (-l --recv-only --send-only style), so the function returns
      # cleanly without leaving orphans even if a process gets stuck —
      # the outer `timeout` is the backstop.
      # Single-quoted heredoc-style body for `bash -c '…'`: the inner
      # script intentionally does NOT expand $vars in the parent shell;
      # it runs inside `ip netns exec` and only references its own
      # locals. Annotated so shellcheck doesn't flag it.
      # shellcheck disable=SC2016
      inject_one() {
        local nsname=$1
        timeout 3 ip netns exec "$nsname" bash -c '
          # Bring up lo so 127.0.0.1 is routable inside the ns. (Most
          # nsTest-created namespaces have lo DOWN by default; without
          # this every connection would EHOSTUNREACH.) Surface errors
          # to stderr (which is journal+console for this service) so
          # cap/perms problems become visible.
          if ! ip link set lo up 2>&1; then
            echo "ns=$0 ip link set lo up FAILED"
            exit 1
          fi
          # One-shot listener that accepts one connection and exits.
          ncat -l 127.0.0.1 5000 --recv-only --no-shutdown >/dev/null 2>&1 &
          server_pid=$!
          # Brief delay so the listener has socket() + bind() done.
          sleep 0.1
          # Fire a payload at it; this produces ESTABLISHED on both
          # sides for ~50-100 ms, then TIME_WAIT — both visible to xtcp2.
          if ! ncat --send-only -w 1 127.0.0.1 5000 < /etc/hostname >/dev/null 2>&1; then
            echo "ns=$0 ncat client FAILED"
            kill $server_pid 2>/dev/null || true
            exit 1
          fi
          wait $server_pid 2>/dev/null || true
        ' "$nsname"
      }

      max_inflight=30
      while true; do
        # Snapshot the current ns list — /run/netns/ can churn out from
        # under a long-running loop, so re-read every cycle. Glob
        # expansion (not ls|grep) keeps shellcheck happy.
        namespaces=()
        for f in /run/netns/ns*; do
          [ -e "$f" ] || continue
          namespaces+=("$(basename "$f")")
        done
        if [ "''${#namespaces[@]}" -eq 0 ]; then
          sleep 0.5
          continue
        fi
        for nsname in "''${namespaces[@]}"; do
          # Block until we have a slot — keeps total fork pressure
          # bounded regardless of ns population.
          while [ "$(jobs -r 2>/dev/null | wc -l)" -ge "$max_inflight" ]; do
            wait -n 2>/dev/null || true
          done
          inject_one "$nsname" &
        done
        wait
        # Brief gap so we don't busy-loop when ns count is small.
        sleep 0.2
      done
    '';
  };

  soakScrapeScript = pkgs.writeShellApplication {
    name = "xtcp2-soak-scrape";
    runtimeInputs = with pkgs; [
      coreutils
      curl
    ];
    text = ''
      # Scrape /metrics on a fixed cadence so the soak run leaves a
      # historical trail of every xtcp_counts / xtcp_histograms value.
      # Each scrape is a JSON-shaped record so jq can post-process later.
      while true; do
        ts=$(date -u +%FT%TZ)
        body=$(curl --silent --fail --max-time 5 ${vmAuthHeader} \
          "http://127.0.0.1:${toString cfg.promPort}/metrics" \
          | grep '^xtcp_' || true)
        if [ -z "$body" ]; then
          echo "{\"t\":\"$ts\",\"err\":\"scrape_empty\"}"
        else
          # Wrap the raw text in a JSON envelope keyed on the scrape ts.
          printf '{"t":"%s","metrics":' "$ts"
          # Encode the prom text exposition as a JSON string array so the
          # whole record is one valid JSON line per scrape — easy to tail
          # with jq, easy to split.
          printf '%s' "$body" | awk '
            BEGIN { printf "[" }
            { gsub(/\\/, "\\\\"); gsub(/"/, "\\\""); printf (NR>1?",":"") "\"" $0 "\"" }
            END { print "]}" }
          '
        fi
        sleep ${toString soakScrapePeriodSec}
      done
    '';
  };

  vmConfig = ./xtcp2-vm-config.json;

  # Phase C scripts: load the OCI image into the VM's docker daemon at
  # boot, then spin up N containers each running tcp_server + tcp_client.
  # The image arrives as a streamLayeredImage script — pipe it into
  # docker load to materialize it inside the daemon.
  tcpStressLoadScript = pkgs.writeShellApplication {
    name = "xtcp2-tcp-stress-load";
    runtimeInputs = with pkgs; [
      coreutils
      docker
    ];
    text = ''
      # Wait for dockerd's socket to be ready. NixOS' docker.service
      # ordering should already gate us, but a brief readiness loop
      # keeps the boot ordering robust if Type=notify isn't honored.
      for _ in $(seq 1 30); do
        if docker info >/dev/null 2>&1; then break; fi
        sleep 1
      done
      docker info >/dev/null 2>&1 || { echo "FATAL: docker not ready"; exit 1; }

      # The image is a streamLayeredImage script in the nix store. Run
      # it; it streams a tar of the image to stdout, which `docker load`
      # consumes directly.
      ${
        if tcpStressImage != null then
          "${tcpStressImage} | docker load"
        else
          "echo 'no image provided'; exit 1"
      }
    '';
  };

  tcpStressSpawnScript = pkgs.writeShellApplication {
    name = "xtcp2-tcp-stress-spawn";
    runtimeInputs = with pkgs; [
      coreutils
      docker
    ];
    text = ''
      # Spawn N containers, each running TCP_MODE=both with M sockets.
      # No port publishing — each container has its own bridge netns,
      # so the in-container client just dials 127.0.0.1 inside that ns.
      # The point is for xtcp2 to discover each container's netns via the
      # /proc/<pid>/ns/net scan (Method B) and observe its sockets via inet_diag.
      n=${toString tcpStressNumContainers}
      m=${toString tcpStressSocketsPerContainer}
      sleep_dur=${tcpStressClientSleep}
      pads=${toString tcpStressPads}

      # The s3parquet-stress and clickhouse-pipeline-stress flavors keep
      # /var/lib/docker on a disk image that outlives the VM, so the previous
      # boot's stress-N containers are still there and dockerd restarts them
      # (--restart on-failure). Remove them first: otherwise every `docker run
      # --name stress-N` below fails on the name conflict, and the containers
      # left running carry the previous build's image and settings.
      for i in $(seq 1 "$n"); do
        if docker rm --force "stress-$i" >/dev/null 2>&1; then
          echo "  stress-$i: removed the previous boot's container"
        fi
      done

      echo "spawning $n containers, each with TCP_MODE=both TCP_COUNT=$m"
      for i in $(seq 1 "$n"); do
        # --detach because we want them all live concurrently. Reusing
        # the same image name from `docker load` (xtcp2-tcp-stress:latest).
        # Names stress-1, stress-2, … so cleanup is scriptable.
        if err=$(docker run --detach \
            --name "stress-$i" \
            --restart on-failure \
            --env TCP_MODE=both \
            --env "TCP_COUNT=$m" \
            --env "TCP_SLEEP=$sleep_dur" \
            --env "TCP_PADS=$pads" \
            xtcp2-tcp-stress:latest 2>&1 >/dev/null); then
          echo "  stress-$i: started"
        else
          echo "  stress-$i: FAILED to start: $err"
        fi
      done
      # Keep the unit alive — it's Type=simple. Tail the logs of one
      # representative container so this service's journal has signal.
      sleep infinity
    '';
  };

  # Phase E clickhouse-pipeline scripts: docker pull → bring up the
  # `xtcp` network + redpanda + clickhouse → connect them. xtcp2 (running
  # on the microvm host, NOT in a container) connects to redpanda via
  # the published external port (localhost:19092) so it can see netns
  # outside the container.
  clickPipeUpScript = pkgs.writeShellApplication {
    name = "xtcp2-clickpipe-up";
    runtimeInputs = with pkgs; [
      coreutils
      curl
      docker
      gnugrep
      jq
      natscli
    ];
    text = ''
      # Wait for dockerd's socket to be ready.
      for _ in $(seq 1 30); do
        if docker info >/dev/null 2>&1; then break; fi
        sleep 1
      done
      docker info >/dev/null 2>&1 || { echo "FATAL: docker not ready"; exit 1; }

      # 1) shared network so redpanda + clickhouse see each other by name
      docker network create xtcp --subnet 10.20.0.0/24 2>/dev/null || true

      # 1b) Named volumes — mirror the compose stack so the dirs that
      # the entrypoint chowns are docker-managed (and thus writable
      # with the right ownership from the start). They live on the host's
      # persistent docker disk, so they may hold data from an earlier VM boot.
      docker volume create redpanda-0  2>/dev/null || true
      docker volume create clickhouse_db 2>/dev/null || true

      # 2) Pull both images. First boot needs internet (qemu user-mode
      # NAT). After the layers are cached in /var/lib/docker the runner
      # comes up offline.
      ${lib.optionalString (!isNatsPipeStress) ''
        echo "pulling ${clickPipeRedpandaImage}"
        docker pull ${clickPipeRedpandaImage} || \
          { echo "FATAL: docker pull redpanda failed"; exit 1; }
      ''}
      echo "pulling ${clickPipeClickhouseImage}"
      docker pull ${clickPipeClickhouseImage} || \
        { echo "FATAL: docker pull clickhouse failed"; exit 1; }

      ${lib.optionalString (!isNatsPipeStress) ''
        # 3) Start redpanda. Mirrors the production compose: internal kafka
        # addr inside the docker net, external kafka addr published as
        # localhost:19092 on the VM host so xtcp2 can dial it.
        docker rm -f redpanda-0 2>/dev/null || true
        # docker --memory=2G enforces a hard cgroup ceiling. The redpanda
        # `start --memory=1G` flag below only sets the seastar data plane
        # reservation — it does NOT bound the rest of the process. A 21h
        # soak observed redpanda triggering the system OOM-killer with a
        # 12.9 GiB folio_prealloc allocation, killing the unrelated CH
        # container as collateral. The docker cgroup limit catches that.
        docker run --detach \
          --name redpanda-0 \
          --network xtcp \
          --hostname redpanda-0 \
          -p 19092:19092 -p 19644:9644 -p 18081:8081 \
          --memory=2G \
          -v redpanda-0:/var/lib/redpanda/data \
          --restart on-failure \
          ${clickPipeRedpandaImage} \
          redpanda start \
            --kafka-addr=internal://0.0.0.0:9092,external://0.0.0.0:19092 \
            --advertise-kafka-addr=internal://redpanda-0:9092,external://localhost:19092 \
            --schema-registry-addr=internal://0.0.0.0:8081,external://0.0.0.0:18081 \
            --rpc-addr=redpanda-0:33145 \
            --advertise-rpc-addr=redpanda-0:33145 \
            --mode=dev-container \
            --smp=1 \
            --memory=1G \
            --reserve-memory=0M \
            --default-log-level=info >/dev/null
        echo "redpanda-0: started"

        # 4) Wait for the Kafka API to be up (a few seconds), then create
        # the topic xtcp2 will produce to. Idempotent — running it again
        # is a noop after the first time.
        for _ in $(seq 1 30); do
          if docker exec redpanda-0 rpk cluster health 2>/dev/null \
              | grep -q 'Healthy.*true'; then
            break
          fi
          sleep 1
        done
        # ClickHouse reads messages within seconds, so keep 10 min, not the 7-day
        # default. Only closed segments are deleted, hence the small 16 MiB ones.
        docker exec redpanda-0 rpk topic create ${clickPipeKafkaTopic} \
          --partitions 1 --replicas 1 \
          -c retention.ms=600000 -c segment.bytes=16777216 || true
        # A topic left on a reused disk keeps its old config, so set it again.
        docker exec redpanda-0 rpk topic alter-config ${clickPipeKafkaTopic} \
          --set retention.ms=600000 --set segment.bytes=16777216 || true
        # Read it back: alter-config can exit 0 even when it failed.
        topic_cfg=$(docker exec redpanda-0 rpk topic describe ${clickPipeKafkaTopic} -c || true)
        if ! grep -qE '^retention\.ms +600000 ' <<<"$topic_cfg" \
            || ! grep -qE '^segment\.bytes +16777216 ' <<<"$topic_cfg"; then
          echo "FATAL: redpanda topic config failed"
          printf '%s\n' "$topic_cfg" | grep -E '^(retention|segment)\.' || true
          exit 1
        fi
        echo "topic ${clickPipeKafkaTopic}: ready"

        # Wait for the schema registry to start listening too — xtcp2's
        # newKafkaDest calls registerProtobufSchema during init, which
        # POSTs to the schema registry. If it isn't up yet the daemon
        # crashes and systemd restart-loops it. Schema registry binds on
        # localhost:18081 via the docker run -p mapping.
        for _ in $(seq 1 30); do
          if curl --silent --fail --max-time 2 \
              http://localhost:18081/subjects >/dev/null 2>&1; then
            break
          fi
          sleep 1
        done
        echo "schema-registry: ready"
      ''}
      ${lib.optionalString isNatsPipeStress ''
        # 3) Start NATS with JetStream and its data on the docker disk.
        echo "pulling ${natsPipeImage}"
        docker pull ${natsPipeImage} || \
          { echo "FATAL: docker pull nats failed"; exit 1; }
        docker volume create nats 2>/dev/null || true
        docker rm -f nats 2>/dev/null || true
        docker run --detach \
          --name nats \
          --network xtcp \
          --hostname nats \
          -p 4222:4222 -p 18222:8222 \
          --memory=1G \
          -v nats:/data \
          --restart on-failure \
          ${natsPipeImage} -js -sd /data -m 8222 >/dev/null
        echo "nats: started"

        # 4) The stream and its pull consumer must exist before ClickHouse subscribes.
        export NATS_URL=nats://127.0.0.1:4222
        for _ in $(seq 1 30); do
          if nats account info >/dev/null 2>&1; then break; fi
          sleep 1
        done
        # Both persist across boots, so "already exists" is fine: read them back.
        natsSetupLog=$(mktemp)
        nats stream add ${natsPipeStream} --subjects ${clickPipeKafkaTopic} \
          --storage file --retention limits --discard old \
          --max-age ${toString natsPipeMaxAgeSec}s --max-bytes ${toString natsPipeMaxGiB}GiB \
          --defaults >>"$natsSetupLog" 2>&1 || true
        nats consumer add ${natsPipeStream} ${natsPipeConsumer} \
          --pull --ack explicit --deliver all --wait 60s --defaults >>"$natsSetupLog" 2>&1 || true
        if ! nats stream info ${natsPipeStream} --json | jq -e \
            '.config.max_age == ${toString natsPipeMaxAgeSec}000000000 and .config.max_bytes == ${toString natsPipeMaxGiB} * 1073741824' \
            >/dev/null \
          || ! nats consumer info ${natsPipeStream} ${natsPipeConsumer} --json >/dev/null; then
          echo "FATAL: nats stream setup failed"
          grep "error" "$natsSetupLog" || true
          exit 1
        fi
        echo "stream ${natsPipeStream}: ready"
      ''}

      # 5) Start clickhouse with the initdb scripts mounted from a
      # writable tmpfs copy of clickPipeInitdb. The init scripts
      # 005_start.sh / 010_clear_tracking_files.sh + the *_recreate_*
      # ones write tracking files into out/ — they can't run from a
      # read-only /nix/store mount. We also patch any `rm --recursive`
      # to `rm -r` since alpine's busybox `rm` doesn't accept the long
      # option (the original compose used the full-coreutils alpine
      # which did).
      initdbRw=/var/lib/xtcp2-clickhouse-initdb
      rm -rf "$initdbRw"
      mkdir -p "$initdbRw"
      cp -r ${clickPipeInitdb}/. "$initdbRw"/
      chmod -R u+w "$initdbRw"
      # Replace long --recursive flags with -r (busybox-compatible).
      # Done in-place because the source dir is a writable copy now.
      find "$initdbRw" -type f -name '*.sh' -exec \
        sed -i 's/rm --recursive --force/rm -rf/g' {} +
      # The initdb shell scripts invoke `clickhouse-client` without a
      # --password. With CLICKHOUSE_PASSWORD set on the container, the
      # default user requires auth even over the local TCP loopback, so
      # the bare invocations fail with code 194 and the container exits.
      # Patch the variable definition to include the password.
      find "$initdbRw" -type f -name '*.sh' -exec \
        sed -i 's|CLICKHOUSE_CLIENT="clickhouse-client";|CLICKHOUSE_CLIENT="clickhouse-client --password ${clickPipeChPassword}";|g' {} +
      # The 020 script uses a heredoc into `clickhouse-client -n` rather
      # than the CLICKHOUSE_CLIENT variable — patch that directly too.
      find "$initdbRw" -type f -name '*.sh' -exec \
        sed -i 's|clickhouse-client -n <<-EOSQL|clickhouse-client --password ${clickPipeChPassword} -n <<-EOSQL|g' {} +
      # Same writable-copy pattern for format_schemas: clickhouse's
      # entrypoint chowns the mountpoint, which fails on a read-only
      # /nix/store bind. tmpfs the .proto file so the chown succeeds.
      schemasRw=/var/lib/xtcp2-clickhouse-schemas
      rm -rf "$schemasRw"
      mkdir -p "$schemasRw"
      cp ${clickPipeProtoSchemas}/* "$schemasRw"/
      chmod -R u+w "$schemasRw"
      # config.d mount: read-only is fine (no chown required by entrypoint).
      configDRo=/var/lib/xtcp2-clickhouse-config-d
      rm -rf "$configDRo"
      mkdir -p "$configDRo"
      cp ${clickPipeConfigD}/* "$configDRo"/
      # users.d mount: read-WRITE — our allow-host.xml lives here AND the image
      # entrypoint writes default-user.xml (the CLICKHOUSE_PASSWORD file) here,
      # so a read-only mount makes the container exit.
      usersDRw=/var/lib/xtcp2-clickhouse-users-d
      rm -rf "$usersDRw"
      mkdir -p "$usersDRw"
      cp ${clickPipeUsersD}/* "$usersDRw"/
      chmod -R u+w "$usersDRw"
      docker rm -f clickhouse 2>/dev/null || true
      # --add-host host.docker.internal:host-gateway gives ClickHouse a
      # routable name for the VM host (where the in-VM Garage listens
      # for the mixed clickpipe-parquet flavor). The mapping is
      # harmless for the plain clickpipe flavor too: it's just an
      # /etc/hosts entry that nothing references unless an s3() table
      # function asks for it.
      docker run --detach \
        --name clickhouse \
        --network xtcp \
        --hostname clickhouse \
        --add-host host.docker.internal:host-gateway \
        -p 18123:8123 -p 19001:9000 \
        --ulimit nofile=262144:262144 \
        --memory=${clickPipeClickhouseMemory} \
        --cap-add CAP_NET_ADMIN --cap-add CAP_SYS_NICE \
        --cap-add CAP_IPC_LOCK --cap-add CAP_SYS_PTRACE \
        --env CLICKHOUSE_PASSWORD=${clickPipeChPassword} \
        --env "MALLOC_CONF=background_thread:true,dirty_decay_ms:1000,muzzy_decay_ms:1000" \
        -v clickhouse_db:/var/lib/clickhouse \
        -v "$initdbRw":/docker-entrypoint-initdb.d:rw \
        -v "$schemasRw":/var/lib/clickhouse/format_schemas:rw \
        -v "$configDRo":/etc/clickhouse-server/config.d:ro \
        -v "$usersDRw":/etc/clickhouse-server/users.d:rw \
        --restart on-failure \
        ${clickPipeClickhouseImage} >/dev/null
      echo "clickhouse: started"

      # 6) Wait for the last initdb object (055). SELECT 1 is not enough: it also
      # answers mid-initdb, and after --restart on-failure brings up a server
      # whose initdb failed partway.
      ch_ready=0
      for _ in $(seq 1 60); do
        if docker exec clickhouse clickhouse-client --password ${clickPipeChPassword} \
            -q 'EXISTS VIEW xtcp.xtcp_flat_records_errors_mv' 2>/dev/null | grep -q '^1$'; then
          ch_ready=1
          break
        fi
        sleep 1
      done
      if [ "$ch_ready" -ne 1 ]; then
        echo "FATAL: clickhouse initdb did not complete"
        docker logs clickhouse 2>&1 | grep -E 'Exception|initdb' | tail -n 20 || true
        exit 1
      fi
      echo "clickhouse: ready"
      ${lib.optionalString (isClickPipeStress || isNatsPipeStress) ''

        # Stress flavor ONLY: shrink the records TTL from 1 MONTH (unchanged for
        # prod) to 1 HOUR, so a 24h run stays bounded. Done here rather than in
        # initdb, which ClickHouse skips when the disk already has a database.
        # xtcp_flat_records is a Merge table, which takes no TTL: alter the
        # per-version tables behind it, found with the same pattern it uses.
        # merge_with_ttl_timeout is how often expired rows are dropped; its 4h
        # default would keep up to ~5h of rows. alter_sync=0: do not wait for the
        # rewrite of rows already on a reused disk.
        set_stress_ttl() {
          local tables table
          tables=$(docker exec clickhouse clickhouse-client --password ${clickPipeChPassword} \
            -q "SELECT name FROM system.tables WHERE database = 'xtcp' AND match(name, '^xtcp_flat_records_v[0-9]+\$')") || return 1
          [ -n "$tables" ] || return 1
          for table in $tables; do
            docker exec clickhouse clickhouse-client --password ${clickPipeChPassword} \
              -q "ALTER TABLE xtcp.$table MODIFY SETTING merge_with_ttl_timeout = 600" || return 1
            docker exec clickhouse clickhouse-client --password ${clickPipeChPassword} \
              --alter_sync=0 -q "ALTER TABLE xtcp.$table MODIFY TTL toDateTime(timestamp_ns) + INTERVAL 1 HOUR DELETE" || return 1
            echo "clickhouse: $table TTL set to 1h"
          done
        }
        # Retry: the entrypoint's initdb server may still be handing over to the
        # real one.
        ttl_ok=0
        for _ in $(seq 1 30); do
          if set_stress_ttl; then
            ttl_ok=1
            break
          fi
          sleep 1
        done
        if [ "$ttl_ok" -ne 1 ]; then
          echo "FATAL: clickhouse stress TTL failed"
          exit 1
        fi
      ''}

      # All ready — exit so the next oneshot/service ordered After=us
      # can start. The monitor service tails the row count after xtcp2
      # has had a chance to produce.
      echo "clickpipe-up: complete"
    '';
  };

  # Companion service that tails the row count every 30s once xtcp2 +
  # the clickpipe stack are up. Decoupled from clickpipe-up so the
  # oneshot can exit cleanly and let xtcp2.service start.
  clickPipeMonitorScript = pkgs.writeShellApplication {
    name = "xtcp2-clickpipe-monitor";
    runtimeInputs = with pkgs; [
      coreutils
      docker
      gnugrep
    ];
    text = ''
      # Wait for the table to exist (initdb runs async during clickhouse
      # first start).
      for _ in $(seq 1 60); do
        if docker exec clickhouse clickhouse-client --password ${clickPipeChPassword} \
            -q 'EXISTS TABLE xtcp.xtcp_flat_records' 2>/dev/null \
            | grep -q '^1$'; then
          break
        fi
        sleep 2
      done
      # Periodic snapshot — sentinel prefix lets the host runner grep
      # without ambiguity. prev_msgs drives the "only dump deep diagnostics
      # when something looks wrong" gate at the bottom of the loop.
      #
      # NB: there is intentionally NO periodic `SYSTEM DROP FORMAT SCHEMA
      # CACHE FOR Protobuf` here. An earlier version flushed the cache every
      # loop on a "poisoned cache" theory — that theory was wrong. The real
      # stall was a package-qualified kafka_schema message name that never
      # resolves (fixed in sql/xtcp_xtcp_flat_records_kafka.sql). The cache
      # is fine; do not reintroduce the flush.
      prev_msgs=-1
      while true; do
        rows=$(docker exec clickhouse clickhouse-client --password ${clickPipeChPassword} \
          -q 'SELECT count() FROM xtcp.xtcp_flat_records' 2>/dev/null || echo 0)
        # Distinct netns_inode = how many network namespaces have landed
        # records end-to-end. This is the Method B discovery proof: each
        # tcp-stress container's netns should show up as a distinct inode
        # once xtcp2 discovers it and its records reach ClickHouse.
        nsc=$(docker exec clickhouse clickhouse-client --password ${clickPipeChPassword} \
          -q 'SELECT uniqExact(netns_inode) FROM xtcp.xtcp_flat_records' 2>/dev/null || echo 0)
        # Distinct non-empty container_id = per-container ENRICHMENT proof.
        # With -resolveContainerId (the stress flavor), records from the
        # tcp-stress load containers' sockets carry the owning docker
        # container_id, resolved from the socket's cgroup v2 id (pkg/cgroupid).
        # 0 when resolution is disabled (the other clickpipe flavors).
        cid=$(docker exec clickhouse clickhouse-client --password ${clickPipeChPassword} \
          -q 'SELECT uniqExact(container_id) FROM xtcp.xtcp_flat_records WHERE length(container_id) > 0' 2>/dev/null || echo 0)
        # Kafka consumer health: a non-zero count here means the Kafka-engine
        # consumer hit an exception (e.g. MEMORY_LIMIT_EXCEEDED) — the signal
        # that ingestion has stalled. 0 = healthy end-to-end ingest.
        # Last 10 min only, as the array keeps old errors. "err" = the query
        # itself failed, so the health is unknown.
        kexc=$(docker exec clickhouse clickhouse-client --password ${clickPipeChPassword} \
          -q 'SELECT count() FROM system.kafka_consumers WHERE arrayExists(t -> t > now() - INTERVAL 10 MINUTE, exceptions.time)' 2>/dev/null || echo err)
        # Rebalance-loop diagnostics. reb = cumulative consumer-group
        # rebalance revocations; if this climbs while rows stall, the
        # consumer is in the documented max.poll.interval.ms rebalance
        # death loop (see kafka_client_tuning.xml). msgs = kafka messages
        # the consumer has actually read; if this freezes near one poll
        # batch (~kafka_poll_max_batch_size) the consumer stopped polling.
        reb=$(docker exec clickhouse clickhouse-client --password ${clickPipeChPassword} \
          -q 'SELECT sum(num_rebalance_revocations) FROM system.kafka_consumers' 2>/dev/null || echo 0)
        msgs=$(docker exec clickhouse clickhouse-client --password ${clickPipeChPassword} \
          -q 'SELECT sum(num_messages_read) FROM system.kafka_consumers' 2>/dev/null || echo 0)
        # Disk utilization of the persistent docker volume (/var/lib/docker,
        # the 16 GiB ext4 disk that backs the clickhouse_db MergeTree +
        # redpanda segment logs). This grows over a soak; if it saturates,
        # the kafka_engine can't commit offsets, xtcp2's producer back-
        # pressures, and ingestion silently plateaus — the exact failure
        # that froze a 12h run at ~18k rows and reads like a decode/consumer
        # bug when it is really disk-full. Surface it every heartbeat so the
        # host runner can assert on it. Integer percent (no % sign).
        disk=$(df --output=pcent /var/lib/docker 2>/dev/null | tail -1 | tr -dc '0-9')
        disk=''${disk:-0}
        echo "XTCP2_CLICKPIPE_ROWS $(date -u +%FT%TZ) rows=$rows netns=$nsc container_id=$cid kafka_exc=$kexc reb=$reb msgs=$msgs disk=$disk"
        # Deep-dive diagnostics for the consumer-detach stall — ONLY when
        # something looks wrong, so a healthy multi-hour soak stays quiet.
        # Trouble = a consumer exception, or the cumulative messages-read
        # count (monotonic) not advancing since the last sample = the
        # consumer stopped polling. We gate on msgs, not rows, because the
        # stress flavor's 1h TTL legitimately shrinks the row count at steady
        # state and must not be mistaken for a stall. When it fires it dumps
        # the full consumer row (incl. the exceptions array, which keeps the
        # last ~10 errors even after ingest recovers) + the ClickHouse
        # server-log Kafka lines (the actual reason the stream engine stops).
        if [ "$kexc" != 0 ] || [ "$msgs" -le "$prev_msgs" ]; then
          docker exec clickhouse clickhouse-client --password ${clickPipeChPassword} -q \
            "SELECT concat('used=', toString(is_currently_used), ' msgs=', toString(num_messages_read), ' commits=', toString(num_commits), ' reb=', toString(num_rebalance_revocations), ' lastpoll=', toString(last_poll_time), ' lastcommit=', toString(last_commit_time), ' exc=[', arrayStringConcat(arrayMap(x -> replaceAll(x, '\n', ' '), exceptions.text), ' || '), ']') FROM system.kafka_consumers" 2>/dev/null \
            | sed 's/^/XTCP2_CH_CONSUMER /' || true
          docker exec clickhouse sh -c \
            "grep -iE 'StorageKafka|rdkafka|rebalance|assign|Committed|Stalled|Polled|DirectKafka' /var/log/clickhouse-server/clickhouse-server.log 2>/dev/null | tail -12" 2>/dev/null \
            | sed 's/^/XTCP2_CH_KAFKALOG /' || true
        fi
        prev_msgs=$msgs
        sleep 30
      done
    '';
  };

  # NATS flavor's monitor. Prints the XTCP2_CLICKPIPE_ROWS line the Kafka flavor
  # does, plus the JetStream counters the host runner checks for loss.
  natsPipeMonitorScript = pkgs.writeShellApplication {
    name = "xtcp2-natspipe-monitor";
    runtimeInputs = with pkgs; [
      coreutils
      curl
      docker
      gawk
      gnused
      jq
    ];
    text = ''
      PROM="http://127.0.0.1:${toString cfg.promPort}/metrics"
      # ch SQL FALLBACK → the query's result, or FALLBACK if it fails.
      ch() {
        docker exec clickhouse clickhouse-client --password ${clickPipeChPassword} \
          -q "$1" 2>/dev/null || echo "$2"
      }
      # published TYPE → xtcp2's own count of NATS publishes (count or error).
      published() {
        { curl --silent --fail --max-time 3 ${vmAuthHeader} "$PROM" 2>/dev/null || true; } \
          | awk -v t="type=\"$1\"" '
              /^xtcp_counts/ && /function="destNATS"/ && /variable="Publish"/ && index($0, t) { s += $NF }
              END { printf "%d", s }'
      }

      # sent/stored sum the growth between samples, so an xtcp2 restart (which
      # zeroes its counter) skips one interval instead of breaking the total.
      sent=0
      stored=0
      prev_pub=-1
      prev_seq=0
      prev_ack=-1
      start=$(date +%s)
      while true; do
        rows=$(ch 'SELECT count() FROM xtcp.xtcp_flat_records' 0)
        nsc=$(ch 'SELECT uniqExact(netns_inode) FROM xtcp.xtcp_flat_records' 0)
        cid=$(ch 'SELECT uniqExact(container_id) FROM xtcp.xtcp_flat_records WHERE length(container_id) > 0' 0)
        # Messages ClickHouse could not parse. A failed query counts as 1.
        exc=$(ch 'SELECT count() FROM xtcp.xtcp_flat_records_errors' 1)
        pub=$(published count)
        puberr=$(published error)
        js=$(curl --silent --fail --max-time 3 \
          'http://127.0.0.1:18222/jsz?streams=true&consumers=true' 2>/dev/null \
          | jq -r '.account_details[0].stream_detail[0]
              | .consumer_detail[0] as $c
              | [.state.first_seq, .state.last_seq, .state.bytes,
                 $c.ack_floor.stream_seq, $c.num_pending, $c.num_redelivered]
              | map(. // 0) | @tsv' 2>/dev/null || true)
        disk=$(df --output=pcent /var/lib/docker 2>/dev/null | tail -1 | tr -dc '0-9')
        # An outage makes the stats unreadable: skip that sample's accounting.
        read -r first seq bytes ack pending redel <<<"''${js:-0 0 0 0 0 0}"
        if [ "$seq" -gt 0 ] && [ "$pub" -gt 0 ]; then
          # Count from 10 min in: the self-test runs extra publishers before that.
          if [ "$prev_pub" -ge 0 ] && [ "$pub" -ge "$prev_pub" ]; then
            sent=$((sent + pub - prev_pub))
            stored=$((stored + seq - prev_seq))
          fi
          if [ $(($(date +%s) - start)) -ge 600 ]; then
            prev_pub=$pub
            prev_seq=$seq
          fi
          # Messages the stream expired before ClickHouse acknowledged them.
          expired=$((first - 1 - ack))
          if [ "$expired" -lt 0 ]; then expired=0; fi
          echo "XTCP2_CLICKPIPE_ROWS $(date -u +%FT%TZ) rows=$rows netns=$nsc container_id=$cid ingest_exc=$exc disk=''${disk:-0} js_sent=$sent js_stored=$stored js_refused=$puberr js_acked=$ack js_pending=$pending js_redelivered=$redel js_expired=$expired js_bytes=$bytes"
          if [ "$ack" -le "$prev_ack" ]; then
            docker exec clickhouse sh -c \
              "grep -iE 'StorageNATS|NATSConnection' /var/log/clickhouse-server/clickhouse-server.log 2>/dev/null | tail -12" 2>/dev/null \
              | sed 's/^/XTCP2_CH_NATSLOG /' || true
          fi
          prev_ack=$ack
        else
          echo "XTCP2_NATS_STATS_UNAVAILABLE $(date -u +%FT%TZ)"
        fi
        sleep 30
      done
    '';
  };

  # Stops NATS for 60 s, 15 min in and then hourly. PASS means messages published
  # after the outage reached ClickHouse with nothing restarted by hand.
  natsPipeOutageScript = pkgs.writeShellApplication {
    name = "xtcp2-natspipe-outage";
    runtimeInputs = with pkgs; [
      coreutils
      curl
      docker
      jq
    ];
    text = ''
      # state JQ_PATH → one number from the stream's state, or 0.
      state() {
        { curl --silent --fail --max-time 3 \
          'http://127.0.0.1:18222/jsz?streams=true&consumers=true' 2>/dev/null || true; } \
          | jq -r ".account_details[0].stream_detail[0]$1 // 0" 2>/dev/null || echo 0
      }
      sleep 900
      while true; do
        echo "XTCP2_NATS_OUTAGE_START $(date -u +%FT%TZ)"
        if ! docker stop nats >/dev/null; then
          echo "XTCP2_NATS_OUTAGE_FAIL  (docker stop failed)"
          exit 1
        fi
        sleep 60
        if ! docker start nats >/dev/null; then
          echo "XTCP2_NATS_OUTAGE_FAIL  (docker start failed)"
          exit 1
        fi
        up=$(date +%s)
        # Everything stored before the outage; an ack beyond it is new data.
        last=0
        for _ in $(seq 1 30); do
          last=$(state .state.last_seq)
          if [ "''${last:-0}" -gt 0 ]; then break; fi
          sleep 1
        done
        ok=0
        for _ in $(seq 1 90); do
          ack=$(state '.consumer_detail[0].ack_floor.stream_seq')
          if [ "''${last:-0}" -gt 0 ] && [ "''${ack:-0}" -gt "$last" ]; then
            ok=1
            break
          fi
          sleep 2
        done
        took=$(($(date +%s) - up))
        if [ "$ok" -eq 1 ]; then
          echo "XTCP2_NATS_OUTAGE_PASS  (ClickHouse read new data ''${took}s after NATS came back)"
        else
          echo "XTCP2_NATS_OUTAGE_FAIL  (no new data after ''${took}s, last=$last ack=''${ack:-?})"
        fi
        sleep 3600
      done
    '';
  };

  # clickhouse-pipeline-rate flavor: the runtime-control behavioral test.
  # A dedicated monitor drives xtcp2ctl through a poll-frequency schedule and
  # asserts the RATE of rows arriving in xtcp.xtcp_flat_records responds:
  #   BASELINE(10s) → FAST(1s, ~10× faster) → REVERT(10s, back down)
  # then a poll-burst (6 polls, 10s apart) with the ticker parked. Rate is the
  # ClickHouse row-count delta over a fixed window (default 60s); a steady
  # 100-connection tcp load keeps rows-per-poll stable so rate tracks only the
  # frequency. Emits per-phase data + PASS/FAIL verdict sentinels + a terminal
  # XTCP2_RATE_DONE the host runner (lib.nix mkClickPipeRateRunner) waits on.
  clickPipeRateScript = pkgs.writeShellApplication {
    name = "xtcp2-clickpipe-rate";
    runtimeInputs = with pkgs; [
      coreutils
      curl
      docker
      gawk
      gnugrep
      xtcp2AllPackage # provides xtcp2ctl
    ];
    text = ''
      # Never abort mid-schedule — we want to reach XTCP2_RATE_DONE so the host
      # runner never blocks to timeout on a single transient hiccup.
      set +e

      WINDOW=''${RATE_WINDOW_SEC:-180}  # per-phase measurement window (seconds)
      SETTLE=''${RATE_SETTLE_SEC:-30}   # settle after a frequency change before measuring
      TOL=''${RATE_TOL_PCT:-10}         # ± tolerance percent for the quantitative asserts
      GPORT=${toString cfg.grpcPort}
      PROM="http://127.0.0.1:${toString cfg.promPort}/metrics"

      ch_rows() {
        docker exec clickhouse clickhouse-client --password ${clickPipeChPassword} \
          -q 'SELECT count() FROM xtcp.xtcp_flat_records' 2>/dev/null | tr -dc '0-9'
      }
      # Sum a Poller counter row (function="Poller",variable=$1) from /metrics.
      # Handles integer or scientific-notation values (awk coerces both).
      poller_counter() {
        curl --silent --fail --max-time 3 ${vmAuthHeader} "$PROM" 2>/dev/null \
          | awk -v v="variable=\"$1\"" '
              /^xtcp_counts/ && index($0,"function=\"Poller\"")>0 && index($0,v)>0 { s += $NF + 0 }
              END { printf "%d", s+0 }'
      }
      setfreq() { xtcp2ctl set-poll-frequency -frequency "$1" -timeout "$2" ${vmGrpcTcp ''"$GPORT"''} >/dev/null 2>&1; }
      # within_tol ACTUAL EXPECTED → true when |actual-expected|*100/expected <= TOL.
      within_tol() {
        local a="$1" e="$2" d
        [ "$e" -le 0 ] && return 1
        d=$(( a >= e ? a - e : e - a ))
        [ $(( d * 100 / e )) -le "$TOL" ]
      }
      verdict() { # NAME OK MSG
        if [ "$2" -eq 1 ]; then echo "XTCP2_RATE_''${1}_PASS ($3)"; else echo "XTCP2_RATE_''${1}_FAIL ($3)"; fi
      }

      # measure PHASE FREQ_SECONDS → samples (ClickHouse rows, produced rows,
      # poll count) across one window and sets the globals M_CH / M_PRODUCED /
      # M_POLLS / M_EXPECTED / M_N. N = produced/polls = sockets-per-poll (the
      # daemon's own socket estimate). Jitter is disabled, so M_POLLS ≈ W/f.
      measure() {
        local phase="$1" fsec="$2" t0 e0 k0 t1 e1 k1
        t0=$(ch_rows); t0=''${t0:-0}; e0=$(poller_counter envelopeRows); k0=$(poller_counter ticker)
        sleep "$WINDOW"
        t1=$(ch_rows); t1=''${t1:-0}; e1=$(poller_counter envelopeRows); k1=$(poller_counter ticker)
        M_CH=$(( t1 - t0 )); M_PRODUCED=$(( e1 - e0 )); M_POLLS=$(( k1 - k0 ))
        M_EXPECTED=$(( WINDOW / fsec ))
        if [ "$M_POLLS" -gt 0 ]; then M_N=$(( M_PRODUCED / M_POLLS )); else M_N=0; fi
        echo "XTCP2_RATE_$phase $(date -u +%FT%TZ) freq=''${fsec}s window=''${WINDOW}s polls=$M_POLLS expected_polls=$M_EXPECTED sockets_per_poll=$M_N produced=$M_PRODUCED ch_delta=$M_CH"
      }

      echo "XTCP2_RATE_START $(date -u +%FT%TZ) window=''${WINDOW}s settle=''${SETTLE}s tol=''${TOL}% grpc=$GPORT"

      # ── Ready gate: xtcp2 metrics up AND rows already flowing into ClickHouse.
      ready=0
      for _ in $(seq 1 90); do
        if curl --silent --fail --max-time 3 ${vmAuthHeader} "$PROM" 2>/dev/null | grep -q '^xtcp_'; then
          r=$(ch_rows); r=''${r:-0}
          if [ "$r" -gt 0 ]; then ready=1; break; fi
        fi
        sleep 2
      done
      if [ "$ready" -ne 1 ]; then
        echo "XTCP2_RATE_OVERALL_FAIL (pipeline not ready: no rows in ClickHouse within 180s)"
        echo "XTCP2_RATE_DONE"
        exit 1
      fi

      # ── Phase 1: BASELINE (10s) — defines the reference socket estimate.
      setfreq 10s 2s;   sleep "$SETTLE"; measure BASELINE 10
      base_polls=$M_POLLS; base_exp=$M_EXPECTED; base_ch=$M_CH; base_prod=$M_PRODUCED; NCALIB=$M_N
      # ── Phase 2: FAST (1s) — ~10× the poll rate.
      setfreq 1s 500ms; sleep "$SETTLE"; measure FAST 1
      fast_polls=$M_POLLS; fast_exp=$M_EXPECTED; fast_ch=$M_CH; fast_prod=$M_PRODUCED; fast_n=$M_N
      # ── Phase 3: REVERT (10s) — rate returns to baseline.
      setfreq 10s 2s;   sleep "$SETTLE"; measure REVERT 10
      rev_polls=$M_POLLS; rev_exp=$M_EXPECTED; rev_ch=$M_CH; rev_prod=$M_PRODUCED; rev_n=$M_N

      # CADENCE: the actual poll count each window matched window/frequency —
      # i.e. set-poll-frequency really changed the poll rate (quantitatively).
      cad_ok=1
      within_tol "$base_polls" "$base_exp" || cad_ok=0
      within_tol "$fast_polls" "$fast_exp" || cad_ok=0
      within_tol "$rev_polls" "$rev_exp"  || cad_ok=0
      verdict CADENCE "$cad_ok" "polls vs W/f: base=$base_polls/$base_exp fast=$fast_polls/$fast_exp revert=$rev_polls/$rev_exp"

      # PREDICT (the headline): ClickHouse rows in the FAST and REVERT windows
      # matched the prediction from the socket estimate + the known frequency:
      # expected = NCALIB × (window/freq).
      fast_pred=$(( NCALIB * fast_exp )); rev_pred=$(( NCALIB * rev_exp ))
      pred_ok=1
      within_tol "$fast_ch" "$fast_pred" || pred_ok=0
      within_tol "$rev_ch" "$rev_pred"  || pred_ok=0
      verdict PREDICT "$pred_ok" "ch vs N*W/f (N=$NCALIB): fast=$fast_ch/$fast_pred revert=$rev_ch/$rev_pred"

      # DELIVERY: every row the daemon produced reached ClickHouse (no loss /
      # consumer stall) — ch_delta ≈ produced each phase.
      del_ok=1
      within_tol "$base_ch" "$base_prod" || del_ok=0
      within_tol "$fast_ch" "$fast_prod" || del_ok=0
      within_tol "$rev_ch" "$rev_prod"  || del_ok=0
      verdict DELIVERY "$del_ok" "ch vs produced: base=$base_ch/$base_prod fast=$fast_ch/$fast_prod revert=$rev_ch/$rev_prod"

      # SOCKETS: the socket estimate stayed stable across phases, so the rate
      # change is attributable to frequency, not socket drift.
      soc_ok=1
      within_tol "$fast_n" "$NCALIB" || soc_ok=0
      within_tol "$rev_n" "$NCALIB"  || soc_ok=0
      verdict SOCKETS "$soc_ok" "sockets/poll stable: calib=$NCALIB fast=$fast_n revert=$rev_n"

      # ── Phase 4: BURST. Park the ticker at 1h (1s timeout lets a 10s burst
      # interval satisfy interval>poll_timeout). Measure one poll's rows via the
      # daemon counter (no lag), then fire 6 polls 10s apart and confirm the
      # poll counter advanced by >=6 and 6× the rows were produced AND delivered.
      setfreq 3600s 1s; sleep "$SETTLE"
      pe0=$(poller_counter envelopeRows)
      xtcp2ctl trigger-poll ${vmGrpcTcp ''"$GPORT"''} >/dev/null 2>&1
      sleep 8
      pe1=$(poller_counter envelopeRows)
      perpoll=$(( pe1 - pe0 ))

      pr0=$(poller_counter pollRequestCh); be0=$(poller_counter envelopeRows)
      bc0=$(ch_rows); bc0=''${bc0:-0}
      xtcp2ctl poll-burst -count 6 -interval 10s ${vmGrpcTcp ''"$GPORT"''} >/dev/null 2>&1
      sleep 80   # 6 × 10s spacing + ClickHouse consume lag
      pr1=$(poller_counter pollRequestCh); be1=$(poller_counter envelopeRows)
      bc1=$(ch_rows); bc1=''${bc1:-0}
      pollreq_delta=$(( pr1 - pr0 )); burst_prod=$(( be1 - be0 )); burst_ch=$(( bc1 - bc0 ))
      burst_exp=$(( 6 * perpoll ))
      echo "XTCP2_RATE_BURST $(date -u +%FT%TZ) perpoll=$perpoll pollreq_delta=$pollreq_delta produced=$burst_prod ch_delta=$burst_ch expected=$burst_exp"

      burst_ok=1
      [ "$pollreq_delta" -ge 6 ] || burst_ok=0
      [ "$perpoll" -gt 0 ] || burst_ok=0
      within_tol "$burst_prod" "$burst_exp" || burst_ok=0
      within_tol "$burst_ch" "$burst_prod"  || burst_ok=0
      verdict BURST "$burst_ok" "6 polls: pollreq_delta=$pollreq_delta produced=$burst_prod/~$burst_exp ch=$burst_ch"

      if [ "$cad_ok" -eq 1 ] && [ "$pred_ok" -eq 1 ] && [ "$del_ok" -eq 1 ] \
         && [ "$soc_ok" -eq 1 ] && [ "$burst_ok" -eq 1 ]; then
        echo "XTCP2_RATE_OVERALL_PASS"
      else
        echo "XTCP2_RATE_OVERALL_FAIL (cadence=$cad_ok predict=$pred_ok delivery=$del_ok sockets=$soc_ok burst=$burst_ok)"
      fi
      echo "XTCP2_RATE_DONE"
    '';
  };

  # s3parquet flavor: in-VM Garage + bucket bootstrap. The xtcp2 daemon
  # talks to Garage directly via the minio-go client; no proto-desc file
  # or unixgram socket required. The long-soak variant additionally
  # brings up a local Pyroscope server so xtcp2 can stream profiles
  # for goroutine/thread-leak diagnosis without an external dependency.
  s3ParquetModules = [
    (import ../modules/garage-bucket-bootstrap.nix {
      # The clickpipe-parquet AND s3parquet-stress flavors mount a dedicated
      # ext4 disk at /var/lib/s3 via microvm.volumes (see below) — tell the
      # bootstrap module not to also declare a tmpfs there. The short-run
      # s3parquet / s3parquet-long flavors keep the 512 MiB tmpfs.
      useTmpfs = !isClickPipeParquet && !isS3ParquetStress;
    })
  ]
  ++ lib.optionals (isS3ParquetLong || isS3ParquetStress || isS3ParquetLowfreq) [
    (import ../modules/pyroscope-server.nix { })
  ];

  # The broker flavors (valkey/nats/nsq) share one parameterized module
  # (broker-server.nix): a native server + a pre-subscribed consumer whose
  # delivery count the self-test reads. Ports and topics/channels must match
  # the matching xtcp2*Args' -dest/-topic (and the self-test's queries).

  # valkey: pub/sub. valkey-cli block-buffers stdout to a pipe, so both the
  # readiness ping and the subscriber run bare / under a PTY (`unbuffer`)
  # respectively — stdbuf can't defeat valkey-cli's internal buffering.
  valkeyModules = [
    (import ../modules/broker-server.nix {
      serverName = "valkey-server";
      consumerName = "valkey-subscriber";
      label = "valkey";
      serverExecStart = pkgs: ''
        ${pkgs.valkey}/bin/valkey-server \
          --bind 0.0.0.0 --port 6379 \
          --protected-mode no --save "" --appendonly no
      '';
      readyCheck = pkgs: "${pkgs.valkey}/bin/valkey-cli -h 127.0.0.1 -p 6379 ping >/dev/null 2>&1";
      consumerExec = pkgs: ''
        exec ${pkgs.expect}/bin/unbuffer \
          ${pkgs.valkey}/bin/valkey-cli -h 127.0.0.1 -p 6379 \
          subscribe ${valkeyTopic}
      '';
    })
  ];

  # nats: core NATS is fire-and-forget. Readiness via bash /dev/tcp (no extra
  # tools); the subscriber (natscli) runs under a PTY so it flushes per message.
  natsModules = [
    (import ../modules/broker-server.nix {
      serverName = "nats-server";
      consumerName = "nats-subscriber";
      label = "nats";
      serverExecStart = pkgs: "${pkgs.nats-server}/bin/nats-server --addr 0.0.0.0 --port 4222";
      readyCheck = _pkgs: "(exec 3<>/dev/tcp/127.0.0.1/4222) 2>/dev/null";
      consumerExec = pkgs: ''
        exec ${pkgs.expect}/bin/unbuffer \
          ${pkgs.natscli}/bin/nats --server nats://127.0.0.1:4222 \
          sub ${natsTopic}
      '';
    })
  ];

  # nsq: nsqd + an nsq_tail consumer that FINISHes each message, so nsqd's
  # per-channel finish_count (/stats) is a deterministic consumed count.
  nsqModules = [
    (import ../modules/broker-server.nix {
      serverName = "nsqd";
      consumerName = "nsq-consumer";
      label = "nsq";
      serverExecStart = pkgs: ''
        ${pkgs.nsq}/bin/nsqd \
          --tcp-address 0.0.0.0:4150 \
          --http-address 0.0.0.0:4151 \
          --data-path /var/lib/nsqd
      '';
      serverServiceConfig = {
        StateDirectory = "nsqd";
      };
      readyCheck = _pkgs: "(exec 3<>/dev/tcp/127.0.0.1/4150) 2>/dev/null";
      consumerExec = pkgs: ''
        exec ${pkgs.nsq}/bin/nsq_tail \
          --topic=${nsqTopicName} --channel=${nsqChannelName} \
          --nsqd-tcp-address=127.0.0.1:4150
      '';
    })
  ];

  # Long-soak monitor: emit one sentinel line per
  # S3PARQUET_REPORT_INTERVAL seconds. The numbers come from xtcp2's
  # own Prometheus counters (destS3Parquet/upload + uploadBytes)
  # rather than listing the bucket — under nsTest load an S3 listing is
  # too slow to complete inside the cadence window.
  s3ParquetMonitorScript = pkgs.writeShellApplication {
    name = "xtcp2-s3parquet-monitor";
    runtimeInputs = with pkgs; [
      coreutils
      curl
      gawk
      gnugrep
      gnused
    ];
    text = ''
      # Wait for xtcp2's /metrics endpoint to come up before reporting.
      # No S3 probe — xtcp2 itself owns the upload counter we
      # rely on, so the metrics endpoint is the right readiness gate.
      for _ in $(seq 1 60); do
        if curl --silent --fail --max-time 2 ${vmAuthHeader} \
             http://127.0.0.1:9088/metrics >/dev/null 2>&1; then
          break
        fi
        sleep 2
      done

      interval="''${S3PARQUET_REPORT_INTERVAL:-3600}"
      echo "XTCP2_S3PARQUET_MONITOR_START interval=''${interval}s"

      # Extract a single Prometheus counter value by full label match.
      # Returns "0" when the counter hasn't been emitted yet (e.g.
      # before the first finalize), so smoke runs see a clean
      # files=0 line. The `|| true` swallows pipefail when grep
      # finds nothing — without it set -e (from
      # writeShellApplication) kills the whole monitor on the first
      # cold-start scrape, causing a systemd restart loop.
      get_counter() {
        local metrics="$1" pattern="$2"
        local out
        out=$( { echo "$metrics" \
                 | grep -E "^xtcp_counts\\{[^}]*''${pattern}[^}]*\\}" \
                 | sed -nE 's/.*\}[[:space:]]+([0-9.+e-]+).*/\1/p' \
                 | head -n1; } || true )
        echo "''${out:-0}"
      }

      # Pull the simple Go runtime metrics by their bare name (no
      # label prefix). Used for goroutine / thread leak diagnosis.
      get_simple() {
        local metrics="$1" name="$2"
        local out
        out=$( { echo "$metrics" \
                 | grep -E "^''${name}[[:space:]]" \
                 | sed -nE 's/[^[:space:]]+[[:space:]]+([0-9.+e-]+).*/\1/p' \
                 | head -n1; } || true )
        echo "''${out:-0}"
      }

      while true; do
        sleep "$interval"
        metrics=$(curl --silent --fail --max-time 5 ${vmAuthHeader} \
                       http://127.0.0.1:9088/metrics 2>/dev/null || echo "")
        files=$(get_counter "$metrics" 'variable="upload"')
        bytes=$(get_counter "$metrics" 'variable="uploadBytes"')
        rows=$(get_counter "$metrics" 'variable="uploadRows"')
        drops=$(get_counter "$metrics" 'variable="envelopePostFlushDrop"')
        appends=$(get_counter "$metrics" 'variable="envelopeAppend"')
        gor=$(get_simple "$metrics" 'go_goroutines')
        thr=$(get_simple "$metrics" 'go_threads')
        : "''${files:=0}" "''${bytes:=0}" "''${rows:=0}" "''${drops:=0}" "''${appends:=0}" "''${gor:=0}" "''${thr:=0}"
        # Prometheus client may print "5.4e+07"; convert through awk so
        # the sentinel shows the integer rather than the scientific-
        # notation prefix (a previous attempt used "''${var%.*}" which
        # strips after the last `.` and turned "5.4e+07" into "5").
        files=$(awk -v n="$files" 'BEGIN { printf "%.0f", n+0 }')
        bytes=$(awk -v n="$bytes" 'BEGIN { printf "%.0f", n+0 }')
        rows=$(awk -v n="$rows" 'BEGIN { printf "%.0f", n+0 }')
        drops=$(awk -v n="$drops" 'BEGIN { printf "%.0f", n+0 }')
        appends=$(awk -v n="$appends" 'BEGIN { printf "%.0f", n+0 }')
        gor=$(awk -v n="$gor" 'BEGIN { printf "%.0f", n+0 }')
        thr=$(awk -v n="$thr" 'BEGIN { printf "%.0f", n+0 }')
        # Disk utilization of the Garage data dir (integer percent, no % sign).
        # For s3parquet-stress this is the dedicated ext4 disk that holds the
        # parquet objects; the runner asserts it never saturates (a full disk
        # would back-pressure uploads and stall ingest). For s3parquet-long it
        # is the 512 MiB tmpfs — harmless, just reported.
        disk=$(df --output=pcent /var/lib/s3 2>/dev/null | tail -1 | tr -dc '0-9')
        disk=''${disk:-0}
        echo "XTCP2_S3PARQUET_HOURLY $(date -u +%FT%TZ) files=''${files} bytes=''${bytes} rows=''${rows} drops=''${drops} appends=''${appends} goroutines=''${gor} threads=''${thr} disk=''${disk}"
      done
    '';
  };

  # s3parquet-stress retention: the parquet path has no TTL of its own, so a
  # long soak would grow the Garage disk without bound. This is the direct
  # analog of the clickhouse-pipeline-stress table's 1h TTL — every 10 min it
  # deletes objects older than 1h, keeping ~1h of parquet retained so the disk
  # sits at steady state and the disk guard stays meaningful at any duration.
  s3ParquetRetentionScript = pkgs.writeShellApplication {
    name = "xtcp2-s3parquet-retention";
    runtimeInputs = with pkgs; [
      coreutils
      gnugrep
      rclone
    ];
    text = ''
      # Address Garage through an rclone remote defined entirely in the
      # environment, so no config file is read or written. RCLONE_CONFIG
      # points at /dev/null for the same reason: a unit has no HOME to find
      # ~/.config/rclone in. rclone has no Garage provider; "Other" with path
      # style is the generic S3 one.
      export RCLONE_CONFIG=/dev/null
      export RCLONE_CONFIG_S3_TYPE=s3
      export RCLONE_CONFIG_S3_PROVIDER=Other
      export RCLONE_CONFIG_S3_ENDPOINT=http://127.0.0.1:9000
      export RCLONE_CONFIG_S3_REGION=us-east-1
      export RCLONE_CONFIG_S3_FORCE_PATH_STYLE=true
      export RCLONE_CONFIG_S3_ACCESS_KEY_ID=xtcp2test
      export RCLONE_CONFIG_S3_SECRET_ACCESS_KEY=xtcp2testsecretkey
      # Retention window + sweep cadence are overridable (defaults = the 1h
      # analog of the clickhouse-stress table TTL, swept every 10 min); a
      # verification run can shorten both to see deletions without waiting 1h.
      AGE="''${S3PARQUET_RETENTION_AGE:-1h}"
      IVAL="''${S3PARQUET_RETENTION_INTERVAL:-600}"
      # Wait for Garage to answer (a credentialed list) before the loop.
      for _ in $(seq 1 60); do
        if rclone lsd s3: >/dev/null 2>&1; then break; fi
        sleep 2
      done
      echo "XTCP2_S3PARQUET_RETENTION start: deleting objects older than $AGE every ''${IVAL}s"
      while true; do
        sleep "$IVAL"
        # Capture stdout+stderr so a failure is visible on the console (as
        # err=[...]) instead of a silent expired=0. With -v, rclone logs one
        # "<key>: Deleted" line per deleted object. `|| true` keeps the loop
        # alive across a transient Garage blip.
        out=$(rclone delete -v --min-age "$AGE" s3:xtcp2-records 2>&1) || true
        n=$(printf '%s\n' "$out" | grep -c ': Deleted$' || true)
        err=$(printf '%s\n' "$out" | grep -iE 'error|unable|fail' | head -1 || true)
        echo "XTCP2_S3PARQUET_RETENTION $(date -u +%FT%TZ) expired=''${n}''${err:+ err=[''${err}]}"
      done
    '';
  };

  # ── Service bodies converted from writeShellScript ──────────────────────
  # These three were `pkgs.writeShellScript` inline in their serviceConfig,
  # which meant their bash was never shellcheck'd (writeShellApplication's
  # build-time check is the only shell linting in this repo) and never ran
  # under errexit/nounset/pipefail. Hoisted to let bindings to match the
  # eleven writeShellApplication scripts above, and referenced as
  # "''${script}/bin/<name>" — the bare form would put a *directory* in
  # ExecStart and fail at VM runtime rather than at build time.

  promSnapshotScript = pkgs.writeShellApplication {
    name = "xtcp2-prom-snapshot";
    runtimeInputs = with pkgs; [
      coreutils # seq, sleep, date
      curl
      jq
    ];
    text = ''
      # Wait for Prometheus to come up. The curl sits inside `if`, so errexit
      # is suspended for it and a not-yet-ready Prometheus is tolerated.
      for _ in $(seq 1 30); do
        if curl --silent --fail --max-time 2 \
            http://127.0.0.1:9090/-/ready >/dev/null 2>&1; then
          break
        fi
        sleep 1
      done
      while true; do
        # errexit would kill the unit on a failing date — and with
        # Restart=on-failure that is a restart loop rather than one degraded
        # line. A missing timestamp is the lesser harm.
        ts=$(date -u +%FT%TZ || echo unknown)
        # Use Prometheus's instant-query API. Each query gives
        # the current value of one summable counter. Prefix each
        # line with a sentinel so the host runner can grep it
        # out of the serial transcript without ambiguity.
        ns_start=0
        {
          printf 'XTCP2_PROM_SNAPSHOT {"t":"%s"' "$ts"
          # netNamespaceInstance/start = per-namespace instances
          # started (Method B discovery signal). reconcile/start =
          # the pre-poll reconcile firing (replaced the removed
          # watchNamespaces inotify counter, which is dead under
          # Method B).
          for q in \
            'sum(xtcp_counts{variable="p"})' \
            'sum(xtcp_counts{variable="packets"})' \
            'sum(xtcp_counts{function="netNamespaceInstance",variable="start"})' \
            'sum(xtcp_counts{function="reconcile",variable="start"})' \
            'sum(xtcp_counts{function="nsAdd",variable="store"})' \
            'sum(xtcp_counts{variable="OrphanCQE"})' ; do
            # `|| echo "0"` applies to the whole pipeline, so it also absorbs
            # what pipefail now surfaces: a curl --fail on a 4xx/5xx that jq
            # would otherwise mask by exiting 0.
            v=$(curl --silent --fail --max-time 2 \
              --data-urlencode "query=$q" \
              http://127.0.0.1:9090/api/v1/query 2>/dev/null \
              | jq -r '.data.result[0].value[1] // "0"' 2>/dev/null \
              || echo "0")
            printf ',"%s":%s' "$q" "$v"
            case "$q" in *netNamespaceInstance*) ns_start="$v" ;; esac
          done
          printf '}\n'
        }
        # Clean, unambiguous per-namespace discovery signal for the
        # host runner. Under Method B there is no inotify CREATE
        # event to grep — xtcp2 starts one netNamespaceInstance per
        # netns it discovers via /proc (host + each container). The
        # tcp-stress runner asserts this is >= the container count.
        printf 'XTCP2_NS_INSTANCES start=%s\n' "''${ns_start:-0}"
        sleep 30
      done
    '';
  };

  resourceSnapshotScript = pkgs.writeShellApplication {
    name = "xtcp2-resource-snapshot";
    runtimeInputs = with pkgs; [
      procps # pgrep
      gnugrep # grep
      coreutils # head, date, sleep
      glibc.bin # getconf — see the CLK_TCK note below
    ];
    text = ''
      # getconf lives in glibc.bin, which was NOT on this unit's old
      # `path = [ procps gnugrep coreutils ]`, so the `|| echo 100` fallback
      # was firing on every boot and clk was never actually measured. It is in
      # runtimeInputs now, so the value is correct by construction rather than
      # by the accident that USER_HZ is 100 on x86_64. The fallback stays as a
      # belt-and-braces guard.
      clk=$(getconf CLK_TCK 2>/dev/null || echo 100)
      while true; do
        # pgrep exits 1 when nothing matches and pipefail would surface that
        # past the successful head, hence || true.
        pid=$(pgrep -x xtcp2 | head -1 || true)
        if [ -n "''${pid:-}" ] && [ -r "/proc/$pid/stat" ]; then
          # /proc/PID/stat: utime=14, stime=15 (clock ticks).
          #
          # TOCTOU: xtcp2 can exit between the [ -r ] test above and this
          # read, in which case the redirect fails. Under errexit that would
          # kill the unit, and with Restart=on-failure it would become a
          # restart loop on exactly the soak flavors that bounce xtcp2 on
          # purpose. Skip the sample and try again next tick instead.
          read -r -a st < "/proc/$pid/stat" || { sleep 30; continue; }
          # :-0 on the subscripts, not just on the printf args below: under
          # nounset a short/truncated stat line would abort the unit at the
          # assignment before the guarded printf ever ran.
          utime=''${st[13]:-0}; stime=''${st[14]:-0}
          # grep legitimately finds nothing if the field is absent; || echo 0
          # keeps errexit/pipefail from killing the loop.
          vctx=$(grep -m1 '^voluntary_ctxt_switches' "/proc/$pid/status" | grep -oE '[0-9]+' || echo 0)
          nvctx=$(grep -m1 '^nonvoluntary_ctxt_switches' "/proc/$pid/status" | grep -oE '[0-9]+' || echo 0)
          rss=$(grep -m1 '^VmRSS' "/proc/$pid/status" | grep -oE '[0-9]+' || echo 0)
          threads=$(grep -m1 '^Threads' "/proc/$pid/status" | grep -oE '[0-9]+' || echo 0)
          printf 'XTCP2_RES_SNAPSHOT {"t":"%s","clk":%s,"utime":%s,"stime":%s,"vctx":%s,"nvctx":%s,"rss_kb":%s,"threads":%s}\n' \
            "$(date -u +%FT%TZ)" "$clk" "''${utime:-0}" "''${stime:-0}" "$vctx" "$nvctx" "$rss" "''${threads:-0}"
        fi
        sleep 30
      done
    '';
  };

  discoveryBenchRunScript = pkgs.writeShellApplication {
    name = "discovery-bench-run";
    runtimeInputs = [ xtcp2AllPackage ]; # provides discovery-bench
    text = ''
      # DISCO_* are not set anywhere in the tree; the :- defaults always apply.
      # They remain as env overrides for a manual run (see nix/default.nix).
      NS_GRID="''${DISCO_NS_GRID:-1,10,50,100}"
      PID_GRID="''${DISCO_PID_GRID:-100,500,1000,3000}"
      ITERS="''${DISCO_ITERS:-30}"
      echo "DISCOBENCH_START ns_grid=$NS_GRID pid_grid=$PID_GRID iters=$ITERS"
      # `|| echo` absorbs a non-zero grid run and the DISCOBENCH_DONE echo then
      # sets exit 0, so this oneshot reports success even when the grid failed.
      # Pre-existing behaviour, preserved on purpose: the host runner greps
      # DISCOBENCH_ERR out of the serial transcript rather than reading the
      # unit result. Without the `|| echo`, errexit would now kill the unit
      # before DISCOBENCH_DONE and the runner would hang waiting for it.
      discovery-bench \
        -mode grid -json \
        -nsGrid "$NS_GRID" -pidGrid "$PID_GRID" -iters "$ITERS" \
        || echo "DISCOBENCH_ERR grid exited non-zero"
      echo "DISCOBENCH_DONE"
    '';
  };

  # socket-scale flavor: phases and pass rules are in the script's header.
  socketScaleRunScript = pkgs.writeShellApplication {
    name = "socket-scale-run";
    runtimeInputs = with pkgs; [
      xtcp2AllPackage # sockfill
      xtcp2Package
      iproute2
      procps
      curl
      gawk
      gnugrep
      coreutils
      util-linux
      hping
      systemd
    ];
    text = builtins.readFile ./scripts/socket-scale-run.sh;
  };

  # The three long-running s3parquet flavors (long/stress/lowfreq) share one
  # production parquet→S3 (Garage) config — 64 MiB flush, 5s timeout, Pyroscope leak
  # diagnosis streaming to the in-VM server — and differ ONLY in poll frequency
  # and the Pyroscope app name. -s3FlushInterval is intentionally left unset so
  # it derives to the out-of-the-box staleness ceiling.
  #
  # (The lifecycle s3parquet flavor is a different shape — 1 MiB flush, no
  # Pyroscope — so it stays a separate list, xtcp2S3ParquetArgs below.)
  mkS3ParquetArgs =
    {
      frequency,
      pyroscopeAppName,
    }:
    [
      "-dest"
      "s3parquet:http://127.0.0.1:9000"
      # The in-VM Garage fixture is plaintext http; xtcp2 refuses that without the opt-in.
      "-s3AllowInsecure"
      "-marshal"
      "protobufList"
      "-frequency"
      frequency
      "-timeout"
      "5s"
      "-s3Bucket"
      "xtcp2-records"
      "-s3AccessKey"
      "xtcp2test"
      "-s3SecretKey"
      "xtcp2testsecretkey"
      "-s3ParquetFlushBytes"
      "67108864"
      "-pyroscopeUrl"
      "http://127.0.0.1:14040"
      "-pyroscopeAppName"
      pyroscopeAppName
    ];

  # long-soak: at the steady ~1 MB/min raw-row rate seen in the 30 min smoke, a
  # 12 h run produces ~12 finalized objects. 10s poll keeps the daemon CPU-cheap.
  xtcp2S3ParquetLongArgs = mkS3ParquetArgs {
    frequency = "10s";
    pyroscopeAppName = "xtcp2.s3parquet-long";
  };

  # stress: same config as long, but this flavor ALSO runs the tcp-stress load
  # containers (20 × 250 sockets), so xtcp2 discovers many container netns and
  # reads real socket load while uploading (+ ~1h retention cleanup + disk guard).
  xtcp2S3ParquetStressArgs = mkS3ParquetArgs {
    frequency = "10s";
    pyroscopeAppName = "xtcp2.s3parquet-stress";
  };

  # lowfreq: low-activity counterpart — same sink + container load as stress, but
  # poll ONCE AN HOUR with only 2 sockets/container. The 64 MiB byte cap is never
  # reached (~40 sockets), so the staleness TIMER is the only thing that finalizes
  # a parquet object — verifies the bucket still fills under low poll + low count.
  xtcp2S3ParquetLowfreqArgs = mkS3ParquetArgs {
    frequency = "1h";
    pyroscopeAppName = "xtcp2.s3parquet-lowfreq";
  };

  # s3parquet-golden: the capture unit keeps the second poll. Polls every
  # 30 s with no jitter, and a 5 s unjittered Parquet flush puts poll 1 in
  # its own object (the first poll can miss a namespace still opening its
  # netlink socket); the 64 MiB byte flush never fires. Container, NIC and nsid
  # enrichment are on; ASN and locality need the ipmeta data and no gate
  # reads them. The S3 keys come from /etc/xtcp2/s3-*-key files: the
  # production build refuses them as flags.
  goldenContainers = 3;
  # The capture scrapes metrics from a unix socket listener of its own: a
  # TCP scrape would leave TIME_WAIT sockets in the host namespace for
  # xtcp2 to record.
  goldenPromSocket = "/run/xtcp2/golden-metrics.sock";
  goldenSockets = 4;
  # The algorithms the golden workload also runs a 4 MiB echo with, over
  # netem loss, one per info struct (cubic has none).
  goldenBulkCc = "cubic bbr dctcp vegas";
  xtcp2S3ParquetGoldenArgs = [
    "-dest"
    "s3parquet:http://127.0.0.1:9000"
    "-s3AllowInsecure"
    "-marshal"
    "protobufList"
    "-frequency"
    "30s"
    "-pollJitterPct"
    "0"
    "-timeout"
    "5s"
    "-s3Bucket"
    "xtcp2-records"
    "-s3ParquetFlushBytes"
    "67108864"
    "-s3FlushInterval"
    "5s"
    "-s3FlushJitterPct"
    "0"
    "-listener=name=golden,serves=metrics,address=${goldenPromSocket},tokenFile=${vmListenerTokenFile}"
    "-enrichContainer"
    "-enrichNic"
    "-populateNsid"
  ]
  # The golden flavor adds locality and ASN over goldenAsnDb; the families
  # check keeps the base args.
  # The 5s refresh lets the capture's uplink_follows_metric row see a route
  # swap re-read within a poll (refreshUplinks).
  ++ lib.optionals isS3ParquetGolden [
    "-enrichLocality"
    "-localityRefreshInterval"
    "5s"
    "-enrichAsn"
    "-asnDbPath"
    "${goldenAsnDb}"
    "-ipmetaBootstrapPath"
    ""
    "-ipmetaCachePath"
    "/run/xtcp2/golden-asn.lookup.parquet.zst"
  ];

  # The golden capture's ASN artifact, built here from documentation
  # prefixes only (the golden-remote netns in golden-workload.sh), so
  # -enrichAsn resolves without a feed or the internet. The columns are the
  # ones pkg/ipasn reads.
  goldenAsnPrefixes = [
    {
      prefix = "203.0.113.0/24";
      asn = 64500;
      owner = "fixture-net";
    }
    {
      prefix = "2001:db8:113::/48";
      asn = 64501;
      owner = "fixture-net6";
    }
  ];
  goldenAsnDb = pkgs.runCommand "xtcp2-golden-asn.parquet" { nativeBuildInputs = [ pkgs.duckdb ]; } ''
    export HOME=$TMPDIR
    duckdb -c "COPY (SELECT prefix, asn::UINTEGER AS asn, network_owner FROM (VALUES ${
      lib.concatMapStringsSep ", " (
        p: "('${p.prefix}', ${toString p.asn}, '${p.owner}')"
      ) goldenAsnPrefixes
    }) t(prefix, asn, network_owner)) TO '$out' (FORMAT parquet)"
  '';

  # The golden flavor's NICs. virtio-net reports no speed unless told
  # (drivers/net/virtio_net.c), so eth0 gets 10000. A second uplink, an
  # emulated e1000e on its own restricted SLiRP net, gives a PCI vendor and
  # device, a firmware version and a bus address; its default route (below)
  # has the higher metric, so DefaultUplinks lists it second.
  goldenUplink2Mac = "02:00:00:00:10:02";
  goldenErnic = lib.optionalAttrs (ernic != null) (import ./golden-ernic.nix { inherit ernic; });
  goldenErnicNics = goldenErnic.nics or [ ];
  # ERNIC_* lines for the golden scripts; none without ernic, which skips
  # the ernic workload and its ROWs.
  shellVars =
    vars: lib.concatStrings (lib.mapAttrsToList (k: v: "${k}=${lib.escapeShellArg v}\n") vars);
  goldenErnicWorkloadEnv = shellVars (goldenErnic.workloadEnv or { });
  goldenErnicCaptureEnv = shellVars (goldenErnic.captureEnv or { });
  goldenNicArgs = lib.optionals (ernic != null) (ernic.nics.qemuArgs goldenErnicNics) ++ [
    "-global"
    "virtio-net-pci.speed=10000"
    "-global"
    "virtio-net-pci.duplex=full"
    "-netdev"
    "user,id=up2,restrict=on,net=10.0.3.0/24"
    "-device"
    "e1000e,netdev=up2,mac=${goldenUplink2Mac},romfile="
  ];

  goldenWorkloadScript = pkgs.writeShellApplication {
    name = "xtcp2-golden-workload";
    runtimeInputs = with pkgs; [
      coreutils
      docker
      ethtool
      gawk
      gnugrep
      iproute2
      iputils
      kmod
      procps
      systemd
      tcpdump
      util-linux
    ];
    text = ''
      IMAGE=xtcp2-tcp-stress:latest
      CONTAINERS=${toString goldenContainers}
      SOCKETS=${toString goldenSockets}
      TCP_SERVER=${xtcp2AllPackage}/bin/tcp_server
      TCP_CLIENT=${xtcp2AllPackage}/bin/tcp_client
      BULK_CC="${goldenBulkCc}"
      ${goldenErnicWorkloadEnv}
    ''
    + builtins.readFile ./scripts/golden-workload.sh;
  };

  goldenCaptureScript = pkgs.writeShellApplication {
    name = "xtcp2-golden-capture";
    runtimeInputs = with pkgs; [
      coreutils
      curl
      docker
      duckdb
      ethtool
      gawk
      gnugrep
      gnutar
      gzip
      iproute2
      jq
      rclone
      systemd
      tcpdump
      util-linux
    ];
    text = ''
      PROM_SOCKET=${goldenPromSocket}
      TOKEN_FILE=${vmListenerTokenFile}
      BUCKET=xtcp2-records
      CONTAINERS=${toString goldenContainers}
      SOCKETS=${toString goldenSockets}
      FLAVOR=${xtcp2Package.pname or xtcp2Package.name}
      TCP_CLIENT=${xtcp2AllPackage}/bin/tcp_client
      BULK_CC="${goldenBulkCc}"
      ERR_TAG=GOLDEN_ERR
      ${goldenErnicCaptureEnv}
    ''
    + builtins.readFile ./scripts/golden-common.sh
    + builtins.readFile ./scripts/golden-capture.sh;
  };

  # s3parquet-families: the golden harness over sockets of each family.
  familiesSockets = 4;
  familiesWorkloadScript = pkgs.writeShellApplication {
    name = "xtcp2-families-workload";
    runtimeInputs = with pkgs; [
      coreutils
      docker
      iproute2
      systemd
      util-linux
    ];
    text = ''
      IMAGE=xtcp2-tcp-stress:latest
      SOCKETS=${toString familiesSockets}
      TCP_SERVER=${xtcp2AllPackage}/bin/tcp_server
      TCP_CLIENT=${xtcp2AllPackage}/bin/tcp_client
    ''
    + builtins.readFile ./scripts/tcp-families-workload.sh;
  };
  familiesCheckScript = pkgs.writeShellApplication {
    name = "xtcp2-families-check";
    runtimeInputs = with pkgs; [
      coreutils
      curl
      docker
      duckdb
      gawk
      gnugrep
      iproute2
      rclone
      systemd
      util-linux
    ];
    text = ''
      PROM_SOCKET=${goldenPromSocket}
      TOKEN_FILE=${vmListenerTokenFile}
      BUCKET=xtcp2-records
      SOCKETS=${toString familiesSockets}
      ERR_TAG=FAMILIES_ERR
    ''
    + builtins.readFile ./scripts/golden-common.sh
    + builtins.readFile ./scripts/tcp-families-check.sh;
  };

  # Args for the SECOND xtcp2 instance in the clickhouse-pipeline-parquet
  # flavor. The primary instance writes to kafka (xtcp2ClickPipeArgs);
  # this one writes parquet to the same in-VM Garage so ClickHouse can
  # read both paths. Different prom + grpc ports so the two instances
  # don't clash. 256 KiB flush threshold gives parquet turnover within
  # the 5-10 min boot exercise window (production deployments would
  # raise this to the 63 MiB default).
  xtcp2ClickPipeParquetArgs = [
    "-dest"
    "s3parquet:http://127.0.0.1:9000"
    # The in-VM Garage fixture is plaintext http; xtcp2 refuses that without the opt-in.
    "-s3AllowInsecure"
    "-marshal"
    "protobufList"
    "-frequency"
    "5s"
    "-timeout"
    "2s"
    "-s3Bucket"
    "xtcp2-records"
    "-s3AccessKey"
    "xtcp2test"
    "-s3SecretKey"
    "xtcp2testsecretkey"
    "-s3ParquetFlushBytes"
    "262144"
  ]
  ++ mkTcpListenerArgs 9089 8890;

  # Both the basic and coverage flavors override the default dest. The
  # default in cmd/xtcp2 is `kafka:redpanda-0:9092` which makes the kafka
  # destination factory read /xtcp_flat_record.proto — that file lives
  # in the source tree, never inside the stripped VM, so the daemon
  # crashes during init and systemd never lets the prom listener stay up
  # long enough for the self-test to scrape it. `-dest null` sidesteps
  # the proto read entirely.
  xtcp2BasicArgs = [
    "-dest"
    "null"
    "-frequency"
    "2s"
    "-timeout"
    "1s"
  ];

  # Where the minimal flavor writes its jsonl records (daemon file dest) and
  # where the OUTPUT_CONTENT self-test check reads them back. Both xtcp2 and
  # the self-test run as root, so a 0600 file under /var/log is readable.
  fileOutputPath = "/var/log/xtcp2.jsonl";

  # Where the events export writes when the flavor turns it on: the
  # -eventsDest file: path (EXD's v1 sink, beside the record file dest —
  # both root-owned 0600 under /var/log, readable by the self-test). The
  # interface-naming flavor's EVENTS_EXPORT check reads it back.
  eventsExportPath = "/var/log/xtcp2-events.bin";

  # socket-sink flavors: stream jsonl records over the raw socket destination
  # (tcp/udp/unix/unixgram) to the in-VM ncat receiver. For inet dests,
  # `localhost` (dual-stack) resolves to 127.0.0.1 AND ::1 and the sink listens
  # on [::], so whichever family Go's resolver picks reaches it.
  xtcp2SocketSinkArgs = [
    "-dest"
    socketSinkDest
    "-marshal"
    "jsonl"
    "-frequency"
    "2s"
    "-timeout"
    "1s"
  ];

  # minimal (lifecycle) flavor: same fast cadence as basic, but write records
  # as jsonl to a file so the self-test's OUTPUT_CONTENT check can validate the
  # daemon's serialized output (jsonl marshaller → file destination → record
  # field population). Soak deliberately stays on `-dest null` (a file dest
  # would grow unbounded over a multi-hour soak). The file is small over the
  # ~90 s self-test (2 s cadence, tiny records).
  xtcp2FileArgs = [
    "-dest"
    "file:${fileOutputPath}"
    "-marshal"
    "jsonl"
    "-frequency"
    "2s"
    "-timeout"
    "1s"
  ];

  # UDS security flavor: the default metrics socket (the shape xtcp2 serves
  # with no -listener) and the documented gRPC socket, both 0600 with the
  # test token; the gRPC socket splits read and admin, with the same token
  # file for both.
  xtcp2UdsSecurityArgs = xtcp2FileArgs ++ [
    "-listener=name=metrics,serves=health+metrics+metrics-detail,address=${udsPromSocket},tokenFile=${vmListenerTokenFile}"
    "-listener=name=grpc,serves=grpc-read+grpc-admin,address=${udsGrpcSocket},tokenFile=${vmListenerTokenFile},adminTokenFile=${vmListenerTokenFile}"
    "-listenerAuthFailureJitterMin"
    "0s"
    "-listenerAuthFailureJitterMax"
    "0s"
  ];

  # Phase E: xtcp2 produces directly into the in-VM redpanda. external
  # advertise addr is localhost:19092 so we dial that. -topic matches
  # the clickhouse kafka-engine table's kafka_topic_list. -xtcpProtoFile
  # overrides the hardcoded /xtcp_flat_record.proto default so we can
  # point at the proto NixOS dropped under /etc (see environment.etc
  # block below).
  xtcp2ClickPipeArgs = [
    "-dest"
    "kafka:localhost:19092"
    "-topic"
    clickPipeKafkaTopic
    "-marshal"
    "protobufList"
    "-xtcpProtoFile"
    "/etc/xtcp2/xtcp_flat_record.proto"
    "-frequency"
    "5s"
    "-timeout"
    "2s"
    "-kafkaSchemaUrl"
    "http://localhost:18081"
  ];

  # Metadata-enrichment flags (best-effort, non-fatal). Turned on for the plain
  # clickhouse-pipeline flavor so the ENRICH_* self-test checks can assert the
  # enrichers reach ClickHouse end-to-end (see self-test.nix runEnrichCheck):
  #   -enrichContainer : map each socket's netns → owning docker container via
  #                      the Docker Engine API (/run/docker.sock), stamping
  #                      container_id/name/image. dockerd is already up on this
  #                      flavor (needsDocker), and the redpanda/clickhouse
  #                      containers provide real container netns to discover.
  #   -enrichNic       : read the uplink NIC identity (driver/model/pci/…) from
  #                      sysfs+ethtool. The VM's virtio_net primary NIC populates
  #                      uplink1_nic_driver — the most reliable enrichment check.
  #   -enrichLldp      : read LLDP neighbors from lldpd's control socket
  #                      (/run/lldpd.socket) once at startup. A single VM has no
  #                      neighbor, so this only proves the read is wired + non-
  #                      fatal; -lldpdVersionHint pins the 1.0.22 struct layout
  #                      (pkg/lldp Layout1_0_22) matching the pinned nixpkgs
  #                      lldpd so auto-detect can't guess wrong.
  #   -populateNsid    : best-effort NETNSA_NSID into the nsid column.
  # Socket paths are left at their defaults (docker /run/docker.sock, lldpd
  # /run/lldpd.socket) which match the NixOS services below.
  xtcp2EnrichArgs = [
    "-enrichContainer"
    "-enrichNic"
    "-enrichLldp"
    "-lldpdVersionHint"
    "1.0.22"
    "-populateNsid"
  ];

  # Plain clickhouse-pipeline flavor: kafka pipeline + metadata enrichment.
  xtcp2ClickPipeEnrichArgs = xtcp2ClickPipeArgs ++ xtcp2EnrichArgs;

  # clickhouse-pipeline-rate flavor: same kafka pipeline, but poll jitter is
  # DISABLED so each measurement window's poll count is exactly window/frequency.
  # The rate monitor predicts expected rows = sockets_per_poll × (window/freq)
  # and asserts ClickHouse matches within tolerance — jitter's ±20% cadence
  # variance would defeat that tight prediction. The rate *behavior* is
  # identical; only the variance is removed. The monitor overrides -frequency
  # at runtime via xtcp2ctl, so the 5s here is just the pre-baseline cadence.
  xtcp2ClickPipeRateArgs = xtcp2ClickPipeArgs ++ [
    "-pollJitterPct"
    "0"
  ];

  # clickhouse-pipeline-stress: same kafka pipeline, but enable container-id
  # resolution so records from the tcp-stress load containers carry their
  # docker container_id/runtime (resolved from the socket's cgroup v2 id via
  # pkg/cgroupid). The stress monitor asserts distinct container_ids land in
  # ClickHouse — the enrichment analog of the netns-diversity check.
  xtcp2ClickPipeStressArgs = xtcp2ClickPipeArgs ++ [
    "-resolveContainerId"
  ];

  # nats-pipeline-stress: the same daemon settings as clickhouse-pipeline-stress.
  xtcp2NatsPipeStressArgs = [
    "-dest"
    "nats:127.0.0.1:4222"
    "-topic"
    clickPipeKafkaTopic
    "-marshal"
    "protobufList"
    "-frequency"
    "5s"
    "-timeout"
    "2s"
    "-resolveContainerId"
  ];

  # clickhouse-http flavor: xtcp2 inserts DIRECTLY into ClickHouse over HTTP,
  # no Kafka. The http dest POSTs the marshalled batch to the VERBATIM -dest
  # URL (destinations_http.go), so the whole ClickHouse insert is baked into
  # -dest: the INSERT query, FORMAT ProtobufList, the existing format_schema
  # mount (same .proto the kafka-engine table uses), and auth via &password.
  # Spaces are '+'-encoded, not %20. ExecStart is now escaped
  # (nix/lib/xtcp2-exec-start.nix doubles '%'), so %20 would survive too, but
  # '+' predates that and still works: ClickHouse's HTTP
  # interface decodes '+' as space in the query param, and Go's url.Parse keeps
  # '+' literal in the raw query, so it round-trips. protobufList matches by
  # field NUMBER via the schema (avoids JSONEachRow column-name mismatch).
  # Inserts land in the base MergeTree xtcp.xtcp_flat_records (independent of
  # the idle kafka table + MV). CH HTTP is published at localhost:18123.
  # `localhost` (dual-stack) resolves to both 127.0.0.1 and ::1; ClickHouse
  # binds 0.0.0.0 + :: (config.d/listen.xml), so whichever family Go's resolver
  # picks reaches ClickHouse through the docker -p forward.
  xtcp2ClickHttpArgs = [
    "-dest"
    "http://localhost:18123/?query=INSERT+INTO+xtcp.xtcp_flat_records+FORMAT+ProtobufList&format_schema=xtcp_flat_record.proto:XtcpFlatRecord&password=${clickPipeChPassword}"
    "-marshal"
    "protobufList"
    "-frequency"
    "5s"
    "-timeout"
    "2s"
  ];

  xtcp2CoverageArgs =
    xtcp2BasicArgs
    # sink=coverage-iouring adds -ioUring so the netlinkerIoUring code
    # path runs (otherwise 0% covered; the syscall variant runs by default).
    ++ lib.optionals isCoverageIoUring [ "-ioUring" ];

  # s3parquet flavor: write Parquet straight to Garage. Lifecycle-test
  # threshold dropped to 1 MiB so a 90 s boot exercise actually triggers
  # a finalize+upload; production default (set via
  # S3_PARQUET_FLUSH_BYTES=0) is 63 MiB.
  xtcp2S3ParquetArgs = [
    "-dest"
    "s3parquet:http://127.0.0.1:9000"
    # The in-VM Garage fixture is plaintext http; xtcp2 refuses that without the opt-in.
    "-s3AllowInsecure"
    "-marshal"
    "protobufList"
    "-frequency"
    "2s"
    "-timeout"
    "1s"
    "-s3Bucket"
    "xtcp2-records"
    "-s3AccessKey"
    "xtcp2test"
    "-s3SecretKey"
    "xtcp2testsecretkey"
    "-s3ParquetFlushBytes"
    "1048576"
    # A shallow upload queue, so the self-test's S3 outage (Check 14c)
    # overflows it within a few polls.
    "-s3QueueDepth"
    "2"
    # Spill failed objects to disk (Check 14d), and flush every ~10s so the
    # outage finalizes a few objects to spill.
    "-s3SpillDir"
    "/var/lib/xtcp2/s3spill"
    "-s3FlushInterval"
    "10s"
  ];

  # The three broker flavors (valkey/nats/nsq) share one arg shape: publish
  # each poll's records to <dest> on <topic> as protobufList, 2s poll / 1s
  # timeout. protobufList keeps them consistent with the other flavors; the
  # self-test counts delivered messages, independent of payload encoding.
  # -topic maps to config.Topic (the pub/sub channel / subject / nsq topic).
  mkBrokerArgs =
    {
      dest,
      topic,
    }:
    [
      "-dest"
      dest
      "-marshal"
      "protobufList"
      "-topic"
      topic
      "-frequency"
      "2s"
      "-timeout"
      "1s"
    ];

  # valkey: xtcp2 PUBLISHes to the Valkey pub/sub channel `valkeyTopic`.
  valkeyTopic = "xtcp2-records";
  xtcp2ValkeyArgs = mkBrokerArgs {
    dest = "valkey:127.0.0.1:6379";
    topic = valkeyTopic;
  };

  # nats: xtcp2 PUBLISHes to the NATS subject `natsTopic`.
  natsTopic = "xtcp2-records";
  xtcp2NatsArgs = mkBrokerArgs {
    dest = "nats:127.0.0.1:4222";
    topic = natsTopic;
  };

  # nsq: xtcp2 PUBLISHes to the nsq topic `nsqTopicName`; the in-VM nsq_tail
  # consumer reads them on `nsqChannelName`.
  nsqTopicName = "xtcp2-records";
  nsqChannelName = "selftest";
  xtcp2NsqArgs = mkBrokerArgs {
    dest = "nsq:127.0.0.1:4150";
    topic = nsqTopicName;
  };
in
(nixpkgs.lib.nixosSystem {
  inherit pkgs;

  modules = [
    microvm.nixosModules.microvm
    ../modules/xtcp2-service.nix
  ]
  ++ extraModules
  ++ lib.optional (isS3ParquetGolden && ernic != null) (ernic.nics.guestConfig goldenErnicNics)
  ++ lib.optionals isAnyS3Parquet s3ParquetModules
  ++ lib.optionals isValkey valkeyModules
  ++ lib.optionals isNats natsModules
  ++ lib.optionals isNsq nsqModules
  ++ [
    (
      { config, ... }:
      {
        system.stateVersion = "26.05";
        networking.hostName = vmId.hostname;

        # Trim VM surface area
        documentation.enable = false;
        documentation.man.enable = false;
        documentation.doc.enable = false;
        documentation.info.enable = false;
        documentation.nixos.enable = false;
        security.polkit.enable = false;
        services.udisks2.enable = false;
        programs.command-not-found.enable = false;
        fonts.fontconfig.enable = false;
        nix.enable = false;
        xdg.mime.enable = false;
        hardware.enableRedistributableFirmware = false;
        boot.supportedFilesystems = lib.mkForce [
          "vfat"
          "ext4"
        ];

        # When microvm.forwardPorts maps host → guest, the NixOS
        # firewall on the guest still has to allow the inbound packet.
        # Open the same set of ports that forwardPorts above covers,
        # gated by the same flavor predicates. Default firewall in
        # NixOS is enabled and blocks everything but ssh, so without
        # these `curl 127.0.0.1:18123` from the host gets a TCP RST.
        networking.firewall.allowedTCPPorts =
          lib.optionals (isTcpStress || isAnyClickPipe || isAnyS3Parquet) [
            9088 # xtcp2 prometheus
            8889 # xtcp2 grpc
          ]
          ++ lib.optional isTcpStress 9090 # in-VM Prometheus
          ++ lib.optionals isAnyS3Parquet [
            9000 # Garage S3 API
          ]
          ++ lib.optionals isS3ParquetLong [
            14040 # Pyroscope OSS UI + ingest
          ]
          ++ lib.optionals isAnyClickPipe [
            18123 # clickhouse HTTP
            19001 # clickhouse native
            19092 # redpanda kafka external
            19644 # redpanda admin
            18081 # schema registry
            3000 # grafana
            9090 # prometheus (host accesses via :19090 → guest :9090)
          ]
          ++ lib.optionals isClickPipeParquet [
            # Second xtcp2 instance's prom + grpc endpoints (parquet path).
            9089
            8890
          ];

        microvm = {
          hypervisor = "qemu";
          mem = if isNlcapWorkbench then cfg.nlcapWs.mem else effectiveMem;
          # The workbench runs `-j N` rows at once, each a tcpdump, the
          # command and the helper's filtering; at 2 vCPUs -j 4 measured
          # 0.95 s a row. See constants.nix nlcapWs.
          vcpu =
            if isNlcapWorkbench then
              cfg.nlcapWs.vcpu
            else if isSocketScale then
              cfg.vcpuSocketScale
            else
              cfg.vcpu;
          cpu = if cfg.useKvm then null else cfg.qemuCpu;
          # Default: no disk. /var/lib/docker lives on the root tmpfs.
          # For clickhouse-pipeline this proved a problem at hour ~1
          # of a 12h run: clickhouse_db's MergeTree storage saturated
          # the tmpfs cap, threw NOT_ENOUGH_SPACE 700+ times, the
          # kafka_engine couldn't commit offsets, back-pressure froze
          # xtcp2's producer, row count plateaued at ~18k. Fix: give
          # docker its own ext4 disk on the host so /var/lib/docker
          # gets real (not RAM) bytes. 16 GiB covers a 24h soak with
          # MergeTree compression (~3.6 GiB / 24h) + dockerd working
          # set + redpanda topic data (kept for 10 min, see
          # clickPipeUpScript). The earlier 8 GiB hit 99 % at T+22h of a
          # 24h soak, when redpanda still kept everything.
          volumes =
            lib.optionals isAnyClickPipe [
              {
                # User-writable path so microvm-run can autoCreate the
                # image without sudo. /tmp is RAM-backed on most distros
                # but big enough for the 16 GiB image; if you want
                # cross-boot persistence move this to ~/.cache or a
                # mounted disk and add `microvm.preStart` to mkdir.
                # Its own file, so the two ClickHouse versions never share a data dir.
                image =
                  if isNatsPipeStress then
                    constants.natsPipeDockerImg
                  else
                    constants.clickPipeDockerImg;
                mountPoint = "/var/lib/docker";
                size = 16384;
                autoCreate = true;
                fsType = "ext4";
                label = "xtcp2dock";
              }
            ]
            ++ lib.optionals isClickPipeParquet [
              {
                # Dedicated disk for Garage data in the mixed
                # clickhouse-pipeline-parquet flavor. Default
                # garage-bucket-bootstrap.nix puts /var/lib/s3 on
                # a 512 MiB tmpfs — fine for short smokes, ran out
                # at T+22h of a 24h soak (the parquet path uploads
                # ~10 MiB/min sustained → 14 GiB over 24h). 16 GiB
                # ext4 disk covers a full 24h with margin; sparse
                # file so disk space on the host is consumed
                # incrementally.
                image = "/tmp/xtcp2-microvm-clickhouse-pipeline-s3.img";
                mountPoint = "/var/lib/s3";
                size = 16384;
                autoCreate = true;
                fsType = "ext4";
                label = "xtcp2s3";
              }
            ]
            ++ lib.optionals isS3ParquetStress [
              {
                # s3parquet-stress spawns the tcp-stress load containers, so it
                # needs dockerd on a real disk for /var/lib/docker (the load
                # image + 20 containers) — same rationale as the clickpipe
                # docker disk above. Own image path so flavors never share
                # state (a reused image once skipped ClickHouse initdb and
                # corrupted the docker image store).
                image = "/tmp/xtcp2-microvm-s3parquet-stress-docker.img";
                mountPoint = "/var/lib/docker";
                size = 16384;
                autoCreate = true;
                fsType = "ext4";
                label = "xtcp2s3pdock";
              }
              {
                # Dedicated disk for the Garage parquet objects. Bounded by the
                # ~1h retention cleanup (xtcp2-s3parquet-retention.service), so
                # 16 GiB is ample steady-state headroom; sparse file, grown
                # incrementally. The disk guard asserts it never saturates.
                image = "/tmp/xtcp2-microvm-s3parquet-stress-s3.img";
                mountPoint = "/var/lib/s3";
                size = 16384;
                autoCreate = true;
                fsType = "ext4";
                label = "xtcp2s3pdat";
              }
            ];
          interfaces = [
            {
              type = "user";
              id = "eth0";
              mac = "02:00:00:00:10:01";
            }
          ];
          # Host → guest port forwards via qemu's SLiRP hostfwd. Only
          # applies when the interface is `type = "user"` (which it is
          # for every flavor here). Each entry maps a host port to the
          # SAME guest port — so e.g. `curl 127.0.0.1:18123` on the
          # host hits clickhouse's HTTP endpoint inside the VM, which
          # the docker `-p 18123:8123` mapping then routes into the
          # clickhouse container.
          forwardPorts =
            lib.optionals (isTcpStress || isAnyClickPipe || isAnyS3Parquet) [
              # xtcp2 daemon's prometheus + grpc endpoints — same on
              # every flavor that runs xtcp2 with networking surface.
              {
                from = "host";
                host.port = 9088;
                guest.port = 9088;
              }
              {
                from = "host";
                host.port = 8889;
                guest.port = 8889;
              }
            ]
            ++ lib.optionals isAnyS3Parquet [
              # Garage S3 API (9000) — lets a host-side S3 client (rclone,
              # aws s3) reach the in-VM bucket from the dev box. Garage has
              # no web console, so there is no console forward.
              {
                from = "host";
                host.port = 9000;
                guest.port = 9000;
              }
            ]
            ++ lib.optionals (isS3ParquetLong || isS3ParquetStress || isS3ParquetLowfreq) [
              # Pyroscope UI on the long-soak / stress flavors so operators can
              # open http://127.0.0.1:14040 from the host and inspect
              # the live profile. Port shifted off the canonical 4040
              # because pyroscope was failing to bind it inside the
              # VM (still investigating; alternate port lets the run
              # proceed).
              {
                from = "host";
                host.port = 14040;
                guest.port = 14040;
              }
            ]
            ++ lib.optionals isTcpStress [
              # in-VM Prometheus server for the tcp-stress flavor. Host side
              # shifted to 19090 (guest stays 9090) so it doesn't collide with
              # a Prometheus already running on the dev box's :9090 — qemu
              # refuses to start if the hostfwd port is taken. Matches the
              # clickpipe convention (host :19090 → guest :9090).
              {
                from = "host";
                host.port = 19090;
                guest.port = 9090;
              }
            ]
            ++ lib.optionals isAnyClickPipe [
              # ClickHouse HTTP (clickhouse-client uses it via 8123,
              # native via 9000; the docker run publishes them on 18123
              # and 19001 respectively to avoid clashing with anything
              # else on the VM).
              {
                from = "host";
                host.port = 18123;
                guest.port = 18123;
              }
              {
                from = "host";
                host.port = 19001;
                guest.port = 19001;
              }
              # Redpanda external Kafka API + admin + schema registry.
              {
                from = "host";
                host.port = 19092;
                guest.port = 19092;
              }
              {
                from = "host";
                host.port = 19644;
                guest.port = 19644;
              }
              {
                from = "host";
                host.port = 18081;
                guest.port = 18081;
              }
              # Grafana on the VM host (not in docker). Use host:13000
              # (instead of :3000) because :3000 is a popular dev-server
              # default that often clashes — your host may have its
              # own Grafana / next.js / etc. already there.
              {
                from = "host";
                host.port = 13000;
                guest.port = 3000;
              }
              # Prometheus inside the VM is reachable to Grafana via
              # 127.0.0.1:9090 internally — host-side access via
              # 19090 (avoiding the common :9090 clash).
              {
                from = "host";
                host.port = 19090;
                guest.port = 9090;
              }
            ]
            ++ lib.optionals isNlcapWorkbench [
              # The workbench's sshd, on loopback only: the key is the only
              # credential, and nothing off this host has any business here.
              {
                from = "host";
                host.address = "127.0.0.1";
                host.port = cfg.nlcapWs.sshPort;
                guest.port = 22;
              }
            ]
            ++ lib.optionals isClickPipeParquet [
              # Second xtcp2 instance's prom + grpc — the secondary
              # parquet-writing instance binds these (encoded in
              # xtcp2ClickPipeParquetArgs). Host curl :9089/metrics
              # shows the s3parquet upload counter directly.
              {
                from = "host";
                host.port = 9089;
                guest.port = 9089;
              }
              {
                from = "host";
                host.port = 8890;
                guest.port = 8890;
              }
            ];
          shares = [
            {
              source = "/nix/store";
              mountPoint = "/nix/store";
              tag = "nix-store";
              proto = "9p";
            }
          ];
          qemu = {
            serialConsole = false;
            machine = cfg.qemuMachine;
            package = pkgs.qemu_kvm;
            extraArgs = [
              "-name"
              "${vmId.hostname},process=${vmId.hostname}"
              "-serial"
              "tcp:127.0.0.1:${toString vmId.serialPort},server,nowait"
              "-device"
              "virtio-serial-pci"
              "-chardev"
              "socket,id=virtcon,port=${toString vmId.virtioPort},host=127.0.0.1,server=on,wait=off"
              "-device"
              "virtconsole,chardev=virtcon"
              "-append"
              (builtins.concatStringsSep " " (
                [
                  "console=ttyS0,115200"
                  "console=hvc0"
                  "reboot=t"
                  "panic=-1"
                  "loglevel=4"
                  "init=${config.system.build.toplevel}/init"
                ]
                ++ config.boot.kernelParams
              ))
            ]
            # The lacp pair's two dgram links; empty for every other flavor.
            ++ lacpNicArgs
            ++ lib.optionals isS3ParquetGolden goldenNicArgs
            # The workbench's ephemeral ssh key. A relative path, resolved in
            # the directory the host CLI starts qemu from (its state dir), so
            # the key is chosen at `up` time and never baked into the runner.
            ++ lib.optionals isNlcapWorkbench [
              "-fw_cfg"
              "name=opt/xtcp2/authorized_keys,file=authorized_keys"
            ];
          };
        };

        boot.kernelPackages = pkgs.linuxPackages_latest;
        # The workbench and the goip-parity guest add the RPL and IOAM6
        # lwtunnels, which the stock kernel lacks (its `encap rpl` and
        # `encap ioam6` are ENOTSUP): the workbench so the lwtenc family can
        # capture them (NC8-T01 in docs/netlink/goip-parity-next.md), the
        # parity guest so its rpl and ioam6 rows install (NX9-T01). One
        # patch, so both build the same kernel. Same version, so the corpus
        # directory does not move; every other flavor keeps the stock kernel.
        boot.kernelPatches =
          lib.optionals (isNlcapWorkbench || isGoipParity) [
            {
              name = "nlcap-lwtunnels";
              patch = null;
              structuredExtraConfig = with lib.kernel; {
                IPV6_RPL_LWTUNNEL = yes;
                IPV6_IOAM6_LWTUNNEL = yes;
              };
            }
          ]
          # The genl-clones arc captures the vdpa genl family hardware-free.
          # The base kernel has VDPA=m but not the software simulator, so the
          # workbench adds vdpa_sim_net: a mgmtdev registered at module_init
          # (drivers/vdpa/vdpa_sim/vdpa_sim_net.c) off which `vdpa dev add`
          # creates a software device, with nothing to simulate. VDPA_SIM_NET
          # selects VDPA_SIM; VDPA (the genl core) is already a module.
          # VDPA_SIM depends on RUNTIME_TESTING_MENU (off in the base config),
          # so that menu must be turned on or both options are dropped as
          # unmet-dependency ("unused") symbols.
          ++ lib.optionals isNlcapWorkbench [
            {
              name = "nlcap-vdpa-sim";
              patch = null;
              structuredExtraConfig = with lib.kernel; {
                # nixpkgs' common-config pins this off; force it on so the
                # VDPA_SIM symbols below are reachable.
                RUNTIME_TESTING_MENU = lib.mkForce yes;
                # Turning the test menu on lets nixpkgs' autoModules answer "m"
                # to every test symbol it unhides. TEST_KALLSYMS's build-time
                # GEN step runs gen_test_kallsyms.sh, whose /usr/bin/env shebang
                # is absent in the sandbox (exit 126), so pin it off explicitly.
                TEST_KALLSYMS = no;
                VDPA_SIM = module;
                VDPA_SIM_NET = module;
              };
            }
          ];
        boot.kernelParams = [
          "console=ttyS0,115200"
          "console=hvc0"
          "systemd.default_standard_error=journal+console"
          "systemd.show_status=true"
        ];
        boot.initrd.availableKernelModules = [
          "9p"
          "9pnet"
          "9pnet_virtio"
          "virtio_pci"
          "virtio_console"
        ];
        boot.initrd.systemd.emergencyAccess = true;

        # netlink + io_uring sysctls
        boot.kernel.sysctl = {
          # io_uring availability is gated by kernel.io_uring_disabled on newer kernels
          "kernel.io_uring_disabled" = 0;
        };

        # xtcp2 discovers namespaces via the /proc/<pid>/ns/net scan
        # (Method B), but its name resolver still reads /run/netns/ and
        # /run/docker/netns/ to map a discovered inode to a best-effort
        # bind-mount NAME (xtcp2 now tolerates these dirs being absent —
        # pkg/xtcp/init.go). Pre-create BOTH in every flavor so name
        # resolution works and the self-test's Check 10 (NS_DOCKER) has a
        # target to bind-mount into. Creating an empty /run/docker/netns/
        # doesn't pull docker in — the daemon just reads an empty dir.
        systemd.tmpfiles.rules = [
          "d /run/netns 0755 root root -"
          "d /run/docker 0755 root root -"
          "d /run/docker/netns 0755 root root -"
        ]
        ++ lib.optionals isCoverage [
          "d ${coverDir} 0755 root root -"
        ]
        ++ lib.optionals isGoipParity [
          "d /run/nlcap-ws 0755 root root -"
          "L+ /run/nlcap-ws/lwt_bpf.o - - - - ${nlcapLwtBpf}/lwt_bpf.o"
        ];

        # GOCOVERDIR for the coverage-instrumented xtcp2 build. The runtime
        # writes covcounters.* + covmeta files into this directory on clean
        # exit (SIGTERM via systemctl stop). The self-test scrapes those
        # files between XTCP2_COVERAGE_DUMP_{START,END} markers.
        # GOCOVERDIR for coverage flavors + (clickhouse-pipeline) ordering after
        # the enricher sockets. Merged because isCoverage and isClickPipe are
        # mutually exclusive but both target systemd.services.xtcp2.
        systemd.services.xtcp2 = lib.mkMerge [
          { environment = xtcp2Environment; }
          (lib.mkIf isCoverage {
            environment.GOCOVERDIR = coverDir;
          })
          (lib.mkIf isUdsSecurity {
            environment = {
              LISTENER_AUTH_FAILURE_JITTER_MIN = "0s";
              LISTENER_AUTH_FAILURE_JITTER_MAX = "0s";
            };
          })
          # Order xtcp2 after lldpd + docker so the enricher sockets exist by the
          # time xtcp2 reads LLDP/container metadata at startup. Both reads are
          # best-effort, so this is about making the positive checks meaningful,
          # not correctness.
          (lib.mkIf isClickPipe {
            after = [
              "lldpd.service"
              "docker.service"
            ];
            wants = [ "lldpd.service" ];
          })
          # s3parquet-golden: the one poll must see the whole workload.
          (lib.mkIf isGoldenHarness {
            environment = {
              S3_ACCESS_KEY_FILE = "/etc/xtcp2/s3-access-key";
              S3_SECRET_KEY_FILE = "/etc/xtcp2/s3-secret-key";
            };
            after = [ "xtcp2-golden-workload.service" ];
            requires = [ "xtcp2-golden-workload.service" ];
          })
        ];

        # clickhouse-pipeline flavor: run lldpd so xtcp2's -enrichLldp has a real
        # control socket (/run/lldpd.socket) to read. The NixOS lldpd module
        # ships lldpd 1.0.22 (matching pkg/lldp Layout1_0_22 / -lldpdVersionHint
        # above). A single VM has no LLDP peer, so this only proves the read path
        # is wired and non-fatal — the ENRICH_LLDP self-test check asserts the
        # best-effort contract (socket present + daemon healthy + records
        # flowing), and ENRICH_BESTEFFORT_NEGATIVE proves a MISSING socket is
        # also non-fatal.
        services.lldpd.enable = lib.mkIf isClickPipe true;

        # Hold a live process inside a test network namespace before xtcp2
        # starts, so xtcp2's /proc/<pid>/ns/net scan (Method B) discovers it
        # and exercises netNamespaceInstance → openAndSetNSWithRetries →
        # openDefaultNetLinkSocket. NOTE: under Method B an empty
        # `ip netns add` (no process in the ns) is invisible to the /proc
        # scan — the namespace must hold a live process to be discovered — so
        # this keeps a `sleep infinity` running inside it, not a bare oneshot.
        # Otherwise those code paths stay at 0% even with coverage instrumentation.
        systemd.services.create-test-netns = lib.mkIf isCoverage {
          description = "Hold a live process in a test netns for xtcp2 coverage";
          wantedBy = [ "xtcp2.service" ];
          before = [ "xtcp2.service" ];
          after = [ "local-fs.target" ];
          serviceConfig = {
            Type = "simple";
            ExecStartPre = "${pkgs.iproute2}/bin/ip netns add xtcpcovns";
            ExecStart = "${pkgs.iproute2}/bin/ip netns exec xtcpcovns ${pkgs.coreutils}/bin/sleep infinity";
            ExecStopPost = "${pkgs.iproute2}/bin/ip netns delete xtcpcovns";
          };
        };

        environment.etc."xtcp2/listener-token" = {
          text = vmListenerToken;
          mode = "0600";
        };
        environment.etc."xtcp2/s3-access-key" = lib.mkIf isGoldenHarness {
          text = "xtcp2test";
          mode = "0400";
        };
        environment.etc."xtcp2/s3-secret-key" = lib.mkIf isGoldenHarness {
          text = "xtcp2testsecretkey";
          mode = "0400";
        };

        services.getty.autologinUser = "root";
        systemd.enableEmergencyMode = false;

        # The reason we're here: xtcp2 as a systemd unit.
        #
        # Except on the netlink-quiet flavors, where the daemon is the problem:
        # it polls RTM_GETLINK/GETADDR/GETROUTE on a timer, nlmon mirrors
        # every one of those datagrams, and what we are trying to record would
        # be lost in the daemon's own dump traffic. Those VMs run the capture
        # and nothing else.
        #
        # netlink-dump-capture and goip-parity take their captures inside
        # throwaway namespaces, so a per-netns tap would not see the daemon
        # anyway. It is disabled regardless: a quiet guest boots faster, and
        # the isolation should be the second line of defense rather than the
        # only one.
        services.xtcp2 = {
          enable = !isNetlinkQuiet && !isSocketScale;
          package = xtcp2Package;
          configFile = vmConfig;
          extraArgs =
            (
              if isCoverage then
                xtcp2CoverageArgs
              else if isClickPipeRate then
                # Rate test: kafka pipeline with poll jitter disabled for a
                # deterministic per-window poll count (see xtcp2ClickPipeRateArgs).
                xtcp2ClickPipeRateArgs
              else if isClickHttp then
                # Direct HTTP→ClickHouse: insert straight into CH over HTTP,
                # bypassing Kafka (must come before isAnyClickPipe, which it is
                # a member of, so it doesn't fall into the kafka-dest branch).
                xtcp2ClickHttpArgs
              else if isNatsPipeStress then
                xtcp2NatsPipeStressArgs
              else if isClickPipeStress then
                # Kafka pipeline + container-id resolution (before isAnyClickPipe).
                xtcp2ClickPipeStressArgs
              else if isClickPipe then
                # Plain kafka pipeline + metadata enrichment (container/nic/lldp/
                # nsid). Enrichers are best-effort; the ENRICH_* self-test checks
                # assert they reach ClickHouse. Must precede isAnyClickPipe (of
                # which isClickPipe is a member).
                xtcp2ClickPipeEnrichArgs
              else if isAnyClickPipe then
                # Phase E: produce to redpanda → clickhouse via kafka dest.
                # The mixed flavor uses these args for its primary xtcp2
                # instance (kafka path); a second instance writing parquet
                # is declared separately below.
                xtcp2ClickPipeArgs
              else if isS3Parquet then
                # s3parquet lifecycle flavor: 1 MiB flush threshold so the
                # 90 s boot exercise triggers a finalize+upload.
                xtcp2S3ParquetArgs
              else if isS3ParquetLong || isCapCheckFail then
                # s3parquet-long flavor: production 63 MiB flush threshold,
                # 10 s polling. Pairs with mkS3ParquetRunner.
                # capcheck-fail reuses the same args (so the daemon's
                # config is otherwise valid; the capability check is the
                # only thing that fails).
                xtcp2S3ParquetLongArgs
              else if isS3ParquetStress then
                # s3parquet-stress flavor: production parquet config under the
                # tcp-stress load containers. Pairs with mkS3ParquetStressRunner.
                xtcp2S3ParquetStressArgs
              else if isGoldenHarness then
                xtcp2S3ParquetGoldenArgs
              else if isS3ParquetLowfreq then
                # s3parquet-lowfreq: 1h poll + 2 sockets/container — timer-only
                # parquet flush. Reuses mkS3ParquetStressRunner.
                xtcp2S3ParquetLowfreqArgs
              else if isValkey then
                # valkey flavor: PUBLISH each poll's records to the in-VM Valkey
                # pub/sub channel; the self-test's subscriber counts deliveries.
                xtcp2ValkeyArgs
              else if isNats then
                # nats flavor: PUBLISH each poll's records to the in-VM NATS
                # subject; the self-test's subscriber counts deliveries.
                xtcp2NatsArgs
              else if isNsq then
                # nsq flavor: PUBLISH each poll's records to the in-VM nsqd topic;
                # the self-test reads nsqd's per-channel finish_count.
                xtcp2NsqArgs
              else if isInterfaceNaming then
                # interface-naming: jsonl to a file (so the IFNAME check can read
                # the enrich_socket_*_ifname fields) + the locality enricher, kept
                # current by -localityEvents. The 10m refresh is only the
                # listener's backstop, so it never runs inside the self-test: a
                # change xtcp2 sees (the veths if it raced ahead, the
                # LOCALITY_EVENTS check's address) has to come from the listener.
                # -enrichAsn against the collector-produced artifact; the 5s
                # -asnRefreshInterval is what picks the late-arriving file up (see
                # asnDbPath above).
                (
                  xtcp2FileArgs
                  ++ [
                    "-enrichLocality"
                    "-localityEvents"
                    "-localityRefreshInterval"
                    "10m"
                    "-eventsEnable"
                    "-eventsDest"
                    "file:${eventsExportPath}"
                    "-enrichAsn"
                    "-asnDbPath"
                    asnDbPath
                    "-asnRefreshInterval"
                    "5s"
                    "-ipmetaBootstrapPath"
                    ""
                    "-ipmetaCachePath"
                    asnCachePath
                  ]
                )
              else if isIpmetaBootstrap then
                (
                  xtcp2FileArgs
                  ++ [
                    "-enrichAsn"
                    "-asnDbPath"
                    ipmetaDbPath
                    "-asnRefreshInterval"
                    "5s"
                    "-ipmetaBootstrapPath"
                    ipmetaBootstrapPath
                    "-ipmetaCachePath"
                    ipmetaCachePath
                  ]
                )
              else if isMinimal then
                # minimal (lifecycle) writes jsonl to a file so OUTPUT_CONTENT
                # can validate the daemon's serialized output.
                xtcp2FileArgs
              else if isUdsSecurity then
                xtcp2UdsSecurityArgs
              else if isSocketSink then
                # socket-sink: stream jsonl over the raw tcp/udp/unix/unixgram
                # dest to the ncat sink.
                xtcp2SocketSinkArgs
              else
                # Soak reuses the basic args (`-dest null`, fast frequency).
                # The point of soak is namespace + netlink churn, not
                # downstream destination throughput.
                xtcp2BasicArgs
            )
            # golden: its own unix metrics listener only (see goldenPromSocket).
            ++ lib.optionals (!isUdsSecurity && !isGoldenHarness) (mkTcpListenerArgs cfg.promPort cfg.grpcPort);
          # capcheck-fail intentionally drops CAP_SYS_ADMIN. Anything
          # else gets the default full set.
          capabilities = lib.mkIf isCapCheckFail [
            "CAP_NET_ADMIN"
            "CAP_NET_RAW"
            "CAP_SYS_RESOURCE"
            # CAP_SYS_ADMIN omitted on purpose — startup capability
            # check should refuse to start with a clear diagnostic.
          ];
        };

        # Second xtcp2 instance for the mixed flavor: writes parquet
        # to Garage in parallel with the kafka-producing primary
        # instance above. Same caps, different prom + grpc ports
        # (encoded in xtcp2ClickPipeParquetArgs), no extra docker /
        # Garage setup needed (the bucket bootstrap module is already
        # imported by s3ParquetModules under isAnyS3Parquet).
        systemd.services.xtcp2-parquet = lib.mkIf isClickPipeParquet {
          description = "xtcp2 — TCP socket introspection (parquet sink, secondary instance)";
          after = [
            "network-online.target"
            "xtcp2-bucket-bootstrap.service"
          ];
          wants = [
            "network-online.target"
            "xtcp2-bucket-bootstrap.service"
          ];
          wantedBy = [ "multi-user.target" ];
          serviceConfig = {
            Type = "simple";
            ExecStart = xtcp2Exec.mkExecStart xtcp2Package xtcp2ClickPipeParquetArgs;
            Restart = "on-failure";
            RestartSec = "2s";
            User = "root";
            AmbientCapabilities = [
              "CAP_NET_ADMIN"
              "CAP_NET_RAW"
              "CAP_SYS_RESOURCE"
              "CAP_SYS_ADMIN"
            ];
            CapabilityBoundingSet = [
              "CAP_NET_ADMIN"
              "CAP_NET_RAW"
              "CAP_SYS_RESOURCE"
              "CAP_SYS_ADMIN"
            ];
            TasksMax = 8192;
            LimitNPROC = 8192;
            StandardOutput = "journal+console";
            StandardError = "journal+console";
          };
        };

        # Self-test oneshot. The self-test's check 1 retries `systemctl
        # is-active xtcp2` for 30 s, robust to xtcp2 starting directly at
        # boot or via a systemd.path gate. Skipped on long-running flavors
        # (soak / s3parquet-long), which run heartbeat services instead, and
        # on the netlink-quiet flavors, which have no xtcp2 to test and whose
        # whole point is a netlink-silent guest.
        systemd.services.xtcp2-self-test =
          lib.mkIf
            (
              !isSoak
              && !isS3ParquetLong
              && !isClickPipeRate
              && !isNetlinkQuiet
              && !isSocketScale
              # The golden capture stops xtcp2 itself, and the self-test's
              # scrapes would add sockets to the one poll it records.
              && !isGoldenHarness
            )
            {
              description = "xtcp2 microvm self-test";
              after = [
                "xtcp2.service"
                "multi-user.target"
              ];
              wants = [ "xtcp2.service" ];
              wantedBy = [ "multi-user.target" ];
              serviceConfig = {
                Type = "oneshot";
                RemainAfterExit = true;
                ExecStart = "${selfTest}/bin/xtcp2-self-test";
                StandardOutput = "journal+console";
                StandardError = "journal+console";
              };
            };

        # socket-sink flavors: an ncat receiver that appends everything xtcp2
        # streams over the raw socket destination (tcp/udp/unix/unixgram) to
        # socketSinkFile, for the RAW_SOCKET self-test check to count +
        # validate. inet dests listen dual-stack on [::] (bindv6only=0 → also
        # accepts IPv4-mapped) so `localhost` on the daemon side reaches it on
        # either family. Ordered before xtcp2 so the dest dial doesn't race a
        # missing listener (xtcp2's Restart=on-failure also covers the race).
        systemd.services.xtcp2-socket-sink = lib.mkIf isSocketSink {
          description = "xtcp2 socket-sink — ncat receiver for the raw ${socketSinkScheme} dest";
          before = [ "xtcp2.service" ];
          wantedBy = [ "multi-user.target" ];
          serviceConfig = {
            Type = "simple";
            ExecStart = "${socketSinkScript}/bin/xtcp2-socket-sink";
            Restart = "on-failure";
            RestartSec = "1s";
            StandardError = "journal+console";
          };
        };

        # Soak flavor: long-running services that churn namespaces + scrape
        # /metrics into a file inside the VM. The host-side soak runner
        # (see nix/microvms/lib.nix mkSoakRunner) boots the VM, sleeps for
        # the configured -duration, then powers it off and inspects the
        # metric log + journal for crashes/restarts.
        systemd.services.xtcp2-soak-churn = lib.mkIf (isSoak || isS3ParquetLong || isClickPipeParquet) {
          description = "xtcp2 soak — nsTest namespace churn driver";
          after = [
            "xtcp2.service"
            "multi-user.target"
          ];
          wants = [ "xtcp2.service" ];
          wantedBy = [ "multi-user.target" ];
          serviceConfig = {
            Type = "simple";
            ExecStart = "${soakChurnScript}/bin/xtcp2-soak-churn";
            # Soak runs are open-ended. If nsTest itself crashes we want
            # systemd to restart it so the soak workload keeps generating
            # load even across an `ip netns` blip.
            Restart = "on-failure";
            RestartSec = "2s";
            StandardOutput = "journal+console";
            StandardError = "journal+console";
          };
        };

        # s3parquet-long / s3parquet-stress: S3 upload monitor. Sentinel
        # format mirrors XTCP2_CLICKPIPE_ROWS so the host-side runner can grep
        # for it with the same idiom. Cadence is S3PARQUET_REPORT_INTERVAL
        # (seconds); the stress flavor uses a tight 30 s so the soak heartbeat
        # and disk-guard track closely, the long flavor keeps the 60 s default.
        systemd.services.xtcp2-s3parquet-monitor =
          lib.mkIf (isS3ParquetLong || isS3ParquetStress || isS3ParquetLowfreq)
            {
              description = "xtcp2 s3parquet — S3 upload-count + disk reporter";
              after = [
                "xtcp2.service"
                "multi-user.target"
              ];
              wants = [ "xtcp2.service" ];
              wantedBy = [ "multi-user.target" ];
              environment.S3PARQUET_REPORT_INTERVAL = toString (
                if isS3ParquetStress then 30 else s3ParquetReportIntervalDefault
              );
              serviceConfig = {
                Type = "simple";
                ExecStart = "${s3ParquetMonitorScript}/bin/xtcp2-s3parquet-monitor";
                # Crash-loop here would silently hide xtcp2's progress; restart
                # so a brief Garage blip doesn't permanently silence the
                # sentinel stream.
                Restart = "on-failure";
                RestartSec = "5s";
                StandardOutput = "journal+console";
                StandardError = "journal+console";
              };
            };

        # CPU contention for investigations that depend on scheduling (the
        # envelopePostFlushDrop race). Starts with xtcp2 and runs until
        # poweroff; the start line tells the runner it was active.
        systemd.services.xtcp2-cpu-stress = lib.mkIf (cpuStress != null) {
          description = "stress-ng CPU contention alongside xtcp2";
          after = [ "xtcp2.service" ];
          wantedBy = [ "multi-user.target" ];
          script = ''
            echo "XTCP2_CPU_STRESS_START workers=${toString cpuStress.workers} load=${toString cpuStress.loadPct}"
            exec ${pkgs.stress-ng}/bin/stress-ng --cpu ${toString cpuStress.workers} \
              --cpu-load ${toString cpuStress.loadPct} --timeout 0
          '';
          serviceConfig = {
            Type = "simple";
            StandardOutput = "journal+console";
            StandardError = "journal+console";
          };
        };

        # s3parquet-stress: bounded ~1h object retention (analog of the
        # clickhouse-stress 1h table TTL). Keeps the Garage disk at steady state.
        systemd.services.xtcp2-s3parquet-retention = lib.mkIf isS3ParquetStress {
          description = "xtcp2 s3parquet-stress — delete parquet objects older than 1h";
          after = [
            "garage.service"
            "xtcp2-bucket-bootstrap.service"
          ];
          wants = [ "garage.service" ];
          wantedBy = [ "multi-user.target" ];
          # Production window: keep ~1h of objects, swept every 10 min (the
          # script defaults). Override S3PARQUET_RETENTION_AGE /
          # S3PARQUET_RETENTION_INTERVAL here to verify deletions in a short
          # run (e.g. "10m" / "120" fires within a 1h run — validated 2026-07-28).
          serviceConfig = {
            Type = "simple";
            ExecStart = "${s3ParquetRetentionScript}/bin/xtcp2-s3parquet-retention";
            Restart = "on-failure";
            RestartSec = "10s";
            StandardOutput = "journal+console";
            StandardError = "journal+console";
          };
        };

        systemd.services.xtcp2-soak-scrape = lib.mkIf isSoak {
          description = "xtcp2 soak — periodic /metrics scraper";
          after = [
            "xtcp2.service"
            "multi-user.target"
          ];
          wants = [ "xtcp2.service" ];
          wantedBy = [ "multi-user.target" ];
          serviceConfig = {
            Type = "simple";
            # Use shell redirect so each line is JSON. /var/log is tmpfs in
            # microvm — the host runner tar-scrapes this path before the
            # poweroff completes.
            ExecStart = "${pkgs.bash}/bin/bash -c '${soakScrapeScript}/bin/xtcp2-soak-scrape >> ${soakMetricsLog}'";
            Restart = "on-failure";
            RestartSec = "2s";
            StandardOutput = "journal";
            StandardError = "journal+console";
          };
        };

        # Phase A — native TCP stress: spin up N echo-listeners + N clients
        # in the VM's default netns. Gives xtcp2's inet_diag readout a
        # known population of ESTABLISHED sockets with measurable RTT /
        # bytes-sent / segs-out for the parser to chew on. The two units
        # below run alongside the nsTest churn for the soak flavor.
        systemd.services.xtcp2-soak-tcp-server =
          lib.mkIf (isSoak || isS3ParquetLong || isClickPipeParquet || isClickPipeRate)
            {
              description = "xtcp2 soak — tcp_server echo listeners";
              after = [ "network-online.target" ];
              wants = [ "network-online.target" ];
              wantedBy = [ "multi-user.target" ];
              serviceConfig = {
                Type = "simple";
                ExecStart = "${xtcp2AllPackage}/bin/tcp_server -count ${toString soakTcpServerCount} -bind 0.0.0.0";
                Restart = "on-failure";
                RestartSec = "2s";
                # Need enough fd headroom for `tcpServerCount` listeners +
                # `tcpClientCount` accepted conns. Default nofile is 1024;
                # bump it explicitly.
                LimitNOFILE = 65536;
                StandardOutput = "journal";
                StandardError = "journal+console";
              };
            };

        # Inject brief loopback TCP traffic INSIDE each ns. The
        # tcp_server/tcp_client pair above lives in the default ns
        # only — without this service the per-namespace netlink reads
        # would be empty and parquet would build nothing.
        #
        # NOTE: replaced by nsTest's in-process -traffic flag (see
        # soakChurnScript). This unit is left guarded behind `false`
        # so callers / debug references still resolve but the broken
        # shell-loop variant doesn't try to run.
        systemd.services.xtcp2-soak-ns-traffic = lib.mkIf false {
          description = "xtcp2 soak — in-namespace TCP loopback injector";
          # No After/Wants on xtcp2-soak-churn — that creates a
          # systemd ordering cycle (caught it in the first
          # aggressive 12 h: the unit got SKIPped with
          # "Ordering cycle found"). The driver script already
          # idles when /run/netns/ is empty, so racing churn at
          # boot is fine.
          after = [ "network-online.target" ];
          wants = [ "network-online.target" ];
          wantedBy = [ "multi-user.target" ];
          # The first aggressive 12 h soak ran but produced
          # files=0 / envelopeRows=72 across the whole 12 h. The
          # `ip link set lo up` inside the entered netns was
          # silently failing (script swallowed errors) because
          # systemd's default service caps don't cover what
          # `ip netns exec` needs to manipulate interfaces in the
          # new ns. Grant the same set xtcp2 itself uses + put
          # them in Ambient so child processes (ip, ncat) inherit.
          serviceConfig = {
            Type = "simple";
            ExecStart = "${soakNsTrafficScript_UNUSED}/bin/xtcp2-soak-ns-traffic";
            Restart = "on-failure";
            RestartSec = "2s";
            AmbientCapabilities = [
              "CAP_NET_ADMIN"
              "CAP_NET_RAW"
              "CAP_SYS_ADMIN"
            ];
            CapabilityBoundingSet = [
              "CAP_NET_ADMIN"
              "CAP_NET_RAW"
              "CAP_SYS_ADMIN"
            ];
            # Lots of short-lived processes per cycle.
            TasksMax = 8192;
            LimitNOFILE = 65536;
            # Errors from the inject helper must reach console so
            # cap/perms regressions don't silently produce
            # files=0 runs again.
            StandardOutput = "journal+console";
            StandardError = "journal+console";
          };
        };

        systemd.services.xtcp2-soak-tcp-client =
          lib.mkIf (isSoak || isS3ParquetLong || isClickPipeParquet || isClickPipeRate)
            {
              description = "xtcp2 soak — tcp_client traffic generators";
              # tcp_server takes a moment to bind all N ports — gate the
              # clients behind its readiness so the dial-retry loop in
              # tcp_client doesn't burn through its budget at boot.
              after = [
                "xtcp2-soak-tcp-server.service"
                "network-online.target"
              ];
              wants = [
                "xtcp2-soak-tcp-server.service"
                "network-online.target"
              ];
              wantedBy = [ "multi-user.target" ];
              serviceConfig = {
                Type = "simple";
                # Brief delay so the server's Accept loop is up. tcp_client
                # also retries dial up to -dialr times so this is belt+suspenders.
                ExecStartPre = "${pkgs.coreutils}/bin/sleep 2";
                ExecStart = "${xtcp2AllPackage}/bin/tcp_client -count ${toString soakTcpClientCount} -connect ${soakTcpConnect} -sleep ${soakTcpClientSleep} -pads ${toString soakTcpPads}";
                Restart = "on-failure";
                RestartSec = "2s";
                LimitNOFILE = 65536;
                StandardOutput = "journal";
                StandardError = "journal+console";
              };
            };

        # ── interface-naming flavor: host-ns veth topology + generators ──────
        # netsetup builds the veth pairs + peer netns BEFORE xtcp2 starts so the
        # host-ns routing table (which xtcp2 dumps for locality) already names the
        # veths. Ordered before xtcp2.service the same way the coverage prep
        # oneshot is.
        # ── ASN enrichment chain (interface-naming flavor) ─────────────────
        # 1. Loopback HTTP server for the synthetic goog.json fixture.
        systemd.services.xtcp2-asn-feed = lib.mkIf isInterfaceNaming {
          description = "asn — loopback HTTP server for the synthetic goog.json feed";
          wantedBy = [ "multi-user.target" ];
          after = [ "network.target" ];
          serviceConfig = {
            Type = "simple";
            ExecStartPre = "${pkgs.coreutils}/bin/sleep ${asnFeedStartDelay}";
            ExecStart = "${pkgs.python3}/bin/python3 -m http.server ${toString asnFeedPort} --bind 127.0.0.1 --directory ${asnFeedFixture}";
            Restart = "always";
            RestartSec = "1s";
            StandardOutput = "journal";
            StandardError = "journal";
          };
        };

        # 2. The real collector, one shot, writing the Parquet artifact xtcp2
        #    reads. Ordered after xtcp2 on purpose (late-arriving artifact →
        #    daemon retry path). It is deliberately NOT ordered after the feed
        #    service: the feed waits before binding loopback, so the collector
        #    starts against a blocked/unreachable source and must succeed via
        #    its own fetch retry/backoff path.
        systemd.services.xtcp2-asn-collector = lib.mkIf isInterfaceNaming {
          description = "asn — ipfeed-collector builds ${asnDbPath} from the loopback feed";
          wantedBy = [ "multi-user.target" ];
          after = [ "xtcp2.service" ];
          serviceConfig = {
            Type = "oneshot";
            RemainAfterExit = true;
            # RuntimeDirectory lives as long as this (RemainAfterExit) unit does.
            RuntimeDirectory = baseNameOf asnDir;
            RuntimeDirectoryMode = "0755";
            ExecStart = "${asnCollectorTwice}/bin/xtcp2-asn-collector-twice";
            StandardOutput = "journal+console";
            StandardError = "journal+console";
          };
        };

        # 3. Hold a TCP connection to ${asnDialTarget}:${toString asnDialPort}
        #    (Google public DNS over TCP) so xtcp2 sees a REMOTE socket whose
        #    destination is inside the fixture's 8.8.8.0/24. Google closes an
        #    idle DNS/TCP connection after a few seconds and the VM's SLiRP
        #    NAT may not reach the internet at all — either way the loop
        #    re-dials, so a socket to 8.8.8.8 (ESTABLISHED, or SYN_SENT if the
        #    host is offline) exists for most of the self-test window.
        systemd.services.xtcp2-asn-dialer = lib.mkIf isInterfaceNaming {
          description = "asn — hold a TCP connection to ${asnDialTarget}:${toString asnDialPort}";
          wantedBy = [ "multi-user.target" ];
          after = [ "network-online.target" ];
          wants = [ "network-online.target" ];
          serviceConfig = {
            Type = "simple";
            ExecStart = "${pkgs.bash}/bin/bash -c 'exec 3<>/dev/tcp/${asnDialTarget}/${toString asnDialPort}; sleep 15'";
            Restart = "always";
            RestartSec = "1s";
            StandardOutput = "journal";
            StandardError = "journal";
          };
        };

        system.activationScripts.xtcp2IpmetaBootstrap = lib.mkIf isIpmetaBootstrap ''
          mkdir -p /share/xtcp2/ipmeta
          ln -sfn ${ipmetaBootstrapArtifact} ${ipmetaBootstrapPath}
        '';

        systemd.services.xtcp2-ipmeta-feed = lib.mkIf isIpmetaBootstrap {
          description = "ipmeta bootstrap — delayed loopback HTTP feed";
          wantedBy = [ "multi-user.target" ];
          after = [ "network.target" ];
          serviceConfig = {
            Type = "simple";
            ExecStartPre = "${pkgs.coreutils}/bin/sleep ${ipmetaFeedStartDelay}";
            ExecStart = "${pkgs.python3}/bin/python3 -m http.server ${toString ipmetaFeedPort} --bind 127.0.0.1 --directory ${ipmetaFeedFixture}";
            Restart = "always";
            RestartSec = "1s";
            StandardOutput = "journal";
            StandardError = "journal";
          };
        };

        systemd.services.xtcp2-ipmeta-collector = lib.mkIf isIpmetaBootstrap {
          description = "ipmeta bootstrap — collect delayed good feed, then publish bad update";
          wantedBy = [ "multi-user.target" ];
          after = [ "xtcp2.service" ];
          serviceConfig = {
            Type = "oneshot";
            RemainAfterExit = true;
            RuntimeDirectory = baseNameOf ipmetaDir;
            RuntimeDirectoryMode = "0755";
            ExecStart = "${ipmetaCollectorScenario}/bin/xtcp2-ipmeta-collector-scenario";
            StandardOutput = "journal+console";
            StandardError = "journal+console";
          };
        };

        systemd.services.xtcp2-ipmeta-dialer = lib.mkIf isIpmetaBootstrap {
          description = "ipmeta bootstrap — hold a TCP socket to ${ipmetaDialTarget}:${toString ipmetaDialPort}";
          wantedBy = [ "multi-user.target" ];
          after = [ "network-online.target" ];
          wants = [ "network-online.target" ];
          serviceConfig = {
            Type = "simple";
            ExecStart = "${pkgs.bash}/bin/bash -c 'exec 3<>/dev/tcp/${ipmetaDialTarget}/${toString ipmetaDialPort}; sleep 15'";
            Restart = "always";
            RestartSec = "1s";
            StandardOutput = "journal";
            StandardError = "journal";
          };
        };

        systemd.services.xtcp2-ifname-netsetup = lib.mkIf isInterfaceNaming {
          description = "interface-naming — build veth topology + peer netns";
          wantedBy = [
            "multi-user.target"
            "xtcp2.service"
          ];
          # The generators are useless without the topology: make them hard
          # dependents (Requires=, not Wants=) so a failed netsetup stops them
          # with a clear dependency error instead of letting them crash-loop
          # against missing interfaces.
          requiredBy = [
            "xtcp2-ifname-server.service"
            "xtcp2-ifname-client-bound.service"
            "xtcp2-ifname-client-egress.service"
          ];
          before = [ "xtcp2.service" ];
          after = [ "network-pre.target" ];
          serviceConfig = {
            Type = "oneshot";
            RemainAfterExit = true;
            ExecStart = "${ifnameNetSetupScript}/bin/xtcp2-ifname-netsetup";
            AmbientCapabilities = [
              "CAP_NET_ADMIN"
              "CAP_SYS_ADMIN"
            ];
            CapabilityBoundingSet = [
              "CAP_NET_ADMIN"
              "CAP_SYS_ADMIN"
            ];
            StandardOutput = "journal+console";
            StandardError = "journal+console";
          };
        };

        # Echo servers live in the peer netns, listening on 0.0.0.0 so both veth
        # far-end addresses (10.88.1.2 / 10.88.2.2) are reachable.
        systemd.services.xtcp2-ifname-server = lib.mkIf isInterfaceNaming {
          description = "interface-naming — peer-ns tcp_server echo listeners";
          after = [ "xtcp2-ifname-netsetup.service" ];
          wants = [ "xtcp2-ifname-netsetup.service" ];
          wantedBy = [ "multi-user.target" ];
          serviceConfig = {
            Type = "simple";
            ExecStart = "${pkgs.iproute2}/bin/ip netns exec ${ifnPeerNs} ${xtcp2AllPackage}/bin/tcp_server -count ${toString ifnServerCount} -bind 0.0.0.0";
            Restart = "on-failure";
            RestartSec = "2s";
            LimitNOFILE = 65536;
            AmbientCapabilities = [
              "CAP_NET_ADMIN"
              "CAP_SYS_ADMIN"
            ];
            CapabilityBoundingSet = [
              "CAP_NET_ADMIN"
              "CAP_SYS_ADMIN"
            ];
            StandardOutput = "journal";
            StandardError = "journal+console";
          };
        };

        # Client A (host ns): SO_BINDTODEVICE-bound to ${ifnBoundIf}, dialing the
        # peer reachable on that veth → drives enrich_socket_interface_name.
        # SO_BINDTODEVICE has been unprivileged since Linux 5.7; CAP_NET_RAW is
        # granted anyway so the unit also works on an older guest kernel.
        # Restart=always: the generator exits normally when its connections
        # finish (or the peer server restarts), and the self-test needs the
        # ESTABLISHED sockets to keep existing while it polls the jsonl.
        systemd.services.xtcp2-ifname-client-bound = lib.mkIf isInterfaceNaming {
          description = "interface-naming — host-ns tcp_client bound to ${ifnBoundIf}";
          after = [
            "xtcp2-ifname-server.service"
            "xtcp2-ifname-netsetup.service"
          ];
          wants = [
            "xtcp2-ifname-server.service"
            "xtcp2-ifname-netsetup.service"
          ];
          wantedBy = [ "multi-user.target" ];
          serviceConfig = {
            Type = "simple";
            ExecStartPre = "${pkgs.coreutils}/bin/sleep 2";
            ExecStart = "${xtcp2AllPackage}/bin/tcp_client -count ${toString ifnSocketCount} -connect ${ifnBoundPeerIp} -iface ${ifnBoundIf} -sleep ${tcpStressClientSleep} -pads 512";
            Restart = "always";
            RestartSec = "2s";
            LimitNOFILE = 65536;
            AmbientCapabilities = [ "CAP_NET_RAW" ];
            CapabilityBoundingSet = [ "CAP_NET_RAW" ];
            StandardOutput = "journal";
            StandardError = "journal+console";
          };
        };

        # Client B (host ns): unbound, dialing the peer whose route egresses
        # ${ifnEgrIf} → drives enrich_socket_dest_egress_ifname. Restart=always
        # for the same reason as client A.
        systemd.services.xtcp2-ifname-client-egress = lib.mkIf isInterfaceNaming {
          description = "interface-naming — host-ns tcp_client egress via ${ifnEgrIf}";
          after = [
            "xtcp2-ifname-server.service"
            "xtcp2-ifname-netsetup.service"
          ];
          wants = [
            "xtcp2-ifname-server.service"
            "xtcp2-ifname-netsetup.service"
          ];
          wantedBy = [ "multi-user.target" ];
          serviceConfig = {
            Type = "simple";
            ExecStartPre = "${pkgs.coreutils}/bin/sleep 2";
            ExecStart = "${xtcp2AllPackage}/bin/tcp_client -count ${toString ifnSocketCount} -connect ${ifnEgrPeerIp} -sleep ${tcpStressClientSleep} -pads 512";
            Restart = "always";
            RestartSec = "2s";
            LimitNOFILE = 65536;
            StandardOutput = "journal";
            StandardError = "journal+console";
          };
        };

        # Enable docker daemon for any flavor that needs it. Adds
        # ~150 MiB to the VM image (dockerd + containerd) but keeps the
        # rest of the surface minimal — no docker-buildx, no compose.
        virtualisation.docker = lib.mkIf needsDocker {
          enable = true;
          # Disable docker's bridge auto-configuration via iptables to
          # avoid microvm-vs-host iptables-version drift. Containers
          # still get bridge networking via dockerd's default bridge.
          enableOnBoot = true;
        };

        # Phase D: Prometheus server inside the tcp-stress VM, scraping
        # xtcp2's /metrics endpoint every 15s. Lets us run a long-form
        # session (300s smoke → 12h) and inspect what counters did over
        # time: per-ns Netlinker.p / .packets / start, netNamespaceInstance
        # start, reconcile start/stores, GC behaviour, etc. The server listens on
        # 127.0.0.1:9090; the runner also includes a periodic snapshot
        # service that curls Prometheus and writes per-query JSON lines
        # to a file so the user sees concrete data even if they don't
        # log into the VM to browse the web UI.
        services.prometheus = lib.mkIf (isTcpStress || isAnyClickPipe) {
          enable = true;
          port = 9090;
          listenAddress = "0.0.0.0";
          globalConfig = {
            scrape_interval = "15s";
            evaluation_interval = "15s";
          };
          scrapeConfigs = [
            {
              job_name = "xtcp2";
              # The test token inline: the prometheus user cannot read the
              # root-only token file.
              authorization.credentials = vmListenerToken;
              static_configs = [
                {
                  targets = [ "127.0.0.1:${toString cfg.promPort}" ];
                  labels.instance = "xtcp2-primary";
                }
              ]
              ++ lib.optional isClickPipeParquet {
                # The mixed flavor runs a second xtcp2 instance for the
                # parquet path on port 9089. Scrape both so we can
                # compare goroutine/memory/GC trends across the two
                # backends side-by-side in Grafana / promql.
                targets = [ "127.0.0.1:9089" ];
                labels.instance = "xtcp2-parquet";
              };
            }
            {
              job_name = "prometheus-self";
              static_configs = [
                {
                  targets = [ "127.0.0.1:9090" ];
                  labels.instance = "prometheus-vm";
                }
              ];
            }
          ];
          # Keep retention well above the longest planned soak (12h).
          # Storage lives in /var/lib/prometheus2 which is tmpfs in this
          # VM — a 12h run with 15s scrape ≈ 2880 samples per series,
          # well under the default ~16 GiB block budget.
          retentionTime = "48h";
        };

        # Phase F: Grafana on the clickhouse-pipeline flavor. Browses
        # both data sources we already have inside the VM:
        #   1. ClickHouse @ localhost:19001 (docker bridge maps 9000 of
        #      the container → host port 19001). The grafana-clickhouse-
        #      datasource plugin from nixpkgs handles wire protocol.
        #   2. Prometheus @ localhost:9090 (in-VM TSDB scraping xtcp2:9088).
        # Grafana itself listens on 0.0.0.0:3000; microvm.forwardPorts
        # (below) opens that to the host so the operator can browse
        # http://127.0.0.1:3000 directly. Default admin/admin login —
        # change via grafana UI on first browse, or set a password via
        # services.grafana.settings.security.admin_password.
        services.grafana = lib.mkIf isAnyClickPipe {
          enable = true;
          declarativePlugins = with pkgs.grafanaPlugins; [
            grafana-clickhouse-datasource
          ];
          settings = {
            server = {
              http_addr = "0.0.0.0";
              http_port = 3000;
              root_url = "http://127.0.0.1:3000/";
            };
            "auth.anonymous" = {
              enabled = true;
              org_role = "Viewer";
            };
            analytics.reporting_enabled = false;
            # NixOS module asserts secret_key is set explicitly so a
            # silent upgrade can't lose access to encrypted secrets in
            # the DB. This is a local-dev microvm so a hardcoded key
            # is fine — change for production deployments.
            security.secret_key = "xtcp2-local-dev-microvm-secret-key";
          };
          provision = {
            enable = true;
            datasources.settings = {
              apiVersion = 1;
              datasources = [
                {
                  name = "xtcp2-clickhouse";
                  type = "grafana-clickhouse-datasource";
                  uid = "xtcp2-clickhouse";
                  access = "proxy";
                  # Docker -p 19001:9000 exposes ClickHouse native protocol
                  # on the VM host's localhost. Grafana runs on the VM
                  # host (not in docker) so it connects there.
                  jsonData = {
                    host = "127.0.0.1";
                    port = 19001;
                    username = "default";
                    protocol = "native";
                    defaultDatabase = "xtcp";
                    secure = false;
                  };
                  # Grafana's env provider, so the provisioning file holds a
                  # reference rather than the password (the NixOS module warns
                  # otherwise). The value is the fixture password and still
                  # lands in the unit file below; fine for a dev microvm.
                  secureJsonData.password = "$__env{XTCP2_CLICKHOUSE_PASSWORD}";
                  isDefault = true;
                }
                {
                  name = "xtcp2-prometheus";
                  type = "prometheus";
                  uid = "xtcp2-prometheus";
                  access = "proxy";
                  url = "http://127.0.0.1:9090";
                  isDefault = false;
                }
              ];
            };
          };
        };
        systemd.services.grafana.environment = lib.mkIf isAnyClickPipe {
          XTCP2_CLICKHOUSE_PASSWORD = clickPipeChPassword;
        };

        # Snapshot service: every 30s, query Prometheus for a handful of
        # key xtcp2 metrics and append a JSON line to a tmpfs log file.
        # On exit the runner prints the last few lines so the user has
        # concrete evidence Prometheus collected data without needing
        # to log into the VM.
        systemd.services.xtcp2-prom-snapshot = lib.mkIf isTcpStress {
          description = "xtcp2 tcp-stress — periodic Prometheus query snapshots";
          after = [ "prometheus.service" ];
          wants = [ "prometheus.service" ];
          wantedBy = [ "multi-user.target" ];
          serviceConfig = {
            Type = "simple";
            ExecStart = "${promSnapshotScript}/bin/xtcp2-prom-snapshot";
            Restart = "on-failure";
            RestartSec = "5s";
            # journal+console so the lines also stream out the serial
            # console — the host runner greps them from the transcript.
            StandardOutput = "journal+console";
            StandardError = "journal+console";
          };
        };

        # Periodic /proc-based resource snapshots for the leak-soak (and the
        # io_uring-vs-syscall comparison). Every 30s emit xtcp2's cumulative
        # user/kernel CPU (utime/stime from /proc/PID/stat), voluntary and
        # nonvoluntary context switches, RSS, and thread count (/proc/PID/status)
        # as one XTCP2_RES_SNAPSHOT json line. Diff consecutive lines host-side
        # to see long-term trends: rss_kb is the memory-growth signal, threads
        # the OS-thread-leak signal, CPU + ctxt round it out. Gated to the load
        # flavors (soak / tcp-stress).
        systemd.services.xtcp2-resource-snapshot =
          lib.mkIf (isTcpStress || isSoak || isAnyClickPipe || isS3ParquetStress || isS3ParquetLowfreq)
            {
              description = "xtcp2 — periodic CPU/ctxt/RSS/thread snapshots (leak-soak)";
              after = [ "xtcp2.service" ];
              wants = [ "xtcp2.service" ];
              wantedBy = [ "multi-user.target" ];
              # No `path = [ … ]`: the deps moved into the script's
              # runtimeInputs, which is the same set plus glibc.bin for getconf.
              serviceConfig = {
                Type = "simple";
                ExecStart = "${resourceSnapshotScript}/bin/xtcp2-resource-snapshot";
                Restart = "on-failure";
                RestartSec = "5s";
                StandardOutput = "journal+console";
                StandardError = "journal+console";
              };
            };

        systemd.services.xtcp2-tcp-stress-load = lib.mkIf (isAnyTcpStressLoad || isGoldenHarness) {
          description = "xtcp2 tcp-stress — load OCI image into docker";
          after = [ "docker.service" ];
          requires = [ "docker.service" ];
          wantedBy = [ "multi-user.target" ];
          serviceConfig = {
            Type = "oneshot";
            RemainAfterExit = true;
            ExecStart = "${tcpStressLoadScript}/bin/xtcp2-tcp-stress-load";
            StandardOutput = "journal+console";
            StandardError = "journal+console";
          };
        };

        # s3parquet-golden: the workload is up before xtcp2 starts, so its one
        # poll sees every socket; the capture unit then stops xtcp2.
        systemd.services.xtcp2-golden-workload = lib.mkIf isGoldenHarness {
          description = "xtcp2 golden capture — fixed socket workload";
          after = [ "xtcp2-tcp-stress-load.service" ];
          requires = [ "xtcp2-tcp-stress-load.service" ];
          wantedBy = [ "multi-user.target" ];
          serviceConfig = {
            Type = "oneshot";
            RemainAfterExit = true;
            ExecStart =
              if isS3ParquetFamilies then
                "${familiesWorkloadScript}/bin/xtcp2-families-workload"
              else
                "${goldenWorkloadScript}/bin/xtcp2-golden-workload";
            StandardOutput = "journal+console";
            StandardError = "journal+console";
          };
        };
        systemd.services.xtcp2-golden-capture = lib.mkIf isGoldenHarness {
          description = "xtcp2 golden capture — one poll to the console";
          # No After=xtcp2: this unit stops xtcp2 while it is itself still
          # starting, and with the ordering that stop job waits on this
          # start job forever. The script waits for xtcp2's poll instead.
          wants = [ "xtcp2.service" ];
          wantedBy = [ "multi-user.target" ];
          serviceConfig = {
            Type = "oneshot";
            RemainAfterExit = true;
            ExecStart =
              if isS3ParquetFamilies then
                "${familiesCheckScript}/bin/xtcp2-families-check"
              else
                "${goldenCaptureScript}/bin/xtcp2-golden-capture";
            StandardOutput = "journal+console";
            StandardError = "journal+console";
          };
        };

        systemd.services.xtcp2-tcp-stress-spawn = lib.mkIf isAnyTcpStressLoad {
          description = "xtcp2 tcp-stress — spawn N stress containers";
          after = [
            "xtcp2-tcp-stress-load.service"
            "xtcp2.service"
          ];
          requires = [ "xtcp2-tcp-stress-load.service" ];
          wantedBy = [ "multi-user.target" ];
          serviceConfig = {
            Type = "simple";
            ExecStart = "${tcpStressSpawnScript}/bin/xtcp2-tcp-stress-spawn";
            Restart = "on-failure";
            RestartSec = "5s";
            StandardOutput = "journal+console";
            StandardError = "journal+console";
          };
        };

        # Phase E: docker network + redpanda + clickhouse + topic + initdb.
        # The xtcp2 daemon (on the VM host) connects to redpanda's
        # external advertised addr localhost:19092. Records flow through:
        #   xtcp2 → kafka (redpanda) → kafka-engine-table → MV → MergeTree.
        # The script's tail loop also prints XTCP2_CLICKPIPE_ROWS every 30s
        # so the host runner can grep current row count out of the
        # transcript without docker exec.
        systemd.services.xtcp2-clickpipe-up = lib.mkIf isAnyClickPipe {
          description = "xtcp2 clickhouse-pipeline — redpanda + clickhouse + topic + initdb";
          after = [ "docker.service" ];
          requires = [ "docker.service" ];
          # before xtcp2.service so the kafka broker + topic + schema
          # registry are all live by the time newKafkaDest tries to
          # registerProtobufSchema.
          before = [ "xtcp2.service" ];
          wantedBy = [ "multi-user.target" ];
          serviceConfig = {
            # oneshot + RemainAfterExit so units ordered After=us can
            # start only after the script returns 0. Type=simple would
            # let xtcp2.service kick in immediately and crash-loop while
            # the docker pulls were still going.
            Type = "oneshot";
            RemainAfterExit = true;
            ExecStart = "${clickPipeUpScript}/bin/xtcp2-clickpipe-up";
            # First-boot image pulls can be slow; give the up-script up
            # to 10 min to settle before systemd considers it a failure.
            TimeoutStartSec = "600";
            StandardOutput = "journal+console";
            StandardError = "journal+console";
          };
        };

        # Companion monitor: tail row count from xtcp.xtcp_flat_records
        # every 30s so the operator can see records arriving without
        # logging in.
        systemd.services.xtcp2-clickpipe-monitor = lib.mkIf isAnyClickPipe {
          description = "xtcp2 clickhouse-pipeline — periodic row count monitor";
          after = [
            "xtcp2-clickpipe-up.service"
            "xtcp2.service"
          ];
          requires = [ "xtcp2-clickpipe-up.service" ];
          wantedBy = [ "multi-user.target" ];
          serviceConfig = {
            Type = "simple";
            ExecStart =
              if isNatsPipeStress then
                "${natsPipeMonitorScript}/bin/xtcp2-natspipe-monitor"
              else
                "${clickPipeMonitorScript}/bin/xtcp2-clickpipe-monitor";
            Restart = "on-failure";
            RestartSec = "10s";
            StandardOutput = "journal+console";
            StandardError = "journal+console";
          };
        };

        systemd.services.xtcp2-natspipe-outage = lib.mkIf isNatsPipeStress {
          description = "xtcp2 nats-pipeline-stress — periodic NATS outage";
          after = [ "xtcp2-clickpipe-up.service" ];
          requires = [ "xtcp2-clickpipe-up.service" ];
          wantedBy = [ "multi-user.target" ];
          serviceConfig = {
            Type = "simple";
            ExecStart = "${natsPipeOutageScript}/bin/xtcp2-natspipe-outage";
            Restart = "on-failure";
            RestartSec = "10s";
            StandardOutput = "journal+console";
            StandardError = "journal+console";
          };
        };

        # clickhouse-pipeline-rate flavor: the runtime-control rate test driver.
        # Runs the baseline→fast→revert→burst schedule against the live daemon
        # via xtcp2ctl and prints XTCP2_RATE_* sentinels the host runner scrapes.
        # Ordered after the pipeline is up + xtcp2 is serving gRPC.
        systemd.services.xtcp2-clickpipe-rate = lib.mkIf isClickPipeRate {
          description = "xtcp2 clickhouse-pipeline-rate — runtime-control rate test";
          after = [
            "xtcp2-clickpipe-up.service"
            "xtcp2.service"
            "xtcp2-soak-tcp-client.service"
          ];
          requires = [ "xtcp2-clickpipe-up.service" ];
          wantedBy = [ "multi-user.target" ];
          serviceConfig = {
            # oneshot: the schedule runs once to XTCP2_RATE_DONE and exits.
            Type = "oneshot";
            RemainAfterExit = true;
            ExecStart = "${clickPipeRateScript}/bin/xtcp2-clickpipe-rate";
            # ~15 min schedule (3×180s windows + settles + burst) + readiness
            # headroom. The host runner's --timeout bounds the overall run.
            TimeoutStartSec = "1900";
            StandardOutput = "journal+console";
            StandardError = "journal+console";
          };
        };

        # Phase E: ship the xtcp_flat_record.proto so the kafka destination
        # factory can read it (registerProtobufSchema is the first thing
        # newKafkaDest does — without the file the daemon crashes during
        # init, restart-loops, and never gets the prom listener up long
        # enough to scrape). NixOS drops it at /etc/xtcp2/xtcp_flat_record.proto
        # and the -xtcpProtoFile arg in xtcp2ClickPipeArgs points at that
        # path.
        environment.etc."xtcp2/xtcp_flat_record.proto" = lib.mkIf isAnyClickPipe {
          source = ../../proto/xtcp_flat_record/v1/xtcp_flat_record.proto;
        };

        # discovery-bench flavor: run the namespace-discovery A/B grid on boot,
        # emit DISCOBENCH_GRID JSON lines + a DISCOBENCH_DONE sentinel to the
        # serial console, then let the host runner power the VM off. Runs as root
        # inside the VM, so Method B's /proc scan sees every namespace (no
        # ptrace-gated skips) and `ip netns` can build the controlled N×P grid.
        systemd.services.discovery-bench-run = lib.mkIf isDiscoveryBench {
          description = "xtcp2 — namespace-discovery A/B grid benchmark";
          after = [ "network.target" ];
          wantedBy = [ "multi-user.target" ];
          path = with pkgs; [
            iproute2
            coreutils
            util-linux
          ];
          serviceConfig = {
            Type = "oneshot";
            RemainAfterExit = true;
            # The largest grid cell spawns thousands of `sleep` procs in this
            # service's cgroup; lift the per-service task cap to fit them.
            TasksMax = 16384;
            ExecStart = "${discoveryBenchRunScript}/bin/discovery-bench-run";
            StandardOutput = "journal+console";
            StandardError = "journal+console";
          };
        };

        # socket-scale flavor: run the scale phases on boot, emit SOCKSCALE_*
        # lines and a SOCKSCALE_DONE sentinel to the console; the host runner
        # powers the VM off.
        systemd.services.socket-scale-run = lib.mkIf isSocketScale {
          description = "xtcp2 — socket-count gate, SYN flood and namespace flood at scale";
          after = [ "network.target" ];
          wantedBy = [ "multi-user.target" ];
          serviceConfig = {
            Type = "oneshot";
            RemainAfterExit = true;
            # 500k sockets in sockfill, thousands of flood namespaces.
            LimitNOFILE = 1048576;
            TasksMax = "infinity";
            ExecStart = "${socketScaleRunScript}/bin/socket-scale-run";
            StandardOutput = "journal+console";
            StandardError = "journal+console";
          };
        };

        # All three netlink-quiet flavors: the nlmon monitor device and the
        # veth/dummy/bridge links the capture scripts drive are all kernel
        # modules that a minimal microvm does not autoload. Name them so the
        # initrd/boot pulls them in rather than relying on `modprobe` finding
        # them at runtime.
        #
        # `bridge` is netlink-dump-capture's alone, for the advisory mesh
        # namespace - a bridge with an enslaved veth is the only way to get
        # real IFLA_MASTER and IFLA_LINKINFO{bridge} replies. goip-parity
        # captures only off the clean topology, which has no bridge on
        # purpose (scripts/netlink-topology.exp), so loading one there would
        # add a module the run never touches.
        #
        # The five TUNNEL modules the tunnel capture set needs - ipip, ip_gre,
        # sit, ip6_tunnel, ip6_gre - are deliberately NOT here, and that is a
        # measured decision rather than an oversight.
        #
        # Each of them creates that family's fallback device from
        # pernet_operations, so the devices appear in EVERY network namespace
        # the moment the module loads, including namespaces that already
        # exist. Naming them here does not put tunl0/gre0/sit0/ip6tnl0/
        # ip6gre0 in the tunnel namespace alone - it puts them in the clean
        # and mesh namespaces too. Measured: that took the clean set from
        # three links to ten and moved goip0 from ifindex 3 to ifindex 10,
        # which rewrites every committed fixture and every ifindex-bearing
        # request byte with it. A separate namespace does not help, because a
        # module is a kernel-wide object.
        #
        # scripts/capture-netlink-dumps.exp therefore modprobes them itself,
        # after the clean and mesh sets are already captured. See the comment
        # there.
        boot.kernelModules = lib.mkIf isNetlinkQuiet (
          [
            "nlmon"
            "veth"
            "dummy"
          ]
          ++ lib.optional isNetlinkDumpCapture "bridge"
          ++ lib.optional needsBonding "bonding"
          # The workbench's ssh key arrives as a fw_cfg blob; see
          # nlcap-ws-authorized-keys.
          ++ lib.optional isNlcapWorkbench "qemu_fw_cfg"
        );

        # The workbench and the goip-parity guest exec thousands of short
        # processes (tcpdump, ip, tc,
        # the helper's coreutils) out of the 9p /nix/store, and microvm.nix
        # mounts it with no cache option, i.e. cache=none: every open, stat
        # and page is a round trip to the host. Measured: `ip -V` 0.4 s, one
        # write row 10 s. cache=loose lets the guest keep dentries, inodes and
        # pages. That is safe for a store, whose paths never change once
        # built; a path the host builds after boot has a name the guest has
        # never looked up, so no stale entry can hide it.
        fileSystems."/nix/store".options = lib.mkIf (isNlcapWorkbench || isGoipParity) [
          "cache=loose"
        ];

        # The workbench is driven over ssh rather than the serial console.
        # Keys only, root only: the guest is a throwaway with nothing on it,
        # and the host side is a loopback hostfwd.
        services.openssh = lib.mkIf isNlcapWorkbench {
          enable = true;
          settings = {
            PermitRootLogin = "prohibit-password";
            PasswordAuthentication = false;
            KbdInteractiveAuthentication = false;
          };
        };

        # Install the host CLI's ephemeral public key before sshd can accept
        # a connection. qemu_fw_cfg exposes the blob under by_name; it is
        # root-only, which is why this is a oneshot rather than an
        # AuthorizedKeysCommand (sshd refuses to run that as root).
        systemd.services.nlcap-ws-authorized-keys = lib.mkIf isNlcapWorkbench {
          description = "nlcap workbench: install the host's ephemeral ssh key";
          wantedBy = [ "multi-user.target" ];
          before = [ "sshd.service" ];
          requiredBy = [ "sshd.service" ];
          path = [ pkgs.kmod ];
          serviceConfig = {
            Type = "oneshot";
            RemainAfterExit = true;
          };
          script = ''
            set -eu
            modprobe qemu_fw_cfg 2>/dev/null || true
            src=/sys/firmware/qemu_fw_cfg/by_name/opt/xtcp2/authorized_keys/raw
            [ -r "$src" ] || { echo "NLCAP_WS_NOKEY $src" >&2; exit 1; }
            install -d -m 700 /root/.ssh
            install -m 600 "$src" /root/.ssh/authorized_keys
            echo "NLCAP_WS_KEY_OK"
          '';
        };

        # `bonding` is for link-write-capture, for goip-parity's write rows
        # (link-write-path.md phase 7) and for both VMs of the lacp pair
        # (Tier 2, phase 8), and max_bonds=0 is load-bearing
        # rather than tidy. bonding_init creates max_bonds
        # devices in init_net at load time (drivers/net/bonding/bond_main.c,
        # default 1), so without it the guest's root namespace grows a bond0
        # that no capture asked for. The captures are namespaced and would
        # not see it, but the root-namespace sidecars would, and it is the
        # same class of surprise as the tunnel fallback devices above. The
        # driver checks for a root bond0 and warns if this did not take.
        boot.extraModprobeConfig = lib.mkIf needsBonding "options bonding max_bonds=0";

        # The lacp pair's ports are named by MAC, la1/la2 on A and lb1/lb2 on
        # B, the names the Tier 1 veth ends have, so the two tiers' fixtures
        # and the decode tests over them read alike. Without this they are
        # ens16/ens17, names that come from the PCI slot rather than the role.
        # .link files are applied by udev whether or not networkd runs.
        systemd.network.links = lib.listToAttrs (
          map (
            p:
            lib.nameValuePair "10-${p.name}" {
              matchConfig.MACAddress = p.mac;
              linkConfig.Name = p.name;
            }
          ) lacpPorts
        );

        # systemd-networkd must leave the LACP ports and the bond alone.
        # microvm.nix runs it, and NixOS's 99-ethernet-default-dhcp.network
        # matches every ethernet link, so without this it runs DHCP and IPv6
        # autoconfiguration on the ports and brings them up, and
        # bond_enslave refuses a port that is up. Measured on the first
        # Tier 2 run: lb1 sent DHCP discovers from inside B's bond, and B's
        # bond sent one LACPDU and then none.
        # The golden flavor's virtio NIC keeps SLiRP DHCP, with its default
        # route behind the ionic (512) and e1000e (2048) uplinks, so
        # DefaultUplinks(2) leaves it out (docs/design-rocm-ernic-nics.md).
        systemd.network.networks."05-golden-eth0" = lib.mkIf (isS3ParquetGolden && ernic != null) {
          matchConfig.MACAddress = "02:00:00:00:10:01";
          networkConfig.DHCP = "yes";
          dhcpV4Config.RouteMetric = 4096;
          ipv6AcceptRAConfig.RouteMetric = 4096;
        };
        # The default route is ionic0's, where no NTP server answers, and
        # timesyncd's polls (with the gateway ARP before them) would land on
        # the emulator's fault counters at a time of their own. The guest
        # clock is kvmclock's.
        services.timesyncd.enable = lib.mkIf (isS3ParquetGolden && ernic != null) false;
        # The golden flavor's second uplink (goldenNicArgs): static, with a
        # default route behind the DHCP one on the virtio NIC.
        systemd.network.networks."05-golden-uplink2" = lib.mkIf isS3ParquetGolden {
          matchConfig.MACAddress = goldenUplink2Mac;
          address = [ "10.0.3.15/24" ];
          routes = [
            {
              Gateway = "10.0.3.2";
              Metric = 2048;
            }
          ];
          networkConfig = {
            DHCP = "no";
            IPv6AcceptRA = false;
            LinkLocalAddressing = "no";
          };
        };

        systemd.network.networks."05-lacp-unmanaged" = lib.mkIf isLacpPair {
          matchConfig.Name = "la* lb* bond*";
          linkConfig.Unmanaged = true;
        };

        # lacp-b's partner bond: lacpb of Tier 1, built at boot over the two
        # NICs instead of by a driver. The options are lwtopo::bond_args with
        # B's identity, so the two ends cannot disagree on anything else.
        # Nothing waits on this unit: the driver on A waits for its own ports
        # to converge, which can only happen once this has run.
        systemd.services.lacp-partner-bond = lib.mkIf isLacpB {
          description = "lacp-pair-capture partner bond over lb1 and lb2";
          wantedBy = [ "multi-user.target" ];
          requires = [
            "sys-subsystem-net-devices-lb1.device"
            "sys-subsystem-net-devices-lb2.device"
          ];
          after = [
            "sys-subsystem-net-devices-lb1.device"
            "sys-subsystem-net-devices-lb2.device"
          ];
          path = [ pkgs.iproute2 ];
          serviceConfig = {
            Type = "oneshot";
            RemainAfterExit = true;
            StandardOutput = "journal+console";
            StandardError = "journal+console";
          };
          script = ''
            set -eu
            ip link add bond0 address 02:00:00:00:0b:00 type bond mode 802.3ad \
              lacp_rate fast miimon 100 ad_actor_system 02:00:00:00:00:0b
            # Enslaved while down: bond_enslave refuses a port that is up.
            for p in lb1 lb2; do
              ip link set "$p" down
              ip link set "$p" master bond0
            done
            ip link set bond0 up
            echo "LACP_PARTNER_READY"
          '';
        };

        # B's side of the negotiation, on B's console every 5 s. Nothing reads
        # it but a person: B is not driven, so when A's ports do not converge
        # this is the only record of what B saw. Read from sysfs, which puts
        # no traffic on any link.
        systemd.services.lacp-partner-report = lib.mkIf isLacpB {
          description = "lacp-pair-capture partner port state, every 5 s";
          wantedBy = [ "multi-user.target" ];
          after = [ "lacp-partner-bond.service" ];
          serviceConfig = {
            StandardOutput = "journal+console";
          };
          script = ''
            while true; do
              line="LACP_PARTNER_STATE"
              for p in lb1 lb2; do
                d=/sys/class/net/$p/bonding_slave
                line="$line $p=$(cat /sys/class/net/$p/carrier 2>/dev/null)/$(cat $d/ad_actor_oper_port_state 2>/dev/null)/$(cat $d/ad_partner_oper_port_state 2>/dev/null)"
              done
              echo "$line"
              sleep 5
            done
          '';
        };

        environment.systemPackages =
          (with pkgs; [
            coreutils
            (if isGoipParity then lib.hiPrio parityIproute2 else iproute2)
            netcat-gnu
            tcpdump
            curl
            jq
            procps
            util-linux
            systemd
          ])
          ++ lib.optionals isTcpStress (with pkgs; [ docker ])
          # The two driven flavors need the same exfil tools, plus the helper
          # itself: each driver's first act is `command -v xtcp2-nlcap`, and it
          # aborts naming this entry if the helper is not here. iproute2 and
          # tcpdump are already in the base set above, but the helper carries
          # its own runtimeInputs anyway so it does not depend on that.
          #
          # goip-parity needs the exfil tools too, even though its verdict
          # never leaves the guest: the blob it packs is the evidence behind
          # the verdict, and `--out` is how a failing run gets inspected.
          # `goip` and `goip-parity` themselves arrive via xtcp2AllPackage
          # below, which every flavor gets.
          ++ lib.optionals isNetlinkDriven (
            (with pkgs; [
              kmod
              gzip
              gnutar
            ])
            ++ [
              netlinkCaptureHelper
              rdmaNativeCapture
            ]
          )
          # The workbench's tools for the families the generated rows cover.
          # The capture helper and batch runner are deliberately absent: the
          # host CLI runs them by store path (see isNlcapWorkbench).
          ++ lib.optionals isNlcapWorkbench (
            with pkgs;
            [
              kmod
              gzip
              gnutar
              ethtool
              conntrack-tools
              ipset
              python3
            ]
          )
          # Every flavor but the workbench, which must not depend on the
          # repository's source (see isNlcapWorkbench).
          ++ lib.optionals (!isNlcapWorkbench) [ xtcp2AllPackage ];
      }
    )
  ];
}).config.microvm.declaredRunner
