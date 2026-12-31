# nix/binaries.nix
#
# Enumerates the buildable `cmd/<name>/` entries and produces derivations for
# every {binary} × {variant} × {destination-flavor} × {enrichment-flavor} cell
# relevant to its cmd.
#
# Variant axis (debug / default / stripped) is in versions.nix → buildVariants
# and affects ldflags + strip. Applies to all cmds.
#
# Destination-flavor axis (full / min / kafka / nats / nsq / valkey / s3parquet)
# is in versions.nix → destinationFlavors and affects build tags. Only applies to
# `xtcp2` and `ns` — the other 8 cmds don't import pkg/xtcp so destinations
# are irrelevant to them.
#
# Enrichment-flavor axis (none / asn / locality / enrich) is in versions.nix →
# enrichmentFlavors and likewise affects build tags. Same scope as the
# destination axis. These are the two heavyweight enrichers (pkg/ipasn drags in
# parquet-go; pkg/localnet drags in bart), gated so the slim flavors stay slim.
#
# Top-level exports (those that show up in `nix flake show .#packages`):
#   <cmd>                         default variant, full destinations, all enrichers
#   xtcp2-debug                   main xtcp2, debug variant, full, all enrichers
#   xtcp2-stripped                main xtcp2, stripped variant, full, all enrichers
#   xtcp2-min                     main xtcp2, default variant, stdlib only, no enrichers
#   xtcp2-kafka                   main xtcp2, default variant, kafka only, no enrichers
#   xtcp2-nats / -nsq / -valkey   ditto for nats / nsq / valkey
#   xtcp2-s3parquet               main xtcp2, default variant, s3parquet only
#   xtcp2-<dest>-asn              …plus the ASN enricher
#   xtcp2-<dest>-locality         …plus the locality enricher
#   xtcp2-<dest>-enrich           …plus both
#   xtcp2-full-<enrich>           full destination set × each enrichment set
#   xtcp2-all                     symlinkJoin of every binary, full, all enrichers
#   xtcp2-all-debug               symlinkJoin, debug variant, full
#   xtcp2-all-stripped            symlinkJoin, stripped variant, full
#   byVariant / joins             internal nested attrsets used by containers/
#
# Note the deliberate asymmetry: the fat `xtcp2-all*` joins and every plain
# `<cmd>` attr keep ALL enrichers (mkGoBinary's `enrichments ? null` default),
# while the slim per-destination attrs default to NONE. The fat images are the
# "everything" images; the slim ones are where opting in matters.
#
# Not every directory under cmd/ is buildable: grpcurl is README-only, io_uring
# and io_uring_peek are stashed under .not files. The list below tracks the
# `package main` entries that actually compile.
#
{
  pkgs,
  lib,
  src,
  commit ? "nix",
  date ? "1970-01-01-00:00",
  # Release version stamped into main.version → the record's daemon_version.
  # Sourced from the repo-root ./VERSION file (hand-bumped semver) so a pure
  # nix build has a real version without needing git in the sandbox. The fleet
  # build (runpod/xtcp2) can still override commit/date/version explicitly.
  version ? lib.fileContents ../VERSION,
}:

