# nix/versions.nix
#
# Pinned tool versions for the xtcp2 Nix flake.
#
# Single source of truth — every other module reads from here.
# Changing a version here propagates to dev shell, build derivations, and checks.
#
{ pkgs }:

{
  # Go toolchain — the latest Go release, as nixpkgs packages it. Keep go.mod's
  # `go` line on the same minor version.
  go = pkgs.go_1_27;

  # protobuf tooling
  inherit (pkgs) buf;
  protoc = pkgs.protobuf; # also provides the protoc builtins (python/pyi/cpp)

  # Local buf codegen plugins (nix-pinned) — used by nix/protos/buf-generate.nix
  # so `buf generate` runs fully offline (no buf-cloud remote plugins). See
  # buf.gen.yaml. grpc-gateway ships protoc-gen-grpc-gateway + protoc-gen-openapiv2;
  # grpc ships grpc_python_plugin + grpc_cpp_plugin.
  inherit (pkgs)
    protoc-gen-go
    protoc-gen-go-grpc
    protoc-gen-go-vtproto
    grpc-gateway
    protoc-gen-dart
    grpc
    ;

  # Static analysis. deadnix (dead Nix bindings) and statix (Nix antipatterns)
  # back nix/checks/{deadnix,statix}.nix — added 2026-09-23 because nothing
  # linted the Nix tree, which is how the dead nix/containers/oci-xtcp2.nix
  # survived unnoticed for months.
  inherit (pkgs)
    golangci-lint
    deadnix
    statix
    ;
  # gosec 2.29.0, the latest release, pins golang.org/x/tools v0.49.0, whose
  # export-data reader stops at version 4; Go 1.27 writes version 5 ("export
  # data version 5 is greater than maximum supported version 4"). gosec's
  # master moved to x/tools v0.52.0, so build that commit, with the pinned Go.
  # Return to `pkgs.gosec` once a gosec release carries x/tools v0.52.0 or later.
  gosec = (pkgs.gosec.override { buildGoModule = pkgs.buildGo127Module; }).overrideAttrs (_: {
    version = "2.29.0-unstable-2026-10-21";
    src = pkgs.fetchFromGitHub {
      owner = "securego";
      repo = "gosec";
      rev = "17ad2dd7533fd4c773d916e2bc81446917d593b5";
      hash = "sha256-k9SUidmfXA+5moxeSvVK5PxkgklvSxSkJ1ei4q49FLo=";
    };
    vendorHash = "sha256-OI84VCRAkKsVB9AMmf1n20toBDhSL64By0pxssXqwwI=";
  });
  inherit (pkgs) nixfmt;

  # Supply chain: nix/checks/govulncheck.nix (with the offline database in
  # nix/lib/govulndb.nix), the govulncheck-fresh app, and the CycloneDX SBOMs.
  inherit (pkgs) govulncheck cyclonedx-gomod;

  # gRPC / proto inspection
  inherit (pkgs) grpcurl;

  # Per-variant build configuration. mkGoBinary picks one by name.
  #
  # Reference: https://words.filippo.io/shrink-your-go-binaries-with-this-one-weird-trick/
  #
  #   debug    — plain `go build` output. Keeps the symbol table and DWARF
  #              debug info. Largest; works directly with delve / `go tool
  #              pprof -symbolize`. Use for development and post-mortems.
  #   default  — `-ldflags "-s -w"`. Drops the symbol table (-s) and DWARF
  #              info (-w). ~25% smaller. Production default; matches the
  #              existing Containerfile.
  #   stripped — default + binutils `strip` over the build outputs. A few
  #              more % off. Smallest. Loses the Go buildid (still readable
  #              via `go version <bin>` because that's a separate note
  #              section preserved by strip).
  buildVariants = {
    debug = {
      extraLdflags = [ ];
      doStrip = false;
      tagSuffix = "-debug";
    };
    default = {
      extraLdflags = [
        "-s"
        "-w"
      ];
      doStrip = false;
      tagSuffix = "";
    };
    stripped = {
      extraLdflags = [
        "-s"
        "-w"
      ];
      doStrip = true;
      tagSuffix = "-stripped";
    };
  };

  buildTags = [
    "netgo"
    "osusergo"
  ];
  cgoEnabled = false;

  # Destination flavors. Each maps to a list of `dest_<scheme>` build tags
  # appended to the binary's build. `null` means "all" — backward-compat
  # default that pulls in every library destination (kafka/nats/nsq/valkey/s3parquet)
  # plus the debug destinations below.
  # Stdlib destinations (null/stdout/stderr/tcp/http/udp/unix/unixgram) are
  # always compiled regardless of this list.
  #
  # See nix/binaries.nix for which flavors are surfaced as top-level attrs.
  destinationFlavors = {
    full = null;
    min = [ ];
    kafka = [ "kafka" ];
    nats = [ "nats" ];
    nsq = [ "nsq" ];
    valkey = [ "valkey" ];
    s3parquet = [ "s3parquet" ];
  };

  # The full destination set, expanded explicitly. mkGoBinary uses this when
  # `destinations = null` is passed (the "full" flavor) so the build tag
  # surface is identical to the explicit `destinations = [ "kafka" "nats" "nsq" "valkey" ]` form.
  allLibraryDestinations = [
    "kafka"
    "nats"
    "nsq"
    "valkey"
    "s3parquet"
  ];

  # Debug destinations: stdlib code, but they write wherever configuration
  # points them, so they are tag-gated like the library destinations and
  # compiled only into the full (development) flavor — `destinations = null`.
  # No slim (production) flavor carries them; nix/checks/flavor-tags.nix
  # enforces that.
  debugDestinations = [ "file" ];

  # Build tags that no shipped flavor or image carries. `capture` compiles in
  # the netlink capture writer (-writeFiles), which writes raw netlink replies
  # to disk; it is reachable only through the dedicated `xtcp2-capture` attr.
  # `goip_write` compiles in goip's write verbs (the netlink request
  # encoders); only goip and goip-parity carry it (goipWriteTags below).
  # `gotc_write` compiles in gotc's qdisc, class, filter and chain writes
  # (gotcWriteTags). `gobridge_write` compiles in gobridge's link and mst
  # writes (gobridgeWriteTags).
  # nix/checks/flavor-tags.nix fails if one of these reaches a flavor.
  optInOnlyTags = [
    "capture"
    "goip_write"
    "gotc_write"
    "gobridge_write"
  ];

  # goip's write path: internal/goip's write verbs and pkg/xtcpnl's write
  # request builders. cmd/goip and cmd/goip-parity build with it; xtcp2 and
  # go-link-monitor, which serve goip's listings on /ip, never do.
  goipWriteTags = [ "goip_write" ];

  # gotc's write path: internal/gotc's qdisc and class writes and pkg/xtcpnl's
  # tc write builder. Dry-run like goip's: a write goes to a replay or to
  # GOTC_WRITE_OUT, never to a live socket. The default gotc is built
  # without it and refuses writes.
  gotcWriteTags = [ "gotc_write" ];

  # gobridge's write path: internal/gobridge's link set and mst set and
  # pkg/xtcpnl's bridge write builder. Dry-run like gotc's: a write goes to a
  # replay or to GOBRIDGE_WRITE_OUT, never to a live socket. The default
  # gobridge is built without it and refuses writes.
  gobridgeWriteTags = [ "gobridge_write" ];

  # Enrichment flavors — the third build axis, alongside buildVariants and
  # destinationFlavors. Each maps to a list of `enrich_<feature>` build tags.
  #
  # These two enrichers are opt-in at COMPILE time, unlike the container /
  # lldp / nic / nsid enrichers which are always compiled and toggled only at
  # runtime. The reason is weight: pkg/ipasn pulls in parquet-go and bart, and
  # without a tag it links into every flavor including `min` — which defeats
  # the whole point of a stdlib-only build. Before the enrichment work,
  # parquet-go reached the daemon only via `//go:build dest_s3parquet`.
  #
  #   none     — neither enricher. The plain slim flavors.
  #   asn      — IP->ASN lookup (pkg/ipasn: parquet-go + bart).
  #   locality — network-locality classification (pkg/localnet: bart).
  #   enrich   — both.
  #
  # Both still default to OFF at runtime (-enrichAsn / -enrichLocality); the
  # tag only decides whether the code is in the binary at all. Asking for an
  # enricher that was not compiled in is a fatal startup error, not a silent
  # no-op — see pkg/xtcp/enrich_core.go.
  enrichmentFlavors = {
    none = [ ];
    asn = [ "asn" ];
    locality = [ "locality" ];
    enrich = [
      "asn"
      "locality"
    ];
  };

  # The full enrichment set, expanded explicitly. mkGoBinary uses this when
  # `enrichments = null` is passed, which is the default — so every existing
  # call site (the per-cmd attrs and the three fat images) keeps every
  # enricher and nothing about them changes.
  allEnrichmentFeatures = [
    "asn"
    "locality"
  ];

  # Go vendor hash. Update by running `nix build .#xtcp2` and pasting the
  # `got:` value from the hash mismatch error. Used by every Nix check that
  # needs deps in the sandbox (see nix/lib/goModules.nix).
  goVendorHash = "sha256-edC07JgIpw07SXDd1ieNNBGLhRvNDTkqNUIpmYUsx0Q=";
}
