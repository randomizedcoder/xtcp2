# nix/nfswire-replay.nix
#
# nfsreplay (tools/nfsreplay): indexes the captured NFS traffic of
# pkg/nfswire/testdata and replays a capture to a kernel NFS client
# (docs/nfs/analysis-plan.md N5-T03). The replay guest
# (nix/kernel/nfs-replay.nix) runs the binary; it is linked statically, with
# the standard library alone, so the guest needs no library store path.
#
# The check runs the tests of the tool, of the walker (tools/nfsxdr), of
# the RPC client (tools/nfsrpc), the mutation engine (tools/nfsmutate) and
# of the server-side fuzzing runner
# (tools/nfsfuzz, nix/nfsfuzz.nix), which read the committed corpus: every
# program payload in it is walked to its last byte by the wire definitions.
# It then runs the freshness gate: the committed manifest and indexes are
# the ones this code writes now. The tests are built as the repository's
# module, since the walk test imports the walker and the runner imports
# both; the binaries need nothing beyond their own packages.
{
  pkgs,
  go,
  src,
}:

let
  sources = "${src}/tools/nfsreplay";
  walker = "${src}/tools/nfsxdr";
  rpc = "${src}/tools/nfsrpc";
  fuzzer = "${src}/tools/nfsfuzz";
  mutator = "${src}/tools/nfsmutate";
  goEnvironment = ''
    export HOME=$TMPDIR GOCACHE=$TMPDIR/gocache GOFLAGS=-mod=mod GOTOOLCHAIN=local GOPROXY=off CGO_ENABLED=0
  '';

  # The binary spans three packages of the repository's module -- the tool,
  # the mutation engine (tools/nfsmutate) and the walker (tools/nfsxdr),
  # whose definitions the engine reads, embedded -- and is linked
  # statically, with the standard library alone, so the guest needs no
  # library store path.
  bin = pkgs.runCommand "nfsreplay" { nativeBuildInputs = [ go ]; } ''
    ${goEnvironment}
    mkdir -p build/tools/nfsreplay build/tools/nfsmutate build/tools/nfsxdr/xdr $out/bin
    for p in nfsreplay nfsmutate nfsxdr; do
      for f in ${src}/tools/$p/*.go; do
        case "$f" in *_test.go) ;; *) cp "$f" build/tools/$p/ ;; esac
      done
    done
    cp ${src}/tools/nfsxdr/xdr/*.x build/tools/nfsxdr/xdr/
    cd build
    printf 'module github.com/randomizedcoder/xtcp2\n\ngo ${go.version}\n' > go.mod
    go build -trimpath -o $out/bin/nfsreplay ./tools/nfsreplay
  '';

  # The committed corpus, in the layout the tests expect it under the
  # package directory.
  corpus = "${src}/pkg/nfswire/testdata/7_4_0_rc4";

  check = pkgs.runCommand "xtcp2-test-nfswire" { nativeBuildInputs = [ go ]; } ''
    ${goEnvironment}
    mkdir -p build/tools/nfsreplay build/tools/nfsxdr/xdr build/tools/nfsrpc build/tools/nfsfuzz build/tools/nfsmutate build/pkg/nfswire/testdata
    cp ${sources}/*.go build/tools/nfsreplay/
    # the tests read definitions from testdata (RFC 7863's SEQUENCE)
    cp -r ${sources}/testdata build/tools/nfsreplay/
    cp -r ${walker}/. build/tools/nfsxdr/
    cp ${rpc}/*.go build/tools/nfsrpc/
    cp ${fuzzer}/*.go build/tools/nfsfuzz/
    cp ${mutator}/*.go build/tools/nfsmutate/
    cp -r ${corpus} build/pkg/nfswire/testdata/
    cd build
    printf 'module github.com/randomizedcoder/xtcp2\n\ngo ${go.version}\n' > go.mod
    go test ./tools/... > $out
    go run ./tools/nfsreplay index -check -dir pkg/nfswire/testdata/7_4_0_rc4 >> $out
  '';
in
{
  inherit bin check corpus;
  packages = { nfsreplay = bin; };
  checks = { test-nfswire = check; };
}