let
  versions = import ./versions.nix { inherit pkgs; };
  mkGoBinary = import ./lib/mkGoBinary.nix { inherit pkgs lib; };

  binaryNames = [
    "clickhouse_http_insert_protobuflist"
    "clickhouse_protobuflist"
    "clickhouse_protobuflist_db"
    # goip is not a fleet binary: it is a read-only ip(8) subset that exists to
    # exercise pkg/xtcpnl's breadth (docs/netlink/coverage-expansion.md). It is
    # listed here anyway, because this list is what puts a name into xtcp2-all
    # below and therefore into every microVM flavor via mkVm.nix — which is
    # where the goip-parity harness has to run it, beside the pinned `ip`.
    "goip"
    # goip-parity is the comparator half of that harness, and it is a SEPARATE
    # binary from goip on purpose — the plan's Risk 8. The comparator runs
    # while captures are open, so it must never be able to open a netlink
    # socket; internal/goipparity's TestParityCannotOpenASocket enforces that
    # its closure never reaches internal/goip. Listed here for the same reason
    # as goip: this list is what puts it in the guest.
    "goip-parity"
    # goip-parity-run is the harness's row loop, run in the guest. It starts ip
    # and goip, so it stays apart from goip-parity, which must open no socket.
    "goip-parity-run"
    # gordma is goip's sibling for rdma(8): a read-only clone that exists to
    # exercise pkg/xtcpnl's nldev decoders against rdma's strace corpus
    # (internal/gordma). Listed for the same reason as goip, so a later live
    # parity run can find it in the guest beside the pinned rdma.
    "gordma"
    # godevlink is the genl-clones arc's sibling for devlink(8): a read-only
    # clone that replays devlink's nlmon (ws) pcap corpus to exercise
    # pkg/xtcpnl's ParseDevlink (internal/godevlink). Listed for the same
    # reason as gordma, so a later live parity run can find it in the guest.
    "godevlink"
    # govdpa is the arc's vdpa(8) clone: it replays vdpa's ws pcap corpus to
    # exercise pkg/xtcpnl's ParseVdpa and BuildGetVdpaRequest
    # (internal/govdpa). Listed for the same reason as godevlink.
    "govdpa"
    # gotipc is the arc's tipc(8) clone: it replays tipc's ws pcap corpus to
    # exercise pkg/xtcpnl's ParseTIPC and BuildTIPCRequest
    # (internal/gotipc). Listed for the same reason as govdpa.
    "gotipc"
    # gobridge is the bridge(8) clone (increment 6): it replays bridge's ws
    # pcap corpus to exercise pkg/xtcpnl's ParseBridgeLink, ParseTunnelMsg
    # and ParseBrVlanTables (internal/gobridge), and without a capture asks
    # the kernel, so a live run can diff it against the pinned bridge.
    "gobridge"
    # gotc is the tc(8) clone (increment 9): it replays tc's ws pcap corpus
    # to exercise pkg/xtcpnl's tcmsg decoders (internal/gotc), and without
    # a capture asks the kernel, so a live run can diff it against the
    # pinned tc.
    "gotc"
    # tnlsnap records what `ip tunnel` and `ip tuntap` ask outside netlink
    # (internal/tnlsys): it runs `ip` under ptrace and prints the tunnel
    # ioctls, tun sysfs properties and /dev/net/tun holders as the JSON
    # sidecar goip's GOIP_TNLSYS replays. A capture row runs it as a
    # readback, so it has to be in the guest.
    "tnlsnap"
    "ipmeta-bootstrap"
    "ipfeed-collector"
    "kafka_to_clickhouse"
    "ns"
    "nsTest"
    "register_schema"
    "xtcp2"
    "xtcp2-controller"
    "xtcp2-controllerctl"
    # The standalone treatment agent pairs with slim xtcp2 flavors, which do
    # not embed it (mkGoBinary's `treatment` knob); the watchdog is separate
    # in both arrangements. See docs/tcp-controller.md, "Agent deployment".
    "xtcp2-treatment-agent"
    "xtcp2-treatmentctl"
    "xtcp2client"
    "xtcp2ctl"
    "xtcp2_kafka_client"
    "zstd-probe"
  ];

  variantNames = builtins.attrNames versions.buildVariants;

  # Per-binary build tags on top of the variant's. goip and goip-parity*
  # carry goip's write path; every other binary, the daemons included, is built
  # without it.
  extraTagsByName = {
    goip = versions.goipWriteTags;
    goip-parity = versions.goipWriteTags;
    goip-parity-run = versions.goipWriteTags;
  };

  # Attr-name suffix for an enrichment flavor. The `none` cell keeps the
  # historical unsuffixed name (xtcp2-min, xtcp2-s3parquet, …) so existing
  # references stay valid; the other cells append their flavor name.
  flavorSuffix = enrich: lib.optionalString (enrich != "none") "-${enrich}";

  # byVariant.<variant>.<cmd>: every cmd in every build variant, with the
  # default (full) destination set. Used by the OCI image fan-out and as the
  # backing store for the top-level <cmd> attrs.
  byVariant = lib.genAttrs variantNames (
    variant:
    lib.genAttrs binaryNames (
      name:
      mkGoBinary {
        inherit
          name
          src
          variant
          commit
          date
          version
          ;
        extraTags = extraTagsByName.${name} or [ ];
      }
    )
  );

  # xtcp2 destination × enrichment flavors: only built in the default variant,
  # since debug/stripped × per-flavor would explode the eval surface for
  # marginal value. Users wanting `xtcp2-kafka-stripped` can call mkGoBinary
  # directly.
  #
  # Two-level: xtcp2ByFlavor.<dest>.<enrich>. The `none` enrichment cell is
  # what the historical `xtcp2-<dest>` attrs point at, so the slim flavors are
  # slim again — before the enrichment build tags, pkg/ipasn dragged parquet-go
  # into every one of them including `min`.
  xtcp2ByFlavor = lib.mapAttrs (
    dest: destList:
    lib.mapAttrs (
      _enrich: enrichList:
      mkGoBinary {
        name = "xtcp2";
        inherit
          src
          commit
          date
          version
          ;
        variant = "default";
        destinations = destList;
        enrichments = enrichList;
        # Every slim flavor is a production build; `full` is development.
        production = dest != "full";
      }
    ) versions.enrichmentFlavors
  ) versions.destinationFlavors;

  # Joined /bin trees per build variant (full destination set). OCI images
  # and the xtcp2-all-* attrs consume these.
  joinVariant =
    variant:
    let
      suffix = versions.buildVariants.${variant}.tagSuffix;
    in
    pkgs.symlinkJoin {
      name = "xtcp2-all${suffix}-${version}";
      # Include the tools/ helpers (tcp_server, tcp_client) only in the
      # default variant join — they're test utilities, not production.
      # Building them in every variant just for the sake of join symmetry
      # would explode the eval surface for no benefit.
      #
      # ipfeed-collector is excluded on the same opt-in principle as the
      # enrichment axis: it is a standalone daemon that builds the ASN Parquet
      # artifact on its own schedule, not something the xtcp2 daemon invokes,
      # and at ~24.9 MB it was 12.7% of the fat image. ipmeta-bootstrap is a
      # build-time artifact normalizer, and zstd-probe is a measurement helper
      # for the embedded-compression design, not a fleet binary. Anyone who
      # wants one has `nix build .#<name>` or, for the collector, the slim
      # `oci-ipfeed-collector` image. They stay in binaryNames, so those attrs
      # and cli-help-smoke coverage are unaffected.
      paths =
        lib.attrValues (
          removeAttrs byVariant.${variant} [
            "ipmeta-bootstrap"
            "ipfeed-collector"
            "zstd-probe"
          ]
        )
        ++ lib.optionals (variant == "default") (lib.attrValues toolBinaries);
    };

  joins = lib.genAttrs variantNames joinVariant;

  # Per-flavor single-binary join: a derivation containing only the xtcp2
  # binary for that {destination, enrichment} cell. Used by the per-flavor
  # OCI images. Same two-level shape as xtcp2ByFlavor.
  xtcp2OnlyByFlavor = lib.mapAttrs (
    dest: byEnrich:
    lib.mapAttrs (
      enrich: drv:
      pkgs.symlinkJoin {
        name = "xtcp2-only-${dest}${flavorSuffix enrich}-${version}";
        paths = [ drv ];
      }
    ) byEnrich
  ) xtcp2ByFlavor;

  # Test-utility binaries that live under tools/ rather than cmd/. Built
  # through the same mkGoBinary machinery via the subPath override so the
  # microvm soak / tcp-stress flavors can pull them in via xtcp2AllPackage.
  toolBinaryNames = [
    "tcp_server"
    "tcp_client"
    # discovery-bench: namespace-discovery A/B benchmark (dir-scan vs /proc
    # inode scan). Rides xtcp2AllPackage into the soak/tcp-stress/discovery-bench
    # microvms so its root-only `grid` mode can run against a real kernel.
    "discovery-bench"
    # idiag-extprobe: verifies against the real kernel that inet_diag_req_v2's
    # idiag_ext bitmask gates which INET_DIAG_* attributes are returned ("what we
    # ask for is what we get"). Rides xtcp2AllPackage into the clickhouse-pipeline
    # microvm, where the self-test runs it as the IDIAG_EXT_PROBE check.
    "idiag-extprobe"
    # rtnlmon-probe: runs pkg/rtnlmon's rtnetlink listener and prints its
    # snapshots and events. Rides xtcp2AllPackage into every lifecycle microvm,
    # where the self-test runs it as the RTNL_EVENTS check.
    "rtnlmon-probe"
    # events-probe: reads the events-export destination file (-eventsEnable
    # producer output) back and prints one line per row. Rides xtcp2AllPackage
    # into the interface-naming microvm, where the self-test runs it as the
    # EVENTS_EXPORT check (events-export.md, EXD-T03).
    "events-probe"
    # sockfill: holds N loopback TCP pairs (or a never-accepting listener)
    # open in its namespace. Rides xtcp2AllPackage into the socket-scale
    # microvm, which builds 100k-500k socket tables with it.
    "sockfill"
    # ipfeed-fixture: crafts collector-shaped ASN artifacts (adversarial
    # prefix tables) and zstd bombs for the red-team artifact-poisoner rows
    # (docs/redteam-plan.md rt-7-1..3). Rides the attacker-tools tar into
    # the red-team attacker VM.
    "ipfeed-fixture"
    # slowloris: holds HTTP connections open with partial, slowly-dripped
    # requests — the rt-4-2 slowloris shape. Rides the attacker-tools tar.
    "slowloris"
    # grpcidle: holds N idle gRPC connections (15-min MaxConnectionIdle on
    # server) — the rt-11-2 FD-pin shape. Rides the attacker-tools tar.
    "grpcidle"
    # grpcstorm: drives authenticated FlatRecords/PollFlatRecords stream
    # shapes — never-reading streams (rt-11-3 wedge), paced readers (rt-4-4
    # backpressure), conns×streams storm (rt-4-3), and the oversize
    # recv-cap probe. Rides the attacker-tools tar.
    "grpcstorm"
    # grpcraw: raw-socket HTTP/2 and gRPC frame shapes — bad prefacing,
    # oversized/oversized-count headers, protocol-violating frames, and
    # valid-framed garbage protobuf (rt-8-4 malformed storm). Rides the
    # attacker-tools tar.
    "grpcraw"
    # arppoison: sends gratuitous ARP replies claiming the delivery
    # endpoint's IP for a poison MAC — the rt-11-5 L2 blackhole of the
    # daemon→sink path. Rides the attacker tools tar.
    "arppoison"
  ];
  toolBinaries = lib.genAttrs toolBinaryNames (
    name:
    mkGoBinary {
      inherit
        name
        src
        commit
        date
        version
        ;
      subPath = "tools/${name}";
      variant = "default";
    }
  );

  # Default-variant attrs (every cmd → default-variant derivation).
  defaultBinaries = byVariant.default;

  # Flatten the two-level {dest}.{enrich} matrix into top-level attrs:
  #   xtcp2-min, xtcp2-min-asn, xtcp2-min-locality, xtcp2-min-enrich, …
  #
  # The `none` enrichment cell is elided from the name so the historical slim
  # attrs (xtcp2-min, xtcp2-kafka, …) keep pointing at a no-enrichment build.
  # `full` is the exception: it always spells its enrichment out, because a
  # bare `xtcp2-full` would read as a synonym for the plain `xtcp2` attr when
  # in fact they differ (`xtcp2` has every enricher, dest=full/enrich=none has
  # none). 7 destinations × 4 enrichment sets = 28 attrs.
  flavorAttrs = lib.listToAttrs (
    lib.concatMap (
      dest:
      map (enrich: {
        name = if dest == "full" then "xtcp2-full-${enrich}" else "xtcp2-${dest}${flavorSuffix enrich}";
        value = xtcp2ByFlavor.${dest}.${enrich};
      }) (builtins.attrNames versions.enrichmentFlavors)
    ) (builtins.attrNames versions.destinationFlavors)
  );

  # Coverage-instrumented xtcp2: `-cover` build flag plus `-coverpkg` set
  # to the in-scope namespace. Writes Go coverage data to $GOCOVERDIR on
  # clean exit. Consumed by the wave 10 microvm coverage harness; not
  # exposed by default for production use.
  #
  # `destinations = [ ]` builds the stdlib-only flavor (null/udp/unix/
  # unixgram) — same as host `go test ./...` without dest_kafka/dest_nats/
  # dest_nsq/dest_valkey build tags. Keeping the block universe in sync
  # with host tests lets the VM profile merge cleanly with host coverage
  # without introducing build-tag-gated blocks that drag the total down.
  #
  # `enrichments = [ ]` is there for exactly the same reason: untagged host
  # tests don't compile the enrich_asn / enrich_locality files either, so
  # including them here would add blocks the host profile can never cover.
  # The netlink capture writer (-writeFiles / -capturePath) is a debugging
  # tool that writes raw netlink replies — every socket's addresses — to disk.
  # It is compiled in only here; no flavor or image carries the tag (see
  # versions.optInOnlyTags and nix/checks/flavor-tags.nix). Full destinations
  # and enrichers otherwise, so it is the development build plus capture.
  xtcp2-capture = mkGoBinary {
    name = "xtcp2";
    inherit
      src
      commit
      date
      version
      ;
    variant = "default";
    extraTags = [ "capture" ];
  };

  # Golden-record tool (pkg/goldenrec): scrub, normalize, diff and check
  # Parquet captures. Built with the s3parquet destination for ParquetRow; not
  # in xtcp2-all, since no image or guest runs it.
  xtcp2-golden = mkGoBinary {
    name = "xtcp2-golden";
    inherit
      src
      commit
      date
      version
      ;
    variant = "default";
    destinations = [ "s3parquet" ];
    enrichments = [ ];
  };

  xtcp2-cover = mkGoBinary {
    name = "xtcp2";
    inherit
      src
      commit
      date
      version
      ;
    variant = "default";
    destinations = [ ];
    enrichments = [ ];
    coverage = true;
    coverPkg = "github.com/randomizedcoder/xtcp2/...";
  };

  # xtcp2-mac: the macOS TCP collector (docs/design-macos-tcp-collection.md).
  # Reads net.inet.tcp.pcblist_n and emits XtcpFlatRecords. Built natively on
  # every platform it can run on: on Darwin it is the live collector, elsewhere
  # it still decodes captured blobs (-replay), which is how the fixture tests
  # run on Linux. Not in binaryNames on purpose: like xtcp2-golden it is no
  # fleet binary, so it does not ride into xtcp2-all or any microVM.
  #
  # Destination and enrichment tags are irrelevant to it (cmd/xtcp2-mac never
  # imports pkg/xtcp), so it takes the defaults rather than a -min pname.
  xtcp2-mac = mkGoBinary {
    name = "xtcp2-mac";
    inherit
      src
      commit
      date
      version
      ;
  };

  # The same collector cross-compiled for macOS from a Linux build host, so
  # a Mac needs no nix build to run it: `nix build .#xtcp2-mac-aarch64-darwin`
  # and copy result/bin/xtcp2-mac over. Identical source to the native build
  # (nix/darwin.nix builds the same mkGoBinary call on a Mac); the one
  # difference is `-s -w` instead of a strip(1) pass, see mkGoBinary.nix.
  xtcp2-mac-aarch64-darwin = mkGoBinary {
    name = "xtcp2-mac";
    inherit
      src
      commit
      date
      version
      ;
    goos = "darwin";
    goarch = "arm64";
  };
  xtcp2-mac-x86_64-darwin = mkGoBinary {
    name = "xtcp2-mac";
    inherit
      src
      commit
      date
      version
      ;
    goos = "darwin";
    goarch = "amd64";
  };

  # xtcp2-macd: the privileged reader that feeds xtcp2-mac (see
  # docs/macos-install.md). It is a plain unix-socket server around one
  # sysctl; off macOS that sysctl answers "macOS only", which is what lets
  # its protocol, access rules and launchd wiring be built and tested from
  # Linux. Cross-compiled for the Mac beside the collector.
  xtcp2-macd = mkGoBinary {
    name = "xtcp2-macd";
    inherit
      src
      commit
      date
      version
      ;
  };
  xtcp2-macd-aarch64-darwin = mkGoBinary {
    name = "xtcp2-macd";
    inherit
      src
      commit
      date
      version
      ;
    goos = "darwin";
    goarch = "arm64";
  };
  xtcp2-macd-x86_64-darwin = mkGoBinary {
    name = "xtcp2-macd";
    inherit
      src
      commit
      date
      version
      ;
    goos = "darwin";
    goarch = "amd64";
  };
