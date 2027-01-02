# nix/nfsfuzz.nix
#
# nfsfuzz (tools/nfsfuzz): the NFS server-side fuzzing runner of
# docs/nfs/analysis-plan.md N6-T02. It sends the capture corpus's own calls
# (nfsreplay seeds), hand-crafted requests known to be bad, and seeded
# mutations of both to a kernel nfsd, and counts what nfsd did with each
# by the class of its reply. The guest that runs it against the fuzz kernel
# is nix/kernel/nfsd-fuzz.nix.
#
# The binary is built from four packages of the repository's module -- the
# runner, its RPC client (tools/nfsrpc), the mutation engine (tools/nfsmutate)
# and the walker (tools/nfsxdr), whose definitions the mutations are made by -- and linked statically, with the
# standard library alone, so the guest needs no library store path. The
# walker's definitions are embedded in it.
#
# seeds is the corpus's calls as files, one call per file, written by
# nfsreplay: what the guest runs its seeds and mutations cases on.
{
  pkgs,
  go,
  src,
  nfsreplay,
}:

let
  goEnvironment = ''
    export HOME=$TMPDIR GOCACHE=$TMPDIR/gocache GOFLAGS=-mod=mod GOTOOLCHAIN=local GOPROXY=off CGO_ENABLED=0
  '';
  module = "github.com/randomizedcoder/xtcp2";
  goMod = ''
    printf 'module ${module}\n\ngo ${go.version}\n' > go.mod
  '';

  bin = pkgs.runCommand "nfsfuzz" { nativeBuildInputs = [ go ]; } ''
    ${goEnvironment}
    mkdir -p build/tools/nfsfuzz build/tools/nfsrpc build/tools/nfsxdr/xdr build/tools/nfsmutate
    for p in nfsfuzz nfsrpc nfsxdr nfsmutate; do
      for f in ${src}/tools/$p/*.go; do
        case "$f" in *_test.go) ;; *) cp "$f" build/tools/$p/ ;; esac
      done
    done
    cp ${src}/tools/nfsxdr/xdr/*.x build/tools/nfsxdr/xdr/
    cd build
    ${goMod}
    go build -trimpath -o $out/bin/nfsfuzz ./tools/nfsfuzz
  '';

  corpus = "${src}/pkg/nfswire/testdata/7_4_0_rc4";

  seeds = pkgs.runCommand "nfsfuzz-seeds" { } ''
    mkdir -p $out
    ${nfsreplay.bin}/bin/nfsreplay seeds -dir ${corpus} -out $out
  '';
in
{
  inherit bin seeds;
}
