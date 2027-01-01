# nix/nfswire-replay.nix
#
# nfsreplay (tools/nfsreplay): indexes the captured NFS traffic of
# pkg/nfswire/testdata and replays a capture to a kernel NFS client
# (docs/nfs/analysis-plan.md N5-T03). The replay guest
# (nix/kernel/nfs-replay.nix) runs the binary; it is linked statically, with
# the standard library alone, so the guest needs no library store path.
#
# The check runs the tool's tests, which read the committed corpus, and its
# freshness gate: the committed manifest and indexes are the ones this code
# writes now.
{
  pkgs,
  go,
  src,
}:

let
  sources = "${src}/tools/nfsreplay";
  goEnvironment = ''
    export HOME=$TMPDIR GOCACHE=$TMPDIR/gocache GOFLAGS=-mod=mod GOTOOLCHAIN=local GOPROXY=off CGO_ENABLED=0
  '';

  bin = pkgs.runCommand "nfsreplay" { nativeBuildInputs = [ go ]; } ''
    ${goEnvironment}
    mkdir -p build $out/bin
    for f in ${sources}/*.go; do
      case "$f" in *_test.go) ;; *) cp "$f" build/ ;; esac
    done
    cd build
    printf 'module nfsreplay\n\ngo ${go.version}\n' > go.mod
    go build -trimpath -o $out/bin/nfsreplay .
  '';

  # The committed corpus, in the layout the tests expect it under the
  # package directory.
  corpus = "${src}/pkg/nfswire/testdata/7_4_0_rc4";

  check = pkgs.runCommand "xtcp2-test-nfswire" { nativeBuildInputs = [ go ]; } ''
    ${goEnvironment}
    mkdir -p build/tools/nfsreplay build/pkg/nfswire/testdata
    cp ${sources}/*.go build/tools/nfsreplay/
    cp -r ${corpus} build/pkg/nfswire/testdata/
    cd build
    printf 'module nfsreplaytest\n\ngo ${go.version}\n' > go.mod
    go test ./tools/... > $out
    go run ./tools/nfsreplay index -check -dir pkg/nfswire/testdata/7_4_0_rc4 >> $out
  '';
in
{
  inherit bin check corpus;
  packages = { nfsreplay = bin; };
  checks = { test-nfswire = check; };
}