in
defaultBinaries
// flavorAttrs
// {
  default = defaultBinaries.xtcp2;

  # Build-variant axis for xtcp2.
  xtcp2-debug = byVariant.debug.xtcp2;
  xtcp2-stripped = byVariant.stripped.xtcp2;

  # Coverage-instrumented xtcp2 for the microvm coverage harness.
  inherit xtcp2-cover;

  # Development build with the netlink capture writer compiled in.
  inherit xtcp2-capture;

  inherit xtcp2-golden;

  # macOS collector: native build, plus the two cross-compiled Mac binaries
  # (no-ops on a Mac build host, where the native build IS the darwin one).
  inherit xtcp2-mac;
  inherit xtcp2-mac-aarch64-darwin;
  inherit xtcp2-mac-x86_64-darwin;
  inherit xtcp2-macd;
  inherit xtcp2-macd-aarch64-darwin;
  inherit xtcp2-macd-x86_64-darwin;

  # Joined builds.
  xtcp2-all = joins.default;
  xtcp2-all-debug = joins.debug;
  xtcp2-all-stripped = joins.stripped;

  # tools/ helper binaries (test utilities, default variant only).
  inherit (toolBinaries)
    tcp_server
    tcp_client
    discovery-bench
    rtnlmon-probe
    events-probe
    sockfill
    ipfeed-fixture
    slowloris
    grpcidle
    grpcstorm
    grpcraw
    arppoison
    ;

  # Internal nested sets for downstream consumers (containers/).
  inherit
    byVariant
    joins
    xtcp2ByFlavor
    xtcp2OnlyByFlavor
    ;
}
