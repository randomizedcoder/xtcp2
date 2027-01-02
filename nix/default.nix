# nix/default.nix
#
# Aggregator. Returns the per-system attribute set consumed by flake.nix.
#
# On a Darwin build host the whole Linux surface below (microvms, kernel
# modules, OCI images, borrir, the lint baseline) is skipped and
# nix/darwin.nix supplies the macOS slice: the xtcp2-mac collector, a dev
# shell and three checks. Nothing Linux-only is evaluated there, since every
# binding in the `let` below is lazy.
#
{
  pkgs,
  lib,
  src,
  microvm,
  nixpkgs,
  xdp2,
  rocmErnic,
  borrir,
  iproute2Src,
  linuxSrc,
}:

let
  versions = import ./versions.nix { inherit pkgs; };
  inetDiagAllNetns =
    if pkgs.stdenv.hostPlatform.system == "x86_64-linux" then
      import ./kernel/inet-diag-all-netns.nix {
        inherit pkgs lib goSource;
        xtcp2Package = binaries.xtcp2;
      }
    else
      {
        packages = { };
        checks = { };
        apps = { };
      };
  inetDiagNetNext =
    if pkgs.stdenv.hostPlatform.system == "x86_64-linux" then
      import ./kernel/inet-diag-net-next.nix {
        inherit pkgs lib goSource;
        xtcp2Package = binaries.xtcp2;
      }
    else
      {
        packages = { };
        checks = { };
        apps = { };
      };
  inetDiagBounded =
    if pkgs.stdenv.hostPlatform.system == "x86_64-linux" then
      import ./kernel/inet-diag-net-next.nix {
        inherit pkgs lib goSource;
        xtcp2Package = binaries.xtcp2;
        variant = "bounded";
      }
    else
      {
        packages = { };
        checks = { };
        apps = { };
      };
  inetDiagProfile = import ./kernel/inet-diag-profile.nix { inherit pkgs binaries; };
  inetDiagStockReuse = import ./tests/inet-diag-stock-reuse.nix { inherit pkgs binaries; };
  inetDiagSnapshot =
    if pkgs.stdenv.hostPlatform.system == "x86_64-linux" then
      import ./kernel/inet-diag-net-next.nix {
        inherit pkgs lib goSource;
        xtcp2Package = binaries.xtcp2;
        variant = "snapshot";
      }
    else
      {
        packages = { };
        checks = { };
        apps = { };
      };

  # The tree less the files no Go build reads (lib/goSource.nix), and its
  # vendored copy. The binaries, go-link-monitor and the guest test
  # artifacts use it, so a docs- or Nix-only change leaves them, and the
  # vm-* checks that boot them, cached. Repo-wide checks keep `src`.
  goSrc = import ./lib/goSource.nix { inherit lib src; };
  goSource = {
    src = goSrc;
    inherit
      (import ./lib/goModules.nix {
        inherit pkgs;
        src = goSrc;
        vendorHash = versions.goVendorHash;
      })
      vendoredSource
      ;
  };

  # Per-binary derivations + xtcp2-all join + default = xtcp2.
  binaries = import ./binaries.nix {
    inherit
      pkgs
      lib
      ;
    src = goSrc;
  };

  # Vendored source (used by every check that needs Go deps inside the sandbox).
  goMods = import ./lib/goModules.nix {
    inherit
      pkgs
      src
      ;
    vendorHash = versions.goVendorHash;
  };
  inherit (goMods) vendoredSource;

  linkmonitorPackages = import ./lib/linkmonitor-packages.nix {
    inherit pkgs lib;
    inherit (goSource) src vendoredSource;
  };

  # OCI image(s) — three variants in lockstep with the Go build variants.
  containers = import ./containers {
    inherit
      pkgs
      lib
      src
      binaries
      ;
  };
  ipmetaBootstrapArtifact = import ./ipmeta-bootstrap {
    inherit pkgs lib;
    ipmetaBootstrapTool = binaries.ipmeta-bootstrap;
    lockFile = "${toString src}/nix/ipmeta-bootstrap-lock.json";
  };
  containersWithIpmetaBootstrap =
    let
      allBootstrapContainers = import ./containers {
        inherit
          pkgs
          lib
          src
          binaries
          ipmetaBootstrapArtifact
          ;
        daemonAttrSuffix = "-bootstrap";
        daemonTagSuffix = "-bootstrap";
      };
      isUsefulBootstrapImage =
        n:
        n == "oci-xtcp2-bootstrap"
        || n == "oci-xtcp2-debug-bootstrap"
        || n == "oci-xtcp2-stripped-bootstrap"
        || lib.hasSuffix "-asn-bootstrap" n
        || lib.hasSuffix "-enrich-bootstrap" n;
    in
    lib.filterAttrs (n: _v: isUsefulBootstrapImage n) allBootstrapContainers;

  # Protobuf FileDescriptorSet for the XtcpFlatRecord schema. Kept for
  # external consumers that want the .desc without standing up the whole
  # microvm (built and exposed below as the `xtcp-flat-record-desc`
  # package).
  mkProtoDescSet = import ./lib/mkProtoDescSet.nix { inherit pkgs lib src; };
  xtcpFlatRecordDescPackage = mkProtoDescSet {
    name = "xtcp_flat_record";
    protoFile = "proto/xtcp_flat_record/v1/xtcp_flat_record.proto";
  };

  # MicroVM infrastructure (per supported arch)
  microvms = import ./microvms {
    inherit
      pkgs
      lib
      microvm
      nixpkgs
      ;
    xtcp2Package = binaries.xtcp2;
    xtcp2AllPackage = binaries.xtcp2-all;
    inherit goipParityScope goipParityTiming;
    ipfeedCollectorPackage = binaries."ipfeed-collector";
    ipmetaBootstrapTool = binaries.ipmeta-bootstrap;
    xtcp2CoverPackage = binaries.xtcp2-cover;
    tcpStressImage = containers.oci-xtcp2-tcp-stress;
    # The production flavor, so the golden capture records what the fleet runs.
    goldenXtcp2Package = binaries.xtcp2-s3parquet-enrich;
    goldenTool = binaries.xtcp2-golden;
    inherit rdmaCaptureManifest ernic;
  };

  # Static analysis + audit checks
  checks = import ./checks {
    inherit
      pkgs
      lib
      src
      vendoredSource
      binaries
      xdp2
      lintBaselineMeasure
      ;
    linkmonitor = linkmonitorPackages.go-link-monitor;
  };

  # borrIR (LLVM-IR borrow checker) over the two C sides of the netlink
  # boundary: iproute2 and the kernel's netlink surface (nix/borrir).
  # The reports are packages, not checks: findings are a review queue
  # (review.txt), not a pass/fail gate. The selftests of the ownership
  # rules ARE checks, so the rule files cannot silently rot.
  #
  # Named borrirAnalysis, not borrir: the let-bound name would shadow
  # the borrir function parameter inside its own `inherit borrir` (Nix
  # lets are recursive), which used to smuggle this module attrset into
  # nativeBuildInputs and fail with "Dependency is not of a valid type".
  borrirAnalysis = import ./borrir {
    inherit
      pkgs
      lib
      iproute2Src
      linuxSrc
      borrir
      ;
  };

  # Runtime checks for the BN1/BN2 notes (nix/kernel/net-leak.nix).
  netLeak =
    if pkgs.stdenv.hostPlatform.system == "x86_64-linux" then
      import ./kernel/net-leak.nix {
        inherit pkgs lib linuxSrc;
      }
    else
      {
        packages = { };
        checks = { };
      };

  # The NFS fuzz kernel and its boot guest (nix/kernel/nfs-fuzz.nix,
  # docs/nfs/analysis-plan.md N4): the same pin, allmodconfig plus
  # KASAN/KCOV and the NFS set =y, the crasher-collection loop's base.
  nfsFuzz =
    if pkgs.stdenv.hostPlatform.system == "x86_64-linux" then
      import ./kernel/nfs-fuzz.nix {
        inherit pkgs lib linuxSrc;
      }
    else
      {
        packages = { };
        checks = { };
        apps = { };
      };

  # nfsreplay (nix/nfswire-replay.nix, tools/nfsreplay): the index and the
  # replay server of the NFS capture corpus (pkg/nfswire/testdata), and the
  # check over the tool's tests and the committed corpus.
  nfswireReplay = import ./nfswire-replay.nix {
    inherit pkgs src;
    inherit (versions) go;
  };

  # nfsfuzz (nix/nfsfuzz.nix, tools/nfsfuzz): the server-side fuzzing
  # runner of the NFS wire (docs/nfs/analysis-plan.md N6-T02), built with
  # the RPC client and the walker; its seeds are the corpus's calls.
  nfsFuzzRunner = import ./nfsfuzz.nix {
    inherit pkgs src;
    inherit (versions) go;
    nfsreplay = nfswireReplay;
  };

  # The NFS capture guest (nix/kernel/nfs-capture.nix, docs/nfs/analysis-plan.md
  # N5): a stock kernel from the same pin, a server and a client on loopback,
  # tcpdump on lo; the seed corpus for the reply-side fuzzing.
  nfsCapture =
    if pkgs.stdenv.hostPlatform.system == "x86_64-linux" then
      import ./kernel/nfs-capture.nix {
        inherit pkgs lib linuxSrc;
      }
    else
      {
        packages = { };
        checks = { };
        apps = { };
      };

  # The NFS replay guest (nix/kernel/nfs-replay.nix): the capture guest's
  # kernel with the replay server in place of the server; the captures
  # replayed into a mount.
  nfsReplay =
    if pkgs.stdenv.hostPlatform.system == "x86_64-linux" then
      import ./kernel/nfs-replay.nix {
        inherit pkgs lib linuxSrc;
        nfsreplay = nfswireReplay;
      }
    else
      {
        checks = { };
        apps = { };
      };

  # The nfsd fuzz guest (nix/kernel/nfsd-fuzz.nix): the fuzz kernel's nfsd
  # under the runner's requests.
  nfsdFuzz =
    if pkgs.stdenv.hostPlatform.system == "x86_64-linux" then
      import ./kernel/nfsd-fuzz.nix {
        inherit pkgs lib linuxSrc;
        nfsfuzz = nfsFuzzRunner;
      }
    else
      {
        checks = { };
        apps = { };
      };

  # Behavioral test runners
  tests = import ./tests {
    inherit
      pkgs
      lib
      src
      vendoredSource
      goSource
      binaries
      microvms
      linkmonitorPackages
      containers
      ipmetaBootstrapArtifact
      ;
    ipmetaSnapshotImage = containersWithIpmetaBootstrap.oci-xtcp2-s3parquet-enrich-bootstrap;
  };

  # Privileged runner for live netlink checks and root-owned performance
  # profiles. It reuses the cached performance test artifact and only boots
  # when explicitly invoked.
  linkmonitorPerformanceVm = import ./microvms/linkmonitor-performance.nix {
    inherit pkgs lib nixpkgs;
    artifact = tests.test-linkmonitor-performance;
    rdmaNativeBench = linkmonitorPerformance.packages.bench-linkmonitor-rdma-native;
  };

  # Repeatable performance commands share the cached compiled artifact but
  # keep fresh measurements outside Nix build outputs.
  linkmonitorPerformance = import ./tests/linkmonitor-perf {
    inherit pkgs src;
    artifact = tests.test-linkmonitor-performance;
  };

  # Red-team harness wiring (docs/redteam-plan.md, docs/redteam-implementation.md,
  # docs/redteam-harness.md). Apps run on the harness host (l); only the lint is
  # a `nix flake check` member.
  # vagrant is licensed bsl11, which nixpkgs marks unfree: it is evaluated in
  # its own allowUnfree instance so neither the dev shell nor any other flake
  # output needs NIXPKGS_ALLOW_UNFREE. Only the redteam-* apps pull it in.
  redteamVagrant =
    (import nixpkgs {
      inherit (pkgs.stdenv.hostPlatform) system;
      config.allowUnfree = true;
    }).vagrant;
  redteam = import ./redteam.nix {
    inherit pkgs lib src;
    vagrant = redteamVagrant;
    inherit (binaries)
      xtcp2client
      xtcp2ctl
      sockfill
      ipfeed-fixture
      ipmeta-bootstrap
      slowloris
      grpcidle
      grpcstorm
      grpcraw
      arppoison
      goip
      ;
    inherit (containers) oci-xtcp2 oci-xtcp2-tcp-stress;
  };

  # rocm-ernic, read once (nix/ernic): the ionic VM checks and the golden
  # VM's ionic NICs share these store paths.
  ernic = import ./ernic { inherit pkgs lib rocmErnic; };

  # Guest tests that report through the serial console, each built around
  # microvms/mkVmCheck.nix's runner: checks.vm-<name>, run in the build
  # sandbox with KVM and cached by its inputs, and the app test-<name>-vm,
  # the same run with its evidence under ~/.cache/xtcp2-vm.
  vmTests =
    let
      ionic =
        faults:
        import ./microvms/linkmonitor-ionic.nix {
          inherit pkgs lib nixpkgs;
          artifact = tests.test-linkmonitor-rdma-build;
          monitor = linkmonitorPackages.go-link-monitor;
          ernicModule = ernic.guestModule;
          ernicRun = ernic.run;
          inherit rdmaCaptureManifest faults;
        };
    in
    {
      tcp-controller = import ./tests/tcp-controller {
        inherit
          pkgs
          lib
          binaries
          nixpkgs
          ;
        inherit (goSource) vendoredSource;
      };
      goip-argv-paths = import ./tests/goip-argv-paths.nix {
        inherit pkgs lib nixpkgs;
        monitor = linkmonitorPackages.go-link-monitor;
        inherit (binaries) goip;
      };
      linkmonitor-embedding = import ./microvms/linkmonitor-embedding.nix {
        inherit pkgs lib nixpkgs;
        artifact = tests.test-linkmonitor-embedding;
      };
      linkmonitor-ionic = ionic false;
      linkmonitor-ionic-faults = ionic true;
      linkmonitor-rdma = import ./microvms/linkmonitor-rdma.nix {
        inherit
          pkgs
          lib
          microvm
          nixpkgs
          binaries
          ;
        artifact = tests.test-linkmonitor-rdma-build;
      };
      linkmonitor-performance = linkmonitorPerformanceVm;
      xtcp2-linkmonitor = import ./tests/xtcp2-linkmonitor.nix {
        inherit pkgs lib nixpkgs;
        inherit (binaries) xtcp2;
      };
      xtcp2-scrape-auth = import ./tests/xtcp2-scrape-auth.nix {
        inherit pkgs lib nixpkgs;
        inherit (binaries) xtcp2;
      };
      xtcp2-ip-listen = import ./tests/xtcp2-ip-listen.nix {
        inherit pkgs lib nixpkgs;
        inherit (binaries) xtcp2;
      };
    };
  vmChecks = lib.mapAttrs' (name: t: lib.nameValuePair "vm-${name}" t.vmCheck.check) vmTests;
  # Longer repeated discovery/rollback run; opt in separately from vm-all.
  tcpControllerSoak = import ./tests/tcp-controller {
    inherit
      pkgs
      lib
      binaries
      nixpkgs
      ;
    inherit (goSource) vendoredSource;
    soak = true;
  };

  # Dev shell
  devshell = import ./devshell.nix { inherit pkgs; };

  # Every Go fuzz target: the `fuzz-all` app for long runs from a checkout,
  # and a short sandboxed check (nix/fuzz-all.nix).
  fuzzAll = import ./fuzz-all.nix {
    inherit pkgs;
    inherit (goSource) vendoredSource;
  };

  # Proto plumbing
  protos = import ./protos { inherit pkgs src; };

  # Pedantic code-quality aggregator: runs every static-analysis tool +
  # custom audit, never short-circuits, emits a single markdown report.
  qualityReport = import ./quality-report {
    inherit
      pkgs
      vendoredSource
      src
      ;
  };

  # Per-linter auto-fix helper: lets a fix-sweep produce one commit per
  # linter category instead of one giant mixed-bag commit. Invoked via
  # `nix run .#lint-fix-one -- <linter>` from the repo root.
  #
  # Uses the comprehensive config so Tier-2-only auto-fixable linters
  # (misspell, nakedret) are reachable; `--enable-only` scopes the run
  # to just the requested linter so the diff is clean.
  #
  # `--modules-download-mode=mod` overrides the config's `vendor` setting
  # (which exists for the Nix sandbox's vendoredSource path). Locally the
  # repo has no committed vendor/ tree, so we fall back to module-mode
  # against the user's GOMODCACHE.
  coverageMerge = import ./coverage-merge.nix { inherit pkgs; };

  # `nix run .#goip-coverage` from the repo root: internal/goip's unit-test
  # coverage by object, written into docs/netlink/coverage-status.md.
  goipCoverage = import ./goip-coverage.nix { inherit pkgs; };

  # `nix run .#goip-parity-scope -- -base origin/main`: the goip-parity
  # sections a change can affect (tools/parityscope). The parity runner's
  # --changed-since runs the same binary.
  goipParityScope = import ./goip-parity-scope.nix {
    inherit pkgs;
    inherit (versions) go;
  };

  # `nix run .#goip-parity-timing -- LOG`: the time report of a parity run
  # made with --timing (tools/paritytiming).
  goipParityTiming = import ./goip-parity-timing.nix {
    inherit pkgs;
    inherit (versions) go;
  };

  # Reproducible nlmon-based capture of real rtnetlink DUMP replies for the
  # pkg/xtcpnl testdata harness. Invoked via
  # `nix run .#capture-netlink-fixtures` from the repo root; see the file
  # header for the filtering/versioning rationale.
  captureNetlinkFixtures = import ./capture-netlink-fixtures.nix { inherit pkgs; };

  # The go-native RDMA testdata tools (GO-NATIVE-RDMA-DESIGN.md "Testdata"):
  # the capture script the rxe and ionic guests and `l` run, the redaction
  # and manifest tool, and the host app `nix run .#capture-rdma-testdata`.
  rdmaNativeCapture = import ./tests/rdma-native-capture.nix { inherit pkgs; };
  rdmaCaptureManifest = import ./tests/rdma-capture-manifest.nix {
    inherit pkgs;
    inherit (goSource) vendoredSource;
  };
  captureRdmaTestdata = import ./capture-rdma-testdata.nix {
    inherit pkgs rdmaNativeCapture rdmaCaptureManifest;
    umadTests = tests.test-linkmonitor-rdma-build;
  };

  # Asks the upstream remotes where `main` actually is and reports how far
  # behind each pin in nix/upstream-pins.json has fallen. A RUNNER rather than
  # a check for the same reason captureNetlinkFixtures is one: the `nix flake
  # check` sandbox has no network, so it cannot answer "has upstream moved?".
  # Its hermetic counterpart, checks.upstream-pins, keeps the manifest honest.
  checkUpstreamPins = import ./check-upstream-pins.nix { inherit pkgs; };

  # Live-database counterpart of checks.govulncheck, for the same reason.
  govulncheckFresh = import ./govulncheck-fresh.nix {
    inherit pkgs versions;
    inherit (checks.govulncheck) allTags;
  };

  sbomFor = import ./lib/sbom.nix { inherit pkgs versions; };

  # The five golangci-lint tier helpers (lint-quick / lint /
  # lint-comprehensive / lint-fix / lint-new). They live in their own file
  # because nix/devshell.nix puts the very same derivations on the dev
  # shell's PATH — one definition, so the shell and the flake cannot drift.
  lintTiers = import ./lint-tiers.nix { inherit pkgs; };

  # The JSON half of the lint ratchet: runs all three tiers and records each
  # one's findings AND its own exit code, succeeding either way. Consumed by
  # checks.lint-baseline and by `nix run .#update-lint-baseline`.
  lintBaselineMeasure = import ./lint-baseline-measure.nix {
    inherit pkgs vendoredSource;
  };

  # The netns-cleanup half of cmd/nsTest's `make run` (TODO-SOON §9): delete
  # the churn harness's namespaces, exactly ns<N> (cmd/nsTest/nsTest.go
  # namespaceName), and nothing else in /run/netns. Absorbed from
  # cmd/nsTest/delete_network_namespaces.bash, which was live only through the
  # Makefile and reached by no lint; as a writeShellApplication its text is
  # shellcheck'd at build time. It self-elevates (EUID is a bash builtin, so
  # the check needs nothing on PATH) and exits 1 if any delete failed, so
  # `make run` stops instead of starting nsTest over stale namespaces.
  nsTestCleanup = pkgs.writeShellApplication {
    name = "ns-test-cleanup";
    runtimeInputs = [ pkgs.iproute2 ];
    text = ''
      if [[ ''${EUID} -ne 0 ]]; then
        exec sudo "$0" "$@"
      fi
      netns_dir=/run/netns
      if [[ ! -d ''${netns_dir} ]]; then
        echo "no network namespace directory at ''${netns_dir}"
        exit 0
      fi
      removed=0
      failed=0
      for ns in "''${netns_dir}"/*; do
        name=''${ns##*/}
        [[ -e ''${ns} && ''${name} =~ ^ns[0-9]+$ ]] || continue
        if ip netns del "''${name}"; then
          echo "removed: ''${name}"
          removed=$((removed + 1))
        else
          echo "failed to remove: ''${name}" >&2
          failed=$((failed + 1))
        fi
      done
      echo "ns-test-cleanup: removed ''${removed}, failed ''${failed}"
      [[ ''${failed} -eq 0 ]]
    '';
  };

  lintFixOne = pkgs.writeShellApplication {
    name = "xtcp2-lint-fix-one";
    runtimeInputs = [ versions.golangci-lint ];
    text = ''
      set -eu
      if [ $# -lt 1 ]; then
        echo "usage: lint-fix-one <linter>" >&2
        echo "  e.g. lint-fix-one gocritic" >&2
        exit 2
      fi
      if [ ! -f flake.nix ]; then
        echo "lint-fix-one: must be run from the xtcp2 repo root" >&2
        exit 2
      fi
      exec golangci-lint run \
        --config .golangci-comprehensive.yml \
        --modules-download-mode=mod \
        --max-issues-per-linter=0 --max-same-issues=0 \
        --enable-only="$1" \
        --fix ./...
    '';
  };

  focusedQuality = pkgs.writeShellApplication {
    name = "xtcp2-focused-quality";
    runtimeInputs = [
      pkgs.nix
      versions.go
    ];
    text = ''
      set -eu

      if [ ! -f flake.nix ]; then
        echo "focused-quality: must be run from the xtcp2 repo root" >&2
        exit 2
      fi

      # Use path:. for local focused iteration so WIP files that are not yet
      # tracked by git still enter the Nix source. Override for CI/release
      # parity with: XTCP2_FLAKE_REF=. nix run .#focused-quality
      FLAKE_REF=''${XTCP2_FLAKE_REF:-path:.}

      echo "==> building cacheable focused test derivations"
      nix build --accept-flake-config \
        "$FLAKE_REF#test-focused-asn-locality" \
        "$FLAKE_REF#test-focused-goip" \
        "$FLAKE_REF#test-focused-gotc-write" \
        "$FLAKE_REF#test-focused-gobridge-write" \
        "$FLAKE_REF#test-focused-gordma" \
        "$FLAKE_REF#test-focused-xtcp-enrich" \
        "$FLAKE_REF#test-focused-xtcp-treatment"

      echo "==> focused quality checks passed"
    '';
  };

  ociImageSizeReport = pkgs.writeShellApplication {
    name = "xtcp2-oci-size-report";
    runtimeInputs = with pkgs; [
      coreutils
      gawk
      nix
    ];
    text = ''
            set -eu

            mode="default"
            while [ $# -gt 0 ]; do
              case "$1" in
                --default|--slim) mode="default"; shift ;;
                --fat) mode="fat"; shift ;;
                --all) mode="all"; shift ;;
                -h|--help)
                  cat <<'EOF'
      usage: oci-size-report [--default|--slim|--fat|--all]

      Streams docker-loadable OCI tarballs and prints CSV:
        attr,bytes,mib

      Default measures the slim daemon matrix plus standalone images. Use --fat for
      oci-xtcp2{,-debug,-stripped}; use --all for both sets.

      Set XTCP2_FLAKE_REF=. for committed-source parity, or leave it unset to use
      path:. so local WIP files are included.
      EOF
                  exit 0
                  ;;
                *) echo "unknown arg: $1" >&2; exit 2 ;;
              esac
            done

            if [ ! -f flake.nix ]; then
              echo "oci-size-report: must be run from the xtcp2 repo root" >&2
              exit 2
            fi

            FLAKE_REF=''${XTCP2_FLAKE_REF:-path:.}

            fat_attrs=(
              oci-xtcp2 oci-xtcp2-debug oci-xtcp2-stripped
            )
            slim_attrs=(
              oci-xtcp2-min oci-xtcp2-min-asn oci-xtcp2-min-locality oci-xtcp2-min-enrich
              oci-xtcp2-kafka oci-xtcp2-kafka-asn oci-xtcp2-kafka-locality oci-xtcp2-kafka-enrich
              oci-xtcp2-nats oci-xtcp2-nats-asn oci-xtcp2-nats-locality oci-xtcp2-nats-enrich
              oci-xtcp2-nsq oci-xtcp2-nsq-asn oci-xtcp2-nsq-locality oci-xtcp2-nsq-enrich
              oci-xtcp2-valkey oci-xtcp2-valkey-asn oci-xtcp2-valkey-locality oci-xtcp2-valkey-enrich
              oci-xtcp2-s3parquet oci-xtcp2-s3parquet-asn oci-xtcp2-s3parquet-locality oci-xtcp2-s3parquet-enrich
              oci-ipfeed-collector oci-xtcp2client oci-xtcp2ctl oci-xtcp2-tcp-stress
            )

            attrs=()
            case "$mode" in
              default) attrs=("''${slim_attrs[@]}") ;;
              fat) attrs=("''${fat_attrs[@]}") ;;
              all) attrs=("''${fat_attrs[@]}" "''${slim_attrs[@]}") ;;
            esac

            printf 'attr,bytes,mib\n'
            for attr in "''${attrs[@]}"; do
              path=$(nix build --no-link --print-out-paths --accept-flake-config "$FLAKE_REF#$attr")
              bytes=$("$path" | wc -c)
              mib=$(awk -v b="$bytes" 'BEGIN { printf "%.1f", b / 1024 / 1024 }')
              printf '%s,%s,%s\n' "$attr" "$bytes" "$mib"
            done
    '';
  };

  # User-facing wrapper that refreshes docs/quality-report.md from the
  # current source tree. Invoked via `nix run .#update-quality-report`.
  #
  # With --with-microvm, additionally:
  #   1. Boot the coverage-instrumented microvm via
  #      `nix run .#microvm-x86_64-lifecycle-coverage` and scrape the
  #      Go coverage data dump from its serial console.
  #   2. Merge the VM profile with the host-only profile produced by
  #      .#quality-report via `nix run .#coverage-merge`.
  #   3. Re-run the quality-report aggregator binary with the merged
  #      profile through the new -coverage-out flag (no Nix rebuild
  #      needed for the merge step).
  # Result: the headline coverage % in docs/quality-report.md
  # reflects io_uring + real netlink + namespace paths the host
  # sandbox can't exercise.
  updateQualityReport = pkgs.writeShellApplication {
    name = "xtcp2-update-quality-report";
    runtimeInputs = with pkgs; [
      coreutils
      git
      versions.go
    ];
    text = ''
      set -eu

      WITH_MICROVM=0
      while [ $# -gt 0 ]; do
        case "$1" in
          --with-microvm) WITH_MICROVM=1; shift ;;
          -h|--help)
            echo "usage: update-quality-report [--with-microvm]"
            exit 0
            ;;
          *) echo "unknown arg: $1" >&2; exit 2 ;;
        esac
      done

      if [ ! -f flake.nix ]; then
        echo "update-quality-report: must be run from the xtcp2 repo root" >&2
        exit 2
      fi

      # Step 1: optionally run both microvm-coverage lifecycles
      # (stdlib + iouring) and collect their coverage scrape dirs.
      # Each variant exercises different code paths inside the daemon
      # — the iouring one is the only way to reach the netlinkerIoUring
      # body without a real io_uring-capable kernel.
      VMDIR_STD=""
      VMDIR_IOU=""
      if [ "$WITH_MICROVM" = "1" ]; then
        VMDIR_STD="$(mktemp -d -t xtcp2cov-std-XXXXXX)"
        echo "==> running .#microvm-x86_64-lifecycle-coverage (stdlib)"
        echo "    scrape dir: $VMDIR_STD"
        XTCP2_COVERDIR="$VMDIR_STD" \
          nix run --accept-flake-config .#microvm-x86_64-lifecycle-coverage \
          || echo "WARNING: stdlib microvm lifecycle exited non-zero; coverage may be partial"

        VMDIR_IOU="$(mktemp -d -t xtcp2cov-iou-XXXXXX)"
        echo "==> running .#microvm-x86_64-lifecycle-coverage-iouring"
        echo "    scrape dir: $VMDIR_IOU"
        XTCP2_COVERDIR="$VMDIR_IOU" \
          nix run --accept-flake-config .#microvm-x86_64-lifecycle-coverage-iouring \
          || echo "WARNING: iouring microvm lifecycle exited non-zero; coverage may be partial"

        n_std=$(find "$VMDIR_STD" -type f 2>/dev/null | wc -l)
        n_iou=$(find "$VMDIR_IOU" -type f 2>/dev/null | wc -l)
        echo "==> microvm coverage files: stdlib=$n_std iouring=$n_iou"
        if [ "$n_std" -eq 0 ] && [ "$n_iou" -eq 0 ]; then
          echo "WARNING: no coverage files scraped from either VM; falling back to host-only"
          WITH_MICROVM=0
        fi
      fi

      echo "==> building .#quality-report (Tier 2 takes ~10 min on a cold cache;"
      echo "    Nix-cached on subsequent runs)"
      result=$(nix build --no-link --print-out-paths --accept-flake-config .#quality-report)

      mkdir -p docs

      if [ "$WITH_MICROVM" = "1" ]; then
        echo "==> merging host + microvm coverage profiles"
        MERGED=$(mktemp -t merged-cov-XXXXXX.out)
        # nix run .#coverage-merge handles host+VM merge: produces a
        # mode-set profile keyed on the host's block universe with
        # counts upgraded where any VM run also covered the block.
        # Multiple --vm-dir flags are union-merged via covdata textfmt.
        MERGE_ARGS=(--host "$result/raw/coverage.out" --out "$MERGED")
        n_std=$(find "$VMDIR_STD" -type f 2>/dev/null | wc -l)
        n_iou=$(find "$VMDIR_IOU" -type f 2>/dev/null | wc -l)
        if [ "$n_std" -gt 0 ]; then MERGE_ARGS+=(--vm-dir "$VMDIR_STD"); fi
        if [ "$n_iou" -gt 0 ]; then MERGE_ARGS+=(--vm-dir "$VMDIR_IOU"); fi
        nix run --accept-flake-config .#coverage-merge -- "''${MERGE_ARGS[@]}" >&2

        # Copy raw/ to a writable temp dir so we can re-run the
        # aggregator with the merged profile in-place. The Nix store
        # path is read-only; we need a writable rawDir for the
        # -coverage-out regeneration step.
        MERGED_RAW=$(mktemp -d -t merged-raw-XXXXXX)
        cp -r "$result/raw/." "$MERGED_RAW/"
        chmod -R +w "$MERGED_RAW"

        echo "==> re-running quality-report with merged profile"
        # Build and run the binary rather than `go run`: `go run` reports
        # "exit status N" and exits 1 regardless (golang/go#26139), which
        # would collapse a coverage-ratchet breach (3) into the generic
        # failure path and print "report may be incomplete" for a report
        # that is in fact complete — the aggregator emits the whole
        # markdown before it evaluates the ratchet. Same fix as
        # nix/quality-report/default.nix.
        QR_BIN=$(mktemp -t quality-report-bin-XXXXXX)
        go build -o "$QR_BIN" ./tools/quality-report
        qr_rc=0
        "$QR_BIN" \
          -raw-dir "$MERGED_RAW" \
          -repo-root . \
          -known-failures ./tools/quality-report/known-failures.txt \
          -coverage-baseline ./docs/coverage-baseline.txt \
          -coverage-max-drop 0.5 \
          -coverage-out "$MERGED" \
          > docs/quality-report.md || qr_rc=$?
        rm -f "$QR_BIN"
        if [ "$qr_rc" -eq 3 ]; then
          echo "WARNING: coverage ratchet breach; report is complete, but the" \
               "merged total is below docs/coverage-baseline.txt"
        elif [ "$qr_rc" -ne 0 ]; then
          echo "WARNING: aggregator exited $qr_rc; report may be incomplete"
        fi
      else
        cp "$result/quality-report.md" docs/quality-report.md
      fi

      chmod +w docs/quality-report.md
      echo
      echo "==> wrote docs/quality-report.md"

      if command -v git >/dev/null 2>&1 && git rev-parse --git-dir >/dev/null 2>&1; then
        echo
        echo "==> git diff --stat docs/quality-report.md"
        git diff --stat docs/quality-report.md || true
      fi
    '';
  };

  # User-facing wrapper that regenerates docs/lint-baseline.txt from the current
  # source tree. Invoked via `nix run .#update-lint-baseline` from the repo root.
  #
  # This exists because the baseline cannot be regenerated by hand. Every tier
  # config sets `modules-download-mode: vendor` and the repo has no committed
  # vendor/ tree, so golangci-lint only runs inside the Nix sandbox — which is
  # also the only place the measurement is reproducible. The shape is the same
  # as updateQualityReport above: build the derivation, copy its output into
  # docs/, show the diff.
  #
  # The baseline is a STANDING DECISION, so this deliberately does not run as
  # part of any check or hook. Regenerating it is how an accepted new finding
  # gets recorded, and that belongs in a reviewed commit rather than in a build.
  # The tiers to regenerate, quoted for a bash array and taken from the
  # measurement's own passthru rather than written out again. Pre-computed here
  # because a multi-line ${...} inside the '' '' body below makes nixfmt reflow
  # the whole script. checks/lint-baseline.nix single-sources the same list for
  # the same reason; between them, "which tiers exist" is stated exactly once, in
  # nix/lint-baseline-measure.nix.
  measuredTierArray = pkgs.lib.concatMapStringsSep " " (t: "\"${t}\"") lintBaselineMeasure.tierNames;

  updateLintBaseline = pkgs.writeShellApplication {
    name = "xtcp2-update-lint-baseline";
    runtimeInputs = with pkgs; [
      coreutils
      git
      versions.go
    ];
    text = ''
      set -eu

      if [ ! -f flake.nix ]; then
        echo "update-lint-baseline: must be run from the xtcp2 repo root" >&2
        exit 2
      fi

      tiers=(${measuredTierArray})

      echo "==> building .#lint-baseline-measure (all ''${#tiers[@]} tiers, ~13 min"
      echo "    on a cold cache; Nix-cached on subsequent runs)"
      m=$(nix build --no-link --print-out-paths --accept-flake-config .#lint-baseline-measure)

      for t in "''${tiers[@]}"; do
        echo "    $t: golangci-lint exited $(cat "$m/$t.exit") after $(cat "$m/$t.seconds")s"
      done

      # Built as an array rather than written out flag by flag so that the set of
      # tiers regenerated here cannot drift from the set measured. A tier missing
      # from this list would be written to the baseline as having no findings,
      # and the next check run would then read every one of its findings as newly
      # ADDED.
      args=()
      for t in "''${tiers[@]}"; do
        args+=(-findings "$t=$m/$t.json" -exit "$t=$(cat "$m/$t.exit")")
      done

      mkdir -p docs
      # -update refuses to write when any tier's exit code is above 1, so a
      # timeout cannot be baselined as a clean tree. Let that exit status
      # propagate: a half-written baseline is worse than none.
      go run ./tools/lint-baseline \
        -update \
        -baseline docs/lint-baseline.txt \
        -root . \
        "''${args[@]}"

      chmod +w docs/lint-baseline.txt
      echo
      echo "==> wrote docs/lint-baseline.txt"

      if git rev-parse --git-dir >/dev/null 2>&1; then
        echo
        echo "==> git diff --stat docs/lint-baseline.txt"
        git diff --stat docs/lint-baseline.txt || true
      fi
    '';
  };

  # User-facing wrapper that refreshes the ASN bootstrap snapshot baked into the
  # `*-bootstrap` images. Invoked via `nix run .#update-ipmeta-bootstrap-lock`
  # from the repo root.
  #
  # It fetches every feed in cmd/ipfeed-collector/sources (network access, so
  # this cannot be a derivation), compacts the result with ipmeta-bootstrap and
  # writes nix/ipmeta/bootstrap.lookup.parquet.zst plus the lock that points at
  # it. Like the lint baseline, the snapshot is a reviewed commit, not a build
  # step: images built from one commit always carry the same data.
  #
  # Every source must succeed by default, so a feed outage cannot quietly ship a
  # snapshot with a provider missing. IPFEED_MIN_SUCCESSFUL_SOURCES lowers the
  # bar when a feed is known to be down.
  updateIpmetaBootstrapLock = pkgs.writeShellApplication {
    name = "xtcp2-update-ipmeta-bootstrap-lock";
    runtimeInputs = [
      pkgs.coreutils
      pkgs.findutils
      pkgs.git
      binaries."ipfeed-collector"
      binaries.ipmeta-bootstrap
    ];
    text = ''
      set -eu

      if [ ! -f flake.nix ]; then
        echo "update-ipmeta-bootstrap-lock: must be run from the xtcp2 repo root" >&2
        exit 2
      fi

      sources=cmd/ipfeed-collector/sources
      total=$(find "$sources" -maxdepth 1 -name '*.yaml' | wc -l)
      min="''${IPFEED_MIN_SUCCESSFUL_SOURCES:-$total}"

      tmp=$(mktemp -d)
      trap 'rm -rf "$tmp"' EXIT

      echo "==> fetching $total sources (need $min)"
      ipfeed-collector \
        -sources-dir "$sources" \
        -no-upload \
        -min-successful-sources "$min" \
        -out-file "$tmp/ipfeed.parquet"

      echo "==> compacting"
      mkdir -p nix/ipmeta
      ipmeta-bootstrap -in "$tmp/ipfeed.parquet" -out "$tmp/bootstrap.lookup.parquet.zst"
      install -m 0644 "$tmp/bootstrap.lookup.parquet.zst" nix/ipmeta/bootstrap.lookup.parquet.zst

      cat > nix/ipmeta-bootstrap-lock.json <<'EOF'
      {
        "version": 1,
        "artifact": {
          "path": "./ipmeta/bootstrap.lookup.parquet.zst"
        }
      }
      EOF

      echo
      echo "==> wrote nix/ipmeta/bootstrap.lookup.parquet.zst and nix/ipmeta-bootstrap-lock.json"
      if git rev-parse --git-dir >/dev/null 2>&1; then
        git add nix/ipmeta/bootstrap.lookup.parquet.zst nix/ipmeta-bootstrap-lock.json
        echo "    staged both (flakes only see tracked files)"
        git diff --cached --stat -- nix/ipmeta nix/ipmeta-bootstrap-lock.json || true
      fi
    '';
  };

  # Aggregator that drives the whole microVM integration suite from one
  # command: `nix run .#integration-all`. KVM is a single slot, so every
  # flavor runs SEQUENTIALLY.
  #
  #   default        the 19 lifecycle flavors — each self-terminates on
  #                  its XTCP2_SELF_TEST_OVERALL sentinel (minutes each) —
  #                  then the verdict runners, which terminate on a verdict
  #                  of their own rather than on that sentinel.
  #   --soak         additionally run the 8 duration-bounded runners at
  #                  --duration each (soak + the stress/long flavors).
  #   --duration D   per-soak duration (default 1h); ignored without --soak.
  #
  # Each runner already exits 0/1/2 = PASS/FAIL/TIMEOUT, so we just capture
  # the code, keep going, and fold them into a summary + aggregate exit.
  # Binaries are referenced by store path (lib.getExe), so building this
  # derivation builds every VM it drives — no re-entrant `nix run`.
  integrationAll =
    let
      # label → runner derivation. Order = run order.
      lifecycleFlavors = [
        {
          label = "lifecycle";
          drv = microvms.lifecycle.x86_64.fullTest;
        }
        {
          label = "lifecycle-kernel-6_18";
          drv = microvms.lifecycleKernels.x86_64."6_18".fullTest;
        }
        {
          label = "lifecycle-kernel-7_3-proc";
          drv = microvms.lifecycleKernels.x86_64."7_3-proc".fullTest;
        }
        {
          label = "uds-security";
          drv = microvms.lifecycleUdsSecurity.x86_64.fullTest;
        }
        {
          label = "s3parquet";
          drv = microvms.lifecycleS3Parquet.x86_64.fullTest;
        }
        {
          label = "clickhouse-http";
          drv = microvms.lifecycleClickHttp.x86_64.fullTest;
        }
        {
          label = "clickhouse-pipeline";
          drv = microvms.lifecycleClickPipe.x86_64.fullTest;
        }
        {
          label = "valkey";
          drv = microvms.lifecycleValkey.x86_64.fullTest;
        }
        {
          label = "nats";
          drv = microvms.lifecycleNats.x86_64.fullTest;
        }
        {
          label = "nsq";
          drv = microvms.lifecycleNsq.x86_64.fullTest;
        }
        {
          label = "tcp-sink";
          drv = microvms.lifecycleTcpSink.x86_64.fullTest;
        }
        {
          label = "udp-sink";
          drv = microvms.lifecycleUdpSink.x86_64.fullTest;
        }
        {
          label = "unix-sink";
          drv = microvms.lifecycleUnixSink.x86_64.fullTest;
        }
        {
          label = "unixgram-sink";
          drv = microvms.lifecycleUnixgramSink.x86_64.fullTest;
        }
        {
          label = "coverage";
          drv = microvms.lifecycleCoverage.x86_64.fullTest;
        }
        {
          label = "coverage-iouring";
          drv = microvms.lifecycleCoverageIoUring.x86_64.fullTest;
        }
        # io_uring counterparts: the receiver under the no-drop check, and
        # the datagram and stream destination sends.
        {
          label = "s3parquet-iouring";
          drv = microvms.lifecycleS3ParquetIoUring.x86_64.fullTest;
        }
        {
          label = "udp-sink-iouring";
          drv = microvms.lifecycleUdpSinkIoUring.x86_64.fullTest;
        }
        {
          label = "unix-sink-iouring";
          drv = microvms.lifecycleUnixSinkIoUring.x86_64.fullTest;
        }
      ];
      soakFlavors = [
        {
          label = "soak";
          drv = microvms.soak.x86_64.runner;
        }
        {
          label = "tcp-stress";
          drv = microvms.tcpStress.x86_64.runner;
        }
        {
          label = "clickhouse-pipeline-stress";
          drv = microvms.clickPipeStress.x86_64.runner;
        }
        {
          label = "nats-pipeline-stress";
          drv = microvms.natsPipeStress.x86_64.runner;
        }
        {
          label = "s3parquet-long";
          drv = microvms.s3parquetLong.x86_64.runner;
        }
        {
          label = "s3parquet-stress";
          drv = microvms.s3ParquetStress.x86_64.runner;
        }
        {
          label = "s3parquet-stress-iouring";
          drv = microvms.s3ParquetStressVariants.iouring.x86_64.runner;
        }
        {
          label = "s3parquet-lowfreq";
          drv = microvms.s3ParquetLowfreq.x86_64.runner;
        }
      ];
      # Finite runners with their own verdicts, separate from lifecycle and
      # duration-based soak runners. Keep the aggregate sequential to bound
      # resource use and avoid the older guests' fixed serial-port conflicts.
      verdictFlavors = [
        {
          label = "tcp-controller";
          drv = vmTests.tcp-controller;
        }
        {
          label = "goip-parity";
          drv = microvms.goipParity.x86_64.runner;
        }
      ];
      toLine = f: "${f.label}\t${lib.getExe f.drv}";
      lifecycleLines = lib.concatStringsSep "\n" (map toLine lifecycleFlavors);
      soakLines = lib.concatStringsSep "\n" (map toLine soakFlavors);
      verdictLines = lib.concatStringsSep "\n" (map toLine verdictFlavors);
    in
    pkgs.writeShellApplication {
      name = "xtcp2-integration-all";
      runtimeInputs = with pkgs; [ coreutils ];
      text = ''
        SOAK=0
        DURATION="1h"
        while [ $# -gt 0 ]; do
          case "$1" in
            --soak) SOAK=1; shift ;;
            --duration) DURATION="$2"; shift 2 ;;
            --duration=*) DURATION="''${1#--duration=}"; shift ;;
            -h|--help)
              printf '%s\n' \
                "usage: integration-all [--soak] [--duration <1h|30m|...>]" \
                "" \
                "  Runs the xtcp2 microVM integration suite SEQUENTIALLY (KVM is single-slot)." \
                "" \
                "  default          the 19 lifecycle flavors; each self-terminates on its" \
                "                   XTCP2_SELF_TEST_OVERALL sentinel (minutes each; the" \
                "                   clickhouse-http one can take up to ~20m), then the" \
                "                   verdict runners: tcp-controller (seven guests," \
                "                   measured canaries and netem rollback), then" \
                "                   goip-parity, which captures an" \
                "                   ip/goip/ip triple per command and compares them in" \
                "                   the guest (~5m)." \
                "  --soak           additionally run the 8 duration-bounded runners:" \
                "                   soak, tcp-stress, clickhouse-pipeline-stress," \
                "                   nats-pipeline-stress," \
                "                   s3parquet-long, s3parquet-stress," \
                "                   s3parquet-stress-iouring, s3parquet-lowfreq." \
                "                   Also runs tcp-controller-soak (~30m, fixed cycles)." \
                "  --duration <D>   per-soak duration (default 1h). Ignored without --soak." \
                "" \
                "  Prints a PASS/FAIL/TIMEOUT summary; exits non-zero if any flavor failed." \
                "" \
                "  NOT included (finite, not soaks - run directly if wanted):" \
                "    .#microvm-x86_64-clickhouse-pipeline-rate-runner, .#microvm-x86_64-discovery-bench"
              exit 0
              ;;
            *) echo "unknown arg: $1" >&2; exit 2 ;;
          esac
        done

        LIFECYCLE_JOBS='${lifecycleLines}'
        SOAK_JOBS='${soakLines}'
        VERDICT_JOBS='${verdictLines}'

        results=""
        overall_rc=0

        run_job() {
          label="$1"
          bin="$2"
          shift 2
          echo ""
          echo "########################################################"
          echo "# integration-all: $label"
          echo "########################################################"
          rc=0
          "$bin" "$@" || rc=$?
          case "$rc" in
            0) verdict="PASS" ;;
            1) verdict="FAIL" ;;
            2) verdict="TIMEOUT" ;;
            *) verdict="ERROR($rc)" ;;
          esac
          if [ "$rc" -ne 0 ]; then overall_rc=1; fi
          results="''${results}''${label}\t''${verdict}\n"
          echo "==> $label: $verdict (rc=$rc)"
        }

        echo "==> integration-all: lifecycle sweep (sequential)"
        while IFS=$'\t' read -r label bin; do
          [ -z "$label" ] && continue
          run_job "$label" "$bin"
        done < <(printf '%s\n' "$LIFECYCLE_JOBS")

        echo ""
        echo "==> integration-all: verdict runners (sequential)"
        while IFS=$'\t' read -r label bin; do
          [ -z "$label" ] && continue
          run_job "$label" "$bin"
        done < <(printf '%s\n' "$VERDICT_JOBS")

        if [ "$SOAK" = "1" ]; then
          echo ""
          echo "==> integration-all: soak/stress runners @ --duration $DURATION each"
          while IFS=$'\t' read -r label bin; do
            [ -z "$label" ] && continue
            run_job "$label" "$bin" --duration "$DURATION"
          done < <(printf '%s\n' "$SOAK_JOBS")
          run_job "tcp-controller-soak" "${lib.getExe tcpControllerSoak}"
        fi

        echo ""
        echo "================================================"
        echo " integration-all summary"
        echo "================================================"
        printf '%b' "$results" | while IFS=$'\t' read -r label verdict; do
          [ -z "$label" ] && continue
          printf '  %-32s %s\n' "$label" "$verdict"
        done

        echo ""
        if [ "$overall_rc" -eq 0 ]; then
          echo "ALL PASS"
        else
          echo "SOME FAILED"
        fi
        exit "$overall_rc"
      '';
    };
