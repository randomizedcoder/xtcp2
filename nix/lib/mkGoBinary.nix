# nix/lib/mkGoBinary.nix
#
# Builds a single Go binary from ./cmd/<name>/.
#
# Parameters:
#   name           — binary name (matches cmd/<name>/)
#   src            — source tree (typically the repo root)
#   variant        — one of "debug", "default", "stripped" (see versions.nix
#                    buildVariants for the trade-offs). Drives:
#                      - ldflags (whether `-s -w` are appended)
#                      - postFixup strip(1) pass
#                      - the derivation `pname` suffix
#   destinations   — library destinations to compile in (see versions.nix
#                    destinationFlavors); null = all, [] = stdlib only
#   enrichments    — enrichment features to compile in (see versions.nix
#                    enrichmentFlavors); null = all, [] = none
#   treatment      — compile the TCP route treatment agent into cmd/xtcp2
#                    (`-tags treatment`, see docs/tcp-controller.md); null =
#                    only for the full destination set, i.e. the fat builds.
#                    Slim flavors read a standalone agent's journal instead.
#   commit, date,
#   version        — injected into main.{commit,date,version} via -ldflags -X
#   extraLdflags   — additional -ldflags entries appended after the variant's
#   doCheck        — run `go test ./...` during build (default: false; we run
#                    tests as separate Nix checks instead, mirroring gosrt)
#   goos, goarch   — cross-compile for another GOOS/GOARCH, in Go's names
#                    ("darwin"/"arm64", not Nix's "aarch64"), from any build
#                    host. Tests cannot run, so
#                    doCheck is forced off; the host's strip(1) cannot read a
#                    foreign binary, so the strip pass is replaced by Go's own
#                    `-s -w`. The derivation name gains a -<goarch>-<goos>
#                    suffix in Nix's system naming (arm64 → aarch64) so it
#                    cannot be confused with the native build.
#
{
  pkgs,
  lib,
}:

let
  versions = import ../versions.nix { inherit pkgs; };

  # Build with the pinned Go toolchain (versions.go = go_1_27), not pkgs'
  # default `go` — otherwise the compiled binary uses whatever pkgs.go
  # resolves to, defeating the version pin.
  buildGoModule = pkgs.buildGoModule.override { inherit (versions) go; };
in
{
  name,
  src,
  # Subdirectory containing the main package. Defaults to "cmd/${name}"
  # for the historical/production binaries; explicit override lets us
  # build tools/* helpers (tcp_server, tcp_client, …) through the same
  # variant + flavor machinery without moving them out of tools/.
  subPath ? "cmd/${name}",
  variant ? "default",
  # Library destinations to compile into the binary. `null` (default) →
  # every destination (matches pre-build-tag behaviour). `[]` → stdlib
  # destinations only. A list of strings like `[ "kafka" ]` → just those.
  # Stdlib destinations (null/udp/unix/unixgram) are always compiled in.
  destinations ? null,
  # Enrichment features to compile into the binary. `null` (default) → every
  # enricher, which is what all the pre-existing call sites want. `[]` → none.
  # A list like `[ "asn" ]` → just those. See versions.nix enrichmentFlavors
  # for why these two are compile-time gated when the other enrichers are not.
  enrichments ? null,
  # Whether cmd/xtcp2 embeds the treatment agent (build tag `treatment`).
  # `null` → follow the destination axis: the fat builds (destinations ==
  # null) embed it, the slim per-destination flavors do not and pair with
  # the standalone xtcp2-treatment-agent + -treatmentAttribution. A build
  # without the tag refuses -treatmentConfig at startup, like a slim build
  # refuses an enricher it lacks.
  treatment ? null,
  vendorHash ? versions.goVendorHash,
  commit ? "nix",
  date ? "1970-01-01-00:00",
  # Defaults to the repo-root ./VERSION (hand-bumped semver). Normally supplied
  # by binaries.nix, which reads the same file; this default only applies to a
  # direct mkGoBinary call. Keep both in sync with ./VERSION as the source.
  version ? lib.fileContents ../../VERSION,
  extraLdflags ? [ ],
  doCheck ? false,
  # Cross-compile target. null (native) is every existing call site. Both
  # must be set together (see the cross assertion below).
  goos ? null,
  goarch ? null,
  # When true, compile with `-cover` so the binary writes Go coverage
  # data to $GOCOVERDIR on exit. Used by the microvm lifecycle
  # coverage harness (nix/microvms/) to capture integration-test
  # coverage that unit tests alone can't reach.
  coverage ? false,
  # Extra build tags beyond the destination and enrichment axes, e.g.
  # [ "capture" ] for the netlink capture writer. Each tag is appended to the
  # pname so the derivation is distinct from the plain build.
  extraTags ? [ ],
  # Production flavor: links -X main.flavorProduction=true, which makes
  # xtcp2 refuse a credential passed as a flag (cmd/xtcp2/secrets.go). The
  # slim per-destination flavors set it; the full (development) build and
  # every other binary do not.
  production ? false,
  # When coverage=true, the comma-separated package patterns whose code
  # gets instrumented. Defaults to the full xtcp2 namespace.
  coverPkg ? "github.com/randomizedcoder/xtcp2/...",
}:

let
  variantCfg =
    versions.buildVariants.${variant}
      or (throw "mkGoBinary: unknown variant '${variant}'; expected one of ${toString (builtins.attrNames versions.buildVariants)}");

  cross = goos != null || goarch != null;
  # Go's arch names on the left, Nix system names on the right.
  goarchToNix = {
    arm64 = "aarch64";
    amd64 = "x86_64";
  };
  crossTarget =
    assert (goos == null) == (goarch == null);
    if cross then "${goarchToNix.${goarch} or goarch}-${goos}" else "";

  # Resolve the effective destination list.
  effectiveDestinations =
    if destinations == null then
      versions.allLibraryDestinations ++ versions.debugDestinations
    else
      destinations;

  # `dest_kafka`, `dest_nats`, … — one tag per included library destination.
  destinationTags = map (s: "dest_${s}") effectiveDestinations;

  # Short suffix encoding the destination set, used in pname so different
  # flavors produce distinct derivations. Empty for the default ("full") set
  # so the legacy `xtcp2-<variant>` names stay stable.
  destSuffix =
    if destinations == null then
      ""
    else if destinations == [ ] then
      "-min"
    else
      "-" + lib.concatStringsSep "-" destinations;

  # Same shape as the destination axis, one tag per included enricher.
  effectiveEnrichments = if enrichments == null then versions.allEnrichmentFeatures else enrichments;

  enrichmentTags = map (f: "enrich_${f}") effectiveEnrichments;

  # The treatment agent rides the destination axis unless told otherwise:
  # embedded in the fat builds, left to the standalone binary in slim ones.
  embedTreatment = if treatment == null then destinations == null else treatment;
  treatmentTags = lib.optional embedTreatment "treatment";

  # Unlike destSuffix there is no "-min" equivalent: the empty enrichment set
  # is the plain name, so `xtcp2-min` / `xtcp2-s3parquet` keep the names they
  # have always had while gaining `-asn` / `-locality` / `-asn-locality`
  # siblings. `null` is also the plain name, for the full-featured call sites.
  enrichSuffix =
    if enrichments == null || enrichments == [ ] then
      ""
    else
      "-" + lib.concatStringsSep "-" enrichments;
in
# buildGoModule sets env.GOOS/GOARCH from the Go package's own target platform
# *after* merging the caller's `env` (nixpkgs pkgs/build-support/go/module.nix),
# so a cross target has to be applied on top of the derivation rather than
# passed in. overrideAttrs sees the merged env and replaces just the two.
(buildGoModule {
  pname = "${name}${destSuffix}${enrichSuffix}${
    lib.concatMapStrings (t: "-${t}") extraTags
  }${variantCfg.tagSuffix}${lib.optionalString cross "-${crossTarget}"}${lib.optionalString coverage "-cover"}";
  inherit
    version
    src
    vendorHash
    ;

  subPackages = [ subPath ];

  env = {
    CGO_ENABLED = if versions.cgoEnabled then "1" else "0";
  }
  // lib.optionalAttrs cross {
    GOOS = goos;
    GOARCH = goarch;
  };

  # A cross-compiled binary cannot run on the build host.
  doCheck = doCheck && !cross;

  tags = versions.buildTags ++ destinationTags ++ enrichmentTags ++ treatmentTags ++ extraTags;

  ldflags =
    variantCfg.extraLdflags
    ++ [
      "-X main.commit=${commit}"
      "-X main.date=${date}"
      "-X main.version=${version}"
    ]
    ++ lib.optional production "-X main.flavorProduction=true"
    # The host strip(1) cannot read a foreign object file, so a cross build
    # gets Go's own symbol/dwarf stripping instead of the postFixup pass.
    ++ lib.optionals cross [
      "-s"
      "-w"
    ]
    ++ extraLdflags;

  # Strip and trim paths. When coverage=true, also append `-cover` +
  # `-coverpkg=<patterns>` so the binary writes per-package coverage
  # profiles to $GOCOVERDIR on clean exit.
  #
  # Profile-guided optimization (PGO) is applied automatically: Go's default
  # `-pgo=auto` picks up a `default.pgo` committed next to the main package
  # (e.g. cmd/xtcp2/default.pgo), and the full source tree is copied into the
  # build sandbox, so no explicit `-pgo` flag is needed here. To refresh the
  # profile, see docs/performance.md ("PGO & profiling").
  preBuild = ''
    export GOFLAGS="-trimpath ''${GOFLAGS:-}"
  ''
  + lib.optionalString coverage ''
    export GOFLAGS="-cover -coverpkg=${coverPkg} ''${GOFLAGS:-}"
  '';

  # Filippo's trick: `strip` after -s -w shaves a bit more off. Only applied
  # to the "stripped" variant. Other variants explicitly disable Nix's
  # automatic strip so the debug variant keeps its symbols.
  dontStrip = !variantCfg.doStrip || cross;
  postFixup = lib.optionalString (variantCfg.doStrip && !cross) ''
    for bin in $out/bin/*; do
      ${pkgs.binutils-unwrapped}/bin/strip --strip-all "$bin"
    done
  '';

  meta = with lib; {
    description = "xtcp2 ${name} (${variant}) — TCP socket introspection tooling";
    homepage = "https://github.com/randomizedcoder/xtcp2";
    license = licenses.mit;
    platforms = platforms.linux ++ platforms.darwin;
    mainProgram = name;
  };
}).overrideAttrs
  (
    old:
    lib.optionalAttrs (cross || pkgs.stdenv.hostPlatform.isDarwin) {
      env =
        old.env
        // lib.optionalAttrs cross {
          GOOS = goos;
          GOARCH = goarch;
          # Go 1.27 defaults to a PIE build on macOS. arm64 links PIE
          # internally; amd64 does not and would want a C toolchain, so
          # there the plain executable is asked for instead (a non-PIE
          # binary is fine on macOS x86_64; the internal linker ad-hoc
          # signs it either way).
          GOFLAGS =
            old.env.GOFLAGS + lib.optionalString (goos == "darwin" && goarch == "amd64") " -buildmode=exe";
        };
      # buildGoModule parks a cross-compiled binary under bin/<GOOS>_<GOARCH>/
      # and only flattens it for a nixpkgs-style cross stdenv, which this is
      # not (the target is set through the environment). Put it where every
      # other xtcp2 binary lives, so `result/bin/xtcp2-mac` is the path on a
      # Mac too.
      postInstall = lib.optionalString cross ''
        if [ -d "$out/bin/${goos}_${goarch}" ]; then
          mv "$out/bin/${goos}_${goarch}"/* "$out/bin/"
          rmdir "$out/bin/${goos}_${goarch}"
        fi
      '';
    }
  )