in
if pkgs.stdenv.hostPlatform.isDarwin then
  import ./darwin.nix { inherit pkgs lib src; }
else
  {
    packages =
      # Per-binary default-variant attrs (xtcp2, clickhouse_protobuflist, …).
      (removeAttrs binaries [
        "byVariant"
        "joins"
        "xtcp2ByFlavor"
        "xtcp2OnlyByFlavor"
      ])
      # Every OCI image, by prefix rather than by hand. `containers` exports
      # nothing but `oci-*` attrs, so filtering instead of enumerating stops a
      # new flavor from having to be declared both there and here. Covers:
      #   oci-xtcp2{,-debug,-stripped}   fat, every cmd binary
      #   oci-xtcp2-<dest>[-<enrich>]    24 slim single-binary daemons
      #   oci-xtcp2client / oci-xtcp2ctl slim gRPC clients
      #   oci-ipfeed-collector           ASN artifact builder
      #   oci-xtcp2-tcp-stress           TCP_MODE-dispatched stress image
      // (lib.filterAttrs (n: _v: lib.hasPrefix "oci-" n) containers)
      # sbom-<binary attr>: a CycloneDX SBOM per binary (nix/lib/sbom.nix).
      // lib.mapAttrs' (name: drv: lib.nameValuePair "sbom-${name}" (sbomFor drv)) (
        lib.filterAttrs (_n: lib.isDerivation) (
          removeAttrs binaries [
            "byVariant"
            "joins"
            "xtcp2ByFlavor"
            "xtcp2OnlyByFlavor"
          ]
        )
      )
      // containersWithIpmetaBootstrap
      // linkmonitorPackages
      # lint-quick / lint / lint-comprehensive / lint-fix / lint-new. `all` is
      # a convenience list for nix/devshell.nix, not a package, so drop it.
      // (removeAttrs lintTiers [ "all" ])
      // {
        regen-protos = protos.regenerate;
        # Buildable form of the ns-test-cleanup app (TODO-SOON §9), so the
        # shellcheck-during-build can be exercised without running the app.
        ns-test-cleanup = nsTestCleanup;
        rdma-native-capture = rdmaNativeCapture;
        rdma-capture-manifest = rdmaCaptureManifest;
        capture-rdma-testdata = captureRdmaTestdata;
      }
      // inetDiagProfile.packages
      // inetDiagAllNetns.packages
      // inetDiagNetNext.packages
      // lib.optionalAttrs pkgs.stdenv.hostPlatform.isx86_64 {
        test-inet-diag-stock-reuse = inetDiagStockReuse;
      }
      // inetDiagBounded.packages
      // inetDiagSnapshot.packages
      // linkmonitorPerformance.packages
      # borrIR reports + compilation databases (nix/borrir/default.nix).
      // borrirAnalysis.packages
      // nfsFuzz.packages
      // nfsCapture.packages
      // nfswireReplay.packages
      // {
        nfsfuzz = nfsFuzzRunner.bin;
        nfsfuzz-seeds = nfsFuzzRunner.seeds;
      }
      // netLeak.packages
      // {
        # IA4-T01 of cmd/go-link-monitor/IP-ARGV-PATHS-IMPLEMENTATION-PLAN.md:
        # `nix run .#test-goip-argv-paths-vm`, which needs /dev/kvm or TCG.
        test-goip-argv-paths-vm = vmTests.goip-argv-paths;
        test-tcp-controller-vm = vmTests.tcp-controller;
        test-tcp-controller-soak-vm = tcpControllerSoak;
        test-linkmonitor-embedding-vm = vmTests.linkmonitor-embedding;
        test-linkmonitor-performance-vm = linkmonitorPerformanceVm;
        test-linkmonitor-rdma-vm = vmTests.linkmonitor-rdma;
        test-linkmonitor-ionic-vm = vmTests.linkmonitor-ionic;
        test-linkmonitor-ionic-faults-vm = vmTests.linkmonitor-ionic-faults;
        test-xtcp2-linkmonitor-vm = vmTests.xtcp2-linkmonitor;
        test-xtcp2-scrape-auth-vm = vmTests.xtcp2-scrape-auth;
        test-xtcp2-ip-listen-vm = vmTests.xtcp2-ip-listen;
        demo-linkmonitor-ionic-profiles = import ./microvms/linkmonitor-ionic-demo.nix {
          inherit pkgs lib nixpkgs;
          monitor = linkmonitorPackages.go-link-monitor;
          ernicModule = ernic.guestModule;
          ernicRun = ernic.run;
        };
        microvm-x86_64 = microvms.vms.x86_64;
        microvm-x86_64-coverage = microvms.vmsCoverage.x86_64;
        microvm-x86_64-coverage-iouring = microvms.vmsCoverageIoUring.x86_64;
        microvm-x86_64-soak = microvms.vmsSoak.x86_64;
        microvm-x86_64-tcp-stress = microvms.vmsTcpStress.x86_64;
        microvm-x86_64-tcp-families = microvms.vmsS3ParquetFamilies.x86_64;
        microvm-x86_64-interface-naming = microvms.vmsInterfaceNaming.x86_64;
        microvm-x86_64-ipmeta-bootstrap = microvms.vmsIpmetaBootstrap.x86_64;
        microvm-x86_64-clickhouse-pipeline = microvms.vmsClickPipe.x86_64;
        microvm-x86_64-clickhouse-http = microvms.vmsClickHttp.x86_64;
        microvm-x86_64-clickhouse-pipeline-rate = microvms.vmsClickPipeRate.x86_64;
        microvm-x86_64-clickhouse-pipeline-stress = microvms.vmsClickPipeStress.x86_64;
        microvm-x86_64-nats-pipeline-stress = microvms.vmsNatsPipeStress.x86_64;
        microvm-x86_64-clickhouse-pipeline-parquet = microvms.vmsClickPipeParquet.x86_64;
        microvm-x86_64-s3parquet-pipeline = microvms.vmsS3Parquet.x86_64;
        microvm-x86_64-valkey = microvms.vmsValkey.x86_64;
        microvm-x86_64-tcp-sink = microvms.vmsTcpSink.x86_64;
        microvm-x86_64-udp-sink = microvms.vmsUdpSink.x86_64;
        microvm-x86_64-unix-sink = microvms.vmsUnixSink.x86_64;
        microvm-x86_64-unixgram-sink = microvms.vmsUnixgramSink.x86_64;
        microvm-x86_64-nats = microvms.vmsNats.x86_64;
        microvm-x86_64-nsq = microvms.vmsNsq.x86_64;
        microvm-x86_64-s3parquet-long = microvms.vmsS3ParquetLong.x86_64;
        microvm-x86_64-s3parquet-stress = microvms.vmsS3ParquetStress.x86_64;
        microvm-x86_64-s3parquet-lowfreq = microvms.vmsS3ParquetLowfreq.x86_64;
        microvm-x86_64-capcheck-fail = microvms.vmsCapCheckFail.x86_64;
        microvm-x86_64-netlink-dump-capture = microvms.vmsNetlinkDumpCapture.x86_64;
        # Boots nothing under `nix build`: mkVm.nix returns
        # config.microvm.declaredRunner, so this builds the guest closure and
        # runs shellcheck over the runner's script, and that is the whole value
        # of having it here. The VM itself only starts under
        # `nix run .#microvm-x86_64-goip-parity`, which needs /dev/kvm.
        microvm-x86_64-goip-parity = microvms.vmsGoipParity.x86_64;
        # Same: builds the guest closure and shellchecks the runner script; the
        # VM starts only under `nix run .#microvm-x86_64-link-write-capture`.
        microvm-x86_64-link-write-capture = microvms.vmsLinkWriteCapture.x86_64;
        # The two guests of `nix run .#microvm-x86_64-lacp-pair-capture`, which
        # starts both; built here for the same closure and shellcheck value.
        microvm-x86_64-lacp-a = microvms.vmsLacpA.x86_64;
        microvm-x86_64-lacp-b = microvms.vmsLacpB.x86_64;
        # The nl_mon capture workbench's guest and its host CLI. The guest
        # does not depend on the repository's source (mkVm.nix
        # isNlcapWorkbench), so this builds nothing new after a Go edit.
        microvm-x86_64-nlcap-workbench = microvms.vmsNlcapWorkbench.x86_64;
        nlcap-ws = microvms.nlcapWorkbench.x86_64.cli;
        # iproute2 7.4.0, the parity pin (nix/iproute2-7-4-0.nix): the
        # goip-parity guest's ip. 7.3.0 stays for the corpus captured with it:
        # the workbench's `nlcap-ws batch --ip $(nix build --print-out-paths
        # .#iproute2_7_3_0)`. Every other VM's ip stays on nixpkgs' iproute2.
        iproute2_7_4_0 = import ./iproute2-7-4-0.nix { inherit pkgs; };
        iproute2_7_3_0 = import ./iproute2-7-3-0.nix { inherit pkgs; };
        # The workbench's BPF lwt object, for `nlcap-ws batch --bpf` (NC8-T02).
        nlcap-lwt-bpf = import ./nlcap-lwt-bpf { inherit pkgs; };

        # Whole-suite aggregator (see `apps.integration-all`). Buildable so
        # `nix build .#integration-all` builds every VM it drives.
        integration-all = integrationAll;
        oci-size-report = ociImageSizeReport;
        ipmeta-bootstrap-artifact = ipmetaBootstrapArtifact;

        # Protobuf FileDescriptorSet — buildable so users can grab the .desc
        # without standing up the whole microvm.
        xtcp-flat-record-desc = xtcpFlatRecordDescPackage;

        # The netlink layout oracle's binary, re-exported at the pin this repo
        # actually audits with. `checks.proto-audit-netlink` runs it in a fixed
        # shape; this is for reading individual answers out of it by hand, which
        # is how the TCPInfo6_10_3 registry pin was diagnosed:
        #
        #   PROTO_AUDIT_XTCP2_SRC=$PWD nix run .#proto-audit -- \
        #     extract --source xtcp2 --proto NL_Diag_TCPInfo --json
        #
        # Free at eval time and already in the check's closure, so exposing it
        # costs nothing beyond this comment. Both env vars override the stale
        # defaults baked into xdp2's wrapper — see nix/upstream-pins.json.
        proto-audit = xdp2.packages.${pkgs.stdenv.hostPlatform.system}.proto-audit;

        # Test runners exposed as packages so they can be built via
        # `nix build .#test-go-unit`, etc.
        test-go-unit = tests.go-unit;
        test-go-bench = tests.go-bench;
        test-tcp-controller-unit = tests.tcp-controller-quality.unit;
        test-tcp-controller-race = tests.tcp-controller-quality.race;
        bench-tcp-controller = tests.tcp-controller-quality.bench;
        bench-tcp-controller-postgres-indexes = tests.tcp-controller-quality.postgres-indexes;
        test-go-race = tests.go-race;
        test-listener-security = tests.listener-security;
        test-proto-deserialize-golden = tests.proto-deserialize-golden;
        test-ipmeta-bootstrap-artifact = tests.ipmeta-bootstrap-artifact;
        test-oci-ipmeta-bootstrap-contents = tests.oci-ipmeta-bootstrap-contents;
        test-ipmeta-bootstrap-snapshot = tests.ipmeta-bootstrap-snapshot;
        test-oci-ipmeta-bootstrap-snapshot-contents = tests.oci-ipmeta-bootstrap-snapshot-contents;
        test-oci-link-monitor-env = tests.oci-link-monitor-env;
        test-focused-asn-locality = tests.focused.focused-asn-locality;
        test-focused-goip = tests.focused.focused-goip;
        test-focused-gotc-write = tests.focused.focused-gotc-write;
        test-focused-gobridge-write = tests.focused.focused-gobridge-write;
        test-focused-gordma = tests.focused.focused-gordma;
        test-focused-xtcp-enrich = tests.focused.focused-xtcp-enrich;
        test-focused-xtcp-treatment = tests.focused.focused-xtcp-treatment;
        test-microvm-lifecycle-x86_64 = tests.microvm-lifecycle.x86_64.fullTest;
        test-microvm-lifecycle-x86_64-ipmeta-bootstrap =
          tests.microvm-lifecycle-ipmeta-bootstrap.x86_64.fullTest;
        test-microvm-lifecycle-x86_64-uds-security = microvms.lifecycleUdsSecurity.x86_64.fullTest;
        test-microvm-lifecycle-x86_64-s3parquet = microvms.lifecycleS3Parquet.x86_64.fullTest;
        test-microvm-lifecycle-x86_64-clickhouse-http = microvms.lifecycleClickHttp.x86_64.fullTest;
        test-microvm-lifecycle-x86_64-clickhouse-pipeline = microvms.lifecycleClickPipe.x86_64.fullTest;
        test-microvm-lifecycle-x86_64-valkey = microvms.lifecycleValkey.x86_64.fullTest;
        test-microvm-lifecycle-x86_64-tcp-sink = microvms.lifecycleTcpSink.x86_64.fullTest;
        test-microvm-lifecycle-x86_64-udp-sink = microvms.lifecycleUdpSink.x86_64.fullTest;
        test-microvm-lifecycle-x86_64-unix-sink = microvms.lifecycleUnixSink.x86_64.fullTest;
        test-microvm-lifecycle-x86_64-unixgram-sink = microvms.lifecycleUnixgramSink.x86_64.fullTest;
        test-microvm-lifecycle-x86_64-nats = microvms.lifecycleNats.x86_64.fullTest;
        test-microvm-lifecycle-x86_64-nsq = microvms.lifecycleNsq.x86_64.fullTest;
        test-microvm-lifecycle-x86_64-interface-naming = microvms.lifecycleInterfaceNaming.x86_64.fullTest;
        test-microvm-lifecycle-x86_64-coverage = microvms.lifecycleCoverage.x86_64.fullTest;
        test-microvm-lifecycle-x86_64-coverage-iouring = microvms.lifecycleCoverageIoUring.x86_64.fullTest;
        test-microvm-lifecycle-x86_64-s3parquet-iouring =
          microvms.lifecycleS3ParquetIoUring.x86_64.fullTest;
        test-microvm-lifecycle-x86_64-udp-sink-iouring = microvms.lifecycleUdpSinkIoUring.x86_64.fullTest;
        test-microvm-lifecycle-x86_64-unix-sink-iouring = microvms.lifecycleUnixSinkIoUring.x86_64.fullTest;

        # Pedantic code-quality report — aggregates every tool's findings.
        quality-report = qualityReport;
        focused-quality = focusedQuality;

        # The three tiers' JSON finding lists. A package rather than a check
        # because it deliberately never fails — see its header for why the
        # measurement has to outlive a red check.
        lint-baseline-measure = lintBaselineMeasure;
      }
      # The s3parquet-stress investigation variants' VMs:
      # microvm-x86_64-s3parquet-stress-nl1 and so on.
      // lib.mapAttrs' (
        name: vmsByArch: lib.nameValuePair "microvm-x86_64-s3parquet-stress-${name}" vmsByArch.x86_64
      ) microvms.vmsS3ParquetStressVariants
      # Per-flavor + per-package test targets. The two imports above each
      # return an attrset whose keys already start with `test-` so they
      # merge straight into the flake's packages namespace.
      // (lib.filterAttrs (n: _v: lib.hasPrefix "test-" n) tests)
      # Red-team harness images/tools (docs/redteam-harness.md).
      // redteam.packages;

    devShells = {
      default = devshell;
    };

    checks =
      checks
      // borrirAnalysis.checks
      // nfsFuzz.checks
      // nfsCapture.checks
      // nfswireReplay.checks
      // nfsReplay.checks
      // nfsdFuzz.checks
      // netLeak.checks
      // {
        clickpipe-verdict = microvms.clickPipeVerdictCheck;
        # Microvm lifecycle per arch shows up alongside the rest of the checks.
        microvm-lifecycle-x86_64 = microvms.checks.x86_64;
        # Namespace discovery on the other side of listns(2): Linux 6.18 (no
        # listns, the /proc scan) and 7.3 with the /proc scan forced.
        microvm-lifecycle-x86_64-kernel-6_18 = microvms.kernelChecks.x86_64."6_18";
        microvm-lifecycle-x86_64-kernel-7_3-proc = microvms.kernelChecks.x86_64."7_3-proc";

        # The nl_mon capture workbench's batch runner and CLI argument
        # handling, with stubs for the helper and ip: no VM.
        nlcap-ws = microvms.nlcapWorkbench.x86_64.check;

        # Every guest test above that runs unattended (vmTests), and vm-all,
        # which builds them all. The fault run needs /dev/net/tun in the
        # sandbox (extra-sandbox-paths); without it, it fails with
        # VM_CHECK_NO_TUN. See linkmonitor-ionic.nix.
        vm-all = pkgs.linkFarm "vm-all" (lib.mapAttrsToList (name: path: { inherit name path; }) vmChecks);
        vm-tcp-controller-soak = tcpControllerSoak.vmCheck.check;
        tcp-controller-unit = tests.tcp-controller-quality.unit;
        tcp-controller-race = tests.tcp-controller-quality.race;

        # Race-detector + per-flavor builds. These run as part of
        # `nix flake check` so a flavor-tag regression (e.g. dest_kafka
        # stops compiling because of a new import cycle) or a fresh
        # data race fails CI immediately. The per-package targets are
        # NOT here — quality-report already runs the all-default-tags
        # case, so per-package would be duplicate work.
        test-go-race = tests.go-race;

        # Every Fuzz* target, 10 s each in the sandbox (about 10-16 min). Runs
        # again whenever the source changes; `nix run .#fuzz-all` for longer.
        test-fuzz-all = fuzzAll.check;

        # The committed golden capture (pkg/xtcp/testdata/golden/<kernel>/):
        # records.jsonl is records.parquet normalized, the Parquet file is
        # scrubbed and has ParquetRow's columns, and the manifest counts its
        # rows. Recapture with `nix run .#capture-golden-records`.
        golden-records =
          pkgs.runCommand "xtcp2-golden-records-check"
            {
              nativeBuildInputs = [ binaries.xtcp2-golden ];
              fixtures = ../pkg/xtcp/testdata/golden;
            }
            ''
              n=0
              for dir in "$fixtures"/*/; do
                echo "checking $dir"
                xtcp2-golden check "$dir"
                n=$((n + 1))
              done
              if [ "$n" -eq 0 ]; then
                echo "no golden fixture under pkg/xtcp/testdata/golden" >&2
                exit 1
              fi
              echo "$n fixture(s) ok" > "$out"
            '';

        # The ASN bootstrap wiring (one-prefix fixture) and the real checked-in
        # snapshot, loaded and looked up, and found byte-identical in the image
        # the fleet runs. A refresh by update-ipmeta-bootstrap-lock that drops a
        # provider or fails to load stops here.
        test-ipmeta-bootstrap-artifact = tests.ipmeta-bootstrap-artifact;
        test-oci-ipmeta-bootstrap-contents = tests.oci-ipmeta-bootstrap-contents;
        test-ipmeta-bootstrap-snapshot = tests.ipmeta-bootstrap-snapshot;
        test-oci-ipmeta-bootstrap-snapshot-contents = tests.oci-ipmeta-bootstrap-snapshot-contents;
      }
      // vmChecks
      // {
        inet-diag-tenant-replay = inetDiagProfile.check;
      }
      // inetDiagAllNetns.checks
      // inetDiagNetNext.checks
      // inetDiagBounded.checks
      // inetDiagSnapshot.checks
      // {
        vm-linkmonitor-performance-bundle = vmTests.linkmonitor-performance.bundleTest;
      }
      # The focused monitor aggregate includes pure/race suites, its unchanged
      # comprehensive lint policy, replay, bounded fuzzing and document checks.
      // {
        inherit (tests) test-linkmonitor;
      }
      // (lib.filterAttrs (n: _v: lib.hasPrefix "test-go-flavor-" n) tests)
      # Red-team harness lint and the offline lib tests — the hermetic members of
      # the red-team program (VM scenarios are apps; see nix/redteam.nix).
      // {
        redteam-lint = redteam.checks.redteam-lint;
        redteam-lib-test = redteam.checks.redteam-lib-test;
      };

    apps = {
      # Fuzz every Fuzz* target from the current checkout, so crashers land in
      # its testdata/fuzz/. FUZZTIME, FUZZ_FILTER etc.: nix/scripts/fuzz-all.bash.
      fuzz-all = {
        type = "app";
        program = "${fuzzAll.script}/bin/fuzz-all";
      };
      test-tcp-controller-vm = {
        type = "app";
        program = "${vmTests.tcp-controller}/bin/test-tcp-controller-vm";
      };
      test-tcp-controller-soak-vm = {
        type = "app";
        program = "${tcpControllerSoak}/bin/test-tcp-controller-soak-vm";
      };
      regen-protos = {
        type = "app";
        program = "${protos.regenerate}/bin/regen-protos";
      };
      # The netns cleanup behind cmd/nsTest's `make run` (TODO-SOON §9).
      ns-test-cleanup = {
        type = "app";
        program = "${nsTestCleanup}/bin/ns-test-cleanup";
      };
      # One poll of the production binary over a fixed workload in a microVM,
      # scrubbed into pkg/xtcp/testdata/golden/<guest kernel>/. Run from the
      # repo root; needs /dev/kvm. See nix/README.md, "Golden records".
      capture-golden-records = {
        type = "app";
        program = "${microvms.goldenCapture.x86_64.runner}/bin/xtcp2-golden-capture-x86_64";
      };
      # Sockets of each address family (IPv4-only, IPv6-only, dual-stack
      # containers and an IPv6 named netns) in a microVM: xtcp2's rows per
      # family must match ss -4 / ss -6. Needs /dev/kvm.
      microvm-x86_64-tcp-families = {
        type = "app";
        program = "${microvms.tcpFamilies.x86_64.runner}/bin/xtcp2-tcp-families-x86_64";
      };
      capture-netlink-fixtures = {
        type = "app";
        program = "${captureNetlinkFixtures}/bin/xtcp2-capture-netlink-fixtures";
      };
      # A real host's RDMA bytes for the go-native decoders, redacted, with a
      # manifest. Read-only unless --gid-trigger or --umad; see the file header.
      capture-rdma-testdata = {
        type = "app";
        program = "${captureRdmaTestdata}/bin/capture-rdma-testdata";
      };
      # Warns when an upstream pin's `main` has moved. Needs network, so it is an
      # app and not a check — see nix/upstream-pins.json for the split.
      check-upstream-pins = {
        type = "app";
        program = "${checkUpstreamPins}/bin/xtcp2-check-upstream-pins";
      };
      # Known vulnerabilities against the live database, and `go mod verify`.
      govulncheck-fresh = {
        type = "app";
        program = "${govulncheckFresh}/bin/xtcp2-govulncheck-fresh";
      };
      # Run the whole microVM integration suite sequentially. Lifecycle sweep
      # by default; `-- --soak [--duration 1h]` adds the duration runners.
      integration-all = {
        type = "app";
        program = "${integrationAll}/bin/xtcp2-integration-all";
      };
      microvm-x86_64-lifecycle = {
        type = "app";
        program = "${microvms.lifecycle.x86_64.fullTest}/bin/xtcp2-lifecycle-full-test-x86_64";
      };
      # Privileged link-monitor benchmark/live-netlink VM. The guest captures an
      # nlmon pcap and returns pprof plus test evidence. This app is for a fresh
      # measurement; checks.vm-linkmonitor-performance runs the same guest as a
      # cached check.
      test-linkmonitor-performance-vm = {
        type = "app";
        program = "${linkmonitorPerformanceVm}/bin/test-linkmonitor-performance-vm";
      };
      microvm-x86_64-lifecycle-uds-security = {
        type = "app";
        program = "${microvms.lifecycleUdsSecurity.x86_64.fullTest}/bin/xtcp2-lifecycle-full-test-x86_64-uds-security";
      };
      microvm-x86_64-lifecycle-s3parquet = {
        type = "app";
        program = "${microvms.lifecycleS3Parquet.x86_64.fullTest}/bin/xtcp2-lifecycle-full-test-x86_64-s3parquet";
      };
      microvm-x86_64-lifecycle-s3parquet-iouring = {
        type = "app";
        program = "${microvms.lifecycleS3ParquetIoUring.x86_64.fullTest}/bin/xtcp2-lifecycle-full-test-x86_64-s3parquet-iouring";
      };
      microvm-x86_64-lifecycle-udp-sink-iouring = {
        type = "app";
        program = "${microvms.lifecycleUdpSinkIoUring.x86_64.fullTest}/bin/xtcp2-lifecycle-full-test-x86_64-udp-sink-iouring";
      };
      microvm-x86_64-lifecycle-unix-sink-iouring = {
        type = "app";
        program = "${microvms.lifecycleUnixSinkIoUring.x86_64.fullTest}/bin/xtcp2-lifecycle-full-test-x86_64-unix-sink-iouring";
      };
      microvm-x86_64-lifecycle-clickhouse-http = {
        type = "app";
        program = "${microvms.lifecycleClickHttp.x86_64.fullTest}/bin/xtcp2-lifecycle-full-test-x86_64-clickhouse-http";
      };
      microvm-x86_64-lifecycle-clickhouse-pipeline = {
        type = "app";
        program = "${microvms.lifecycleClickPipe.x86_64.fullTest}/bin/xtcp2-lifecycle-full-test-x86_64-clickhouse-pipeline";
      };
      microvm-x86_64-lifecycle-valkey = {
        type = "app";
        program = "${microvms.lifecycleValkey.x86_64.fullTest}/bin/xtcp2-lifecycle-full-test-x86_64-valkey";
      };
      microvm-x86_64-lifecycle-tcp-sink = {
        type = "app";
        program = "${microvms.lifecycleTcpSink.x86_64.fullTest}/bin/xtcp2-lifecycle-full-test-x86_64-tcp-sink";
      };
      microvm-x86_64-lifecycle-udp-sink = {
        type = "app";
        program = "${microvms.lifecycleUdpSink.x86_64.fullTest}/bin/xtcp2-lifecycle-full-test-x86_64-udp-sink";
      };
      microvm-x86_64-lifecycle-unix-sink = {
        type = "app";
        program = "${microvms.lifecycleUnixSink.x86_64.fullTest}/bin/xtcp2-lifecycle-full-test-x86_64-unix-sink";
      };
      microvm-x86_64-lifecycle-unixgram-sink = {
        type = "app";
        program = "${microvms.lifecycleUnixgramSink.x86_64.fullTest}/bin/xtcp2-lifecycle-full-test-x86_64-unixgram-sink";
      };
      microvm-x86_64-lifecycle-nats = {
        type = "app";
        program = "${microvms.lifecycleNats.x86_64.fullTest}/bin/xtcp2-lifecycle-full-test-x86_64-nats";
      };
      microvm-x86_64-lifecycle-nsq = {
        type = "app";
        program = "${microvms.lifecycleNsq.x86_64.fullTest}/bin/xtcp2-lifecycle-full-test-x86_64-nsq";
      };
      microvm-x86_64-lifecycle-coverage = {
        type = "app";
        program = "${microvms.lifecycleCoverage.x86_64.fullTest}/bin/xtcp2-lifecycle-full-test-x86_64-coverage";
      };
      microvm-x86_64-lifecycle-coverage-iouring = {
        type = "app";
        program = "${microvms.lifecycleCoverageIoUring.x86_64.fullTest}/bin/xtcp2-lifecycle-full-test-x86_64-coverage-iouring";
      };
      # On-demand long-running soak. Default 1h; pass --duration 24h (or
      # 5m for a smoke run) to override. Not wired into `nix flake check`
      # because it holds a KVM slot for the full duration.
      microvm-x86_64-soak = {
        type = "app";
        program = "${microvms.soak.x86_64.runner}/bin/xtcp2-soak-x86_64";
      };
      # Phase C: docker-in-VM tcp-stress smoke. Boots a microvm with
      # dockerd, loads oci-xtcp2-tcp-stress, and spawns N containers
      # (default 5, configurable via tcpStressNumContainers in mkVm.nix)
      # each running tcp_server + tcp_client. Each container's sockets
      # live in their own /run/docker/netns/ entry — xtcp2 watches that
      # directory and discovers all of them. The runner sleeps for
      # `--duration` (default 180s) then powers off with a summary.
      microvm-x86_64-tcp-stress = {
        type = "app";
        program = "${microvms.tcpStress.x86_64.runner}/bin/xtcp2-tcp-stress-runner-x86_64";
      };
      # Phase E: boots a microvm that runs redpanda + clickhouse as docker
      # containers, with xtcp2 producing inet_diag records into the kafka
      # topic, clickhouse_kafka_engine consuming them, and a materialized
      # view writing them into xtcp.xtcp_flat_records. The microvm exposes
      # /bin/microvm-run directly so users can poke clickhouse via:
      #   docker exec clickhouse clickhouse-client -q 'SELECT count() FROM xtcp.xtcp_flat_records'
      microvm-x86_64-clickhouse-pipeline = {
        type = "app";
        program = "${microvms.vmsClickPipe.x86_64}/bin/microvm-run";
      };

      # Full end-to-end integration stress test over the clickhouse-pipeline
      # stack. Boots the same VM as `-clickhouse-pipeline` but wraps it in a
      # duration-bounded runner that taps the serial console, prints a live
      # ClickHouse row/netns heartbeat, and asserts records kept flowing
      # end-to-end (messages advanced, rows from ≥2 distinct netns_inode) with no panics
      # and reports the RSS/thread trend. Default 1h; pass `--duration 24h` for
      # the production stress run or `--keep-alive` to poke it by hand. Not in
      # `nix flake check` — holds a KVM slot for the full duration.
      microvm-x86_64-clickhouse-pipeline-stress = {
        type = "app";
        program = "${microvms.clickPipeStress.x86_64.runner}/bin/xtcp2-clickpipe-stress-runner-x86_64";
      };

      # The same load and ClickHouse tables through NATS JetStream, with a 60 s
      # NATS outage at 15 min and then hourly. Same options as above.
      microvm-x86_64-nats-pipeline-stress = {
        type = "app";
        program = "${microvms.natsPipeStress.x86_64.runner}/bin/xtcp2-natspipe-stress-runner-x86_64";
      };

      # Runtime-control rate test. Boots the clickhouse-pipeline-rate VM, whose
      # in-VM monitor drives xtcp2ctl through a baseline→fast→revert poll-frequency
      # schedule plus a poll-burst, and asserts the ClickHouse ingest RATE responds
      # and returns. Duration-bounded runner (~9 min); prints the per-phase
      # XTCP2_RATE_* lines and passes only if every verdict is PASS. Not in
      # `nix flake check` — holds a KVM slot.
      microvm-x86_64-clickhouse-pipeline-rate-runner = {
        type = "app";
        program = "${microvms.clickPipeRate.x86_64.runner}/bin/xtcp2-clickpipe-rate-runner-x86_64";
      };

      # Mixed: clickpipe stack (redpanda + clickhouse) plus Garage and a
      # second xtcp2 instance writing parquet. ClickHouse can then query
      # both the kafka path (xtcp.xtcp_flat_records) and the parquet
      # path (via s3() table function against Garage at 127.0.0.1:9000).
      # Same boot model as clickhouse-pipeline — `nix run` boots the VM
      # directly; no host-side runner.
      microvm-x86_64-clickhouse-pipeline-parquet = {
        type = "app";
        program = "${microvms.vmsClickPipeParquet.x86_64}/bin/microvm-run";
      };

      # s3parquet flavor: xtcp2 produces Parquet directly into Garage via the
      # in-VM minio-go client. No Vector. After boot, query the bucket from
      # the host with `rclone lsf -R` (or `duckdb` against
      # s3://xtcp2-records/**/*.parquet) on the forwarded S3 endpoint at
      # http://127.0.0.1:9000.
      microvm-x86_64-s3parquet-pipeline = {
        type = "app";
        program = "${microvms.vmsS3Parquet.x86_64}/bin/microvm-run";
      };

      # On-demand long soak for the s3parquet path. Default 1h with hourly
      # XTCP2_S3PARQUET_HOURLY sentinels; pass `--duration 12h` for the
      # production soak or `--report-interval 60 --duration 5m` for a
      # wiring smoke. Not in `nix flake check` — runs out-of-band like
      # the soak / tcp-stress / clickhouse-pipeline flavors.
      microvm-x86_64-s3parquet-runner = {
        type = "app";
        program = "${microvms.s3parquetLong.x86_64.runner}/bin/xtcp2-s3parquet-runner-x86_64";
      };

      # Parquet→S3 upload stress soak: the s3parquet-long harness (in-VM Garage +
      # xtcp2 writing parquet) PLUS the tcp-stress load containers (20 × 250
      # sockets) and a ~1h object-retention cleanup. Duration-bounded runner taps
      # the serial console, prints an upload/disk heartbeat, and asserts uploads
      # kept advancing, the Garage disk stayed healthy, and RSS/threads stayed
      # bounded, with no restarts/panics. Default 1h; pass `--duration 24h` for
      # the production soak or `--keep-alive` to inspect Garage by hand. Analog of
      # `microvm-x86_64-clickhouse-pipeline-stress`. Not in `nix flake check`.
      microvm-x86_64-s3parquet-stress = {
        type = "app";
        program = "${microvms.s3ParquetStress.x86_64.runner}/bin/xtcp2-s3parquet-stress-runner-x86_64";
      };

      # Parquet→S3 LOW-activity verification: same Garage + container harness as
      # -s3parquet-stress, but xtcp2 polls once an hour with only 2 sockets per
      # container, so the 63 MiB byte cap is never reached and parquet files
      # finalize purely on the staleness TIMER. Confirms the bucket still fills
      # under low poll frequency + low socket count. Reuses the stress runner;
      # run ~2h (`--duration 2h`) so the ~hourly timer flush is captured (first
      # file typically lands ~30 min in). Not in `nix flake check`.
      microvm-x86_64-s3parquet-lowfreq = {
        type = "app";
        program = "${microvms.s3ParquetLowfreq.x86_64.runner}/bin/xtcp2-s3parquet-stress-runner-x86_64";
      };

      # Namespace-discovery A/B benchmark: boots a root microvm that runs the
      # discovery-bench grid (dir-scan vs /proc-scan, over an N×P sweep) against a
      # real kernel, prints the per-cell JSON, then powers off. Pass
      # `--timeout <sec>` to bound the wait. Not in `nix flake check` — holds a KVM
      # slot for the sweep. Override the grid via DISCO_NS_GRID / DISCO_PID_GRID /
      # DISCO_ITERS on the in-VM service if needed.
      microvm-x86_64-discovery-bench = {
        type = "app";
        program = "${microvms.discoveryBench.x86_64.runner}/bin/xtcp2-discovery-bench-x86_64";
      };

      # Socket-scale: xtcp2's socket-count gate, dump caps and per-owner
      # namespace quota against real kernel load (shared-table walk cost,
      # 250k-pair namespace, SYN flood, namespace flood). Prints SOCKSCALE_*
      # lines; exits 0 on OVERALL_PASS. Not in `nix flake check` (~15 min,
      # 8 GiB guest).
      microvm-x86_64-socket-scale = {
        type = "app";
        program = "${microvms.socketScale.x86_64.runner}/bin/xtcp2-socket-scale-x86_64";
      };

      # rtnetlink DUMP capture: boots the same quiet root microvm, then drives it
      # over the serial console with expect rather than running a baked-in
      # oneshot. Builds a dummy-only topology in a throwaway netns — chosen so
      # iproute2 issues no side `ll_link_get`, which is what lets the parity
      # harness compare transaction counts positionally — captures each RTM_GET*
      # dump off an nlmon device in that namespace, records the matching `ip -d`
      # and `ip -j` sidecars, and writes the lot into
      # pkg/xtcpnl/testdata/<guest kernel>/dumps/ — a subdirectory, because five
      # sidecar names collide with the committed event set (the retired
      # nlmon-capture oneshot's, V401) and mean something
      # different in each. A second, advisory set (bridge + veth, under
      # dumps/mesh/) carries the IFLA_MASTER / IFLA_LINKINFO replies the clean
      # set deliberately cannot produce; `--skip-mesh` omits it.
      #
      # Run from the repo root. `--timeout <sec>` bounds the wait, `--out <dir>`
      # overrides the destination. Not in `nix flake check`: /dev/kvm plus a write
      # to the working tree. The expect library underneath it IS checked, by
      # `nix build .#checks.x86_64-linux.vm-lib-exp`, against a local pty shell.
      microvm-x86_64-netlink-dump-capture = {
        type = "app";
        program = "${microvms.netlinkDumpCapture.x86_64.runner}/bin/xtcp2-netlink-dump-capture-x86_64";
      };

      # goip/ip netlink parity, Tier C: boots the same quiet root microvm on the
      # same clean topology as the capture above (one definition, in
      # scripts/netlink-topology.exp — D_control only means what it claims if
      # both come off the same objects), captures an ip → goip → ip triple per
      # command with each side's stdout beside its pcap, then runs `goip-parity
      # compare` IN THE GUEST and reports the verdict it reached.
      #
      # The comparison happening in the guest is the point: the captures never
      # have to leave for the answer to exist, so a failure to exfiltrate the
      # evidence cannot mask a parity failure. `--out <dir>` installs the blob
      # anyway, for inspecting a run that went red.
      #
      # `--keep-going` captures every command even after one comes in short;
      # `--no-allowlist` reports suppressed divergences too. Not in `nix flake
      # check`: /dev/kvm, and SERIAL_PORT is fixed so it cannot run concurrently
      # with any other VM.
      microvm-x86_64-goip-parity = {
        type = "app";
        program = "${microvms.goipParity.x86_64.runner}/bin/xtcp2-goip-parity-x86_64";
      };

      # The same run in a 16-vCPU guest, which --preview needs: after the verdict
      # it replays the commands in several copies at once, for times only
      # (nix/microvms/parity-replay.nix).
      microvm-x86_64-goip-parity-wide = {
        type = "app";
        program = "${microvms.goipParityWide.x86_64.runner}/bin/xtcp2-goip-parity-x86_64";
      };

      # Bond / LACP readback capture, phase 0 of docs/netlink/link-write-path.md:
      # boots a quiet root microvm with the bonding module (max_bonds=0), builds
      # an 802.3ad bond in netns lacpa with a real partner bond in netns lacpb
      # over two veth pairs, and captures lacpa's `ip -d link show` and xstats
      # dumps off nlmon0 in three states - no partner, converged at 0x3f, and
      # one partner port down - each entered by polling the ports' LACP state
      # in sysfs rather than by sleeping. Writes
      # pkg/xtcpnl/testdata/<guest kernel>/link-write/<state>/.
      #
      # Run from the repo root. `--out <dir>` overrides the destination. Not in
      # `nix flake check`: /dev/kvm plus a write to the working tree.
      # The nl_mon capture workbench (docs/netlink/coverage-status.md,
      # "Workbench and generated rows"): `nix run .#nlcap-ws -- up`, then
      # `run` and `batch` as often as you like against the one VM, then
      # `down`. Needs /dev/kvm; `batch` writes to the working tree.
      nlcap-ws = {
        type = "app";
        program = "${microvms.nlcapWorkbench.x86_64.cli}/bin/xtcp2-nlcap-ws";
      };

      microvm-x86_64-link-write-capture = {
        type = "app";
        program = "${microvms.linkWriteCapture.x86_64.runner}/bin/xtcp2-link-write-capture-x86_64";
      };

      # RDMA nldev capture (pkg/xtcpnl/xtcpnl_rdma.go). Boots the
      # netlink-dump-capture VM, adds a soft-RoCE device over a veth pair, and
      # records each read-only `rdma` command's NETLINK_RDMA traffic under
      # strace (nlmon cannot tap that protocol). Writes
      # pkg/xtcpnl/testdata/<guest kernel>/rdma/.
      #
      # Run from the repo root. `--out <dir>` overrides the destination. Not in
      # `nix flake check`: /dev/kvm plus a write to the working tree.
      microvm-x86_64-rdma-capture = {
        type = "app";
        program = "${microvms.rdmaCapture.x86_64.runner}/bin/xtcp2-rdma-capture-x86_64";
      };

      # iproute2 tipc, stock against the two unsent draft patches
      # (docs/netlink/upstream/next-postings 9 and 10), in a guest because
      # running tipc loads the tipc module. `--out <dir>` keeps the output.
      # Not in `nix flake check`: /dev/kvm.
      microvm-x86_64-tipc-patch-check = {
        type = "app";
        program = "${microvms.tipcPatchCheck.x86_64.runner}/bin/xtcp2-tipc-patch-check-x86_64";
      };

      # iproute2 tc and ip, stock against the unsent series 18 draft
      # (docs/netlink/upstream/next-postings/series-18-tc-flower-parse): short
      # MAC addresses in the vlan action and macsec, in a guest because they
      # need act_vlan and real root. `--out <dir>` keeps the output.
      # Not in `nix flake check`: /dev/kvm.
      microvm-x86_64-mac-len-patch-check = {
        type = "app";
        program = "${microvms.macLenPatchCheck.x86_64.runner}/bin/xtcp2-mac-len-patch-check-x86_64";
      };
      # iproute2 bridge and ip, stock against the unsent posting 32 draft
      # (docs/netlink/upstream/next-postings/32-bridge-fdb-flush-help): the word
      # "help" inside bridge fdb flush and the other commands that skip the
      # word after it, in a guest because flushing needs a bridge and real root.
      # `--out <dir>` keeps the output. Not in `nix flake check`: /dev/kvm.
      microvm-x86_64-fdb-help-patch-check = {
        type = "app";
        program = "${microvms.fdbHelpPatchCheck.x86_64.runner}/bin/xtcp2-fdb-help-patch-check-x86_64";
      };
      # resource_test of the kernel selftest netdevsim/devlink.sh, stock and with
      # the unsent kernel-postings/8-netdevsim-devlink-size draft, on iproute2
      # stock and with the unsent posting 24 draft (docs/netlink/upstream), in a
      # guest because it loads netdevsim. `--out <dir>` keeps the output.
      # Not in `nix flake check`: /dev/kvm.
      microvm-x86_64-devlink-size-patch-check = {
        type = "app";
        program = "${microvms.devlinkSizePatchCheck.x86_64.runner}/bin/xtcp2-devlink-size-patch-check-x86_64";
      };
    }
    # The lifecycle and the discovery benchmark on the kernels of
    # discoveryKernels (nix/microvms/default.nix), which span Linux 6.19 where
    # listns(2) arrived: microvm-x86_64-lifecycle-kernel-6_18,
    # microvm-x86_64-lifecycle-kernel-7_3-proc (the /proc scan forced) and
    # microvm-x86_64-discovery-bench-kernel-6_18 and so on.
    // lib.mapAttrs' (
      k: v:
      lib.nameValuePair "microvm-x86_64-lifecycle-kernel-${k}" {
        type = "app";
        program = "${v.fullTest}/bin/xtcp2-lifecycle-full-test-x86_64-kernel-${k}";
      }
    ) microvms.lifecycleKernels.x86_64
    // lib.mapAttrs' (
      k: runner:
      lib.nameValuePair "microvm-x86_64-discovery-bench-kernel-${k}" {
        type = "app";
        program = "${runner}/bin/xtcp2-discovery-bench-x86_64";
      }
    ) microvms.discoveryBench.x86_64.kernels
    # The RDMA capture on the other kernels of rdmaCaptureKernels
    # (nix/microvms/default.nix): microvm-x86_64-rdma-capture-7_2 and so on.
    // lib.mapAttrs' (
      k: runner:
      lib.nameValuePair "microvm-x86_64-rdma-capture-${k}" {
        type = "app";
        program = "${runner}/bin/xtcp2-rdma-capture-x86_64";
      }
    ) microvms.rdmaCapture.x86_64.kernels
    # One section of the link-write capture: microvm-x86_64-link-write-capture-
    # brmpls and so on, the runner above with `--only <section>`
    # (scripts/link-write-sections.exp). Writes only that section's
    # directories.
    // lib.mapAttrs' (
      section: app:
      lib.nameValuePair "microvm-x86_64-link-write-capture-${section}" {
        type = "app";
        program = "${app}/bin/xtcp2-link-write-capture-${section}-x86_64";
      }
    ) microvms.linkWriteCapture.x86_64.sections
    # s3parquet-stress with an investigation variant (see
    # docs/investigations/envelope-post-flush-drop.md): -nl1/-nl4/-nl8 set
    # NETLINKERS, -iouring adds -ioUring, -cpuload adds stress-ng contention,
    # -cpuload-nl1 both. Same runner and flags as
    # microvm-x86_64-s3parquet-stress; the runner FAILs on any post-flush drop.
    # Not in `nix flake check`; -iouring is in `integration-all --soak`.
    // lib.mapAttrs' (
      name: byArch:
      lib.nameValuePair "microvm-x86_64-s3parquet-stress-${name}" {
        type = "app";
        program = "${byArch.x86_64.runner}/bin/xtcp2-s3parquet-stress-runner-x86_64";
      }
    ) microvms.s3ParquetStressVariants
    // {

      # Tier 2 bond / LACP readback capture (link-write-path.md phase 8). Boots
      # two microvms joined by two point-to-point qemu dgram links, no tap and
      # no bridge: lacp-b builds an 802.3ad bond over its two virtio-net ports
      # at boot, and lacp-a is driven over serial to build its own over its two
      # and capture its link and xstats dumps off nlmon0 in three states -
      # converged, one link pulled with QMP set_link, and that link restored.
      # Writes pkg/xtcpnl/testdata/<guest kernel>/link-write/lacp-pair/<state>/.
      #
      # Run from the repo root. `--out <dir>` overrides the destination. Not in
      # `nix flake check`: /dev/kvm plus a write to the working tree.
      microvm-x86_64-lacp-pair-capture = {
        type = "app";
        program = "${microvms.lacpPairCapture.x86_64.runner}/bin/xtcp2-lacp-pair-capture-x86_64";
      };

      quality-report = {
        type = "app";
        program = "${qualityReport}/bin/quality-report";
      };
      update-quality-report = {
        type = "app";
        program = "${updateQualityReport}/bin/xtcp2-update-quality-report";
      };
      update-lint-baseline = {
        type = "app";
        program = "${updateLintBaseline}/bin/xtcp2-update-lint-baseline";
      };
      update-ipmeta-bootstrap-lock = {
        type = "app";
        program = "${updateIpmetaBootstrapLock}/bin/xtcp2-update-ipmeta-bootstrap-lock";
      };
      coverage-merge = {
        type = "app";
        program = "${coverageMerge}/bin/xtcp2-coverage-merge";
      };
      goip-coverage = {
        type = "app";
        program = "${goipCoverage}/bin/xtcp2-goip-coverage";
      };
      goip-parity-scope = {
        type = "app";
        program = "${goipParityScope}/bin/goip-parity-scope";
      };
      goip-parity-timing = {
        type = "app";
        program = "${goipParityTiming}/bin/goip-parity-timing";
      };
      lint-fix-one = {
        type = "app";
        program = "${lintFixOne}/bin/xtcp2-lint-fix-one";
      };
      focused-quality = {
        type = "app";
        program = "${focusedQuality}/bin/xtcp2-focused-quality";
      };
      oci-size-report = {
        type = "app";
        program = "${ociImageSizeReport}/bin/xtcp2-oci-size-report";
      };
    }
    // {
      inet-diag-tenant-replay = inetDiagProfile.app;
    }
    // inetDiagAllNetns.apps
    // inetDiagNetNext.apps
    // inetDiagBounded.apps
    // inetDiagSnapshot.apps
    // nfsFuzz.apps
    // nfsCapture.apps
    // nfsReplay.apps
    // nfsdFuzz.apps
    // linkmonitorPerformance.apps
    # The five tiers as apps too, so `nix run .#lint-quick` works without
    # entering the dev shell. Each derivation's single binary is named for the
    # attr, so the program path is derivable rather than spelled out.
    // (
      let
        tiers = removeAttrs lintTiers [ "all" ];
      in
      lib.mapAttrs (name: drv: {
        type = "app";
        program = "${drv}/bin/${name}";
      }) tiers
    )
    # Red-team harness: one app per scenario (vagrant/scenarios/rt-*.sh) plus
    # lifecycle helpers. See nix/redteam.nix.
    // redteam.apps;

    inherit tests;
  }
